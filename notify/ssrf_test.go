package notify

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
)

// SMTP tests use local fake servers. Individual guard tests clear this opt-in
// and assert the deny-by-default behavior.
func TestMain(m *testing.M) {
	_ = os.Setenv(AllowLocalTargetsEnv, "1")
	os.Exit(m.Run())
}

func TestIsBlockedDialIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.1.2.3", "::1", "169.254.169.254", "169.254.1.1",
		"fe80::1", "0.0.0.0", "::", "224.0.0.1", "ff02::1",
		"::ffff:127.0.0.1", "",
	}
	for _, s := range blocked {
		if !isBlockedDialIP(net.ParseIP(s)) {
			t.Errorf("%s should be rejected", s)
		}
	}
	// Private SMTP relays are a supported deployment pattern.
	for _, s := range []string{"10.0.0.5", "172.16.3.4", "192.168.1.10", "8.8.8.8", "2606:4700::1111"} {
		if isBlockedDialIP(net.ParseIP(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestEmailDialGuardRejectsLoopbackByDefault(t *testing.T) {
	f := newFakeSMTP(t)
	cfg := emailCfg(t, f, nil)
	t.Setenv(AllowLocalTargetsEnv, "")

	err := (emailChannel{}).Send(context.Background(), cfg, singleMsg())
	if err == nil {
		t.Fatal("SMTP delivery to loopback should be blocked by default")
	}
	if f.sawCommand("EHLO") || f.sawCommand("HELO") {
		t.Fatal("SMTP connection was established despite the dial guard")
	}
	if !strings.Contains(err.Error(), AllowLocalTargetsEnv) {
		t.Errorf("error should explain the explicit local-SMTP opt-in: %v", err)
	}
}

func TestEmailDialGuardAllowsLoopbackWhenOptedIn(t *testing.T) {
	f := newFakeSMTP(t)
	cfg := emailCfg(t, f, nil)
	t.Setenv(AllowLocalTargetsEnv, "1")

	if err := (emailChannel{}).Send(context.Background(), cfg, singleMsg()); err != nil {
		t.Fatalf("local SMTP should work after explicit opt-in: %v", err)
	}
	if !f.sawCommand("EHLO") {
		t.Fatal("SMTP session was not established")
	}
}
