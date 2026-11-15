package db

import (
	"context"
	"testing"
)

func TestEnvironmentKillChainReportRoundTrip(t *testing.T) {
	d, _ := retestDB(t)
	wantCount, revision, err := d.FindingInventoryState()
	if err != nil {
		t.Fatal(err)
	}
	page, count, pageRevision, err := d.ListEnvironmentFindingsPage(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if count != wantCount || len(page) != 1 || !pageRevision.Equal(revision) {
		t.Fatalf("inventory page = (%d, %d items, %v), want (%d, 1 item, %v)", count, len(page), pageRevision, wantCount, revision)
	}
	empty, _, _, err := d.ListEnvironmentFindingsPage(context.Background(), wantCount+10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("out-of-range inventory page returned %d rows", len(empty))
	}
	previous, err := d.GetEnvironmentKillChainReport()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if previous == nil {
			_, _ = d.Exec(`DELETE FROM environment_kill_chain_reports WHERE id=1`)
			return
		}
		_, _ = d.Exec(`
			INSERT INTO environment_kill_chain_reports (id, report, finding_count, source_updated_at, updated_at)
			VALUES (1, $1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET report=EXCLUDED.report,
				finding_count=EXCLUDED.finding_count, source_updated_at=EXCLUDED.source_updated_at,
				updated_at=EXCLUDED.updated_at`,
			previous.Report, previous.FindingCount, previous.SourceUpdatedAt, previous.UpdatedAt)
	})
	want := "# Environment Kill Chain\n\nOriginal risk: high."
	saved, err := d.SaveEnvironmentKillChainReport(want, wantCount, revision)
	if err != nil || !saved {
		t.Fatalf("SaveEnvironmentKillChainReport() = (%v, %v), want saved", saved, err)
	}
	got, err := d.GetEnvironmentKillChainReport()
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Report != want || got.FindingCount != wantCount || got.UpdatedAt.IsZero() {
		t.Fatalf("unexpected report snapshot: %#v", got)
	}

	updated := "# Updated report"
	if saved, err := d.SaveEnvironmentKillChainReport(updated, wantCount, revision); err != nil || !saved {
		t.Fatalf("SaveEnvironmentKillChainReport(update) = (%v, %v), want saved", saved, err)
	}
	got, err = d.GetEnvironmentKillChainReport()
	if err != nil {
		t.Fatal(err)
	}
	if got.Report != updated || got.FindingCount != wantCount {
		t.Fatalf("report was not replaced: %#v", got)
	}

	newID, err := d.AddFinding(0, 0, "kill-chain-report-test", "new test finding", "low", "new inventory item", "", "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteFinding(newID) })
	if saved, err := d.SaveEnvironmentKillChainReport("# stale", wantCount, revision); err != nil || saved {
		t.Fatalf("stale inventory save = (%v, %v), want (false, nil)", saved, err)
	}
}
