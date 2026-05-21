package uiscsi

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/uiscsi/uiscsi/internal/login"
	"github.com/uiscsi/uiscsi/internal/pdu"
	"github.com/uiscsi/uiscsi/internal/session"
	"github.com/uiscsi/uiscsi/internal/transport"
)

// newTestPublicSession creates a public Session backed by a net.Pipe for testing.
func newTestPublicSession(t *testing.T) (*Session, net.Conn) {
	t.Helper()
	clientConn, targetConn := net.Pipe()

	tc := transport.NewConnFromNetConn(clientConn)
	params := login.Defaults()
	params.CmdSN = 1
	params.ExpStatSN = 1

	s := session.NewSession(tc, params,
		session.WithKeepaliveInterval(30*time.Second),
	)
	sess := &Session{s: s}
	sess.initOps()

	t.Cleanup(func() {
		go targetRespondToLogout(targetConn)
		sess.Close()
		targetConn.Close()
	})

	return sess, targetConn
}

// targetRespondToLogout reads PDUs and responds to Logout so Close() completes.
func targetRespondToLogout(conn net.Conn) {
	for {
		raw, err := transport.ReadRawPDU(conn, false, false, 0)
		if err != nil {
			return
		}
		opcode := pdu.OpCode(raw.BHS[0] & 0x3f)
		if opcode != pdu.OpLogoutReq {
			continue
		}
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		resp := &pdu.LogoutResp{
			Header: pdu.Header{
				OpCode_:          pdu.OpLogoutResp,
				Final:            true,
				InitiatorTaskTag: itt,
			},
			Response: 0,
		}
		bhs, err := resp.MarshalBHS()
		if err != nil {
			return
		}
		_ = transport.WriteRawPDU(conn, &transport.RawPDU{BHS: bhs})
		return
	}
}

// readPDUFromTarget reads and decodes the next PDU from the target conn.
func readPDUFromTarget(t *testing.T, conn net.Conn) (*transport.RawPDU, pdu.OpCode) {
	t.Helper()
	raw, err := transport.ReadRawPDU(conn, false, false, 0)
	if err != nil {
		t.Fatalf("read PDU: %v", err)
	}
	opcode := pdu.OpCode(raw.BHS[0] & 0x3f)
	return raw, opcode
}

// sendSCSIResponse sends a SCSI Response PDU back to the initiator.
func sendSCSIResponse(t *testing.T, conn net.Conn, itt uint32, status uint8, statSN uint32, senseData []byte) {
	t.Helper()
	resp := &pdu.SCSIResponse{
		Header: pdu.Header{
			OpCode_:          pdu.OpSCSIResponse,
			Final:            true,
			InitiatorTaskTag: itt,
			DataSegmentLen:   uint32(len(senseData)),
		},
		Status:   status,
		StatSN:   statSN,
		ExpCmdSN: 2,
		MaxCmdSN: 10,
		Data:     senseData,
	}
	bhs, err := resp.MarshalBHS()
	if err != nil {
		t.Fatalf("MarshalBHS: %v", err)
	}
	raw := &transport.RawPDU{BHS: bhs, DataSegment: senseData}
	if err := transport.WriteRawPDU(conn, raw); err != nil {
		t.Fatalf("write SCSIResponse: %v", err)
	}
}

// sendDataInWithStatus sends a Data-In PDU with S=1 (status piggybacked).
func sendDataInWithStatus(t *testing.T, conn net.Conn, itt uint32, data []byte, status uint8, statSN uint32) {
	t.Helper()
	din := &pdu.DataIn{
		Header: pdu.Header{
			OpCode_:          pdu.OpDataIn,
			Final:            true,
			InitiatorTaskTag: itt,
			DataSegmentLen:   uint32(len(data)),
		},
		HasStatus: true,
		Status:    status,
		StatSN:    statSN,
		ExpCmdSN:  1,
		MaxCmdSN:  10,
		DataSN:    0,
		Data:      data,
	}
	bhs, err := din.MarshalBHS()
	if err != nil {
		t.Fatalf("MarshalBHS DataIn: %v", err)
	}
	raw := &transport.RawPDU{BHS: bhs, DataSegment: data}
	if err := transport.WriteRawPDU(conn, raw); err != nil {
		t.Fatalf("write DataIn: %v", err)
	}
}

