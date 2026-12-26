package service

import (
	"context"
	"testing"
	"time"
)

func TestWatchNodeHealthEnrollmentCancelsOnInvalidation(t *testing.T) {
	ctx, release := WatchNodeHealthEnrollment(context.Background(), 7)
	defer release()
	invalidateNodeHealthEnrollment(7)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("node health enrollment was not cancelled")
	}
}
