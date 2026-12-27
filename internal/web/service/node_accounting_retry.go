package service

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/runtime"
)

const nodeAccountingAttempts = 3

type nodeAccountingConflict struct{ cause error }

func (e *nodeAccountingConflict) Error() string { return e.cause.Error() }
func (e *nodeAccountingConflict) Unwrap() error { return e.cause }

func isNodeSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

func nodeAccountingCommitError(dialect string, err error) error {
	// Retry only an explicit server rejection; a transport error can hide a commit.
	//nolint:errorlint // A wrapped error does not establish the COMMIT outcome.
	if pgErr, ok := err.(*pgconn.PgError); ok && dialect == database.DialectPostgres && pgErr.Code == "40001" {
		return &nodeAccountingConflict{cause: err}
	}
	return err
}

func cloneNodeAccountingInput(snap *runtime.TrafficSnapshot) *runtime.TrafficSnapshot {
	if snap == nil {
		return nil
	}
	next := *snap
	next.Inbounds = make([]*model.Inbound, len(snap.Inbounds))
	for i, inbound := range snap.Inbounds {
		if inbound != nil {
			other := *inbound
			next.Inbounds[i] = &other
		}
	}
	return &next
}

func publishNodeAccountingInput(snap, merged *runtime.TrafficSnapshot) {
	for i, inbound := range merged.Inbounds {
		if inbound == nil {
			snap.Inbounds[i] = nil
		} else {
			*snap.Inbounds[i] = *inbound
		}
	}
	merged.Inbounds = snap.Inbounds
	*snap = *merged
}

func isNodeAccountingConflict(err error) bool {
	var conflict *nodeAccountingConflict
	return errors.As(err, &conflict) || isNodeSerializationFailure(err)
}

// runNodeAccountingAttempts replays the whole attempt on explicit server rejection;
// a new attempt reads a fresh snapshot and never reuses a partial in-memory merge.
func runNodeAccountingAttempts(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 0; attempt < nodeAccountingAttempts; attempt++ {
		err = fn()
		if !isNodeAccountingConflict(err) || attempt == nodeAccountingAttempts-1 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 15 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		timer.Stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return err
}
