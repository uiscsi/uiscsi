package uiscsi

import (
	"testing"
	"time"

	"github.com/uiscsi/uiscsi/internal/scsi"
	"github.com/uiscsi/uiscsi/internal/session"
)

func TestConvertTarget(t *testing.T) {
	dt := session.DiscoveryTarget{
		Name: "iqn.2026-03.com.example:storage",
		Portals: []session.Portal{
			{Address: "192.168.1.100", Port: 3260, GroupTag: 1},
			{Address: "192.168.1.101", Port: 3261, GroupTag: 2},
		},
	}

	got := convertTarget(dt)

	if got.Name != dt.Name {
		t.Errorf("Name: got %q, want %q", got.Name, dt.Name)
	}
	if len(got.Portals) != 2 {
		t.Fatalf("Portals length: got %d, want 2", len(got.Portals))
	}
	if got.Portals[0].Address != "192.168.1.100" {
		t.Errorf("Portal[0].Address: got %q, want %q", got.Portals[0].Address, "192.168.1.100")
	}
	if got.Portals[0].Port != 3260 {
		t.Errorf("Portal[0].Port: got %d, want 3260", got.Portals[0].Port)
	}
	if got.Portals[0].GroupTag != 1 {
		t.Errorf("Portal[0].GroupTag: got %d, want 1", got.Portals[0].GroupTag)
	}
	if got.Portals[1].Address != "192.168.1.101" {
		t.Errorf("Portal[1].Address: got %q, want %q", got.Portals[1].Address, "192.168.1.101")
	}
	if got.Portals[1].Port != 3261 {
		t.Errorf("Portal[1].Port: got %d, want 3261", got.Portals[1].Port)
	}
	if got.Portals[1].GroupTag != 2 {
		t.Errorf("Portal[1].GroupTag: got %d, want 2", got.Portals[1].GroupTag)
	}
}

func TestConvertTargetNoPortals(t *testing.T) {
	dt := session.DiscoveryTarget{Name: "iqn.2026-03.com.example:empty"}
	got := convertTarget(dt)
	if got.Name != dt.Name {
		t.Errorf("Name: got %q, want %q", got.Name, dt.Name)
	}
	if got.Portals != nil {
		t.Errorf("Portals: got %v, want nil", got.Portals)
	}
}

func TestConvertInquiry(t *testing.T) {
	r := &scsi.InquiryResponse{
		PeripheralDeviceType: 0x00,
		Vendor:               "ACME",
		Product:              "VirtualDisk",
		Revision:             "1.0",
	}

	got := convertInquiry(r)

	if got.DeviceType != 0x00 {
		t.Errorf("DeviceType: got %d, want 0", got.DeviceType)
	}
	if got.VendorID != "ACME" {
		t.Errorf("VendorID: got %q, want %q", got.VendorID, "ACME")
	}
	if got.ProductID != "VirtualDisk" {
		t.Errorf("ProductID: got %q, want %q", got.ProductID, "VirtualDisk")
	}
	if got.Revision != "1.0" {
		t.Errorf("Revision: got %q, want %q", got.Revision, "1.0")
	}
}

func TestConvertCapacity16(t *testing.T) {
	r := &scsi.ReadCapacity16Response{
		LastLBA:   999,
		BlockSize: 512,
	}

	got := convertCapacity16(r)

	if got.LBA != 999 {
		t.Errorf("LBA: got %d, want 999", got.LBA)
	}
	if got.BlockSize != 512 {
		t.Errorf("BlockSize: got %d, want 512", got.BlockSize)
	}
	if got.LogicalBlocks != 1000 {
		t.Errorf("LogicalBlocks: got %d, want 1000", got.LogicalBlocks)
	}
}

func TestConvertCapacity10(t *testing.T) {
	r := &scsi.ReadCapacity10Response{
		LastLBA:   4095,
		BlockSize: 4096,
	}

	got := convertCapacity10(r)

	if got.LBA != 4095 {
		t.Errorf("LBA: got %d, want 4095", got.LBA)
	}
	if got.BlockSize != 4096 {
		t.Errorf("BlockSize: got %d, want 4096", got.BlockSize)
	}
	if got.LogicalBlocks != 4096 {
		t.Errorf("LogicalBlocks: got %d, want 4096", got.LogicalBlocks)
	}
}

func TestConvertTMFResult(t *testing.T) {
	r := &session.TMFResult{Response: session.TMFRespComplete}
	got := convertTMFResult(r)
	if got.Response != session.TMFRespComplete {
		t.Errorf("Response: got %d, want %d", got.Response, session.TMFRespComplete)
	}
}

