package xray

import (
	"errors"
	"time"
)

// Done returns the channel closed after cmd.Wait reaps the child, or nil if unstarted.
func (p *process) Done() <-chan struct{} {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	done := p.done
	p.mu.RUnlock()
	return done
}

// PID returns the launched OS process ID, or 0 before start.
func (p *process) PID() int {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	pid := p.pid
	p.mu.RUnlock()
	return pid
}

// CheckStartup observes the child for a short startup window.
func (p *process) CheckStartup(window time.Duration) error {
	p.mu.RLock()
	done := p.done
	p.mu.RUnlock()
	if done == nil {
		return errors.New("Xray process did not start")
	}
	timer := time.NewTimer(window)
	defer timer.Stop()
	select {
	case <-done:
		return errors.New("Xray exited during startup")
	case <-timer.C:
		if !p.IsRunning() {
			return errors.New("Xray exited during startup")
		}
		return nil
	}
}
