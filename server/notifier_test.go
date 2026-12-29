package server

import (
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestDigestTickPlan(t *testing.T) {
	tokens, claimLimit := digestTickPlan()
	if tokens != 1 {
		t.Fatalf("digest send budget = %d, want one SMTP message", tokens)
	}
	if claimLimit != db.MaxDigestBatchSize {
		t.Fatalf("digest batch limit = %d, want %d", claimLimit, db.MaxDigestBatchSize)
	}
}

func TestNotifierTokenBucketRateLimitsAndRefills(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	n := &Notifier{buckets: map[int64]*notifyBucket{}}

	if got := n.takeTokens(7, 10, 2, now); got != 2 {
		t.Fatalf("first token take = %d, want 2", got)
	}
	if got := n.takeTokens(7, 10, 10, now); got != 8 {
		t.Fatalf("remaining burst = %d, want 8", got)
	}
	if got := n.takeTokens(7, 10, 1, now); got != 0 {
		t.Fatalf("empty bucket returned %d tokens, want 0", got)
	}
	if got := n.takeTokens(7, 10, 1, now.Add(6*time.Second)); got != 1 {
		t.Fatalf("refilled bucket returned %d tokens, want 1", got)
	}
}

func TestNotifierUnlimitedBucketStillHasPerTickCap(t *testing.T) {
	n := &Notifier{buckets: map[int64]*notifyBucket{}}
	if got := n.takeTokens(1, 0, notifyUnlimitedBurstPerTick+10, time.Now()); got != notifyUnlimitedBurstPerTick {
		t.Fatalf("unlimited-rate tick cap = %d, want %d", got, notifyUnlimitedBurstPerTick)
	}
}

func TestNotifyTickBudgetFitsWithinLease(t *testing.T) {
	worst := time.Duration(notifyMaxSendsPerChannelPerTick) * notifySendTimeout
	if worst >= notifyLease {
		t.Fatalf("worst-case per-tick SMTP time %v must be shorter than lease %v", worst, notifyLease)
	}
}
