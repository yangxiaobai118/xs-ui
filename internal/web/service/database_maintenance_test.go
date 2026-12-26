package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDatabaseWorkGateDrainsAndResumes(t *testing.T) {
	end, allowed := BeginDatabaseWork()
	if !allowed {
		t.Fatal("initial database work was refused")
	}
	paused := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		paused <- pauseDatabaseWork(ctx)
	}()
	select {
	case err := <-paused:
		t.Fatalf("pause returned while work was admitted: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	end()
	select {
	case err := <-paused:
		if !errors.Is(err, context.DeadlineExceeded) && err != nil {
			t.Fatalf("pause after drain: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pause did not finish after admitted work drained")
	}
	resumeDatabaseWork()
	after, ok := BeginDatabaseWork()
	if !ok {
		t.Fatal("database work stayed refused after resume")
	}
	after()
}

func TestPausedDatabaseRefusesWorkAndXrayRestart(t *testing.T) {
	t.Cleanup(resumeDatabaseWork)
	if err := pauseDatabaseWork(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := BeginDatabaseWork(); ok {
		t.Fatal("database work was admitted while restore drain was active")
	}
	if err := (&XrayService{}).RestartXray(false); !errors.Is(err, ErrDatabaseRestoring) {
		t.Fatalf("RestartXray during restore = %v, want ErrDatabaseRestoring", err)
	}
}
