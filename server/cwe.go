package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

const (
	settingCWEUpdateEnabled         = "cwe_update_enabled"
	settingCWEUpdateCadence         = "cwe_update_cadence"
	settingCWEUpdateURL             = "cwe_update_url"
	settingCWEUpdateExpectedSHA256  = "cwe_update_expected_sha256"
	settingCWEUpdateLastCheckAt     = "cwe_update_last_check_at"
	settingCWEUpdateLastSuccessAt   = "cwe_update_last_success_at"
	settingCWEUpdateLastError       = "cwe_update_last_error"
	settingCWEUpdateLastResult      = "cwe_update_last_result"
	settingCWEUpdateLastVersion     = "cwe_update_last_version"
	defaultCWEUpdateURL             = "https://cwe.mitre.org/data/xml/cwec_latest.xml.zip"
	maxCWECatalogDownloadBytes      = 64 << 20
	maxCWECatalogImportRequestBytes = (64<<20)*4/3 + 1<<20
	cweUpdateDefaultTimeout         = 90 * time.Second
	cweUpdatePollInterval           = 5 * time.Minute
	cweUpdateRetryInterval          = 24 * time.Hour
)

type cweUpdateConfig struct {
	Enabled        bool
	Cadence        string
	URL            string
	ExpectedSHA256 string
	LastCheckAt    string
	LastSuccessAt  string
	LastError      string
	LastResult     string
	LastVersion    string
}

func normalizeCWECadence(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "monthly":
		return "monthly", nil
	case "weekly":
		return "weekly", nil
	default:
		return "", fmt.Errorf("CWE update cadence must be monthly or weekly")
	}
}

func normalizeCWEUpdateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultCWEUpdateURL, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("CWE update URL must be an HTTPS URL without credentials")
	}
	u.Scheme = "https"
	return u.String(), nil
}

func normalizeCWEUpdateSHA256(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	s = strings.TrimSpace(strings.TrimPrefix(s, "sha256:"))
	if len(s) != 64 {
		return "", fmt.Errorf("CWE update SHA-256 must be 64 hex characters")
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", fmt.Errorf("CWE update SHA-256 must be 64 hex characters")
	}
	return s, nil
}

func readCWEUpdateConfig(pg *db.DB) cweUpdateConfig {
	cfg := cweUpdateConfig{
		Enabled:        pg.GetBool(settingCWEUpdateEnabled, false),
		LastCheckAt:    settingString(pg, settingCWEUpdateLastCheckAt),
		LastSuccessAt:  settingString(pg, settingCWEUpdateLastSuccessAt),
		LastError:      settingString(pg, settingCWEUpdateLastError),
		LastResult:     settingString(pg, settingCWEUpdateLastResult),
		LastVersion:    settingString(pg, settingCWEUpdateLastVersion),
		ExpectedSHA256: settingString(pg, settingCWEUpdateExpectedSHA256),
	}
	cadence, err := normalizeCWECadence(settingString(pg, settingCWEUpdateCadence))
	if err != nil {
		cadence = "monthly"
	}
	cfg.Cadence = cadence
	rawURL := settingString(pg, settingCWEUpdateURL)
	if u, err := normalizeCWEUpdateURL(rawURL); err == nil {
		cfg.URL = u
	} else if strings.TrimSpace(rawURL) == "" {
		cfg.URL = defaultCWEUpdateURL
	} else {
		cfg.URL = strings.TrimSpace(rawURL)
	}
	if sha, err := normalizeCWEUpdateSHA256(cfg.ExpectedSHA256); err == nil {
		cfg.ExpectedSHA256 = sha
	}
	return cfg
}

func settingString(pg *db.DB, key string) string {
	v, _, _ := pg.GetSetting(key)
	return strings.TrimSpace(v)
}

func cweUpdateSettingsPayload(pg *db.DB) map[string]any {
	cfg := readCWEUpdateConfig(pg)
	return map[string]any{
		"cwe_update_enabled":         cfg.Enabled,
		"cwe_update_cadence":         cfg.Cadence,
		"cwe_update_url":             cfg.URL,
		"cwe_update_expected_sha256": cfg.ExpectedSHA256,
		"cwe_update_last_check_at":   cfg.LastCheckAt,
		"cwe_update_last_success_at": cfg.LastSuccessAt,
		"cwe_update_last_error":      cfg.LastError,
		"cwe_update_last_result":     cfg.LastResult,
		"cwe_update_last_version":    cfg.LastVersion,
	}
}

