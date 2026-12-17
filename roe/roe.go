// Package roe verifies and enforces signed Rules of Engagement documents.
//
// The package deliberately contains no network, database, SOC, or agent
// dependencies. A trusted controller loads a signed document, verifies it with
// an allow-listed Ed25519 public key, and attaches the resulting Enforcer to a
// task context. Agents only receive the read-only enforcement result.
package roe

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	Format    = "hefesto-roe/v1"
	Algorithm = "Ed25519-SHA256"
	Origin    = "GASIC|Hefesto"
)

// Document is the signed, canonical ROE payload. CredentialRef contains a
// reference only; credentials and private signing keys must never be embedded
// in a ROE document.
type Document struct {
	Format        string        `json:"format"`
	ROEID         string        `json:"roe_id"`
	CampaignID    string        `json:"campaign_id"`
	TaskID        string        `json:"task_id"`
	Objective     string        `json:"objective"`
	Justification string        `json:"justification"`
	Version       string        `json:"version"`
	Validity      Validity      `json:"validity"`
	Assets        []AssetRule   `json:"assets"`
	Exclusions    []AssetRule   `json:"exclusions"`
	Techniques    Techniques    `json:"techniques"`
	Window        Window        `json:"window"`
	Limits        Limits        `json:"limits"`
	Accounts      []TestAccount `json:"accounts"`
	Data          DataPolicy    `json:"data_policy"`
	Criteria      Criteria      `json:"criteria"`
	Stop          StopPolicy    `json:"stop"`
	Contacts      Contacts      `json:"contacts"`
	Rollback      string        `json:"rollback"`
	Divergence    string        `json:"divergence"`
}

type Validity struct {
	ValidFrom  time.Time `json:"valid_from"`
	ValidUntil time.Time `json:"valid_until"`
}

// AssetRule is intentionally exact-match. Broad wildcards, regular
// expressions, and implicit subdomains would make a signed scope ambiguous.
type AssetRule struct {
	Identifier  string `json:"identifier"`
	Environment string `json:"environment"`
}

type Techniques struct {
	Allowed []string `json:"allowed"`
	Denied  []string `json:"denied"`
}

type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Limits struct {
	Requests        int64 `json:"requests"`
	Processes       int64 `json:"processes"`
	MemoryBytes     int64 `json:"memory_bytes"`
	Files           int64 `json:"files"`
	NetworkBytes    int64 `json:"network_bytes"`
	Concurrency     int64 `json:"concurrency"`
	DurationSeconds int64 `json:"duration_seconds"`
}

type TestAccount struct {
	Identifier    string `json:"identifier"`
	CredentialRef string `json:"credential_ref"`
}

type DataPolicy struct {
	Collectable []string `json:"collectable"`
	Retention   string   `json:"retention"`
	Masking     string   `json:"masking"`
	Destination string   `json:"destination"`
}

type Criteria struct {
	Success []string `json:"success"`
	Failure []string `json:"failure"`
}

type StopPolicy struct {
	Immediate []string `json:"immediate"`
}

type Contacts struct {
	Stop       string `json:"stop"`
	Incident   string `json:"incident"`
	Escalation string `json:"escalation"`
}

type Signature struct {
	Format       string    `json:"format"`
	Algorithm    string    `json:"algorithm"`
	KeyID        string    `json:"key_id"`
	DocumentHash string    `json:"document_sha256"`
	SignedAt     time.Time `json:"signed_at"`
	Value        string    `json:"value"`
}

type SignedDocument struct {
	ROE       Document  `json:"roe"`
	Signature Signature `json:"signature"`
}

func EncodeSigned(s SignedDocument) ([]byte, error) {
	return json.Marshal(s)
}

func DecodeSigned(raw []byte) (SignedDocument, error) {
	var s SignedDocument
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return SignedDocument{}, fmt.Errorf("decode signed ROE: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return SignedDocument{}, fmt.Errorf("decode signed ROE: trailing data")
	}
	return s, nil
}

