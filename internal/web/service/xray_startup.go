package service

import (
	"context"
	"errors"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

const xrayStartupWindow = 250 * time.Millisecond

// startAndVerifyCandidate keeps an unready child off the published slot and reaps it on failure.
func (s *XrayService) startAndVerifyCandidate(
	candidate *xray.Process,
	strictOwnership bool,
	fence func(func() error) error,
	postVerify func() error,
) (unverifiedReason string, err error) {
	ctx, finish := xrayState.beginStartupContext(context.Background())
	defer finish()
	wrapped := func(launch func() error) error {
		run := func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return launch()
		}
		if fence != nil {
			return fence(run)
		}
		return run()
	}
	err = candidate.StartFenced(wrapped)
	if err == nil {
		_, unverifiedReason, err = s.verifyXrayStartup(ctx, candidate, strictOwnership)
	}
	if err == nil && postVerify != nil {
		err = postVerify()
	}
	if err == nil {
		xrayState.replace(candidate)
		if unverifiedReason != "" {
			xrayState.setOwnershipCause(unverifiedReason)
		}
		return unverifiedReason, nil
	}
	if candidate.IsRunning() {
		if stopErr := candidate.Stop(); stopErr != nil {
			err = errors.Join(err, stopErr)
		}
	}
	return "", err
}
