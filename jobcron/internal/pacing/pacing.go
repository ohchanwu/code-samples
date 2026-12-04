package pacing

import (
	"context"
	"sync"
	"time"
)

type Pacer struct {
	spacing   time.Duration
	mu        sync.Mutex
	lastStart time.Time
	// Private controlled-time seam, fixed before any callers start.
	now  func() time.Time
	wait func(context.Context, time.Duration) error
}

func New(spacing time.Duration) *Pacer {
	return &Pacer{spacing: spacing, now: time.Now, wait: waitTimer}
}

// Snapshot is a read-only observation, not a reservation.
type Snapshot struct {
	Spacing   time.Duration
	LastStart time.Time
	NextStart time.Time
}

func (p *Pacer) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := Snapshot{Spacing: p.spacing, LastStart: p.lastStart}
	if !p.lastStart.IsZero() {
		s.NextStart = p.lastStart.Add(max(p.spacing, 0))
	}
	return s
}

// WaitAdmit checks a bounded internal admission gate after waiting, before
// recording a start. The gate runs under the admission mutex and must not block,
// reenter the pacer, call transport or notify subscribers. It is not a timing
// hook. Refused admissions do not consume a start; responses never hold the lock.
func (p *Pacer) WaitAdmit(ctx context.Context, check func() error) error {
	return p.waitAdmit(ctx, check)
}

func (p *Pacer) Wait(ctx context.Context) error {
	return p.waitAdmit(ctx, nil)
}

func (p *Pacer) waitAdmit(ctx context.Context, check func() error) error {
	for {
		p.mu.Lock()
		if err := ctx.Err(); err != nil {
			p.mu.Unlock()
			return err
		}
		// Preserve the usable, unpaced zero value as well as New's test seam.
		if p.now == nil {
			p.now = time.Now
		}
		if p.wait == nil {
			p.wait = waitTimer
		}
		now := p.now()
		// Deadline timer callbacks can race an admission timer at the boundary.
		if deadline, ok := ctx.Deadline(); ok && !now.Before(deadline) {
			p.mu.Unlock()
			return context.DeadlineExceeded
		}
		wait := p.spacing - now.Sub(p.lastStart)
		if p.spacing <= 0 || p.lastStart.IsZero() || wait <= 0 {
			if check != nil {
				if err := check(); err != nil {
					p.mu.Unlock()
					return err
				}
			}
			// The bounded gate can still cross a cancellation/deadline boundary.
			// Record its actual completion, not the earlier method-entry time.
			if err := ctx.Err(); err != nil {
				p.mu.Unlock()
				return err
			}
			now = p.now()
			if deadline, ok := ctx.Deadline(); ok && !now.Before(deadline) {
				p.mu.Unlock()
				return context.DeadlineExceeded
			}
			p.lastStart = now
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		if err := p.wait(ctx, wait); err != nil {
			return err
		}
		// Recheck after waking: overdue reservations must not become a burst.
	}
}

func waitTimer(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
