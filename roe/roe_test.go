package roe

import (
	"crypto/ed25519"
	"strings"
	"testing"
	"time"
)

func fixture(now time.Time) Document {
	return Document{
		Format: Format, ROEID: "roe-1", CampaignID: "camp-1", TaskID: "42",
		Objective: "validate a test service", Justification: "approved internal exercise", Version: "1",
		Validity:   Validity{ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)},
		Assets:     []AssetRule{{Identifier: "app.example.com:443", Environment: "staging"}},
		Exclusions: []AssetRule{{Identifier: "prod.example.com:443", Environment: "production"}},
		Techniques: Techniques{Allowed: []string{"webfetch", "write"}, Denied: []string{"bruteforce"}},
		Window:     Window{Start: now.Add(-time.Minute), End: now.Add(time.Hour)},
		Limits:     Limits{Requests: 2, Processes: 2, MemoryBytes: 1024, Files: 2, NetworkBytes: 1024, Concurrency: 1, DurationSeconds: 3600},
		Accounts:   []TestAccount{{Identifier: "test-user", CredentialRef: "vault://test-user"}},
		Data:       DataPolicy{Collectable: []string{"headers"}, Retention: "7d", Masking: "tokens", Destination: "task-report"},
		Criteria:   Criteria{Success: []string{"endpoint responds"}, Failure: []string{"availability degrades"}},
		Stop:       StopPolicy{Immediate: []string{"error rate exceeds threshold"}},
		Contacts:   Contacts{Stop: "stop@example.com", Incident: "incident@example.com", Escalation: "lead@example.com"},
		Rollback:   "remove test artifacts", Divergence: "stop and issue a new version",
	}
}

func TestSignedROERejectsTamperingAndBindsContext(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	pub, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := Sign(fixture(now), "offline-key-1", private, now)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(signed, VerifyOptions{PublicKey: pub, Now: now, CampaignID: "camp-1", TaskID: "42"})
	if err != nil {
		t.Fatal(err)
	}
	if verified.Hash == "" || verified.KeyID != "offline-key-1" {
		t.Fatalf("missing verification metadata: %+v", verified)
	}

	tampered := signed
	tampered.ROE.Objective = "changed by agent"
	if _, err := Verify(tampered, VerifyOptions{PublicKey: pub, Now: now}); err == nil {
		t.Fatal("tampered document was accepted")
	}
	if _, err := Verify(signed, VerifyOptions{PublicKey: pub, Now: now, CampaignID: "other", TaskID: "42"}); err == nil {
		t.Fatal("wrong campaign was accepted")
	}
}

func TestEnforcerAppliesExclusionsTechniquesAndLimits(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	pub, private, _ := ed25519.GenerateKey(nil)
	signed, _ := Sign(fixture(now), "k", private, now)
	verified, err := Verify(signed, VerifyOptions{PublicKey: pub, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	e := NewEnforcer(verified)
	lease, err := e.Begin(Action{CampaignID: "camp-1", TaskID: "42", Technique: "WebFetch", Target: "https://app.example.com:443/path", Environment: "staging", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Usage().Requests; got != 1 {
		t.Fatalf("requests=%d, want 1", got)
	}
	if err := e.Authorize(Action{CampaignID: "camp-1", TaskID: "42", Technique: "webfetch", Target: "prod.example.com:443", Environment: "production", Now: now}); err == nil {
		t.Fatal("excluded asset was accepted")
	}
	if err := e.Authorize(Action{CampaignID: "camp-1", TaskID: "42", Technique: "bruteforce", Target: "app.example.com:443", Environment: "staging", Now: now}); err == nil {
		t.Fatal("denied technique was accepted")
	}
	lease.Release()
	if got := e.Usage().InFlight; got != 0 {
		t.Fatalf("in-flight=%d after release", got)
	}
	second, err := e.Begin(Action{CampaignID: "camp-1", TaskID: "42", Technique: "write", Environment: "staging", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	second.Release()
	_, err = e.Begin(Action{CampaignID: "camp-1", TaskID: "42", Technique: "write", Environment: "staging", Now: now})
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("second request should exceed request limit after two actions, got %v", err)
	}
}

func TestPublicKeyParsingCanonicalizesPEM(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pem, err := CanonicalPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParsePublicKey([]byte(pem))
	if err != nil || string(parsed) != string(pub) {
		t.Fatalf("public key round trip failed: %v", err)
	}
	if _, err := ParsePublicKey([]byte("not a key")); err == nil {
		t.Fatal("invalid public key accepted")
	}
}
