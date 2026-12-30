package db

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// TestPatchFindingIsAtomicPG covers the single-transaction finding patch: every
// field lands together, a failing step rolls the others back, and a missing
// finding writes nothing.
func TestPatchFindingIsAtomicPG(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer d.Close()

	tk, err := d.CreateTask("patch atomic test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(tk.ID)
	nodeID, err := d.Exploration(tk.ExplorationID).AddNode(KindFinding, map[string]any{"summary": "x", "severity": "low"}, 5, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	fid, err := d.AddFinding(tk.ID, nodeID, "XSS", "original name", "low", "summary", "poc", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	str := func(s string) *string { return &s }
	catalog := &CWECatalogVersion{Version: "t-1", SHA256: "abc"}

	// Failing step: an invalid CWE after valid scalar edits must roll everything back.
	bad := FindingPatch{
		Name:     str("must not stick"),
		Severity: str("critical"),
		Status:   str("confirmed"),
		CWE:      &FindingCWEPatch{IDs: []string{"not-a-cwe"}, Source: "manual", Catalog: catalog},
	}
	if _, _, _, err := d.PatchFinding(ctx, fid, bad); err == nil {
		t.Fatal("invalid CWE must fail the patch")
	}
	f, err := d.GetFinding(fid)
	if err != nil || f == nil {
		t.Fatalf("GetFinding: %v %v", f, err)
	}
	if f.Name != "original name" || f.Severity != "low" || f.Status != FindingPending || len(f.CWEIDs) != 0 {
		t.Fatalf("failed patch leaked writes: name=%q severity=%q status=%q cwe=%v", f.Name, f.Severity, f.Status, f.CWEIDs)
	}
	var payload string
	if err := d.QueryRow(`SELECT payload::text FROM exploration_nodes WHERE id=$1`, nodeID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Name == "must not stick" {
		t.Fatalf("node payload leaked the failed name: %s (%v)", payload, err)
	}

	// Successful patch: every field, including the node payload mirror, is written.
	ok := FindingPatch{
		Name:     str("reflected XSS"),
		Severity: str("high"),
		Status:   str("confirmed"),
		CWE:      &FindingCWEPatch{IDs: []string{"CWE-79"}, Primary: "CWE-79", Source: "manual", Catalog: catalog},
	}
	found, from, notified, err := d.PatchFinding(ctx, fid, ok)
	if err != nil || !found {
		t.Fatalf("patch: found=%v err=%v", found, err)
	}
	if from != FindingPending || !notified {
		t.Fatalf("status change: from=%q notified=%v", from, notified)
	}
	f, _ = d.GetFinding(fid)
	if f.Name != "reflected XSS" || f.Severity != "high" || f.Status != "confirmed" ||
		!slices.Equal(f.CWEIDs, []string{"CWE-79"}) || f.PrimaryCWE != "CWE-79" || f.CWESource != "manual" {
		t.Fatalf("successful patch incomplete: %+v", f)
	}
	if err := d.QueryRow(`SELECT payload::text FROM exploration_nodes WHERE id=$1`, nodeID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Name != "reflected XSS" {
		t.Fatalf("node payload not mirrored: %s (%v)", payload, err)
	}

	// Missing finding: nothing is written and no error is returned.
	if found, _, _, err := d.PatchFinding(ctx, fid+900000000, FindingPatch{Name: str("ghost")}); err != nil || found {
		t.Fatalf("missing finding: found=%v err=%v", found, err)
	}
}