type VerifyOptions struct {
	PublicKey  ed25519.PublicKey
	Now        time.Time
	CampaignID string
	TaskID     string
	Revoked    func(documentHash string) bool
}

type Verified struct {
	Document  Document
	Hash      string
	KeyID     string
	SignedAt  time.Time
	PublicKey ed25519.PublicKey
	revoked   func(string) bool
}

// Action is the controller's normalized description of one attempted effect.
// Delta fields are resource amounts consumed by this action. Requests defaults
// to one when omitted. Target is optional for local/reporting operations.
type Action struct {
	CampaignID   string
	TaskID       string
	Technique    string
	Target       string
	Environment  string
	Now          time.Time
	StartedAt    time.Time
	Requests     int64
	Processes    int64
	MemoryBytes  int64
	Files        int64
	NetworkBytes int64
}

type Usage struct {
	Requests     int64 `json:"requests"`
	Processes    int64 `json:"processes"`
	MemoryBytes  int64 `json:"memory_bytes"`
	Files        int64 `json:"files"`
	NetworkBytes int64 `json:"network_bytes"`
	InFlight     int64 `json:"in_flight"`
}

type Enforcer struct {
	verified Verified
	now      func() time.Time
	mu       sync.Mutex
	usage    Usage
	sequence atomic.Uint64
	revoked  atomic.Bool
}

type Lease struct {
	e      *Enforcer
	active atomic.Bool
}

var (
	ErrInvalidDocument  = errors.New("invalid ROE document")
	ErrInvalidSignature = errors.New("invalid ROE signature")
	ErrNotAuthorized    = errors.New("ROE does not authorize this action")
	ErrLimitExceeded    = errors.New("ROE limit exceeded")
	ErrRevoked          = errors.New("ROE has been revoked")
)

func (d Document) Validate() error {
	if d.Format != Format || strings.TrimSpace(d.ROEID) == "" || strings.TrimSpace(d.CampaignID) == "" || strings.TrimSpace(d.TaskID) == "" || strings.TrimSpace(d.Version) == "" {
		return fmt.Errorf("%w: format, identifiers, and version are required", ErrInvalidDocument)
	}
	if strings.TrimSpace(d.Objective) == "" || strings.TrimSpace(d.Justification) == "" || strings.TrimSpace(d.Rollback) == "" || strings.TrimSpace(d.Divergence) == "" {
		return fmt.Errorf("%w: objective, justification, rollback, and divergence are required", ErrInvalidDocument)
	}
	if err := validateUTCWindow(d.Validity.ValidFrom, d.Validity.ValidUntil, "validity"); err != nil {
		return err
	}
	if err := validateUTCWindow(d.Window.Start, d.Window.End, "execution window"); err != nil {
		return err
	}
	if len(d.Assets) == 0 || len(d.Exclusions) == 0 {
		return fmt.Errorf("%w: assets and explicit exclusions are required", ErrInvalidDocument)
	}
	for _, r := range append(append([]AssetRule{}, d.Assets...), d.Exclusions...) {
		if strings.TrimSpace(r.Identifier) == "" || strings.TrimSpace(r.Environment) == "" {
			return fmt.Errorf("%w: asset identifiers and environments are required", ErrInvalidDocument)
		}
		if strings.ContainsAny(r.Identifier, "*?[](){}") {
			return fmt.Errorf("%w: asset identifiers cannot contain patterns", ErrInvalidDocument)
		}
	}
	if err := validateTechniques(d.Techniques); err != nil {
		return err
	}
	if d.Limits.Requests <= 0 || d.Limits.Processes <= 0 || d.Limits.MemoryBytes <= 0 || d.Limits.Files <= 0 || d.Limits.NetworkBytes <= 0 || d.Limits.Concurrency <= 0 || d.Limits.DurationSeconds <= 0 {
		return fmt.Errorf("%w: all resource limits must be positive", ErrInvalidDocument)
	}
	if len(d.Accounts) == 0 {
		return fmt.Errorf("%w: at least one test account reference is required", ErrInvalidDocument)
	}
	for _, a := range d.Accounts {
		if strings.TrimSpace(a.Identifier) == "" || strings.TrimSpace(a.CredentialRef) == "" {
			return fmt.Errorf("%w: test account identifiers and credential references are required", ErrInvalidDocument)
		}
	}
	if len(d.Data.Collectable) == 0 || strings.TrimSpace(d.Data.Retention) == "" || strings.TrimSpace(d.Data.Masking) == "" || strings.TrimSpace(d.Data.Destination) == "" {
		return fmt.Errorf("%w: data policy is incomplete", ErrInvalidDocument)
	}
	if len(d.Criteria.Success) == 0 || len(d.Criteria.Failure) == 0 || len(d.Stop.Immediate) == 0 {
		return fmt.Errorf("%w: success, failure, and immediate-stop criteria are required", ErrInvalidDocument)
	}
	if strings.TrimSpace(d.Contacts.Stop) == "" || strings.TrimSpace(d.Contacts.Incident) == "" || strings.TrimSpace(d.Contacts.Escalation) == "" {
		return fmt.Errorf("%w: stop, incident, and escalation contacts are required", ErrInvalidDocument)
	}
	return nil
}

