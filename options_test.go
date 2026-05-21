package uiscsi

import (
	"context"
	"encoding/binary"
	"testing"
	"time"
)

func TestWithTarget(t *testing.T) {
	cfg := &dialConfig{}
	WithTarget("iqn.2026-03.com.example:storage")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithDialTimeout(t *testing.T) {
	cfg := &dialConfig{}
	WithDialTimeout(5 * time.Second)(cfg)
	if cfg.dialTimeout != 5*time.Second {
		t.Errorf("dialTimeout: got %v, want 5s", cfg.dialTimeout)
	}
}

func TestWithCHAP(t *testing.T) {
	cfg := &dialConfig{}
	WithCHAP("user", "secret")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithMutualCHAP(t *testing.T) {
	cfg := &dialConfig{}
	WithMutualCHAP("user", "secret", "targetSecret")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithInitiatorName(t *testing.T) {
	cfg := &dialConfig{}
	WithInitiatorName("iqn.2026-03.com.example:initiator")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithHeaderDigest(t *testing.T) {
	cfg := &dialConfig{}
	WithHeaderDigest("CRC32C", "None")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithDataDigest(t *testing.T) {
	cfg := &dialConfig{}
	WithDataDigest("CRC32C")(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithLogger(t *testing.T) {
	cfg := &dialConfig{}
	WithLogger(nil)(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithKeepaliveInterval(t *testing.T) {
	cfg := &dialConfig{}
	WithKeepaliveInterval(60 * time.Second)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithKeepaliveTimeout(t *testing.T) {
	cfg := &dialConfig{}
	WithKeepaliveTimeout(10 * time.Second)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithAsyncHandler(t *testing.T) {
	cfg := &dialConfig{}
	WithAsyncHandler(func(context.Context, AsyncEvent) {})(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithPDUHook(t *testing.T) {
	cfg := &dialConfig{}
	WithPDUHook(func(context.Context, PDUDirection, []byte) {})(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithMetricsHook(t *testing.T) {
	cfg := &dialConfig{}
	WithMetricsHook(func(MetricEvent) {})(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithStateChangeHook(t *testing.T) {
	cfg := &dialConfig{}
	WithStateChangeHook(func(SessionState) {})(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithMaxRecvDataSegmentLength(t *testing.T) {
	cfg := &dialConfig{}
	WithMaxRecvDataSegmentLength(262144)(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithOperationalOverrides(t *testing.T) {
	cfg := &dialConfig{}
	WithOperationalOverrides(map[string]string{"InitialR2T": "No"})(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithDigestByteOrder(t *testing.T) {
	cfg := &dialConfig{}
	WithDigestByteOrder(binary.BigEndian)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithMaxBurstLength(t *testing.T) {
	cfg := &dialConfig{}
	WithMaxBurstLength(524288)(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithFirstBurstLength(t *testing.T) {
	cfg := &dialConfig{}
	WithFirstBurstLength(131072)(cfg)
	if len(cfg.loginOpts) != 1 {
		t.Fatalf("loginOpts length: got %d, want 1", len(cfg.loginOpts))
	}
}

func TestWithStreamBufDepth(t *testing.T) {
	cfg := &dialConfig{}
	WithStreamBufDepth(256)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithRouterBufDepth(t *testing.T) {
	cfg := &dialConfig{}
	WithRouterBufDepth(128)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithMaxReconnectAttempts(t *testing.T) {
	cfg := &dialConfig{}
	WithMaxReconnectAttempts(5)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithReconnectBackoff(t *testing.T) {
	cfg := &dialConfig{}
	WithReconnectBackoff(2 * time.Second)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestWithSNACKTimeout(t *testing.T) {
	cfg := &dialConfig{}
	WithSNACKTimeout(3 * time.Second)(cfg)
	if len(cfg.sessionOpts) != 1 {
		t.Fatalf("sessionOpts length: got %d, want 1", len(cfg.sessionOpts))
	}
}

func TestMultipleOptionsCombine(t *testing.T) {
	cfg := &dialConfig{}
	WithTarget("iqn.2026-03.com.example:storage")(cfg)
	WithCHAP("user", "secret")(cfg)
	WithKeepaliveInterval(30 * time.Second)(cfg)
	WithMaxReconnectAttempts(3)(cfg)

	if len(cfg.loginOpts) != 2 {
		t.Errorf("loginOpts length: got %d, want 2", len(cfg.loginOpts))
	}
	if len(cfg.sessionOpts) != 2 {
		t.Errorf("sessionOpts length: got %d, want 2", len(cfg.sessionOpts))
	}
}
