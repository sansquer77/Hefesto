package db

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CWE catalog constants and sentinel errors. The catalog is intentionally local:
// validation never trusts agent memory or an external service at finding time.
const (
	maxCWECatalogInputBytes = 64 << 20
	maxCWECatalogXMLBytes   = 128 << 20
	maxCWECatalogEntries    = 50000
)

var (
	ErrInvalidCWE            = errors.New("invalid CWE identifier")
	ErrUnknownCWE            = errors.New("unknown CWE identifier")
	ErrCWECatalogUnavailable = errors.New("CWE catalog is not available")
	ErrCWECatalogNotFound    = errors.New("CWE catalog version not found")
	ErrCWECatalogParseFailed = errors.New("invalid CWE catalog")
	ErrCWECatalogDuplicateID = errors.New("duplicate CWE identifier in catalog")
	ErrCWEInvalidPrimary     = errors.New("primary_cwe must be one of cwe_ids")
)

// CWECatalogVersion is one immutable imported snapshot of the CWE catalog.
type CWECatalogVersion struct {
	ID          int64      `json:"id"`
	Version     string     `json:"version"`
	ReleaseDate string     `json:"release_date"`
	SHA256      string     `json:"sha256"`
	SourceName  string     `json:"source_name"`
	FileName    string     `json:"file_name"`
	EntryCount  int        `json:"entry_count"`
	IsActive    bool       `json:"is_active"`
	ImportedAt  time.Time  `json:"imported_at"`
	ActivatedAt *time.Time `json:"activated_at,omitempty"`
}