// sendTMFResponse sends a Task Management Response PDU.
func sendTMFResponse(t *testing.T, conn net.Conn, itt uint32, response uint8, statSN uint32) {
	t.Helper()
	resp := &pdu.TaskMgmtResp{
		Header: pdu.Header{
			OpCode_:          pdu.OpTaskMgmtResp,
			Final:            true,
			InitiatorTaskTag: itt,
		},
		Response: response,
		StatSN:   statSN,
		ExpCmdSN: 2,
		MaxCmdSN: 10,
	}
	bhs, err := resp.MarshalBHS()
	if err != nil {
		t.Fatalf("MarshalBHS TMFResp: %v", err)
	}
	if err := transport.WriteRawPDU(conn, &transport.RawPDU{BHS: bhs}); err != nil {
		t.Fatalf("write TMFResp: %v", err)
	}
}

// ── Session accessor tests ──────────────────────────────────────────

func TestSessionAccessors(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	if sess.SCSI() == nil {
		t.Error("SCSI() returned nil")
	}
	if sess.TMF() == nil {
		t.Error("TMF() returned nil")
	}
	if sess.Raw() == nil {
		t.Error("Raw() returned nil")
	}
	if sess.Protocol() == nil {
		t.Error("Protocol() returned nil")
	}
}

// ── submitAndCheck tests ────────────────────────────────────────────

func TestSubmitAndCheckGoodStatus(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, op := readPDUFromTarget(t, targetConn)
		if op != pdu.OpSCSICommand {
			t.Errorf("opcode: got %v, want SCSICommand", op)
			return
		}
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	cmd := session.Command{}
	cmd.CDB[0] = 0x00 // TEST UNIT READY
	data, err := submitAndCheck(sess.s, context.Background(), cmd)
	if err != nil {
		t.Fatalf("submitAndCheck: %v", err)
	}
	if data != nil {
		t.Errorf("data: got %v, want nil", data)
	}
}

func TestSubmitAndCheckCheckCondition(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	// Build fixed-format sense data: KEY=MEDIUM_ERROR, ASC/ASCQ=0x11/0x00
	// Per RFC 7143 Section 11.4.7.2, sense data in a SCSIResponse data
	// segment is prefixed by a 2-byte big-endian SenseLength field.
	rawSense := []byte{
		0x70,       // Response code: current, fixed
		0x00,       // Obsolete
		0x03,       // Sense key: MEDIUM ERROR
		0, 0, 0, 0, // Information
		0x0A,       // Additional sense length
		0, 0, 0, 0, // Command-specific
		0x11, // ASC
		0x00, // ASCQ
		0, 0, 0, 0, // FRU, SKSV
	}
	sense := make([]byte, 2+len(rawSense))
	binary.BigEndian.PutUint16(sense[0:2], uint16(len(rawSense)))
	copy(sense[2:], rawSense)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x02, 1, sense)
	}()

	cmd := session.Command{}
	cmd.CDB[0] = 0x00
	_, err := submitAndCheck(sess.s, context.Background(), cmd)
	if err == nil {
		t.Fatal("expected error for CHECK CONDITION")
	}
	var se *SCSIError
	if !errors.As(err, &se) {
		t.Fatalf("expected *SCSIError, got %T: %v", err, err)
	}
	if se.Status != 0x02 {
		t.Errorf("Status: got 0x%02X, want 0x02", se.Status)
	}
	if se.SenseKey != 0x03 {
		t.Errorf("SenseKey: got 0x%02X, want 0x03", se.SenseKey)
	}
	if se.ASC != 0x11 {
		t.Errorf("ASC: got 0x%02X, want 0x11", se.ASC)
	}
}

func TestSubmitAndCheckContextCanceled(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	cmd := session.Command{}
	cmd.CDB[0] = 0x00
	_, err := submitAndCheck(sess.s, ctx, cmd)
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
}

// ── SCSIOps tests ───────────────────────────────────────────────────

func TestSCSIOpsTestUnitReady(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().TestUnitReady(context.Background(), 0)
	if err != nil {
		t.Fatalf("TestUnitReady: %v", err)
	}
}

func TestSCSIOpsReadBlocks(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	blockData := bytes.Repeat([]byte{0xAB}, 512)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		// Verify CDB is READ(16) = opcode 0x88
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x88 {
			t.Errorf("CDB opcode: got 0x%02X, want 0x88 (READ16)", scsiCmd.CDB[0])
		}
		sendDataInWithStatus(t, targetConn, itt, blockData, 0x00, 1)
	}()

	data, err := sess.SCSI().ReadBlocks(context.Background(), 0, 0, 1, 512)
	if err != nil {
		t.Fatalf("ReadBlocks: %v", err)
	}
	if !bytes.Equal(data, blockData) {
		t.Errorf("data length: got %d, want %d", len(data), len(blockData))
	}
}

