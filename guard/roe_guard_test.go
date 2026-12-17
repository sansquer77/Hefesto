package guard

import (
	"context"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/Autumn-27/hefesto/intercept"
	"github.com/Autumn-27/hefesto/roe"
)

func testEnforcer(t *testing.T) *roe.Enforcer {
	t.Helper()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	pub, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := roe.Document{
		Format: roe.Format, ROEID: "r", CampaignID: "c", TaskID: "7", Objective: "o", Justification: "j", Version: "1",
		Validity:   roe.Validity{ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)},
		Assets:     []roe.AssetRule{{Identifier: "app.example.com:443", Environment: "staging"}},
		Exclusions: []roe.AssetRule{{Identifier: "prod.example.com:443", Environment: "production"}},
		Techniques: roe.Techniques{Allowed: []string{"Bash", "Write"}, Denied: []string{"Monitor"}},
		Window:     roe.Window{Start: now.Add(-time.Minute), End: now.Add(time.Hour)},
		Limits:     roe.Limits{Requests: 5, Processes: 5, MemoryBytes: 1024, Files: 5, NetworkBytes: 1024, Concurrency: 1, DurationSeconds: 3600},
		Accounts:   []roe.TestAccount{{Identifier: "u", CredentialRef: "ref"}},
		Data:       roe.DataPolicy{Collectable: []string{"headers"}, Retention: "1d", Masking: "all", Destination: "report"},
		Criteria:   roe.Criteria{Success: []string{"s"}, Failure: []string{"f"}},
		Stop:       roe.StopPolicy{Immediate: []string{"stop"}},
		Contacts:   roe.Contacts{Stop: "a", Incident: "b", Escalation: "c"},
		Rollback:   "r", Divergence: "d",
	}
	signed, err := roe.Sign(doc, "k", private, now)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := roe.Verify(signed, roe.VerifyOptions{PublicKey: pub, Now: now, CampaignID: "c", TaskID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	e := roe.NewEnforcer(verified)
	e.SetClockForTest(func() time.Time { return now })
	return e
}

func TestROEBlocksToolBeforeExecutionAndReleasesLease(t *testing.T) {
	g := NewTargetOnly(nil)
	scope := intercept.TargetScope{TaskID: "7", CampaignID: "c", Environment: "staging", Enabled: func() bool { return true }, ROE: testEnforcer(t)}
	ctx := intercept.WithTargetScope(context.Background(), scope)
	input := []byte(`{"command":"echo local"}`)
	if block, msg, _ := g.Hooks().PreToolUse(ctx, "Bash", input); block || msg != "" {
		t.Fatalf("authorized tool blocked: %v %q", block, msg)
	}
	if got := scope.ROE.Usage().InFlight; got != 1 {
		t.Fatalf("in-flight=%d before post, want 1", got)
	}
	g.Hooks().PostToolUse(ctx, "Bash", input, []byte(`"ok"`), false)
	if got := scope.ROE.Usage().InFlight; got != 0 {
		t.Fatalf("in-flight=%d after post, want 0", got)
	}

	if block, msg, _ := g.Hooks().PreToolUse(ctx, "Monitor", []byte(`{"command":"scan app.example.com:443"}`)); !block || msg == "" {
		t.Fatalf("denied technique was not blocked: %v %q", block, msg)
	}
}
