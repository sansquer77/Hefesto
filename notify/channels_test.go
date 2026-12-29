package notify

import (
	"strings"
	"testing"
)

func singleMsg() Message {
	return Message{
		Items: []Item{{
			FindingID: 42,
			Name:      `login page "SQL injection" risk`,
			VulnClass: "SQL injection",
			Severity:  "high",
			Summary:   "param id\nunfiltered leads to injection",
			Assets:    []string{"a.example.com", "b.example.com"},
			DetailURL: "https://artex.local/function/findings/detail?id=42",
		}},
	}
}

func batchMsg(n int) Message {
	m := Message{Batch: true, WindowMinutes: 30, HomeURL: "https://artex.local/function/findings"}
	for i := 0; i < n; i++ {
		m.Items = append(m.Items, Item{
			FindingID: int64(i + 1),
			Name:      "vuln" + itoa(i+1),
			VulnClass: "XSS",
			Severity:  "medium",
			Summary:   "reflected cross-site scripting",
			Assets:    []string{"target.example.com"},
		})
	}
	return m
}

func TestRegistrySupportsOnlyEmail(t *testing.T) {
	if got := Kinds(); len(got) != 1 || got[0] != KindEmail {
		t.Fatalf("notification kinds = %v, want only %q", got, KindEmail)
	}
	if !ValidKind(KindEmail) {
		t.Fatal("email should be registered")
	}
	for _, removed := range []string{"telegram", "webhook", "dingtalk", "feishu", "wecom", "discord"} {
		if ValidKind(removed) {
			t.Errorf("%q must not be a supported notification kind", removed)
		}
		if _, ok := Get(removed); ok {
			t.Errorf("%q still has a registered channel adapter", removed)
		}
	}
	if InitKind != KindEmail {
		t.Fatalf("initial channel kind = %q, want %q", InitKind, KindEmail)
	}
}

func TestEmailValidationReportsMissingFields(t *testing.T) {
	ch, ok := Get(KindEmail)
	if !ok {
		t.Fatal("email channel is not registered")
	}
	cases := []struct {
		cfg    map[string]any
		substr string
	}{
		{map[string]any{}, "SMTP"},
		{map[string]any{"host": "smtp.example.com"}, "port"},
		{map[string]any{"host": "smtp.example.com", "port": 587, "from": "a@example.com"}, "recipient"},
	}
	for _, tc := range cases {
		err := ch.Validate(tc.cfg)
		if err == nil || !strings.Contains(err.Error(), tc.substr) {
			t.Errorf("Validate(%v) error = %v, want message containing %q", tc.cfg, err, tc.substr)
		}
	}
}

func TestPermanentErrorUnwrap(t *testing.T) {
	base := &permanentSentinel{}
	err := Permanent(base)
	if !IsPermanent(err) {
		t.Fatal("should be recognized as permanent")
	}
	if !strings.Contains(err.Error(), "sentinel") {
		t.Fatalf("the error message should pass through the underlying one: %v", err)
	}
	if Permanent(nil) != nil {
		t.Fatal("Permanent(nil) must be nil")
	}
	if IsPermanent(nil) {
		t.Fatal("nil is not a permanent failure")
	}
}

type permanentSentinel struct{}

func (*permanentSentinel) Error() string { return "sentinel" }