func TestSCSIOpsWriteBlocks(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	writeData := []byte("hello blocks")

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		// Verify CDB is WRITE(16) = opcode 0x8A
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x8A {
			t.Errorf("CDB opcode: got 0x%02X, want 0x8A (WRITE16)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().WriteBlocks(context.Background(), 0, 0, 1, uint32(len(writeData)), writeData)
	if err != nil {
		t.Fatalf("WriteBlocks: %v", err)
	}
}

func TestSCSIOpsModeSense6(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	modeData := []byte{0x03, 0x00, 0x00, 0x00} // minimal mode page header

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x1A {
			t.Errorf("CDB opcode: got 0x%02X, want 0x1A (MODE SENSE 6)", scsiCmd.CDB[0])
		}
		sendDataInWithStatus(t, targetConn, itt, modeData, 0x00, 1)
	}()

	data, err := sess.SCSI().ModeSense6(context.Background(), 0, 0x3F, 0x00)
	if err != nil {
		t.Fatalf("ModeSense6: %v", err)
	}
	if !bytes.Equal(data, modeData) {
		t.Errorf("data: got %v, want %v", data, modeData)
	}
}

func TestSCSIOpsSynchronizeCache(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x91 {
			t.Errorf("CDB opcode: got 0x%02X, want 0x91 (SYNCHRONIZE CACHE 16)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().SynchronizeCache(context.Background(), 0)
	if err != nil {
		t.Fatalf("SynchronizeCache: %v", err)
	}
}

func TestSCSIOpsVerify(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x8F {
			t.Errorf("CDB opcode: got 0x%02X, want 0x8F (VERIFY 16)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().Verify(context.Background(), 0, 0, 10)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestSCSIOpsUnmap(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x42 {
			t.Errorf("CDB opcode: got 0x%02X, want 0x42 (UNMAP)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().Unmap(context.Background(), 0, []UnmapBlockDescriptor{
		{LBA: 0, Blocks: 100},
		{LBA: 200, Blocks: 50},
	})
	if err != nil {
		t.Fatalf("Unmap: %v", err)
	}
}

func TestSCSIOpsModeSelect6(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x15 {
			t.Errorf("CDB opcode: got 0x%02X, want 0x15 (MODE SELECT 6)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().ModeSelect6(context.Background(), 0, []byte{0x00, 0x00, 0x00, 0x00})
	if err != nil {
		t.Fatalf("ModeSelect6: %v", err)
	}
}

func TestSCSIOpsStartStopUnit(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		scsiCmd := &pdu.SCSICommand{}
		scsiCmd.UnmarshalBHS(raw.BHS)
		if scsiCmd.CDB[0] != 0x1B {
			t.Errorf("CDB opcode: got 0x%02X, want 0x1B (START STOP UNIT)", scsiCmd.CDB[0])
		}
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	err := sess.SCSI().StartStopUnit(context.Background(), 0, 0, true, false)
	if err != nil {
		t.Fatalf("StartStopUnit: %v", err)
	}
}

// ── RawOps tests ────────────────────────────────────────────────────

func TestRawOpsExecuteRead(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	respData := []byte("raw read data")

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendDataInWithStatus(t, targetConn, itt, respData, 0x00, 1)
	}()

	cdb := []byte{0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0} // READ(10)
	result, err := sess.Raw().Execute(context.Background(), 0, cdb, WithDataIn(256))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Status != 0x00 {
		t.Errorf("Status: got 0x%02X, want 0x00", result.Status)
	}
	if !bytes.Equal(result.Data, respData) {
		t.Errorf("Data: got %q, want %q", result.Data, respData)
	}
}

func TestRawOpsExecuteNonRead(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	cdb := []byte{0x00, 0, 0, 0, 0, 0} // TEST UNIT READY
	result, err := sess.Raw().Execute(context.Background(), 0, cdb)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Status != 0x00 {
		t.Errorf("Status: got 0x%02X, want 0x00", result.Status)
	}
	if result.Data != nil {
		t.Errorf("Data: got %v, want nil", result.Data)
	}
}

func TestRawOpsExecuteEmptyCDB(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	_, err := sess.Raw().Execute(context.Background(), 0, nil)
	if err == nil {
		t.Fatal("expected error for empty CDB")
	}
}

func TestRawOpsExecuteOversizedCDB(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	cdb := make([]byte, 17) // exceeds 16-byte max
	_, err := sess.Raw().Execute(context.Background(), 0, cdb)
	if err == nil {
		t.Fatal("expected error for oversized CDB")
	}
}

func TestRawOpsExecuteCheckCondition(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	// Wrap sense data with 2-byte length prefix per RFC 7143 Section 11.4.7.2.
	rawSense := []byte{0x70, 0x00, 0x05, 0, 0, 0, 0, 0x0A, 0, 0, 0, 0, 0x24, 0x00}
	sense := make([]byte, 2+len(rawSense))
	binary.BigEndian.PutUint16(sense[0:2], uint16(len(rawSense)))
	copy(sense[2:], rawSense)

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x02, 1, sense)
	}()

	cdb := []byte{0x00, 0, 0, 0, 0, 0}
	result, err := sess.Raw().Execute(context.Background(), 0, cdb)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Status != 0x02 {
		t.Errorf("Status: got 0x%02X, want 0x02", result.Status)
	}
	if len(result.SenseData) == 0 {
		t.Error("expected sense data")
	}
}

func TestRawOpsStreamExecute(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	respData := []byte("streaming data from target")

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendDataInWithStatus(t, targetConn, itt, respData, 0x00, 1)
	}()

	cdb := []byte{0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0} // READ(10)
	sr, err := sess.Raw().StreamExecute(context.Background(), 0, cdb, WithDataIn(256))
	if err != nil {
		t.Fatalf("StreamExecute: %v", err)
	}

	data, err := io.ReadAll(sr.Data)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(data, respData) {
		t.Errorf("Data: got %q, want %q", data, respData)
	}

	status, _, err := sr.Wait()
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if status != 0x00 {
		t.Errorf("Status: got 0x%02X, want 0x00", status)
	}
}

func TestRawOpsStreamExecuteEmptyCDB(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	_, err := sess.Raw().StreamExecute(context.Background(), 0, nil, WithDataIn(256))
	if err == nil {
		t.Fatal("expected error for empty CDB")
	}
}

func TestRawOpsExecuteWrite(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	writeData := []byte("write payload")

	go func() {
		raw, _ := readPDUFromTarget(t, targetConn)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		sendSCSIResponse(t, targetConn, itt, 0x00, 1, nil)
	}()

	cdb := []byte{0x2A, 0, 0, 0, 0, 0, 0, 0, 1, 0} // WRITE(10)
	result, err := sess.Raw().Execute(context.Background(), 0, cdb,
		WithDataOut(bytes.NewReader(writeData), uint32(len(writeData))))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Status != 0x00 {
		t.Errorf("Status: got 0x%02X, want 0x00", result.Status)
	}
}

// ── TMFOps tests ────────────────────────────────────────────────────

// drainToTMF reads and discards PDUs until a TaskMgmtReq is found.
func drainToTMF(t *testing.T, conn net.Conn) (itt uint32, function uint8) {
	t.Helper()
	for {
		raw, err := transport.ReadRawPDU(conn, false, false, 0)
		if err != nil {
			t.Fatalf("drainToTMF: %v", err)
		}
		opcode := pdu.OpCode(raw.BHS[0] & 0x3f)
		if opcode == pdu.OpTaskMgmtReq {
			tmf := &pdu.TaskMgmtReq{}
			tmf.UnmarshalBHS(raw.BHS)
			return tmf.InitiatorTaskTag, tmf.Function
		}
		// Auto-respond to NOP-Out keepalives to prevent timeouts.
		if opcode == pdu.OpNOPOut {
			nopITT := binary.BigEndian.Uint32(raw.BHS[16:20])
			if nopITT == 0xFFFFFFFF {
				continue
			}
			nopIn := &pdu.NOPIn{
				Header: pdu.Header{
					OpCode_:          pdu.OpNOPIn,
					Final:            true,
					InitiatorTaskTag: nopITT,
				},
				TargetTransferTag: 0xFFFFFFFF,
				StatSN:            0,
				ExpCmdSN:          1,
				MaxCmdSN:          10,
			}
			bhs, _ := nopIn.MarshalBHS()
			_ = transport.WriteRawPDU(conn, &transport.RawPDU{BHS: bhs})
		}
	}
}

func TestTMFOpsTargetWarmReset(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		itt, fn := drainToTMF(t, targetConn)
		if fn != session.TMFTargetWarmReset {
			t.Errorf("Function: got %d, want %d", fn, session.TMFTargetWarmReset)
		}
		sendTMFResponse(t, targetConn, itt, session.TMFRespComplete, 1)
	}()

	result, err := sess.TMF().TargetWarmReset(context.Background())
	if err != nil {
		t.Fatalf("TargetWarmReset: %v", err)
	}
	if result.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", result.Response, session.TMFRespComplete)
	}
}

