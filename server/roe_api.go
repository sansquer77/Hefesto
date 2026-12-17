package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Autumn-27/hefesto/roe"
)

// installTaskROE verifies a signed ROE with the global administrator-managed
// public key and binds the immutable verified document to the task runtime. The
// agent cannot call this handler or mutate the resulting enforcer through its
// context; replacing the binding is an operator action that must present a new
// valid signature.
func (s *Server) installTaskROE(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	keyRaw, keySet, err := s.m.ROEPublicKey()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !keySet || strings.TrimSpace(keyRaw) == "" {
		writeErr(w, http.StatusConflict, "no ROE public verification key is configured")
		return
	}
	pub, err := roe.ParsePublicKey([]byte(keyRaw))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "configured ROE public key is invalid")
		return
	}
	var req struct {
		Environment string             `json:"environment"`
		ROE         roe.SignedDocument `json:"roe"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid signed ROE payload: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Environment) == "" {
		writeErr(w, http.StatusBadRequest, "environment is required")
		return
	}
	verified, err := roe.Verify(req.ROE, roe.VerifyOptions{
		PublicKey: pub, Now: time.Now().UTC(), CampaignID: req.ROE.ROE.CampaignID, TaskID: t.ID,
	})
	if err != nil {
		writeErr(w, http.StatusForbidden, "signed ROE rejected: "+err.Error())
		return
	}
	t.installROE(roe.NewEnforcer(verified), verified.Document.CampaignID, strings.TrimSpace(req.Environment))
	// A signed target scope always requires the target gate, so installation
	// cannot accidentally leave a network path running without target checks.
	t.targetGate.Store(true)
	hash, keyID, campaignID, environment, _ := t.roeStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"active": true, "document_sha256": hash, "key_id": keyID,
		"campaign_id": campaignID, "task_id": t.ID, "environment": environment,
		"target_gate": true,
	})
}

func (s *Server) taskROEStatus(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	hash, keyID, campaignID, environment, active := t.roeStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"active": active, "document_sha256": hash, "key_id": keyID,
		"campaign_id": campaignID, "task_id": t.ID, "environment": environment,
	})
}

func (s *Server) revokeTaskROE(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	if !t.revokeROE() {
		writeErr(w, http.StatusNotFound, "task has no active ROE")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"active": false, "revoked": true, "task_id": t.ID, "target_gate": false})
}
