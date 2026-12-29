package notify

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MaskedPrefix marks a credential echoed by the API. Returning the same masked
// value in a PATCH means "keep the stored credential unchanged".
const MaskedPrefix = "__masked__"

func MaskedValue(secret string) string {
	if len(secret) <= 6 {
		return MaskedPrefix
	}
	return MaskedPrefix + ":…" + secret[len(secret)-6:]
}

func IsMasked(v string) bool { return strings.HasPrefix(v, MaskedPrefix) }

// MaskConfig returns a copy with channel credentials masked. Unknown legacy
// channel kinds return an empty map rather than exposing unrecognized config.
func MaskConfig(kind string, cfg map[string]any) map[string]any {
	channel, ok := Get(kind)
	if !ok {
		return map[string]any{}
	}
	secrets := map[string]bool{}
	for _, k := range channel.SecretKeys() {
		secrets[k] = true
	}
	out := make(map[string]any, len(cfg))
	for k, v := range cfg {
		if !secrets[k] {
			out[k] = v
			continue
		}
		if s, ok := v.(string); ok {
			out[k] = MaskedValue(s)
		} else {
			out[k] = MaskedPrefix
		}
	}
	return out
}

// ErrDestinationChangedWithoutCredentials prevents an SMTP credential from
// being carried to a different server without explicit confirmation.
type ErrDestinationChangedWithoutCredentials struct {
	Changed []string
	Missing []string
}

func (e *ErrDestinationChangedWithoutCredentials) Error() string {
	return "SMTP destination (" + strings.Join(e.Changed, ", ") +
		") changed; provide or explicitly clear credential fields (" +
		strings.Join(e.Missing, ", ") + ")"
}

// PrepareConfigUpdate merges a partial update while requiring explicit
// credentials whenever the SMTP destination (host, port, or TLS mode) changes.
func PrepareConfigUpdate(kind string, stored, incoming map[string]any) (map[string]any, error) {
	channel, ok := Get(kind)
	if !ok {
		return nil, fmt.Errorf("channel kind %q is not registered", kind)
	}
	secrets := channel.SecretKeys()
	if err := rejectMaskedInContainers(incoming, secrets); err != nil {
		return nil, err
	}

	var changed []string
	for _, key := range channel.DestinationKeys() {
		raw, present := incoming[key]
		if !present {
			continue
		}
		if s, ok := raw.(string); ok && IsMasked(s) {
			continue
		}
		if !sameConfigValue(raw, stored[key]) {
			changed = append(changed, key)
		}
	}
	if len(changed) == 0 {
		return MergeConfig(stored, incoming), nil
	}

	var missing []string
	for _, key := range secrets {
		raw, present := incoming[key]
		if !present {
			missing = append(missing, key)
			continue
		}
		if s, ok := raw.(string); ok && IsMasked(s) {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return nil, &ErrDestinationChangedWithoutCredentials{Changed: changed, Missing: missing}
	}
	return MergeConfig(stored, incoming), nil
}

func rejectMaskedInContainers(incoming map[string]any, secretKeys []string) error {
	for _, key := range secretKeys {
		raw, present := incoming[key]
		if !present {
			continue
		}
		if _, ok := raw.(string); ok {
			continue
		}
		encoded, err := json.Marshal(raw)
		if err == nil && strings.Contains(string(encoded), MaskedPrefix) {
			return fmt.Errorf("field %s contains the masking marker %q inside a non-string value", key, MaskedPrefix)
		}
	}
	return nil
}

func sameConfigValue(a, b any) bool {
	if isBlankConfigValue(a) && isBlankConfigValue(b) {
		return true
	}
	ra, errA := json.Marshal(a)
	rb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ra) == string(rb)
}

func isBlankConfigValue(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// MergeConfig preserves omitted values, keeps masked values unchanged and uses
// an empty string to explicitly clear a field.
func MergeConfig(stored, incoming map[string]any) map[string]any {
	out := make(map[string]any, len(stored)+len(incoming))
	for k, v := range stored {
		out[k] = v
	}
	for k, v := range incoming {
		if s, ok := v.(string); ok {
			if IsMasked(s) {
				continue
			}
			if strings.TrimSpace(s) == "" {
				delete(out, k)
				continue
			}
		}
		out[k] = v
	}
	return out
}
