package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRetryDelayDoublesUpToTenMinutes(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 10 * time.Minute, 10 * time.Minute}
	for i, expected := range want {
		if got := retryDelay(i + 1); got != expected {
			t.Fatalf("retryDelay(%d) = %s, want %s", i+1, got, expected)
		}
	}
	if got := retryDelay(1000); got != 10*time.Minute {
		t.Fatalf("retryDelay(1000) = %s, want 10m", got)
	}
}

func TestBatchFailureCauseNamesTheCauseWithoutAddresses(t *testing.T) {
	if got := batchFailureCause(errors.New("email claim failed")); got != "email claim failed" {
		t.Fatalf("fixed cause changed: %q", got)
	}
	got := batchFailureCause(errors.New(`send to "someone@example.test" via postgres://user:secret@db/app failed`))
	for _, leaked := range []string{"someone@example.test", "secret@db", "user:secret"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("cause leaks %q: %q", leaked, got)
		}
	}
	if !strings.Contains(got, "failed") {
		t.Fatalf("cause lost its meaning: %q", got)
	}
	if long := batchFailureCause(errors.New(strings.Repeat("x", 500))); len(long) > 203 {
		t.Fatalf("cause not truncated: %d bytes", len(long))
	}
}
