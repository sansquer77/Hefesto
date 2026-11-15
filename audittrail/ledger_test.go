package audittrail

import (
	"strings"
	"testing"
)

func TestLedgerRecordsAndVerifiesHashChain(t *testing.T) {
	path := t.TempDir() + "/audit/actions.sqlite"
	ledger, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()

	marker := "audit-fixture-42"
	for _, event := range []Event{
		{AgentKey: "worker", Tool: "Bash", ToolUseID: "call-1", Phase: "requested", Status: "requested", Input: `{"command":"curl https://example.test","token":"` + marker + `"}`},
		{AgentKey: "worker", Tool: "Bash", ToolUseID: "call-1", Phase: "result", Status: "succeeded", Output: "Authorization: " + "Bearer " + marker + "=="},
	} {
		if err := ledger.Record(event); err != nil {
			t.Fatal(err)
		}
	}

	records, total, err := ledger.List(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(records) != 1 || records[0].Event.Phase != "result" {
		t.Fatalf("List() = (%d, %#v), want newest event of two", total, records)
	}
	if strings.Contains(records[0].Event.Output, marker) {
		t.Fatalf("sensitive output was not redacted: %q", records[0].Event.Output)
	}
	if !records[0].Event.Redacted {
		t.Fatal("redaction was not recorded in event metadata")
	}
	requests, _, err := ledger.List(records[0].ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || strings.Contains(requests[0].Event.Input, marker) || !requests[0].Event.Redacted {
		t.Fatalf("sensitive request input was not redacted: %#v", requests)
	}
	integrity, err := ledger.Verify()
	if err != nil {
		t.Fatal(err)
	}
	if !integrity.Valid || integrity.Events != 2 {
		t.Fatalf("Verify() = %#v, want valid two-event chain", integrity)
	}
}

func TestLedgerDetectsChangedEvent(t *testing.T) {
	ledger, err := Open(t.TempDir() + "/actions.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	if err := ledger.Record(Event{AgentKey: "planner", Tool: "Read", ToolUseID: "call-1", Phase: "requested", Status: "requested"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.db.Exec(`DROP TRIGGER audit_events_no_update`); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.db.Exec(`UPDATE audit_events SET event_json = '{}' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	integrity, err := ledger.Verify()
	if err != nil {
		t.Fatal(err)
	}
	if integrity.Valid || integrity.FirstBadID != 1 {
		t.Fatalf("Verify() = %#v, want tamper detected at event 1", integrity)
	}
}

func TestLedgerRejectsUpdateAndDelete(t *testing.T) {
	ledger, err := Open(t.TempDir() + "/actions.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	if err := ledger.Record(Event{AgentKey: "worker", Tool: "Bash", ToolUseID: "call-1", Phase: "requested", Status: "requested"}); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`UPDATE audit_events SET event_json = '{}' WHERE id = 1`,
		`DELETE FROM audit_events WHERE id = 1`,
	} {
		if _, err := ledger.db.Exec(statement); err == nil {
			t.Fatalf("expected append-only constraint for %q", statement)
		}
	}
}

func TestSanitizeAndBoundRedactsCommonSecretForms(t *testing.T) {
	for _, input := range []string{
		"Authorization: " + "Bearer " + "audit-fixture-43==",
		"curl --" + "token=" + "audit-fixture-43== https://example.test/",
		"https://example.test/?api" + "_key=audit-fixture-43",
		"pass" + "word=audit-fixture-43",
	} {
		got, redacted, _ := sanitizeAndBound(input)
		if !redacted || strings.Contains(got, "audit-fixture-43") {
			t.Errorf("sanitizeAndBound(%q) = (%q, redacted=%t), want secret removed", input, got, redacted)
		}
	}
}