func TestTMFOpsTargetColdReset(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		itt, fn := drainToTMF(t, targetConn)
		if fn != session.TMFTargetColdReset {
			t.Errorf("Function: got %d, want %d", fn, session.TMFTargetColdReset)
		}
		sendTMFResponse(t, targetConn, itt, session.TMFRespComplete, 1)
	}()

	result, err := sess.TMF().TargetColdReset(context.Background())
	if err != nil {
		t.Fatalf("TargetColdReset: %v", err)
	}
	if result.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", result.Response, session.TMFRespComplete)
	}
}

func TestTMFOpsLUNReset(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		itt, fn := drainToTMF(t, targetConn)
		if fn != session.TMFLogicalUnitReset {
			t.Errorf("Function: got %d, want %d", fn, session.TMFLogicalUnitReset)
		}
		sendTMFResponse(t, targetConn, itt, session.TMFRespComplete, 1)
	}()

	result, err := sess.TMF().LUNReset(context.Background(), 0)
	if err != nil {
		t.Fatalf("LUNReset: %v", err)
	}
	if result.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", result.Response, session.TMFRespComplete)
	}
}

func TestTMFOpsAbortTaskSet(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		itt, fn := drainToTMF(t, targetConn)
		if fn != session.TMFAbortTaskSet {
			t.Errorf("Function: got %d, want %d", fn, session.TMFAbortTaskSet)
		}
		sendTMFResponse(t, targetConn, itt, session.TMFRespComplete, 1)
	}()

	result, err := sess.TMF().AbortTaskSet(context.Background(), 0)
	if err != nil {
		t.Fatalf("AbortTaskSet: %v", err)
	}
	if result.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", result.Response, session.TMFRespComplete)
	}
}

