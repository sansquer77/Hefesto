package server

import (
	"testing"
	"time"
)

// Pure: scheduled CWE updates follow the cadence after a success, retry a failed
// attempt after one day, and treat an unreadable timestamp as due.
func TestCWEUpdateAttemptDue(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	last := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	cases := []struct {
		name string
		cfg  cweUpdateConfig
		want bool
	}{
		{"never checked", cweUpdateConfig{Cadence: "monthly"}, true},
		{"monthly, checked 10 days ago", cweUpdateConfig{Cadence: "monthly", LastCheckAt: last(10 * 24 * time.Hour), LastResult: "up_to_date"}, false},
		{"weekly, checked 8 days ago", cweUpdateConfig{Cadence: "weekly", LastCheckAt: last(8 * 24 * time.Hour), LastResult: "updated"}, true},
		{"failed 2 hours ago", cweUpdateConfig{Cadence: "monthly", LastCheckAt: last(2 * time.Hour), LastResult: "error"}, false},
		{"failed 25 hours ago", cweUpdateConfig{Cadence: "monthly", LastCheckAt: last(25 * time.Hour), LastResult: "error"}, true},
		{"unreadable timestamp", cweUpdateConfig{Cadence: "monthly", LastCheckAt: "yesterday", LastResult: "up_to_date"}, true},
	}
	for _, tc := range cases {
		if got := cweUpdateAttemptDue(tc.cfg, now); got != tc.want {
			t.Errorf("%s: due=%v, want %v", tc.name, got, tc.want)
		}
	}
}