// cweUpdateAttemptDue decides whether the scheduler should attempt a fetch. A
// failed attempt is retried after cweUpdateRetryInterval instead of waiting a
// whole cadence period; a successful check follows the configured cadence.
func cweUpdateAttemptDue(cfg cweUpdateConfig, now time.Time) bool {
	if cfg.LastResult == "error" {
		last, err := time.Parse(time.RFC3339, strings.TrimSpace(cfg.LastCheckAt))
		return err != nil || !now.Before(last.Add(cweUpdateRetryInterval))
	}
	return cweUpdateDue(cfg.LastCheckAt, cfg.Cadence, now)
}

func cweUpdateDue(lastCheckAt, cadence string, now time.Time) bool {
	lastCheckAt = strings.TrimSpace(lastCheckAt)
	if lastCheckAt == "" {
		return true
	}
	last, err := time.Parse(time.RFC3339, lastCheckAt)
	if err != nil {
		return true
	}
	if cadence == "weekly" {
		return !now.Before(last.Add(7 * 24 * time.Hour))
	}
	return !now.Before(last.AddDate(0, 1, 0))
}

func (s *Server) registerCWERoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cwe/catalog", s.cweCatalog)
	mux.HandleFunc("GET /api/cwe/search", s.cweSearch)
	mux.HandleFunc("POST /api/cwe/import", s.cweImport)
	mux.HandleFunc("POST /api/cwe/versions/{id}/activate", s.cweActivate)
	mux.HandleFunc("POST /api/cwe/update/check", s.cweUpdateCheck)
}

func (s *Server) cweCatalog(w http.ResponseWriter, r *http.Request) {
	versions, err := s.m.pg.ListCWECatalogVersions()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	active, err := s.m.pg.ActiveCWECatalogVersion()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if versions == nil {
		versions = []*db.CWECatalogVersion{}
	}
	writeJSON(w, 200, map[string]any{
		"active":   active,
		"versions": versions,
		"update":   cweUpdateSettingsPayload(s.m.pg),
	})
}

func (s *Server) cweSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := atoiDefault(r.URL.Query().Get("limit"), 50)
	entries, active, err := s.m.pg.SearchCWECatalog(q, limit)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if entries == nil {
		entries = []*db.CWECatalogEntry{}
	}
	writeJSON(w, 200, map[string]any{
		"active":  active,
		"query":   q,
		"count":   len(entries),
		"entries": entries,
	})
}

