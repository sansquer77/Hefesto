package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestCWECatalogAndFindingAssignmentPG exercises the CWE catalog and finding
// assignment SQL end to end: import, activation/rollback, validation, search,
// assignment on a standalone finding, node payload mirroring, and clearing.
func TestCWECatalogAndFindingAssignmentPG(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer d.Close()

	previous, err := d.ActiveCWECatalogVersion()
	if err != nil {
		t.Fatal(err)
	}
	if previous != nil {
		defer d.ActivateCWECatalogVersion(previous.ID)
	}

	nonce := time.Now().UnixNano()
	v1 := strings.Replace(sampleCWECatalogXML, `Version="4.19"`, fmt.Sprintf(`Version="9.%d"`, nonce), 1)
	v2 := strings.Replace(sampleCWECatalogXML, `Version="4.19"`, fmt.Sprintf(`Version="9.%d"`, nonce+1), 1)

	first, err := d.ImportCWECatalog([]byte(v1), "cwec_test_v1.xml", true)
	if err != nil {
		t.Fatal(err)
	}
	if !first.IsActive || first.EntryCount != 3 {
		t.Fatalf("import v1: %+v", first)
	}
	again, err := d.ImportCWECatalog([]byte(v1), "cwec_test_v1.xml", false)
	if err != nil || again.ID != first.ID {
		t.Fatalf("same-hash import must reuse the snapshot: %+v %v", again, err)
	}
	second, err := d.ImportCWECatalog([]byte(v2), "cwec_test_v2.xml", true)
	if err != nil {
		t.Fatal(err)
	}
	active, err := d.ActiveCWECatalogVersion()
	if err != nil || active == nil || active.ID != second.ID {
		t.Fatalf("activation of v2 failed: %+v %v", active, err)
	}
	rolled, err := d.ActivateCWECatalogVersion(first.ID)
	if err != nil || !rolled.IsActive {
		t.Fatalf("rollback to v1: %+v %v", rolled, err)
	}
	if _, active, err := d.ValidateCWEs([]string{"CWE-79"}); err != nil || active == nil || active.ID != first.ID {
		t.Fatalf("validation must use the active catalog: %+v %v", active, err)
	}

	if _, _, err := d.ValidateCWEs([]string{"CWE-79", "CWE-9999"}); !errors.Is(err, ErrUnknownCWE) {
		t.Fatalf("unknown CWE err = %v, want ErrUnknownCWE", err)
	}
	if _, _, err := d.ValidateCWEs([]string{"not-a-cwe"}); !errors.Is(err, ErrInvalidCWE) {
		t.Fatalf("malformed CWE err = %v, want ErrInvalidCWE", err)
	}

	entries, _, err := d.SearchCWECatalog("injection", 10)
	if err != nil || len(entries) == 0 || entries[0].CWEID != "CWE-89" {
		t.Fatalf("keyword search: %+v %v", entries, err)
	}
	entries, _, err = d.SearchCWECatalog("cwe-79", 10)
	if err != nil || len(entries) == 0 || entries[0].CWEID != "CWE-79" {
		t.Fatalf("id search: %+v %v", entries, err)
	}

	tk, err := d.CreateTask("cwe assignment test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(tk.ID)
	nodeID, err := d.Exploration(tk.ExplorationID).AddNode(KindFinding, map[string]any{"summary": "x", "severity": "high"}, 5, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	fid, err := d.AddFinding(tk.ID, nodeID, "XSS", "reflected XSS", "high", "summary", "poc", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	n, err := d.SetFindingCWEs(fid, []string{"79", "CWE-89"}, "cwe-89", "manual", first)
	if err != nil || n != 1 {
		t.Fatalf("SetFindingCWEs: %d %v", n, err)
	}
	f, err := d.GetFinding(fid)
	if err != nil || f == nil {
		t.Fatalf("GetFinding: %v %v", f, err)
	}
	if !slices.Equal(f.CWEIDs, []string{"CWE-79", "CWE-89"}) || f.PrimaryCWE != "CWE-89" || f.CWESource != "manual" ||
		f.CWECatalogVersion != first.Version || f.CWECatalogSHA256 != first.SHA256 {
		t.Fatalf("stored finding CWE fields: %+v", f)
	}
	meta, err := d.FindingMetaByNodeID(tk.ID)
	if err != nil || !slices.Equal(meta[nodeID].CWEIDs, []string{"CWE-79", "CWE-89"}) || meta[nodeID].PrimaryCWE != "CWE-89" {
		t.Fatalf("task meta CWE fields: %+v %v", meta[nodeID], err)
	}

	var payload string
	if err := d.QueryRow(`SELECT payload::text FROM exploration_nodes WHERE id=$1`, nodeID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var p struct {
		CWEIDs     []string `json:"cwe_ids"`
		PrimaryCWE string   `json:"primary_cwe"`
		Source     string   `json:"cwe_source"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.CWEIDs, []string{"CWE-79", "CWE-89"}) || p.PrimaryCWE != "CWE-89" || p.Source != "manual" {
		t.Fatalf("node payload not mirrored: %s", payload)
	}

	if _, err := d.SetFindingCWEs(fid, []string{"CWE-79"}, "CWE-89", "manual", first); !errors.Is(err, ErrCWEInvalidPrimary) {
		t.Fatalf("primary outside list err = %v, want ErrCWEInvalidPrimary", err)
	}
	if _, err := d.SetFindingCWEs(fid, nil, "", "", nil); err != nil {
		t.Fatal(err)
	}
	cleared, err := d.GetFinding(fid)
	if err != nil || len(cleared.CWEIDs) != 0 || cleared.PrimaryCWE != "" || cleared.CWESource != "" || cleared.CWECatalogSHA256 != "" {
		t.Fatalf("clear left metadata behind: %+v %v", cleared, err)
	}
}

// Archives written before the CWE columns existed must still restore, and the
// current export shape (cwe_ids as a JSON array) must round-trip.
func TestArchivedFindingRowsRestoreWithCWEColumns(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer d.Close()
	legacy := json.RawMessage(`[{"id":900101,"vulnclass":"X","name":"legacy","severity":"low","summary":"s","evidence":"e","worker":"w","asset_ids":[],"status":"pending","created_at":"2026-01-01T00:00:00Z","evidence_version":0,"report_evidence_version":0,"poe_level":0,"verification_status":"unverified","verification_note":"","report":""}]`)
	normalized, err := normalizeArchivedFindingVersions(legacy)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO findings SELECT * FROM json_populate_recordset(NULL::findings,$1::json)`, string(normalized)); err != nil {
		t.Fatalf("legacy archive row: %v", err)
	}
	var exported string
	if err := tx.QueryRow(`SELECT row_to_json(f)::text FROM findings f WHERE id=900101`).Scan(&exported); err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(exported), &row); err != nil {
		t.Fatal(err)
	}
	if _, ok := row["cwe_ids"].([]any); !ok {
		t.Fatalf("cwe_ids must export as a JSON array: %v", row["cwe_ids"])
	}
	again, err := normalizeArchivedFindingVersions(json.RawMessage("[" + exported + "]"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`DELETE FROM findings WHERE id=900101`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO findings SELECT * FROM json_populate_recordset(NULL::findings,$1::json)`, string(again)); err != nil {
		t.Fatalf("current archive row: %v", err)
	}
}
