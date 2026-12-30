package agent

import (
	"strings"
	"testing"
)

// Pure: low-confidence and catalog-less CWE proposals are dropped with a warning
// and never block the finding; empty proposals stay silent.
func TestResolveFindingCWEsDropsWithoutBlocking(t *testing.T) {
	ts := NewToolSet(nil, "")
	ids, primary, source, _, _, _, warning := ts.resolveFindingCWEs([]string{"CWE-79"}, "CWE-79", "low")
	if ids != nil || primary != "" || source != "" || !strings.Contains(warning, "low confidence") {
		t.Fatalf("low confidence not dropped: %v %q %q %q", ids, primary, source, warning)
	}
	ids, _, _, _, _, _, warning = ts.resolveFindingCWEs([]string{"CWE-79"}, "", "high")
	if ids != nil || !strings.Contains(warning, "catalog is unavailable") {
		t.Fatalf("missing catalog not reported: %v %q", ids, warning)
	}
	ids, primary, source, _, _, _, warning = ts.resolveFindingCWEs(nil, "", "")
	if ids != nil || primary != "" || source != "" || warning != "" {
		t.Fatalf("empty proposal should be silent: %v %q %q %q", ids, primary, source, warning)
	}
}
