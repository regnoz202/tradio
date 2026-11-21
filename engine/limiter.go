package engine

import (
	"context"
	"fmt"
	"sync"

	"golang.org/x/time/rate"

	"github.com/regnoz202/tradio/engine/clock"
)

const limiterBurst = 256 * 1024

type Limiter struct {
	mu      sync.Mutex
	limiter *rate.Limiter
	clock   clock.Clock
}

func NewLimiter(c clock.Clock, bytesPerSecond int64) *Limiter {
	l := &Limiter{clock: c, limiter: rate.NewLimiter(rate.Inf, limiterBurst)}
	l.SetRate(bytesPerSecond)
	return l
}

func (l *Limiter) SetRate(bytesPerSecond int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock.Now()
	if bytesPerSecond <= 0 {
		l.limiter.SetLimitAt(now, rate.Inf)
		return
	}
	l.limiter.SetLimitAt(now, rate.Limit(bytesPerSecond))
}

func (l *Limiter) Unlimited() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.limiter.Limit() == rate.Inf
}

func (l *Limiter) Wait(ctx context.Context, n int) error {
	for n > 0 {
		chunk := min(n, limiterBurst)
		if err := l.waitChunk(ctx, chunk); err != nil {
			return err
		}
		n -= chunk
	}
	return nil
}

func (l *Limiter) waitChunk(ctx context.Context, n int) error {
	l.mu.Lock()
	now := l.clock.Now()
	reservation := l.limiter.ReserveN(now, n)
	l.mu.Unlock()
	if !reservation.OK() {
		return fmt.Errorf("limiter cannot grant %d bytes", n)
	}
	delay := reservation.DelayFrom(now)
	if delay <= 0 {
		return nil
	}
	timer := l.clock.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C():
		return nil
	case <-ctx.Done():
		l.mu.Lock()
		reservation.CancelAt(l.clock.Now())
		l.mu.Unlock()
		return ctx.Err()
	}
}
