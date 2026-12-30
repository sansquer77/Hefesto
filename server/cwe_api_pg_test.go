package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// PG: the CWE HTTP surface end to end — import, validation on PATCH, list/detail
// payloads, CSV/Markdown/JSON exports and the task report all show the assignment.
// The scheduled/manual updater is intentionally not exercised: it fetches from the
// network, and this test must stay local.
func TestCWEAssignmentAPIAndReportsPG(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer m.Close()
	td := t.TempDir()
	s := New(context.Background(), m, td, td, td)
	h := s.Handler()
	tok, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	previous, err := m.pg.ActiveCWECatalogVersion()
	if err != nil {
		t.Fatal(err)
	}
	if previous != nil {
		defer m.pg.ActivateCWECatalogVersion(previous.ID)
	}
	version := fmt.Sprintf("7.%d", time.Now().UnixNano())
	xml := fmt.Sprintf(`<?xml version="1.0"?><Weakness_Catalog Name="MITRE CWE" Version="%s" Date="2026-01-15"><Weaknesses>`+
		`<Weakness ID="79" Name="Cross-site Scripting" Abstraction="Base" Status="Stable"><Description>XSS.</Description></Weakness>`+
		`<Weakness ID="89" Name="SQL Injection" Abstraction="Base" Status="Stable"><Description>SQLi.</Description></Weakness>`+
		`</Weaknesses></Weakness_Catalog>`, version)
	imp := do("POST", "/api/cwe/import", fmt.Sprintf(`{"file_name":"cwec.xml","content_base64":%q,"activate":true}`, base64.StdEncoding.EncodeToString([]byte(xml))))
	if imp.Code != 200 {
		t.Fatalf("import: %d %s", imp.Code, imp.Body)
	}
	if rec := do("POST", "/api/cwe/import", `{"file_name":"bad.xml","content_base64":"PGJhZA==","activate":true}`); rec.Code != 400 {
		t.Fatalf("malformed import must be 400, got %d", rec.Code)
	}
	if rec := do("GET", "/api/cwe/search?q=injection&limit=5", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"cwe_id":"CWE-89"`) {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}

	task, err := m.CreateTaskWithOptions("cwe api test", "fixture", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := parseInt64ForTest(task.ID)
	defer m.pg.DeleteTask(taskID)
	nodeID, err := task.Store.AddNode(db.KindFinding, map[string]any{"vulnclass": "XSS", "name": "cwe api finding", "severity": "high", "summary": "fixture"}, 9, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	fid, err := m.pg.AddFinding(taskID, nodeID, "XSS", "cwe api finding", "high", "fixture", "poc", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}

	if rec := do("PATCH", fmt.Sprintf("/api/exploration/findings/%d", fid), `{"cwe_ids":["CWE-9999"]}`); rec.Code != 400 {
		t.Fatalf("unknown CWE must be 400, got %d %s", rec.Code, rec.Body)
	}
	if rec := do("PATCH", fmt.Sprintf("/api/exploration/findings/%d", fid), `{"cwe_ids":["CWE-79"],"primary_cwe":"CWE-89"}`); rec.Code != 400 {
		t.Fatalf("primary outside list must be 400, got %d", rec.Code)
	}
	rec := do("PATCH", fmt.Sprintf("/api/exploration/findings/%d", fid), `{"cwe_ids":["79","CWE-89"],"primary_cwe":"CWE-89"}`)
	if rec.Code != 200 {
		t.Fatalf("patch cwe: %d %s", rec.Code, rec.Body)
	}
	var dto struct {
		CWEIDs     []string `json:"cwe_ids"`
		PrimaryCWE string   `json:"primary_cwe"`
		CWESource  string   `json:"cwe_source"`
		CWEVersion string   `json:"cwe_catalog_version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	if strings.Join(dto.CWEIDs, ",") != "CWE-79,CWE-89" || dto.PrimaryCWE != "CWE-89" || dto.CWESource != "manual" || dto.CWEVersion != version {
		t.Fatalf("patch response: %+v", dto)
	}
	if rec := do("PATCH", fmt.Sprintf("/api/exploration/findings/%d", fid), `{"primary_cwe":"CWE-89"}`); rec.Code != 200 {
		t.Fatalf("primary-only patch on assigned finding: %d %s", rec.Code, rec.Body)
	}

	if rec := do("GET", fmt.Sprintf("/api/exploration/findings/%d", fid), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"cwe_ids":["CWE-79","CWE-89"]`) {
		t.Fatalf("detail payload: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/exploration/findings", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"primary_cwe":"CWE-89"`) {
		t.Fatalf("list payload lacks CWE: %d", rec.Code)
	}
	sel := fmt.Sprintf("scope=selected&ids=%d", fid)
	if rec := do("GET", "/api/exploration/findings/export?"+sel+"&format=csv", ""); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), "Primary CWE") || !strings.Contains(rec.Body.String(), "CWE-79,CWE-89") || !strings.Contains(rec.Body.String(), version) {
		t.Fatalf("csv export lacks CWE: %d", rec.Code)
	}
	if rec := do("GET", "/api/exploration/findings/export?"+sel+"&format=md-single", ""); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), "CWE-89 (primary)") {
		t.Fatalf("markdown export lacks CWE: %d", rec.Code)
	}
	if rec := do("GET", "/api/exploration/findings/export?"+sel+"&format=json", ""); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"cwe_ids": [`) || !strings.Contains(rec.Body.String(), `"CWE-79"`) {
		t.Fatalf("json export lacks CWE: %d", rec.Code)
	}
	if rec := do("GET", "/api/report?task="+task.ID, ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "CWE-89 (primary)") || !strings.Contains(rec.Body.String(), version) {
		t.Fatalf("task report lacks CWE: %d", rec.Code)
	}

	if rec := do("PUT", "/api/settings", `{"cwe_update_cadence":"daily"}`); rec.Code != 400 {
		t.Fatalf("bad cadence must be 400, got %d", rec.Code)
	}
	if rec := do("PUT", "/api/settings", `{"cwe_update_url":"http://example.invalid/cwe.xml"}`); rec.Code != 400 {
		t.Fatalf("non-HTTPS update URL must be 400, got %d", rec.Code)
	}
	if rec := do("GET", "/api/settings", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"cwe_update_enabled":false`) {
		t.Fatalf("updater must default disabled: %d", rec.Code)
	}
}

func parseInt64ForTest(s string) (int64, error) {
	var v int64
	_, err := fmt.Sscan(s, &v)
	return v, err
}
