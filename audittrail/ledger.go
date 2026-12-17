package audittrail

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

const (
	defaultLimit     = 50
	maxLimit         = 100
	contentLimit     = 16 * 1024
	scanLimit        = contentLimit * 4
	truncationSuffix = " [truncated]"
	genesisHash      = "0000000000000000000000000000000000000000000000000000000000000000"
)

var sensitiveKey = regexp.MustCompile(`(?i)(pass(word|wd)?|secret|token|api[_-]?key|access[_-]?key|authorization|cookie|credential|private[_-]?key)`)

var sensitiveText = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(authorization|proxy-authorization|cookie|set-cookie)(\s*[:=]\s*)[^\r\n]+`),
	regexp.MustCompile(`(?i)\b(bearer)\s+[a-z0-9._~+/-]+=*`),
	regexp.MustCompile(`(?i)(--(?:password|passwd|token|secret|api-key|apikey|access-key|client-secret)(?:=|\s+))("[^"]*"|'[^']*'|[^\s]+)`),
	regexp.MustCompile(`(?i)\b((?:password|passwd|passphrase|token|api[_-]?token|access[_-]?token|refresh[_-]?token|auth[_-]?token|secret|api[_-]?key|client[_-]?secret|private[_-]?key)\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s&,;]+)`),
	regexp.MustCompile(`(?i)([?&](?:password|passwd|token|api[_-]?token|access[_-]?token|secret|api[_-]?key|access[_-]?key)=)[^&#\s]+`),
}

type Event struct {
	Origin        string    `json:"origin,omitempty"`
	AgentKey      string    `json:"agent_key"`
	TaskID        int64     `json:"task_id,omitempty"`
	ExplorationID int64     `json:"exploration_id,omitempty"`
	IntentID      int64     `json:"intent_id,omitempty"`
	SessionID     string    `json:"session_id,omitempty"`
	Tool          string    `json:"tool"`
	ToolUseID     string    `json:"tool_use_id"`
	Phase         string    `json:"phase"`
	Status        string    `json:"status"`
	IsError       bool      `json:"is_error,omitempty"`
	Input         string    `json:"input,omitempty"`
	Output        string    `json:"output,omitempty"`
	Redacted      bool      `json:"redacted,omitempty"`
	Truncated     bool      `json:"truncated,omitempty"`
	RecordedAt    time.Time `json:"recorded_at"`
}

type Record struct {
	ID           int64  `json:"id"`
	Event        Event  `json:"event"`
	PreviousHash string `json:"previous_hash"`
	Hash         string `json:"hash"`
}

type Integrity struct {
	Valid      bool      `json:"valid"`
	Events     int64     `json:"events"`
	HeadHash   string    `json:"head_hash"`
	FirstBadID int64     `json:"first_bad_id,omitempty"`
	VerifiedAt time.Time `json:"verified_at"`
}

type Ledger struct {
	db      *sql.DB
	writeMu sync.Mutex
}