func validateUTCWindow(start, end time.Time, label string) error {
	if start.IsZero() || end.IsZero() || start.Location() != time.UTC || end.Location() != time.UTC || !end.After(start) {
		return fmt.Errorf("%w: %s must be a positive UTC interval", ErrInvalidDocument, label)
	}
	return nil
}

func validateTechniques(t Techniques) error {
	if len(t.Allowed) == 0 || len(t.Denied) == 0 {
		return fmt.Errorf("%w: allowed and denied techniques are required", ErrInvalidDocument)
	}
	for _, list := range [][]string{t.Allowed, t.Denied} {
		for _, v := range list {
			v = strings.TrimSpace(v)
			if v == "" || v == "*" || strings.ContainsAny(v, "*?[](){}") {
				return fmt.Errorf("%w: techniques must be explicit, non-pattern values", ErrInvalidDocument)
			}
		}
	}
	return nil
}

func canonicalDocument(d Document) ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(d)
}

func DocumentHash(d Document) (string, error) {
	b, err := canonicalDocument(d)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func signingBytes(hash string) []byte {
	return []byte(Origin + "\n" + Format + "\n" + Algorithm + "\n" + hash)
}

func Sign(d Document, keyID string, privateKey ed25519.PrivateKey, signedAt time.Time) (SignedDocument, error) {
	if len(privateKey) != ed25519.PrivateKeySize || strings.TrimSpace(keyID) == "" || signedAt.IsZero() || signedAt.Location() != time.UTC {
		return SignedDocument{}, fmt.Errorf("%w: signing key, key id, and UTC signing time are required", ErrInvalidSignature)
	}
	hash, err := DocumentHash(d)
	if err != nil {
		return SignedDocument{}, err
	}
	return SignedDocument{ROE: d, Signature: Signature{
		Format: Format, Algorithm: Algorithm, KeyID: keyID, DocumentHash: hash,
		SignedAt: signedAt, Value: base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, signingBytes(hash))),
	}}, nil
}

