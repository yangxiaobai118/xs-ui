package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
)

func TestNodeAccountingCommitClassification(t *testing.T) {
	conflict := &pgconn.PgError{Code: "40001"}
	for _, tc := range []struct {
		name      string
		err       error
		wantRetry bool
	}{
		{"explicit rejection", conflict, true},
		{"wrapped rejection", fmt.Errorf("unknown commit outcome: %w", conflict), false},
		{"lost acknowledgement", io.ErrUnexpectedEOF, false},
		{"deadlock", &pgconn.PgError{Code: "40P01"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := nodeAccountingCommitError(database.DialectPostgres, tc.err)
			var retry *nodeAccountingConflict
			if errors.As(got, &retry) != tc.wantRetry || !errors.Is(got, tc.err) {
				t.Fatalf("commit result %v, retry=%t", got, retry != nil)
			}
		})
	}
}

func TestNodeAccountingAttemptsStopAtLimit(t *testing.T) {
	attempts := 0
	conflict := &pgconn.PgError{Code: "40001"}
	err := runNodeAccountingAttempts(context.Background(), func() error {
		attempts++
		return conflict
	})
	if attempts != nodeAccountingAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, nodeAccountingAttempts)
	}
	if !errors.Is(err, conflict) {
		t.Fatalf("final error = %v, want the last serialization failure", err)
	}
}
