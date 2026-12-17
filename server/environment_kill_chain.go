package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Autumn-27/hefesto/agent"
	"github.com/Autumn-27/hefesto/db"
	actool "github.com/Autumn-27/norma/tool"
)

const (
	auditorAgentKey         = agent.AuditorAgentKey
	maxKillChainReportRunes = 200_000
)

type environmentFindingPageRequest struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

func environmentAuditTools(pg *db.DB) []actool.CoreTool {
	return []actool.CoreTool{
		roTool("list_environment_findings",
			"Read a page of all vulnerability findings across the entire HEFESTO environment, across every task and status. Read every page before producing a complete report. Returns original severity, triage/verification status, timestamp, task, summary and a bounded evidence excerpt. This tool is read-only.",
			objSchema(map[string]any{
				"page":      map[string]any{"type": "integer", "description": "1-based page number; start at 1 and continue until has_more=false"},
				"page_size": map[string]any{"type": "integer", "description": "Page size, 10 by default and maximum 10"},
			}),
			func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
				var req environmentFindingPageRequest
				if err := json.Unmarshal(in, &req); err != nil {
					return actool.Errorf("invalid pagination request: " + err.Error()), nil
				}
				if req.Page < 1 {
					req.Page = 1
				}
				if req.PageSize <= 0 {
					req.PageSize = 10
				}
				if req.PageSize > 10 {
					req.PageSize = 10
				}
				findings, total, latestUpdate, err := pg.ListEnvironmentFindingsPage(ctx, req.Page, req.PageSize)
				if err != nil {
					return actool.Errorf("list environment findings: " + err.Error()), nil
				}
				items := make([]map[string]any, 0, len(findings))
				for _, f := range findings {
					item := map[string]any{
						"id":                  f.ID,
						"task_id":             f.TaskID,
						"task_description":    truncateRunes(f.TaskDescription, 250),
						"asset_ids":           f.AssetIDs,
						"vulnerability_class": f.VulnClass,
						"name":                f.Name,
						"severity":            f.Severity,
						"summary":             truncateRunes(f.Summary, 1000),
						"evidence_excerpt":    truncateRunes(f.Evidence, 500),
						"status":              f.Status,
						"verification_status": f.VerificationStatus,
						"verification_note":   truncateRunes(f.VerificationNote, 250),
						"created_at":          f.CreatedAt,
					}
					items = append(items, item)
				}
				pageCount := total / req.PageSize
				if total%req.PageSize != 0 {
					pageCount++
				}
				hasMore := req.Page < pageCount
				return jsonResult(map[string]any{
					"findings": items,
					"inventory_revision": map[string]any{
						"finding_count": total,
						"latest_updated_at": latestUpdate,
					},
					"page":      req.Page,
					"page_size": req.PageSize,
					"has_more":  hasMore,
				})
			}),
		wrTool("save_environment_kill_chain_report",
			"Persist the completed environment-wide Cyber Kill Chain report in HEFESTO. This stores only the report and a server-calculated finding count; it does not change task findings, severity, status, or verification.",
			objSchema(map[string]any{
				"report": strParam("Complete Markdown report with phase mappings, event chronology, evidence references, uncertainty/gaps, and original finding severities/statuses preserved."),
				"expected_finding_count": map[string]any{"type": "integer", "description": "finding_count from the inventory_revision returned by the first list_environment_findings page"},
				"expected_latest_updated_at": strParam("latest_updated_at from the inventory_revision returned by the first list_environment_findings page"),
			}, "report", "expected_finding_count", "expected_latest_updated_at"),
			func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
				var req struct {
					Report                  string    `json:"report"`
					ExpectedFindingCount    int       `json:"expected_finding_count"`
					ExpectedLatestUpdatedAt time.Time `json:"expected_latest_updated_at"`
				}
				if err := json.Unmarshal(in, &req); err != nil {
					return actool.Errorf("invalid report request: " + err.Error()), nil
				}
				req.Report = strings.TrimSpace(req.Report)
				if req.Report == "" {
					return actool.Errorf("report must not be empty"), nil
				}
				if utf8.RuneCountInString(req.Report) > maxKillChainReportRunes {
					return actool.Errorf("report exceeds the 200000-character limit"), nil
				}
				if req.ExpectedFindingCount < 0 || req.ExpectedLatestUpdatedAt.IsZero() {
					return actool.Errorf("the inventory revision is missing or invalid; list the environment findings before saving"), nil
				}
				saved, err := pg.SaveEnvironmentKillChainReport(req.Report, req.ExpectedFindingCount, req.ExpectedLatestUpdatedAt)
				if err != nil {
					return actool.Errorf("save environment report: " + err.Error()), nil
				}
				if !saved {
					return actool.Errorf("findings changed during the audit; read every page again and regenerate the report before saving"), nil
				}
				snapshot, err := pg.GetEnvironmentKillChainReport()
				if err != nil {
					return actool.Errorf("read saved environment report: " + err.Error()), nil
				}
				if snapshot == nil {
					return actool.Errorf("report save completed but the saved report could not be read back"), nil
				}
				return jsonResult(map[string]any{"saved": true, "finding_count": snapshot.FindingCount})
			}),
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "… [truncated]"
}

func (s *Server) seedAuditorAgent() {
	const flag = "environment_auditor_seed_v1"
	const description = "On-demand, cross-task consolidation of recorded findings into a traceable Cyber Kill Chain report. Does not rescore or modify task risks."
	value, _, err := s.m.pg.GetSetting(flag)
	if err != nil {
		log.Printf("[auditor] failed to read seed state: %v", err)
		return
	}
	if value == "true" {
		return
	}
	if existing, err := s.m.pg.GetAgentByKey(auditorAgentKey); err != nil {
		log.Printf("[auditor] failed to check existing agent: %v", err)
		return
	} else if existing != nil {
		if existing.Description == description {
			if err := s.m.pg.SeedPromptIfEmpty(existing.ID, agent.AuditorDefaultPrompt); err != nil {
				log.Printf("[auditor] failed to seed prompt: %v", err)
				return
			}
		}
		if err := s.m.pg.SetSetting(flag, "true"); err != nil {
			log.Printf("[auditor] failed to store seed state: %v", err)
		}
		return
	}
	a, err := s.m.pg.CreateAgent(auditorAgentKey, "Environment Auditor", description)
	if err != nil {
		log.Printf("[auditor] failed to create agent: %v", err)
		return
	}
	if err := s.m.pg.SeedPromptIfEmpty(a.ID, agent.AuditorDefaultPrompt); err != nil {
		log.Printf("[auditor] failed to seed prompt: %v", err)
		return
	}
	if err := s.m.pg.SetSetting(flag, "true"); err != nil {
		log.Printf("[auditor] failed to store seed state: %v", err)
		return
	}
	log.Printf("[auditor] seeded the on-demand environment findings auditor")
}

func (s *Server) getEnvironmentKillChainReport(w http.ResponseWriter, _ *http.Request) {
	if s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	currentCount, currentUpdatedAt, err := s.m.pg.FindingInventoryState()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	report, err := s.m.pg.GetEnvironmentKillChainReport()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if report == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"report": "", "finding_count": 0, "current_finding_count": currentCount,
			"current_source_updated_at": currentUpdatedAt,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report": report.Report, "finding_count": report.FindingCount,
		"current_finding_count": currentCount, "updated_at": report.UpdatedAt,
		"source_updated_at": report.SourceUpdatedAt, "current_source_updated_at": currentUpdatedAt,
	})
}
