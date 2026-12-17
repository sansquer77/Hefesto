package notify

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	_ = os.Setenv(AllowLocalTargetsEnv, "1")
	os.Exit(m.Run())
}

func TestIsBlockedDialIP(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "::1", "169.254.169.254", "fe80::1", "0.0.0.0", "224.0.0.1", ""} {
		if !isBlockedDialIP(net.ParseIP(raw)) {
			t.Errorf("%s should be rejected", raw)
		}
	}
	for _, raw := range []string{"10.0.0.5", "172.16.3.4", "192.168.1.10", "8.8.8.8"} {
		if isBlockedDialIP(net.ParseIP(raw)) {
			t.Errorf("%s should be allowed as an SMTP target", raw)
		}
	}
}

func TestEmailDialGuardRejectsLoopbackByDefault(t *testing.T) {
	t.Setenv(AllowLocalTargetsEnv, "")
	_, err := (emailChannel{}).Send(context.Background(), map[string]any{
		"host": "127.0.0.1", "port": 25, "from": "a@example.com", "to": []any{"b@example.com"},
	}, singleMsg())
	if err == nil || !strings.Contains(err.Error(), AllowLocalTargetsEnv) {
		t.Fatalf("loopback SMTP target was not rejected with an actionable error: %v", err)
	}
}
