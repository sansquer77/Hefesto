package notify

import (
	"strings"
	"testing"
)

func limitsItem() Item {
	assets := make([]string, 8)
	for i := range assets {
		assets[i] = "host" + itoa(i+1)
	}
	return Item{Severity: "high", Name: "title", Summary: strings.Repeat("Z", 200), Assets: assets}
}

func TestEmailLimitsApplyToSinglePush(t *testing.T) {
	cases := []struct {
		name  string
		lim   *Limits
		must  []string
		wrong []string
	}{
		{
			name:  "defaults",
			must:  []string{strings.Repeat("Z", 119) + ellipsis, "host1, host2, host3 and 5 more"},
			wrong: []string{strings.Repeat("Z", 120), "host4"},
		},
		{
			name:  "zero disables truncation",
			lim:   &Limits{},
			must:  []string{strings.Repeat("Z", 200), "host7, host8"},
			wrong: []string{ellipsis, " more"},
		},
		{
			name:  "custom limits",
			lim:   &Limits{SummaryRunes: 10, AssetsShown: 1},
			must:  []string{strings.Repeat("Z", 9) + ellipsis, "host1 and 7 more"},
			wrong: []string{strings.Repeat("Z", 10), "host2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := htmlBody(Message{Items: []Item{limitsItem()}, Limits: tc.lim}, 0)
			for _, s := range tc.must {
				if !strings.Contains(got, s) {
					t.Errorf("email body missing %q:\n%s", s, got)
				}
			}
			for _, s := range tc.wrong {
				if strings.Contains(got, s) {
					t.Errorf("email body should not contain %q:\n%s", s, got)
				}
			}
		})
	}
}

func TestEmailDigestLimitsApplyToEachFinding(t *testing.T) {
	m := Message{Batch: true, Items: []Item{limitsItem()}}
	body := htmlBody(m, 0)
	if !strings.Contains(body, "host1, host2, host3 and 5 more") {
		t.Fatalf("digest should use the default asset limit:\n%s", body)
	}

	m.Limits = &Limits{}
	body = htmlBody(m, 0)
	if !strings.Contains(body, "host7, host8") || strings.Contains(body, " and 5 more") {
		t.Fatalf("zero asset limit should list every asset:\n%s", body)
	}
	if strings.Contains(body, strings.Repeat("Z", 60)) {
		t.Fatalf("digest summaries should remain one-line and compact:\n%s", body)
	}
}