func Verify(s SignedDocument, opts VerifyOptions) (Verified, error) {
	if len(opts.PublicKey) != ed25519.PublicKeySize {
		return Verified{}, fmt.Errorf("%w: trusted Ed25519 public key is required", ErrInvalidSignature)
	}
	if s.Signature.Format != Format || s.Signature.Algorithm != Algorithm || strings.TrimSpace(s.Signature.KeyID) == "" || s.Signature.SignedAt.IsZero() || s.Signature.SignedAt.Location() != time.UTC {
		return Verified{}, fmt.Errorf("%w: unsupported or incomplete signature envelope", ErrInvalidSignature)
	}
	hash, err := DocumentHash(s.ROE)
	if err != nil {
		return Verified{}, err
	}
	if !strings.EqualFold(hash, s.Signature.DocumentHash) {
		return Verified{}, fmt.Errorf("%w: document hash mismatch", ErrInvalidSignature)
	}
	sig, err := base64.StdEncoding.DecodeString(s.Signature.Value)
	if err != nil || !ed25519.Verify(opts.PublicKey, signingBytes(hash), sig) {
		return Verified{}, ErrInvalidSignature
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if now.Location() != time.UTC || now.Before(s.ROE.Validity.ValidFrom) || !now.Before(s.ROE.Validity.ValidUntil) || now.Before(s.ROE.Window.Start) || !now.Before(s.ROE.Window.End) {
		return Verified{}, fmt.Errorf("%w: ROE is outside its UTC validity or execution window", ErrNotAuthorized)
	}
	if opts.CampaignID != "" && opts.CampaignID != s.ROE.CampaignID || opts.TaskID != "" && opts.TaskID != s.ROE.TaskID {
		return Verified{}, fmt.Errorf("%w: campaign or task binding mismatch", ErrNotAuthorized)
	}
	if opts.Revoked != nil && opts.Revoked(hash) {
		return Verified{}, ErrRevoked
	}
	return Verified{Document: s.ROE, Hash: hash, KeyID: s.Signature.KeyID, SignedAt: s.Signature.SignedAt, PublicKey: append(ed25519.PublicKey(nil), opts.PublicKey...), revoked: opts.Revoked}, nil
}

func NewEnforcer(v Verified) *Enforcer {
	return &Enforcer{verified: v, now: func() time.Time { return time.Now().UTC() }}
}

func (e *Enforcer) Verified() Verified { return e.verified }

// Revoke makes the in-memory binding fail closed immediately. The controller
// uses this for an operator stop, divergence, or emergency revocation.
func (e *Enforcer) Revoke() {
	if e != nil {
		e.revoked.Store(true)
	}
}

func (e *Enforcer) IsRevoked() bool {
	return e == nil || e.revoked.Load()
}

func (e *Enforcer) SetClockForTest(now func() time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if now != nil {
		e.now = now
	}
}

func (e *Enforcer) Begin(a Action) (*Lease, error) {
	if e == nil {
		return nil, fmt.Errorf("%w: no ROE enforcer is attached", ErrNotAuthorized)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := a.Now
	if now.IsZero() {
		now = e.now().UTC()
	}
	if err := e.authorizeLocked(a, now, true); err != nil {
		return nil, err
	}
	requests := a.Requests
	if requests == 0 {
		requests = 1
	}
	e.usage.Requests += requests
	e.usage.Processes += a.Processes
	e.usage.MemoryBytes += a.MemoryBytes
	e.usage.Files += a.Files
	e.usage.NetworkBytes += a.NetworkBytes
	e.usage.InFlight++
	return &Lease{e: e, active: atomic.Bool{}}, nil
}

// Authorize revalidates an action without consuming a resource reservation.
// Network target gates use this at every hook, redirect, and dial boundary;
// the enclosing tool-call controller consumes the request/process budget once.
func (e *Enforcer) Authorize(a Action) error {
	if e == nil {
		return fmt.Errorf("%w: no ROE enforcer is attached", ErrNotAuthorized)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := a.Now
	if now.IsZero() {
		now = e.now().UTC()
	}
	return e.authorizeLocked(a, now, false)
}

func (e *Enforcer) authorizeLocked(a Action, now time.Time, checkUsage bool) error {
	d := e.verified.Document
	if e.revoked.Load() || e.verified.revoked != nil && e.verified.revoked(e.verified.Hash) {
		return ErrRevoked
	}
	if now.Location() != time.UTC || now.Before(d.Validity.ValidFrom) || !now.Before(d.Validity.ValidUntil) || now.Before(d.Window.Start) || !now.Before(d.Window.End) {
		return fmt.Errorf("%w: outside ROE UTC window", ErrNotAuthorized)
	}
	if a.CampaignID != d.CampaignID || a.TaskID != d.TaskID {
		return fmt.Errorf("%w: campaign/task binding mismatch", ErrNotAuthorized)
	}
	if a.StartedAt.IsZero() {
		a.StartedAt = d.Window.Start
	}
	if now.Sub(a.StartedAt) > time.Duration(d.Limits.DurationSeconds)*time.Second {
		return fmt.Errorf("%w: duration limit exceeded", ErrLimitExceeded)
	}
	technique := strings.ToLower(strings.TrimSpace(a.Technique))
	if containsFold(d.Techniques.Denied, technique) || !containsFold(d.Techniques.Allowed, technique) {
		return fmt.Errorf("%w: technique %q is not allowed", ErrNotAuthorized, a.Technique)
	}
	if a.Target != "" && !e.assetAllowed(a.Target, a.Environment) {
		return fmt.Errorf("%w: target %q is outside authorized assets", ErrNotAuthorized, a.Target)
	}
	if checkUsage {
		requests := a.Requests
		if requests == 0 {
			requests = 1
		}
		u := e.usage
		if u.Requests+requests > d.Limits.Requests || u.Processes+a.Processes > d.Limits.Processes || u.MemoryBytes+a.MemoryBytes > d.Limits.MemoryBytes || u.Files+a.Files > d.Limits.Files || u.NetworkBytes+a.NetworkBytes > d.Limits.NetworkBytes || u.InFlight+1 > d.Limits.Concurrency {
			return ErrLimitExceeded
		}
	}
	return nil
}

func (e *Enforcer) assetAllowed(raw, environment string) bool {
	id := normalizeIdentifier(raw)
	for _, rule := range e.verified.Document.Exclusions {
		if normalizeIdentifier(rule.Identifier) == id && strings.EqualFold(strings.TrimSpace(rule.Environment), strings.TrimSpace(environment)) {
			return false
		}
	}
	for _, rule := range e.verified.Document.Assets {
		if normalizeIdentifier(rule.Identifier) == id && strings.EqualFold(strings.TrimSpace(rule.Environment), strings.TrimSpace(environment)) {
			return true
		}
	}
	return false
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), value) {
			return true
		}
	}
	return false
}

