package notify

import "testing"

func singleMsg() Message {
	return Message{Items: []Item{{FindingID: 1, Name: "test finding", Severity: "high", Summary: "summary"}}}
}

func TestRegistryIsEmailOnly(t *testing.T) {
	if got := Kinds(); len(got) != 1 || got[0] != KindEmail {
		t.Fatalf("supported notification kinds = %v, want [%s]", got, KindEmail)
	}
	if !ValidKind(KindEmail) {
		t.Fatal("email should be a valid notification kind")
	}
	for _, kind := range []string{"dingtalk", "feishu", "wecom", "webhook", "telegram"} {
		if ValidKind(kind) {
			t.Fatalf("removed notification kind %q is still accepted", kind)
		}
	}
}

func TestEmailConfigMaskAndUpdate(t *testing.T) {
	stored := map[string]any{
		"host": "smtp.example.com", "port": float64(587), "password": "REALPW", "from": "a@example.com",
		"to": []any{"b@example.com"},
	}
	masked := MaskConfig(KindEmail, stored)
	if masked["password"] == stored["password"] || !IsMasked(masked["password"].(string)) {
		t.Fatalf("password was not masked: %#v", masked)
	}
	if masked["host"] != stored["host"] {
		t.Fatalf("non-secret SMTP host changed during masking: %#v", masked)
	}

	merged, err := PrepareConfigUpdate(KindEmail, stored, map[string]any{
		"host": "smtp.example.com", "port": 587, "password": masked["password"],
	})
	if err != nil {
		t.Fatalf("unchanged email config should be accepted: %v", err)
	}
	if merged["password"] != "REALPW" {
		t.Fatalf("masked password did not preserve stored value: %#v", merged)
	}

	if _, err := PrepareConfigUpdate(KindEmail, stored, map[string]any{"host": "smtp.attacker.example"}); err == nil {
		t.Fatal("changing SMTP destination without explicitly supplying password should be rejected")
	}
}