func TestConvertAsyncEvent(t *testing.T) {
	ae := session.AsyncEvent{
		EventCode:  1,
		VendorCode: 255,
		Parameter1: 10,
		Parameter2: 20,
		Parameter3: 30,
		Data:       []byte("async payload"),
	}

	got := convertAsyncEvent(ae)

	if got.EventCode != 1 {
		t.Errorf("EventCode: got %d, want 1", got.EventCode)
	}
	if got.VendorCode != 255 {
		t.Errorf("VendorCode: got %d, want 255", got.VendorCode)
	}
	if got.Parameter1 != 10 {
		t.Errorf("Parameter1: got %d, want 10", got.Parameter1)
	}
	if got.Parameter2 != 20 {
		t.Errorf("Parameter2: got %d, want 20", got.Parameter2)
	}
	if got.Parameter3 != 30 {
		t.Errorf("Parameter3: got %d, want 30", got.Parameter3)
	}
	if string(got.Data) != "async payload" {
		t.Errorf("Data: got %q, want %q", got.Data, "async payload")
	}
}

func TestConvertMetricEvent(t *testing.T) {
	me := session.MetricEvent{
		Type:    session.MetricCommandComplete,
		OpCode:  0x01,
		Bytes:   4096,
		Latency: 5 * time.Millisecond,
	}

	got := convertMetricEvent(me)

	if got.Type != MetricCommandComplete {
		t.Errorf("Type: got %d, want %d", got.Type, MetricCommandComplete)
	}
	if got.OpCode != 0x01 {
		t.Errorf("OpCode: got 0x%02X, want 0x01", got.OpCode)
	}
	if got.Bytes != 4096 {
		t.Errorf("Bytes: got %d, want 4096", got.Bytes)
	}
	if got.Latency != 5*time.Millisecond {
		t.Errorf("Latency: got %v, want %v", got.Latency, 5*time.Millisecond)
	}
}

func TestSessionStateString(t *testing.T) {
	tests := []struct {
		state SessionState
		want  string
	}{
		{SessionLogin, "login"},
		{SessionFullFeature, "full-feature"},
		{SessionReconnecting, "reconnecting"},
		{SessionClosed, "closed"},
	}
	for _, tt := range tests {
		got := tt.state.String()
		if got != tt.want {
			t.Errorf("SessionState(%d).String(): got %q, want %q", tt.state, got, tt.want)
		}
	}
}

func TestStreamResultWait(t *testing.T) {
	ch := make(chan session.Result, 1)
	ch <- session.Result{
		Status:    0x02,
		SenseData: []byte{0x70, 0x00, 0x05},
	}

	sr := &StreamResult{resultCh: ch}
	status, sense, err := sr.Wait()
	if err != nil {
		t.Fatalf("Wait error: %v", err)
	}
	if status != 0x02 {
		t.Errorf("Status: got 0x%02X, want 0x02", status)
	}
	if len(sense) != 3 {
		t.Errorf("SenseData length: got %d, want 3", len(sense))
	}
}

func TestStreamResultWaitError(t *testing.T) {
	ch := make(chan session.Result, 1)
	ch <- session.Result{
		Err: session.ErrTaskAborted,
	}

	sr := &StreamResult{resultCh: ch}
	_, _, err := sr.Wait()
	if err == nil {
		t.Fatal("expected error from Wait")
	}
	if err != session.ErrTaskAborted {
		t.Errorf("error: got %v, want ErrTaskAborted", err)
	}
}

func TestStreamResultWaitResidual(t *testing.T) {
	ch := make(chan session.Result, 1)
	ch <- session.Result{
		Status:        0x00,
		SenseData:     nil,
		ResidualCount: 1024,
		Underflow:     true,
	}

	sr := &StreamResult{resultCh: ch}
	status, sense, residual, underflow, err := sr.WaitResidual()
	if err != nil {
		t.Fatalf("WaitResidual error: %v", err)
	}
	if status != 0x00 {
		t.Errorf("Status: got 0x%02X, want 0x00", status)
	}
	if sense != nil {
		t.Errorf("SenseData: got %v, want nil", sense)
	}
	if residual != 1024 {
		t.Errorf("Residual: got %d, want 1024", residual)
	}
	if !underflow {
		t.Error("Underflow: got false, want true")
	}
}

func TestStreamResultWaitResidualError(t *testing.T) {
	ch := make(chan session.Result, 1)
	ch <- session.Result{Err: session.ErrTaskAborted}

	sr := &StreamResult{resultCh: ch}
	_, _, _, _, err := sr.WaitResidual()
	if err == nil {
		t.Fatal("expected error from WaitResidual")
	}
}
