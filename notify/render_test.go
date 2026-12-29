package notify

import (
	"strings"
	"testing"
)

func TestTruncateRunesCountsCharacters(t *testing.T) {
	s := strings.Repeat("漏", 10)
	if got := TruncateRunes(s, 4); got != "漏漏漏…" {
		t.Fatalf("TruncateRunes = %q", got)
	}
	if got := TruncateRunes(s, 0); got != s {
		t.Fatalf("zero should mean unlimited, got %q", got)
	}
}

func TestOneLineCollapsesWhitespace(t *testing.T) {
	if got := OneLine("first\n\tsecond   third", 0); got != "first second third" {
		t.Fatalf("OneLine = %q", got)
	}
	if got := OneLine("abcdefgh", 5); got != "abcd…" {
		t.Fatalf("OneLine truncation = %q", got)
	}
}

func TestTruncateHTMLDoesNotCutTagsOrEntities(t *testing.T) {
	for _, tc := range []struct {
		html string
		max  int
		want string
	}{
		{`<b>123456</b>`, 8, "<b>1234…"},
		{`123456&amp;789`, 9, "123456"},
	} {
		got := TruncateHTML(tc.html, tc.max)
		if got != tc.want {
			t.Errorf("TruncateHTML(%q, %d) = %q, want %q", tc.html, tc.max, got, tc.want)
		}
	}
}

func TestAssetLineLimitsNames(t *testing.T) {
	got := assetLine([]string{"a", "b", "c", "d"}, 2)
	if got != "a, b and 2 more" {
		t.Fatalf("assetLine = %q", got)
	}
	if got := assetLine([]string{"a", "b"}, 0); got != "a, b" {
		t.Fatalf("zero limit should include all assets, got %q", got)
	}
}

func TestSeverityAndStatusLabels(t *testing.T) {
	if got := SeverityLabel("high"); got != "🟠 High" {
		t.Fatalf("severity label = %q", got)
	}
	if got := StatusLabel("false_positive"); got != "False positive" {
		t.Fatalf("status label = %q", got)
	}
	if got := StatusLabel("future_status"); got != "future_status" {
		t.Fatalf("unknown status should be passed through, got %q", got)
	}
}
