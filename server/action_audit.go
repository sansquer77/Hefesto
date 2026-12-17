package server

import (
	"net/http"
	"strconv"

	"github.com/Autumn-27/hefesto/agent"
	"github.com/Autumn-27/hefesto/audittrail"
)

func (m *Manager) Record(event agent.ActionEvent) error {
	if m.auditLedger == nil {
		return m.auditErr
	}
	err := m.auditLedger.Record(audittrail.Event{
		AgentKey: event.AgentKey, TaskID: event.TaskID, ExplorationID: event.ExplorationID,
		IntentID: event.IntentID, SessionID: event.SessionID, Tool: event.Tool,
		ToolUseID: event.ToolUseID, Phase: event.Phase, Status: event.Status,
		IsError: event.IsError, Input: string(event.Input), Output: event.Output,
	})
	if err != nil {
		m.auditFailures.Add(1)
	}
	return err
}

func (s *Server) getActionAuditStatus(w http.ResponseWriter, _ *http.Request) {
	if s.m.auditLedger == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"enabled": false, "error": "local SQLite action ledger is unavailable",
		})
		return
	}
	_, total, err := s.m.auditLedger.List(0, 1)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true, "storage": "local SQLite", "relative_path": "audit/actions.sqlite",
		"total": total, "degraded": s.m.auditFailures.Load() > 0,
		"write_failures": s.m.auditFailures.Load(),
	})
}

func (s *Server) getActionAuditEvents(w http.ResponseWriter, r *http.Request) {
	if s.m.auditLedger == nil {
		writeErr(w, http.StatusServiceUnavailable, "local SQLite action ledger is unavailable")
		return
	}
	q := r.URL.Query()
	beforeID, err := strconv.ParseInt(q.Get("before_id"), 10, 64)
	if q.Get("before_id") != "" && (err != nil || beforeID < 0) {
		writeErr(w, http.StatusBadRequest, "before_id must be a non-negative integer")
		return
	}
	limit := atoiDefault(q.Get("limit"), 50)
	records, total, err := s.m.auditLedger.List(beforeID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": records, "total": total})
}

func (s *Server) verifyActionAudit(w http.ResponseWriter, _ *http.Request) {
	if s.m.auditLedger == nil {
		writeErr(w, http.StatusServiceUnavailable, "local SQLite action ledger is unavailable")
		return
	}
	result, err := s.m.auditLedger.Verify()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