// CWECatalogEntry is one weakness entry in a catalog version.
type CWECatalogEntry struct {
	CWEID             string   `json:"cwe_id"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Abstraction       string   `json:"abstraction,omitempty"`
	Status            string   `json:"status,omitempty"`
	RelatedWeaknesses []string `json:"related_weaknesses,omitempty"`
}

// ParsedCWECatalog is the in-memory result of parsing an offline XML/ZIP catalog.
type ParsedCWECatalog struct {
	Version     string
	ReleaseDate string
	SourceName  string
	Entries     []CWECatalogEntry
}

type cweCatalogXML struct {
	XMLName    xml.Name         `xml:"Weakness_Catalog"`
	Name       string           `xml:"Name,attr"`
	Version    string           `xml:"Version,attr"`
	Date       string           `xml:"Date,attr"`
	Weaknesses []cweWeaknessXML `xml:"Weaknesses>Weakness"`
}

type cweWeaknessXML struct {
	ID                  string     `xml:"ID,attr"`
	Name                string     `xml:"Name,attr"`
	Abstraction         string     `xml:"Abstraction,attr"`
	Status              string     `xml:"Status,attr"`
	Description         cweXMLText `xml:"Description"`
	ExtendedDescription cweXMLText `xml:"Extended_Description"`
	Related             []struct {
		CWEID string `xml:"CWE_ID,attr"`
	} `xml:"Related_Weaknesses>Related_Weakness"`
}

// cweXMLText flattens an element's text content, including nested XHTML-like
// markup that MITRE uses in some descriptions, into plain text.
type cweXMLText string

func (t *cweXMLText) UnmarshalXML(d *xml.Decoder, _ xml.StartElement) error {
	var b strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch v := tok.(type) {
		case xml.CharData:
			b.Write(v)
		case xml.StartElement:
			depth++
			if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
				b.WriteByte(' ')
			}
		case xml.EndElement:
			depth--
		}
	}
	*t = cweXMLText(strings.Join(strings.Fields(b.String()), " "))
	return nil
}

// NormalizeCWE canonicalizes a single CWE identifier to CWE-<number>. It accepts
// "79", "079", "cwe-79", "CWE-79" and "CWE 79".
func NormalizeCWE(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidCWE)
	}
	switch {
	case strings.HasPrefix(s, "CWE-"):
		s = strings.TrimSpace(strings.TrimPrefix(s, "CWE-"))
	case strings.HasPrefix(s, "CWE"):
		s = strings.TrimSpace(strings.TrimPrefix(s, "CWE"))
		s = strings.TrimLeft(s, "-_ ")
	}
	if s == "" {
		return "", fmt.Errorf("%w: %q", ErrInvalidCWE, raw)
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%w: %q", ErrInvalidCWE, raw)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return "", fmt.Errorf("%w: %q", ErrInvalidCWE, raw)
	}
	return "CWE-" + strconv.Itoa(n), nil
}

// NormalizeCWEList normalizes and dedupes a list of CWE ids, preserving input
// order. Blank entries are ignored; any malformed identifier fails.
func NormalizeCWEList(items []string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		code, err := NormalizeCWE(item)
		if err != nil {
			return nil, err
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out, nil
}

// NormalizePrimaryCWE validates the optional primary code against the normalized
// list. Empty primary means no primary; otherwise it must be a member of list.
func NormalizePrimaryCWE(list []string, primary string) (string, error) {
	if strings.TrimSpace(primary) == "" {
		return "", nil
	}
	code, err := NormalizeCWE(primary)
	if err != nil {
		return "", err
	}
	for _, item := range list {
		if item == code {
			return code, nil
		}
	}
	return "", fmt.Errorf("%w: %s is not in cwe_ids", ErrCWEInvalidPrimary, code)
}

// ValidateCWEs normalizes items and verifies every code exists in the active
// local catalog. Empty input is always valid (clearing CWE assignments does not
// require an active catalog). Returns the active version used for validation
// (nil only when the list is empty and no catalog is installed).
func (d *DB) ValidateCWEs(items []string) ([]string, *CWECatalogVersion, error) {
	normalized, err := NormalizeCWEList(items)
	if err != nil {
		return nil, nil, err
	}
	active, err := d.ActiveCWECatalogVersion()
	if err != nil {
		return nil, nil, err
	}
	if len(normalized) == 0 {
		return normalized, active, nil
	}
	if active == nil {
		return nil, nil, ErrCWECatalogUnavailable
	}
	for _, code := range normalized {
		var exists bool
		if err := d.QueryRow(`SELECT EXISTS(SELECT 1 FROM cwe_catalog_entries WHERE version_id=$1 AND cwe_id=$2)`, active.ID, code).Scan(&exists); err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, fmt.Errorf("%w: %s is not present in CWE catalog %s", ErrUnknownCWE, code, active.Version)
		}
	}
	return normalized, active, nil
}

func cweCatalogMagicIsZip(data []byte) bool {
	return bytes.HasPrefix(data, []byte{'P', 'K', 0x03, 0x04}) ||
		bytes.HasPrefix(data, []byte{'P', 'K', 0x05, 0x06}) ||
		bytes.HasPrefix(data, []byte{'P', 'K', 0x07, 0x08})
}

func extractCWEXML(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: open zip: %v", ErrCWECatalogParseFailed, err)
	}
	var candidates []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			candidates = append(candidates, f)
		}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("%w: zip archive contains no XML catalog", ErrCWECatalogParseFailed)
	}
	// Prefer names containing "cwe" (MITRE archives contain cwec_latest.xml);
	// otherwise fall back to the first XML entry.
	sort.SliceStable(candidates, func(i, j int) bool {
		ci := strings.Contains(strings.ToLower(candidates[i].Name), "cwe")
		cj := strings.Contains(strings.ToLower(candidates[j].Name), "cwe")
		if ci != cj {
			return ci
		}
		return candidates[i].Name < candidates[j].Name
	})
	rc, err := candidates[0].Open()
	if err != nil {
		return nil, fmt.Errorf("%w: open %s: %v", ErrCWECatalogParseFailed, candidates[0].Name, err)
	}
	defer rc.Close()
	xmlBytes, err := io.ReadAll(io.LimitReader(rc, maxCWECatalogXMLBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %v", ErrCWECatalogParseFailed, candidates[0].Name, err)
	}
	if len(xmlBytes) > maxCWECatalogXMLBytes {
		return nil, fmt.Errorf("%w: XML entry exceeds %d bytes", ErrCWECatalogParseFailed, maxCWECatalogXMLBytes)
	}
	return xmlBytes, nil
}

// ParseCWECatalog parses an MITRE Weakness_Catalog XML document, either raw or
// inside a ZIP archive. It enforces size/count caps and normalizes entry ids.
func ParseCWECatalog(data []byte, fileName string) (*ParsedCWECatalog, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrCWECatalogParseFailed)
	}
	if len(data) > maxCWECatalogInputBytes {
		return nil, fmt.Errorf("%w: file exceeds %d bytes", ErrCWECatalogParseFailed, maxCWECatalogInputBytes)
	}
	xmlBytes := data
	if cweCatalogMagicIsZip(data) {
		var err error
		xmlBytes, err = extractCWEXML(data)
		if err != nil {
			return nil, err
		}
	}
	xmlBytes = bytes.TrimPrefix(xmlBytes, []byte{0xef, 0xbb, 0xbf})
	xmlBytes = bytes.TrimSpace(xmlBytes)
	if len(xmlBytes) == 0 {
		return nil, fmt.Errorf("%w: empty XML", ErrCWECatalogParseFailed)
	}
	var doc cweCatalogXML
	if err := xml.Unmarshal(xmlBytes, &doc); err != nil {
		return nil, fmt.Errorf("%w: parse XML: %v", ErrCWECatalogParseFailed, err)
	}
	if doc.XMLName.Local != "Weakness_Catalog" {
		return nil, fmt.Errorf("%w: root element is <%s>, want <Weakness_Catalog>", ErrCWECatalogParseFailed, doc.XMLName.Local)
	}
	version := strings.TrimSpace(doc.Version)
	if version == "" {
		return nil, fmt.Errorf("%w: catalog XML has no Version", ErrCWECatalogParseFailed)
	}
	if len(doc.Weaknesses) == 0 {
		return nil, fmt.Errorf("%w: catalog XML contains no weaknesses", ErrCWECatalogParseFailed)
	}
	if len(doc.Weaknesses) > maxCWECatalogEntries {
		return nil, fmt.Errorf("%w: catalog has %d entries (max %d)", ErrCWECatalogParseFailed, len(doc.Weaknesses), maxCWECatalogEntries)
	}
	source := strings.TrimSpace(doc.Name)
	if source == "" {
		source = "MITRE CWE"
	}
	entries := make([]CWECatalogEntry, 0, len(doc.Weaknesses))
	seen := make(map[string]bool, len(doc.Weaknesses))
	for _, w := range doc.Weaknesses {
		code, err := NormalizeCWE(w.ID)
		if err != nil {
			return nil, fmt.Errorf("%w: entry ID %q: %v", ErrCWECatalogParseFailed, w.ID, err)
		}
		if seen[code] {
			return nil, fmt.Errorf("%w: %s", ErrCWECatalogDuplicateID, code)
		}
		seen[code] = true
		desc := strings.TrimSpace(string(w.Description))
		if desc == "" {
			desc = strings.TrimSpace(string(w.ExtendedDescription))
		}
		related := make([]string, 0, len(w.Related))
		relatedSeen := make(map[string]bool, len(w.Related))
		for _, rel := range w.Related {
			relCode, err := NormalizeCWE(rel.CWEID)
			if err != nil {
				continue
			}
			if relCode == code || relatedSeen[relCode] {
				continue
			}
			relatedSeen[relCode] = true
			related = append(related, relCode)
		}
		entries = append(entries, CWECatalogEntry{
			CWEID:             code,
			Name:              strings.TrimSpace(w.Name),
			Description:       desc,
			Abstraction:       strings.TrimSpace(w.Abstraction),
			Status:            strings.TrimSpace(w.Status),
			RelatedWeaknesses: related,
		})
	}
	return &ParsedCWECatalog{
		Version:     version,
		ReleaseDate: strings.TrimSpace(doc.Date),
		SourceName:  source,
		Entries:     entries,
	}, nil
}

// CompareCWEVersion compares two catalog version strings numerically by their
// dotted numeric components. Returns -1 if a < b, 0 if equal, 1 if a > b.
func CompareCWEVersion(a, b string) int {
	ta := cweVersionTokens(a)
	tb := cweVersionTokens(b)
	n := len(ta)
	if len(tb) > n {
		n = len(tb)
	}
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(ta) {
			va = ta[i]
		}
		if i < len(tb) {
			vb = tb[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	if len(ta) == 0 && len(tb) == 0 {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	return 0
}

func cweVersionTokens(v string) []int {
	var out []int
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		if n, err := strconv.Atoi(cur.String()); err == nil {
			out = append(out, n)
		}
		cur.Reset()
	}
	for _, r := range v {
		if r >= '0' && r <= '9' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

const cweCatalogVersionCols = `id, version, release_date, sha256, source_name, file_name, entry_count, is_active, imported_at, activated_at`

func scanCWECatalogVersion(rows interface{ Scan(...any) error }) (*CWECatalogVersion, error) {
	var v CWECatalogVersion
	var activated sql.NullTime
	if err := rows.Scan(&v.ID, &v.Version, &v.ReleaseDate, &v.SHA256, &v.SourceName, &v.FileName, &v.EntryCount, &v.IsActive, &v.ImportedAt, &activated); err != nil {
		return nil, err
	}
	if activated.Valid {
		t := activated.Time
		v.ActivatedAt = &t
	}
	return &v, nil
}

// ListCWECatalogVersions returns all imported catalog snapshots, newest first.
func (d *DB) ListCWECatalogVersions() ([]*CWECatalogVersion, error) {
	rows, err := d.Query(`SELECT ` + cweCatalogVersionCols + ` FROM cwe_catalog_versions ORDER BY imported_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*CWECatalogVersion{}
	for rows.Next() {
		v, err := scanCWECatalogVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetCWECatalogVersion returns one version row, or nil when absent.
func (d *DB) GetCWECatalogVersion(id int64) (*CWECatalogVersion, error) {
	row := d.QueryRow(`SELECT `+cweCatalogVersionCols+` FROM cwe_catalog_versions WHERE id=$1`, id)
	v, err := scanCWECatalogVersion(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// ActiveCWECatalogVersion returns the currently active catalog snapshot, or nil
// when no catalog has been imported/activated yet.
func (d *DB) ActiveCWECatalogVersion() (*CWECatalogVersion, error) {
	row := d.QueryRow(`SELECT ` + cweCatalogVersionCols + ` FROM cwe_catalog_versions WHERE is_active LIMIT 1`)
	v, err := scanCWECatalogVersion(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// ImportCWECatalog parses data and stores it as an immutable catalog version.
// Re-importing the exact same bytes (same sha256) returns the existing snapshot
// without duplicating entries. When activate is true, activation happens in the
// same transaction. An active version is replaced atomically.
func (d *DB) ImportCWECatalog(data []byte, fileName string, activate bool) (*CWECatalogVersion, error) {
	parsed, err := ParseCWECatalog(data, fileName)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	fileName = strings.TrimSpace(fileName)

	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	var id int64
	err = tx.QueryRow(`SELECT id FROM cwe_catalog_versions WHERE sha256=$1`, hash).Scan(&id)
	if err == sql.ErrNoRows {
		if err := tx.QueryRow(`INSERT INTO cwe_catalog_versions(version, release_date, sha256, source_name, file_name, entry_count, is_active)
			VALUES($1,$2,$3,$4,$5,$6,false) RETURNING id`,
			parsed.Version, parsed.ReleaseDate, hash, parsed.SourceName, fileName, len(parsed.Entries)).Scan(&id); err != nil {
			return nil, err
		}
		stmt, err := tx.Prepare(`INSERT INTO cwe_catalog_entries(version_id, cwe_id, name, description, abstraction, status, related_weaknesses)
			VALUES($1,$2,$3,$4,$5,$6,$7::text[])`)
		if err != nil {
			return nil, err
		}
		for _, e := range parsed.Entries {
			if _, err := stmt.Exec(id, e.CWEID, e.Name, e.Description, e.Abstraction, e.Status, marshalStringArray(e.RelatedWeaknesses)); err != nil {
				stmt.Close()
				return nil, fmt.Errorf("insert CWE %s: %w", e.CWEID, err)
			}
		}
		if err := stmt.Close(); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	if activate {
		if err := activateCWECatalogTx(tx, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return d.GetCWECatalogVersion(id)
}

func activateCWECatalogTx(tx *sql.Tx, id int64) error {
	var ok bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM cwe_catalog_versions WHERE id=$1)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrCWECatalogNotFound
	}
	if _, err := tx.Exec(`UPDATE cwe_catalog_versions SET is_active=false WHERE is_active AND id<>$1`, id); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE cwe_catalog_versions SET is_active=true, activated_at=now() WHERE id=$1`, id)
	return err
}

// ActivateCWECatalogVersion atomically switches the active catalog snapshot. It
// also implements rollback to an older imported version.
func (d *DB) ActivateCWECatalogVersion(id int64) (*CWECatalogVersion, error) {
	if id <= 0 {
		return nil, ErrCWECatalogNotFound
	}
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := activateCWECatalogTx(tx, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return d.GetCWECatalogVersion(id)
}

// SearchCWECatalog searches the active catalog by CWE id, name, or description.
// Returns an empty list when there is no active catalog.
func (d *DB) SearchCWECatalog(query string, limit int) ([]*CWECatalogEntry, *CWECatalogVersion, error) {
	active, err := d.ActiveCWECatalogVersion()
	if err != nil {
		return nil, nil, err
	}
	if active == nil {
		return []*CWECatalogEntry{}, nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	q := strings.TrimSpace(query)
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	contains := "%" + escaped + "%"
	prefix := escaped + "%"
	exact, _ := NormalizeCWE(q)
	exactOrPrefix := ""
	if exact != "" {
		exactOrPrefix = exact
	}
	rows, err := d.Query(`
		SELECT cwe_id, name, description, abstraction, status, array_to_json(related_weaknesses)::text
		FROM cwe_catalog_entries
		WHERE version_id=$1 AND ($2='' OR cwe_id ILIKE $3 ESCAPE '\' OR name ILIKE $3 ESCAPE '\' OR description ILIKE $3 ESCAPE '\')
		ORDER BY CASE
			WHEN $4 <> '' AND cwe_id = $4 THEN 0
			WHEN $4 <> '' AND cwe_id LIKE $5 ESCAPE '\' THEN 1
			WHEN $2 <> '' AND name ILIKE $6 ESCAPE '\' THEN 2
			ELSE 3 END,
			CASE WHEN cwe_id ~ '^CWE-[0-9]+$' THEN substring(cwe_id from 5)::int ELSE 2147483647 END,
			cwe_id
		LIMIT $7`,
		active.ID, q, contains, exactOrPrefix, prefix, prefix, limit)
	if err != nil {
		return nil, active, err
	}
	defer rows.Close()
	out := []*CWECatalogEntry{}
	for rows.Next() {
		e := &CWECatalogEntry{}
		var relJSON string
		if err := rows.Scan(&e.CWEID, &e.Name, &e.Description, &e.Abstraction, &e.Status, &relJSON); err != nil {
			return nil, active, err
		}
		_ = json.Unmarshal([]byte(relJSON), &e.RelatedWeaknesses)
		out = append(out, e)
	}
	return out, active, rows.Err()
}

// SetFindingCWEs updates a finding's structured CWE assignment and traceability
// metadata and mirrors the same fields into the originating exploration node's
// payload. Returns rows affected (0 when no finding has that id). Empty ids clear
// the assignment (primary/source/catalog metadata are cleared as well).
func (d *DB) SetFindingCWEs(id int64, ids []string, primary, source string, catalog *CWECatalogVersion) (int64, error) {
	var n int64
	err := d.WithEvidenceTx(context.Background(), func(tx *sql.Tx) error {
		var txErr error
		n, txErr = setFindingCWEsTx(tx, id, ids, primary, source, catalog)
		return txErr
	})
	return n, err
}

// setFindingCWEsTx is SetFindingCWEs inside the caller's transaction, so a
// multi-field finding update can commit or roll back as one unit.
func setFindingCWEsTx(tx *sql.Tx, id int64, ids []string, primary, source string, catalog *CWECatalogVersion) (int64, error) {
	normalized, err := NormalizeCWEList(ids)
	if err != nil {
		return 0, err
	}
	if len(normalized) == 0 {
		primary, source, catalog = "", "", nil
	} else {
		primary, err = NormalizePrimaryCWE(normalized, primary)
		if err != nil {
			return 0, err
		}
		if catalog == nil {
			return 0, ErrCWECatalogUnavailable
		}
	}
	var version, releaseDate, hash string
	if catalog != nil {
		version, releaseDate, hash = catalog.Version, catalog.ReleaseDate, catalog.SHA256
	}
	payload, _ := json.Marshal(map[string]any{
		"cwe_ids":             normalized,
		"primary_cwe":         primary,
		"cwe_source":          source,
		"cwe_catalog_version": version,
		"cwe_catalog_date":    releaseDate,
		"cwe_catalog_sha256":  hash,
	})
	var nodeID sql.NullInt64
	err = tx.QueryRow(`UPDATE findings
		SET cwe_ids=$1::text[], primary_cwe=$2, cwe_source=$3, cwe_catalog_version=$4,
		    cwe_catalog_date=$5, cwe_catalog_sha256=$6
		WHERE id=$7 RETURNING node_id`,
		marshalStringArray(normalized), primary, source, version, releaseDate, hash, id).Scan(&nodeID)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if nodeID.Valid {
		if _, err := tx.Exec(`UPDATE exploration_nodes SET payload = payload || $1::jsonb WHERE id=$2`, string(payload), nodeID.Int64); err != nil {
			return 0, err
		}
	}
	return 1, nil
}

// AssetStore wrappers: agents receive only an AssetStore, so expose the CWE
// catalog read/validation helpers there without handing them a *DB.
func (a *AssetStore) ActiveCWECatalog() (*CWECatalogVersion, error) {
	if a == nil || a.db == nil {
		return nil, nil
	}
	return a.db.ActiveCWECatalogVersion()
}

func (a *AssetStore) SearchCWECatalog(query string, limit int) ([]*CWECatalogEntry, *CWECatalogVersion, error) {
	if a == nil || a.db == nil {
		return []*CWECatalogEntry{}, nil, nil
	}
	return a.db.SearchCWECatalog(query, limit)
}

func (a *AssetStore) ValidateCWEs(items []string) ([]string, *CWECatalogVersion, error) {
	if a == nil || a.db == nil {
		normalized, err := NormalizeCWEList(items)
		if err != nil {
			return nil, nil, err
		}
		if len(normalized) == 0 {
			return normalized, nil, nil
		}
		return nil, nil, ErrCWECatalogUnavailable
	}
	return a.db.ValidateCWEs(items)
}
