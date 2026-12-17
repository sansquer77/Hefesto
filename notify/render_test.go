package notify

import (
	"strings"
	"testing"
)

func TestOneLineAndTruncateRunes(t *testing.T) {
	if got := OneLine(" first\n second\tthird ", 0); got != "first second third" {
		t.Fatalf("OneLine = %q", got)
	}
	if got := TruncateRunes("abcdef", 4); got != "abc…" {
		t.Fatalf("TruncateRunes = %q", got)
	}
}

func TestTruncateHTMLNeverCutsTagOrEntity(t *testing.T) {
	for _, raw := range []string{"<b>hello world</b>", "hello &amp; world"} {
		got := TruncateHTML(raw, 8)
		if strings.HasSuffix(got, "<") || (strings.Contains(got, "&") && !strings.Contains(got, ";")) {
			t.Fatalf("truncated HTML is structurally incomplete: %q", got)
		}
	}
}

func TestAssetLineOmitsExcess(t *testing.T) {
	if got := assetLine([]string{"a", "b", "c", "d"}, 2); got != "a, b and 2 more" {
		t.Fatalf("assetLine = %q", got)
	}
}
