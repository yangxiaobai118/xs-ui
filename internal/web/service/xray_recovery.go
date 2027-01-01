package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/mattn/go-sqlite3"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

var (
	errXrayRecoveryStale         = errors.New("Xray recovery skipped because the desired configuration could have changed")
	errXrayRecoveryDBUnavailable = errors.New("Xray recovery is waiting for database access")
)

const xrayRecoveryPendingReason = "candidate failed to start; Xray recovery is waiting for database access"

type xrayRecoveryCandidate struct {
	config     *xray.Config
	generation uint64
}

func (s *XrayService) attemptXrayRecovery(candidate *xrayRecoveryCandidate, event *xray.LifecycleEvent) (*xray.Process, error) {
	recovered, err := s.restoreAdditiveXrayConfig(candidate)
	switch {
	case recovered != nil:
		if event != nil {
			event.NewPID, _ = recovered.LifecycleState()
			event.Event, event.Reason = "restored", "candidate_start_failed"
		}
		xrayState.protectRecoveredCore(candidate.generation)
		s.SetToNeedReconcile()
		xrayState.setMismatchCause("candidate failed to start; previous authorized inbounds were restored")
	case retryableXrayRecoveryDBError(err):
		err = errors.Join(errXrayRecoveryDBUnavailable, err)
		xrayState.setPendingRecovery(candidate)
		xrayState.setMismatchCause(xrayRecoveryPendingReason)
		if event != nil {
			event.Event, event.Reason = "recovery_deferred", "database_unavailable"
		}
	default:
		xrayState.setPendingRecovery(nil)
	}
	return recovered, err
}

// restoreAdditiveXrayConfig only restores handlers still authorized by desired state.
func (s *XrayService) restoreAdditiveXrayConfig(candidate *xrayRecoveryCandidate) (*xray.Process, error) {
	if candidate == nil || candidate.config == nil {
		return nil, nil
	}
	end, allowed := BeginDatabaseWork()
	if !allowed {
		return nil, ErrDatabaseRestoring
	}
	defer end()
	if candidate.generation != database.ConnectionGeneration() {
		return nil, nil
	}

	prior := candidate.config
	desired, err := s.GetEffectiveXrayConfig()
	if err != nil {
		return nil, err
	}
	retained := retainsPriorXrayConfig(desired, prior)
	panelOpenVPN.Release(desired.OpenVPN)
	if !retained {
		return nil, nil
	}
	if err := xray.PreflightConfig(prior); err != nil {
		return nil, fmt.Errorf("Xray refused the recovery config: %w", err)
	}

	restored := xray.NewProcess(prior)
	stillAuthorized := func() error {
		desired, configErr := s.GetEffectiveXrayConfig()
		if configErr != nil {
			return configErr
		}
		defer panelOpenVPN.Release(desired.OpenVPN)
		if !retainsPriorXrayConfig(desired, prior) {
			return errXrayRecoveryStale
		}
		return nil
	}
	fence := func(launch func() error) error {
		if databaseRestoring() || candidate.generation != database.ConnectionGeneration() {
			return errXrayRecoveryStale
		}
		if err := stillAuthorized(); err != nil {
			return err
		}
		return launch()
	}
	postVerify := func() error {
		if databaseRestoring() || candidate.generation != database.ConnectionGeneration() {
			return errXrayRecoveryStale
		}
		return stillAuthorized()
	}
	if _, err := s.startAndVerifyCandidate(restored, true, fence, postVerify); err != nil {
		return nil, fmt.Errorf("restore Xray: %w", err)
	}
	panelOpenVPN.Apply(prior.OpenVPN)
	return restored, nil
}

func retainsPriorXrayConfig(desired, prior *xray.Config) bool {
	if desired == nil || prior == nil || len(desired.InboundConfigs) <= len(prior.InboundConfigs) {
		return false
	}
	tags := make(map[string]struct{}, len(prior.InboundConfigs))
	for _, ib := range prior.InboundConfigs {
		tags[ib.Tag] = struct{}{}
	}
	retained := *desired
	retained.InboundConfigs = make([]xray.InboundConfig, 0, len(prior.InboundConfigs))
	for _, ib := range desired.InboundConfigs {
		if _, ok := tags[ib.Tag]; ok {
			retained.InboundConfigs = append(retained.InboundConfigs, ib)
		}
	}
	return retained.Equals(prior)
}

func retryableXrayRecoveryDBError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrDatabaseRestoring) ||
		errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	if op, ok := errors.AsType[*net.OpError](err); ok && op != nil {
		return true
	}
	if sqliteErr, ok := errors.AsType[sqlite3.Error](err); ok {
		return sqliteErr.Code == sqlite3.ErrBusy || sqliteErr.Code == sqlite3.ErrLocked || sqliteErr.Code == sqlite3.ErrInterrupt
	}
	if pgErr, ok := errors.AsType[interface {
		error
		SQLState() string
	}](err); ok {
		code := pgErr.SQLState()
		switch code {
		case "40001", "40P01", "55P03", "57014", "57P01", "57P02", "57P03", "53300":
			return true
		}
		return strings.HasPrefix(code, "08")
	}
	return false
}