func TestTMFOpsClearTaskSet(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		itt, fn := drainToTMF(t, targetConn)
		if fn != session.TMFClearTaskSet {
			t.Errorf("Function: got %d, want %d", fn, session.TMFClearTaskSet)
		}
		sendTMFResponse(t, targetConn, itt, session.TMFRespComplete, 1)
	}()

	result, err := sess.TMF().ClearTaskSet(context.Background(), 0)
	if err != nil {
		t.Fatalf("ClearTaskSet: %v", err)
	}
	if result.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", result.Response, session.TMFRespComplete)
	}
}

// ── ProtocolOps tests ───────────────────────────────────────────────

func TestProtocolOpsLogout(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		for {
			raw, err := transport.ReadRawPDU(targetConn, false, false, 0)
			if err != nil {
				return
			}
			opcode := pdu.OpCode(raw.BHS[0] & 0x3f)
			if opcode != pdu.OpLogoutReq {
				continue
			}
			itt := binary.BigEndian.Uint32(raw.BHS[16:20])
			resp := &pdu.LogoutResp{
				Header: pdu.Header{
					OpCode_:          pdu.OpLogoutResp,
					Final:            true,
					InitiatorTaskTag: itt,
				},
				Response: 0,
				StatSN:   1,
				ExpCmdSN: 2,
				MaxCmdSN: 10,
			}
			bhs, _ := resp.MarshalBHS()
			_ = transport.WriteRawPDU(targetConn, &transport.RawPDU{BHS: bhs})
			return
		}
	}()

	err := sess.Protocol().Logout(context.Background())
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
}

func TestProtocolOpsSendExpStatSNConfirmation(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go func() {
		raw, err := transport.ReadRawPDU(targetConn, false, false, 0)
		if err != nil {
			return
		}
		opcode := pdu.OpCode(raw.BHS[0] & 0x3f)
		if opcode != pdu.OpNOPOut {
			t.Errorf("opcode: got %v, want NOP-Out", opcode)
		}
		// Verify ITT = 0xFFFFFFFF (no response expected)
		itt := binary.BigEndian.Uint32(raw.BHS[16:20])
		if itt != 0xFFFFFFFF {
			t.Errorf("ITT: got 0x%08X, want 0xFFFFFFFF", itt)
		}
	}()

	err := sess.Protocol().SendExpStatSNConfirmation()
	if err != nil {
		t.Fatalf("SendExpStatSNConfirmation: %v", err)
	}
	// Give goroutine time to verify the PDU.
	time.Sleep(50 * time.Millisecond)
}

// ── Session Close/Drain tests ───────────────────────────────────────

func TestSessionClose(t *testing.T) {
	sess, targetConn := newTestPublicSession(t)

	go targetRespondToLogout(targetConn)

	err := sess.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestSessionDrainNoTasks(t *testing.T) {
	sess, _ := newTestPublicSession(t)

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	err := sess.Drain(ctx)
	if err != nil {
		t.Fatalf("Drain: %v", err)
	}
}
