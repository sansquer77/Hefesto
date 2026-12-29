package notify

import (
	"strings"
	"testing"
)

func TestMaskedValueAndConfig(t *testing.T) {
	if got := MaskedValue("password123"); !strings.HasSuffix(got, "rd123") {
		t.Fatalf("masked value should retain a short identification hint, got %q", got)
	}
	if got := MaskedValue("short"); got != MaskedPrefix {
		t.Fatalf("short secret should not expose a hint, got %q", got)
	}
	cfg := map[string]any{"host": "smtp.example.com", "password": "private"}
	masked := MaskConfig(KindEmail, cfg)
	if masked["host"] != cfg["host"] || !IsMasked(masked["password"].(string)) {
		t.Fatalf("unexpected masked config: %v", masked)
	}
	if cfg["password"] != "private" {
		t.Fatal("MaskConfig mutated the source config")
	}
	if got := MaskConfig("legacy-unknown", cfg); len(got) != 0 {
		t.Fatalf("unknown legacy config must not be echoed: %v", got)
	}
}

func TestMergeConfig(t *testing.T) {
	stored := map[string]any{"host": "smtp.example.com", "port": float64(587), "password": "saved"}
	merged := MergeConfig(stored, map[string]any{
		"host": "smtp.example.com",
		"password": MaskedValue("saved"),
		"username": "auditor",
	})
	if merged["password"] != "saved" || merged["username"] != "auditor" {
		t.Fatalf("masked credential or new field was not merged correctly: %v", merged)
	}
	merged = MergeConfig(merged, map[string]any{"password": ""})
	if _, ok := merged["password"]; ok {
		t.Fatalf("empty value should clear the credential: %v", merged)
	}
}

func TestPrepareEmailConfigUpdateRequiresCredentialOnDestinationChange(t *testing.T) {
	stored := map[string]any{
		"host": "smtp.old.example",
		"port": float64(587),
		"tls": false,
		"username": "mailer",
		"password": "saved-password",
	}
	masked := MaskedValue("saved-password")

	for _, update := range []map[string]any{
		{"host": "smtp.new.example", "password": masked},
		{"port": float64(465), "password": masked},
		{"tls": true, "password": masked},
		{"host": "smtp.new.example"},
	} {
		if _, err := PrepareConfigUpdate(KindEmail, stored, update); err == nil {
			t.Errorf("destination change should require a fresh password: %v", update)
		}
	}

	got, err := PrepareConfigUpdate(KindEmail, stored, map[string]any{
		"host": "smtp.new.example", "password": "new-password",
	})
	if err != nil {
		t.Fatalf("explicit new credential should permit destination change: %v", err)
	}
	if got["password"] != "new-password" || got["host"] != "smtp.new.example" {
		t.Fatalf("new destination config not applied: %v", got)
	}

	got, err = PrepareConfigUpdate(KindEmail, stored, map[string]any{
		"name": "unchanged destination", "password": masked,
	})
	if err != nil || got["password"] != "saved-password" {
		t.Fatalf("same destination should preserve masked credential: config=%v err=%v", got, err)
	}
}

func TestPrepareEmailConfigRejectsNestedMask(t *testing.T) {
	_, err := PrepareConfigUpdate(KindEmail,
		map[string]any{"password": "saved"},
		map[string]any{"password": map[string]any{"value": MaskedPrefix}},
	)
	if err == nil {
		t.Fatal("a mask embedded inside a non-string credential must be rejected")
	}
}
