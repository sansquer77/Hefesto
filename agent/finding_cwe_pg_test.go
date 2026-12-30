package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

const agentCWECatalogXML = `<?xml version="1.0" encoding="UTF-8"?>
<Weakness_Catalog Name="MITRE CWE" Version="%s" Date="2026-01-15">
  <Weaknesses>
    <Weakness ID="79" Name="Cross-site Scripting" Abstraction="Base" Status="Stable"><Description>XSS.</Description></Weakness>
    <Weakness ID="89" Name="SQL Injection" Abstraction="Base" Status="Stable"><Description>SQLi.</Description></Weakness>
  </Weaknesses>
</Weakness_Catalog>`

// PG: report_finding validates agent CWE proposals against the active catalog,
// stores the validated assignment with agent source and catalog provenance, and
// drops low-confidence or unknown proposals without losing the finding.
func TestReportFindingCWEValidationPG(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	previous, err := d.ActiveCWECatalogVersion()
	if err != nil {
		t.Fatal(err)
	}
	if previous != nil {
		defer d.ActivateCWECatalogVersion(previous.ID)
	}
	version := fmt.Sprintf("8.%d", time.Now().UnixNano())
	catalog, err := d.ImportCWECatalog([]byte(fmt.Sprintf(agentCWECatalogXML, version)), "agent-test.xml", true)
	if err != nil {
		t.Fatal(err)
	}

	task, err := d.CreateTask("cwe agent test", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(d.Exploration(task.ExplorationID), "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(d.Assets(), nil)
	tool := ts.addFinding()

	report := func(extra string) (*db.DBFinding, string) {
		t.Helper()
		res, err := tool.Call(t.Context(), json.RawMessage(`{"vulnclass":"XSS","severity":"high","summary":"cwe fixture","evidence":"output"`+extra+`}`), nil)
		if err != nil || !strings.HasPrefix(res.Flatten(), "finding recorded: ") {
			t.Fatalf("report_finding rejected: %v %s", err, res.Flatten())
		}
		var out struct {
			FindingID  int64  `json:"finding_id,string"`
			CWEWarning string `json:"cwe_warning"`
		}
		if err := json.Unmarshal([]byte(strings.SplitN(res.Flatten(), "\n", 2)[1]), &out); err != nil {
			t.Fatal(err)
		}
		f, err := d.GetFinding(out.FindingID)
		if err != nil || f == nil {
			t.Fatalf("GetFinding: %v %v", f, err)
		}
		return f, out.CWEWarning
	}

	f, warning := report(`,"cwe_ids":["79","cwe-89"],"primary_cwe":"CWE-89","cwe_confidence":"high"`)
	if warning != "" || strings.Join(f.CWEIDs, ",") != "CWE-79,CWE-89" || f.PrimaryCWE != "CWE-89" ||
		f.CWESource != "agent" || f.CWECatalogVersion != version || f.CWECatalogSHA256 != catalog.SHA256 {
		t.Fatalf("valid proposal stored wrong: warning=%q %+v", warning, f)
	}

	f, warning = report(`,"cwe_ids":["CWE-79"],"cwe_confidence":"low"`)
	if !strings.Contains(warning, "low confidence") || len(f.CWEIDs) != 0 || f.CWESource != "" || f.Summary != "cwe fixture" {
		t.Fatalf("low confidence must be dropped but keep the finding: warning=%q %+v", warning, f)
	}

	f, warning = report(`,"cwe_ids":["CWE-9999"],"cwe_confidence":"high"`)
	if !strings.Contains(warning, "CWE-9999") || len(f.CWEIDs) != 0 || f.CWESource != "" {
		t.Fatalf("unknown CWE must be dropped but keep the finding: warning=%q %+v", warning, f)
	}
}