func Open(path string) (*Ledger, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create audit ledger directory: %w", err)
	}
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("inspect audit ledger directory: %w", err)
	}
	if !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("audit ledger path is not a private directory")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("secure audit ledger directory: %w", err)
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("audit ledger path is not a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect audit ledger file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create audit ledger: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close audit ledger file: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, fmt.Errorf("secure audit ledger file: %w", err)
	}
	dsn := path
	if !strings.ContainsRune(path, '?') {
		dsn = "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	}
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open audit ledger: %w", err)
	}
	if dsn == path {
		d.SetMaxOpenConns(1)
		d.SetMaxIdleConns(1)
	} else {
		d.SetMaxOpenConns(4)
		d.SetMaxIdleConns(4)
	}
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS audit_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_json TEXT NOT NULL,
			previous_hash TEXT NOT NULL,
			event_hash TEXT NOT NULL UNIQUE
		)`,
		`CREATE TRIGGER IF NOT EXISTS audit_events_no_update
			BEFORE UPDATE ON audit_events BEGIN
				SELECT RAISE(ABORT, 'audit events are append-only');
			END`,
		`CREATE TRIGGER IF NOT EXISTS audit_events_no_delete
			BEFORE DELETE ON audit_events BEGIN
				SELECT RAISE(ABORT, 'audit events are append-only');
			END`,
	} {
		if _, err := d.Exec(statement); err != nil {
			_ = d.Close()
			return nil, fmt.Errorf("initialize audit ledger: %w", err)
		}
	}
	return &Ledger{db: d}, nil
}

func (l *Ledger) Close() error {
	return l.db.Close()
}

func (l *Ledger) Record(event Event) error {
	if event.Phase != "requested" && event.Phase != "result" && event.Phase != "unknown" {
		return fmt.Errorf("invalid audit event phase %q", event.Phase)
	}
	event.Origin = "GASIC|Hefesto"
	event.RecordedAt = time.Now().UTC()
	var redacted, truncated bool
	event.Input, redacted, truncated = sanitizeAndBound(event.Input)
	event.Redacted = event.Redacted || redacted
	event.Truncated = event.Truncated || truncated
	event.Output, redacted, truncated = sanitizeAndBound(event.Output)
	event.Redacted = event.Redacted || redacted
	event.Truncated = event.Truncated || truncated

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("begin audit append: %w", err)
	}
	defer tx.Rollback()

	previous := genesisHash
	err = tx.QueryRow(`SELECT event_hash FROM audit_events ORDER BY id DESC LIMIT 1`).Scan(&previous)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read audit chain head: %w", err)
	}
	hash := eventHash(previous, payload)
	if _, err := tx.Exec(`INSERT INTO audit_events(event_json, previous_hash, event_hash) VALUES (?, ?, ?)`,
		string(payload), previous, hash); err != nil {
		return fmt.Errorf("append audit event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit audit event: %w", err)
	}
	return nil
}

func (l *Ledger) List(beforeID int64, limit int) ([]Record, int64, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	tx, err := l.db.Begin()
	if err != nil {
		return nil, 0, fmt.Errorf("begin audit listing: %w", err)
	}
	defer tx.Rollback()
	var total int64
	if err := tx.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit events: %w", err)
	}
	rows, err := tx.Query(`
		SELECT id, event_json, previous_hash, event_hash
		FROM audit_events
		WHERE (? <= 0 OR id < ?)
		ORDER BY id DESC
		LIMIT ?`, beforeID, beforeID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()
	records := make([]Record, 0, limit)
	for rows.Next() {
		var record Record
		var payload string
		if err := rows.Scan(&record.ID, &payload, &record.PreviousHash, &record.Hash); err != nil {
			return nil, 0, fmt.Errorf("read audit event: %w", err)
		}
		if err := json.Unmarshal([]byte(payload), &record.Event); err != nil {
			return nil, 0, fmt.Errorf("decode audit event %d: %w", record.ID, err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit events: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, fmt.Errorf("close audit event rows: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("commit audit listing: %w", err)
	}
	return records, total, nil
}

func (l *Ledger) Verify() (Integrity, error) {
	result := Integrity{Valid: true, HeadHash: genesisHash, VerifiedAt: time.Now().UTC()}
	rows, err := l.db.Query(`SELECT id, event_json, previous_hash, event_hash FROM audit_events ORDER BY id`)
	if err != nil {
		return result, fmt.Errorf("read audit chain: %w", err)
	}
	defer rows.Close()
	expectedPrevious := genesisHash
	for rows.Next() {
		var id int64
		var payload, previous, actual string
		if err := rows.Scan(&id, &payload, &previous, &actual); err != nil {
			return result, fmt.Errorf("read audit chain row: %w", err)
		}
		want := eventHash(expectedPrevious, []byte(payload))
		result.Events++
		if previous != expectedPrevious || actual != want {
			result.Valid = false
			result.FirstBadID = id
			result.HeadHash = expectedPrevious
			return result, nil
		}
		expectedPrevious = actual
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("iterate audit chain: %w", err)
	}
	result.HeadHash = expectedPrevious
	return result, nil
}

func eventHash(previous string, payload []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(previous))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

func sanitizeAndBound(value string) (string, bool, bool) {
	if value == "" {
		return "", false, false
	}
	var truncated bool
	value, truncated = truncateAt(value, scanLimit)
	unredacted := value
	value = redactText(value)
	var parsed any
	if json.Unmarshal([]byte(value), &parsed) == nil {
		parsed = redactJSON(parsed)
		if encoded, err := json.Marshal(parsed); err == nil {
			value = string(encoded)
		}
	}
	redacted := value != unredacted
	if len(value) <= contentLimit {
		return value, redacted, truncated
	}
	value, _ = truncateAt(value, contentLimit-len(truncationSuffix))
	return value + truncationSuffix, redacted, true
}

func truncateAt(value string, limit int) (string, bool) {
	if len(value) <= limit {
		return value, false
	}
	end := limit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end], true
}

func redactJSON(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if sensitiveKey.MatchString(key) {
				typed[key] = "[REDACTED]"
			} else {
				typed[key] = redactJSON(child)
			}
		}
		return typed
	case []any:
		for i, child := range typed {
			typed[i] = redactJSON(child)
		}
		return typed
	case string:
		return redactText(typed)
	default:
		return value
	}
}

func redactText(value string) string {
	value = sensitiveText[0].ReplaceAllString(value, "${1}${2}[REDACTED]")
	value = sensitiveText[1].ReplaceAllString(value, "${1} [REDACTED]")
	value = sensitiveText[2].ReplaceAllString(value, "${1}[REDACTED]")
	value = sensitiveText[3].ReplaceAllString(value, "${1}[REDACTED]")
	value = sensitiveText[4].ReplaceAllString(value, "${1}[REDACTED]")
	return value
}