func (s *Server) cweImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCWECatalogImportRequestBytes)
	var req struct {
		FileName      string `json:"file_name"`
		ContentBase64 string `json:"content_base64"`
		Activate      bool   `json:"activate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	raw := strings.TrimSpace(req.ContentBase64)
	if raw == "" {
		writeErr(w, 400, "content_base64 is required")
		return
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
	}
	if err != nil {
		writeErr(w, 400, "content_base64 is not valid base64")
		return
	}
	if len(data) == 0 {
		writeErr(w, 400, "catalog file is empty")
		return
	}
	fileName := strings.TrimSpace(req.FileName)
	if fileName == "" {
		fileName = "cwe-catalog"
	}
	version, err := s.m.pg.ImportCWECatalog(data, fileName, req.Activate)
	if err != nil {
		status := 500
		switch {
		case errors.Is(err, db.ErrCWECatalogParseFailed), errors.Is(err, db.ErrCWECatalogDuplicateID):
			status = 400
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"version": version,
		"active":  req.Activate,
	})
}

func (s *Server) cweActivate(w http.ResponseWriter, r *http.Request) {
	id := int64(atoiDefault(r.PathValue("id"), 0))
	if id <= 0 {
		writeErr(w, 400, "bad catalog version id")
		return
	}
	version, err := s.m.pg.ActivateCWECatalogVersion(id)
	if err != nil {
		if errors.Is(err, db.ErrCWECatalogNotFound) {
			writeErr(w, 404, err.Error())
			return
		}
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"version": version, "active": true})
}

func (s *Server) cweUpdateCheck(w http.ResponseWriter, r *http.Request) {
	res, err := s.runCWECatalogUpdate(r.Context())
	out := map[string]any{"ok": err == nil}
	if err != nil {
		out["error"] = err.Error()
	} else {
		out["version"] = res.Version
		out["updated"] = res.Updated
	}
	writeJSON(w, 200, out)
}

type cweUpdateResult struct {
	Version string
	Updated bool
}

func (s *Server) maybeRunCWECatalogUpdate() {
	if s == nil || s.m == nil || s.m.pg == nil {
		return
	}
	// The scheduler ticks every 5s, but due-time only changes at hour/day
	// granularity; poll persisted settings at most once per interval.
	now := time.Now().UTC()
	s.cweUpdateMu.Lock()
	if s.cweUpdateRunning || (!s.cweUpdateLastPoll.IsZero() && now.Sub(s.cweUpdateLastPoll) < cweUpdatePollInterval) {
		s.cweUpdateMu.Unlock()
		return
	}
	s.cweUpdateLastPoll = now
	s.cweUpdateMu.Unlock()

	cfg := readCWEUpdateConfig(s.m.pg)
	if !cfg.Enabled || !cweUpdateAttemptDue(cfg, now) {
		return
	}
	s.cweUpdateMu.Lock()
	if s.cweUpdateRunning {
		s.cweUpdateMu.Unlock()
		return
	}
	s.cweUpdateRunning = true
	s.cweUpdateMu.Unlock()
	go func() {
		defer func() {
			s.cweUpdateMu.Lock()
			s.cweUpdateRunning = false
			s.cweUpdateMu.Unlock()
		}()
		ctx := context.Background()
		if s.ctx != nil {
			ctx = s.ctx
		}
		if _, err := s.executeCWECatalogUpdate(ctx); err != nil {
			log.Printf("[cwe] scheduled catalog update failed: %v", err)
		}
	}()
}

func (s *Server) runCWECatalogUpdate(ctx context.Context) (*cweUpdateResult, error) {
	s.cweUpdateMu.Lock()
	if s.cweUpdateRunning {
		s.cweUpdateMu.Unlock()
		return nil, fmt.Errorf("CWE catalog update is already running")
	}
	s.cweUpdateRunning = true
	s.cweUpdateMu.Unlock()
	defer func() {
		s.cweUpdateMu.Lock()
		s.cweUpdateRunning = false
		s.cweUpdateMu.Unlock()
	}()
	return s.executeCWECatalogUpdate(ctx)
}

// executeCWECatalogUpdate fetches the configured catalog source, verifies the
// optional SHA-256, rejects downgrades/same-version mismatches, and atomically
// imports + activates a newer version. It records last check/result/error state.
func (s *Server) executeCWECatalogUpdate(ctx context.Context) (*cweUpdateResult, error) {
	now := time.Now().UTC()
	_ = s.m.pg.SetSetting(settingCWEUpdateLastCheckAt, now.Format(time.RFC3339))
	_ = s.m.pg.SetSetting(settingCWEUpdateLastError, "")

	res, err := s.doCWECatalogUpdate(ctx, now)
	if err != nil {
		_ = s.m.pg.SetSetting(settingCWEUpdateLastError, err.Error())
		_ = s.m.pg.SetSetting(settingCWEUpdateLastResult, "error")
		return res, err
	}
	_ = s.m.pg.SetSetting(settingCWEUpdateLastSuccessAt, now.Format(time.RFC3339))
	_ = s.m.pg.SetSetting(settingCWEUpdateLastVersion, res.Version)
	if res.Updated {
		_ = s.m.pg.SetSetting(settingCWEUpdateLastResult, "updated")
	} else {
		_ = s.m.pg.SetSetting(settingCWEUpdateLastResult, "up_to_date")
	}
	return res, nil
}

func (s *Server) doCWECatalogUpdate(ctx context.Context, now time.Time) (*cweUpdateResult, error) {
	cfg := readCWEUpdateConfig(s.m.pg)
	sourceURL, err := normalizeCWEUpdateURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	expectedSHA, err := normalizeCWEUpdateSHA256(cfg.ExpectedSHA256)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(sourceURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return nil, fmt.Errorf("CWE update URL must be an HTTPS URL")
	}
	reqCtx, cancel := context.WithTimeout(ctx, cweUpdateDefaultTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Hefesto-CWE-Updater")
	client := &http.Client{
		Timeout: cweUpdateDefaultTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("CWE update redirect must stay on HTTPS")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download CWE catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download CWE catalog: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCWECatalogDownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read CWE catalog: %w", err)
	}
	if len(data) > maxCWECatalogDownloadBytes {
		return nil, fmt.Errorf("CWE catalog download exceeds %d bytes", maxCWECatalogDownloadBytes)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("CWE catalog download is empty")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if expectedSHA != "" && hash != expectedSHA {
		return nil, fmt.Errorf("CWE catalog SHA-256 mismatch: expected %s, got %s", expectedSHA, hash)
	}
	fileName := path.Base(u.Path)
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "cwe-catalog"
	}
	parsed, err := db.ParseCWECatalog(data, fileName)
	if err != nil {
		return nil, err
	}
	active, err := s.m.pg.ActiveCWECatalogVersion()
	if err != nil {
		return nil, err
	}
	if active != nil {
		cmp := db.CompareCWEVersion(parsed.Version, active.Version)
		if cmp < 0 {
			return nil, fmt.Errorf("refusing CWE catalog downgrade: remote %s is older than active %s", parsed.Version, active.Version)
		}
		if cmp == 0 {
			if active.SHA256 != hash {
				return nil, fmt.Errorf("refusing CWE catalog version %s: same version with different SHA-256", parsed.Version)
			}
			return &cweUpdateResult{Version: parsed.Version, Updated: false}, nil
		}
	}
	version, err := s.m.pg.ImportCWECatalog(data, fileName, true)
	if err != nil {
		return nil, err
	}
	return &cweUpdateResult{Version: version.Version, Updated: true}, nil
}

// planFindingCWEs validates a manual CWE assignment patch without writing it, so
// the caller can commit it together with the other fields. It handles both a full
// list replacement and a primary-only update, keeping the existing primary only
// when it remains a member of the resulting list.
func (s *Server) planFindingCWEs(w http.ResponseWriter, id int64, ids *[]string, primary *string) (*db.FindingCWEPatch, bool) {
	current, err := s.m.pg.GetFinding(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return nil, false
	}
	if current == nil {
		writeErr(w, 404, "finding not found")
		return nil, false
	}
	rawIDs := current.CWEIDs
	if ids != nil {
		rawIDs = *ids
	}
	normalized, active, err := s.m.pg.ValidateCWEs(rawIDs)
	if err != nil {
		writeCWEValidationError(w, err)
		return nil, false
	}
	desiredPrimary := current.PrimaryCWE
	if primary != nil {
		desiredPrimary = strings.TrimSpace(*primary)
	}
	if len(normalized) == 0 {
		if primary != nil && desiredPrimary != "" {
			writeErr(w, 400, "primary_cwe requires non-empty cwe_ids")
			return nil, false
		}
		desiredPrimary = ""
	} else if primary == nil {
		member := false
		for _, code := range normalized {
			if code == current.PrimaryCWE {
				member = true
				break
			}
		}
		if !member {
			desiredPrimary = ""
		}
	}
	normalizedPrimary, err := db.NormalizePrimaryCWE(normalized, desiredPrimary)
	if err != nil {
		writeCWEValidationError(w, err)
		return nil, false
	}
	if len(normalized) > 0 && active == nil {
		writeErr(w, 400, db.ErrCWECatalogUnavailable.Error())
		return nil, false
	}
	return &db.FindingCWEPatch{IDs: normalized, Primary: normalizedPrimary, Source: "manual", Catalog: active}, true
}

func writeCWEValidationError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, db.ErrInvalidCWE),
		errors.Is(err, db.ErrUnknownCWE),
		errors.Is(err, db.ErrCWECatalogUnavailable),
		errors.Is(err, db.ErrCWEInvalidPrimary),
		errors.Is(err, db.ErrCWECatalogParseFailed),
		errors.Is(err, db.ErrCWECatalogDuplicateID):
		status = http.StatusBadRequest
	}
	writeErr(w, status, err.Error())
}

// seedFindingCWESchema adds the optional CWE properties to the report_finding
// schema of existing databases (SeedTool is first-insert only). Idempotent: a
// property is added only when the stored schema lacks it, so user edits and
// custom bindings survive restarts.
func (s *Server) seedFindingCWESchema() {
	for _, seed := range agent.BuiltinToolSeeds() {
		if seed.Key != "report_finding" {
			continue
		}
		raw, err := json.Marshal(seed.Schema)
		if err != nil {
			log.Printf("[cwe] report_finding schema: %v", err)
			return
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return
		}
		var properties map[string]json.RawMessage
		if err := json.Unmarshal(obj["properties"], &properties); err != nil {
			return
		}
		for _, name := range []string{"cwe_ids", "primary_cwe", "cwe_confidence"} {
			if len(properties[name]) == 0 {
				continue
			}
			_, err := s.m.pg.Exec(`UPDATE tools SET schema=jsonb_set(schema,ARRAY['properties',$2::text],$3::jsonb,true),updated_at=now()
WHERE key=$1 AND system AND NOT(COALESCE(schema->'properties','{}'::jsonb) ? $2)`, "report_finding", name, string(properties[name]))
			if err != nil {
				log.Printf("[cwe] upgrade report_finding.%s: %v", name, err)
			}
		}
		return
	}
}