func (l *Lease) Release() {
	if l == nil || l.e == nil || !l.active.CompareAndSwap(false, true) {
		return
	}
	l.e.mu.Lock()
	if l.e.usage.InFlight > 0 {
		l.e.usage.InFlight--
	}
	l.e.mu.Unlock()
}

func (e *Enforcer) Usage() Usage {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.usage
}

func (e *Enforcer) NextActionID() string {
	return fmt.Sprintf("%s-%d", e.verified.Hash[:16], e.sequence.Add(1))
}

func ParsePublicKey(raw []byte) (ed25519.PublicKey, error) {
	raw = []byte(strings.TrimSpace(string(raw)))
	if block, _ := pem.Decode(raw); block != nil {
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		pub, ok := key.(ed25519.PublicKey)
		if !ok {
			return nil, errors.New("public key is not Ed25519")
		}
		return append(ed25519.PublicKey(nil), pub...), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(decoded) != ed25519.PublicKeySize {
		return nil, errors.New("expected Ed25519 PKIX PEM or base64 public key")
	}
	return ed25519.PublicKey(decoded), nil
}

// CanonicalPublicKey returns a stable PKIX PEM representation for storage and
// display in the administration panel.
func CanonicalPublicKey(pub ed25519.PublicKey) (string, error) {
	if len(pub) != ed25519.PublicKeySize {
		return "", errors.New("expected Ed25519 public key")
	}
	b, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: b})), nil
}

func PublicKeyFingerprint(pub ed25519.PublicKey) (string, error) {
	if len(pub) != ed25519.PublicKeySize {
		return "", errors.New("expected Ed25519 public key")
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}

func normalizeIdentifier(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if p := u.Port(); p != "" {
			return net.JoinHostPort(host, p)
		}
		return host
	}
	if host, port, err := net.SplitHostPort(s); err == nil {
		return net.JoinHostPort(strings.TrimSuffix(host, "."), port)
	}
	return strings.TrimSuffix(strings.Trim(s, "[]"), ".")
}
