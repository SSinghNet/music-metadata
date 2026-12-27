package httpx

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"
)

const untilWoken = time.Duration(math.MaxInt64)

type turns struct {
	interval time.Duration

	mu          sync.Mutex
	next        time.Time
	pausedUntil time.Time
	interactive []*waiter
	background  []*waiter
}

type waiter struct {
	deadline time.Time
	wake     chan struct{}
}

func (w *waiter) expiresBefore(at time.Time) bool {
	return !w.deadline.IsZero() && w.deadline.Before(at)
}

func (t *turns) wait(ctx context.Context) error {
	w := &waiter{wake: make(chan struct{}, 1)}
	w.deadline, _ = ctx.Deadline()
	t.join(w, IsBackground(ctx))
	defer t.leave(w)

	for {
		delay, taken, err := t.take(ctx, w)
		if taken || err != nil {
			return err
		}
		if err := sleepUnlessWoken(ctx, delay, w.wake); err != nil {
			return err
		}
	}
}

func (t *turns) join(w *waiter, background bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if background {
		t.background = append(t.background, w)
	} else {
		t.interactive = append(t.interactive, w)
	}
}

func (t *turns) leave(w *waiter) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.remove(w)
}

func (t *turns) remove(w *waiter) {
	isLeaving := func(other *waiter) bool { return other == w }
	t.interactive = slices.DeleteFunc(t.interactive, isLeaving)
	t.background = slices.DeleteFunc(t.background, isLeaving)
	t.wakeFirst()
}

func (t *turns) take(ctx context.Context, w *waiter) (delay time.Duration, taken bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	now := time.Now()
	turn := t.earliestTurn(w, now)
	if w.expiresBefore(turn) {
		return 0, false, fmt.Errorf("%w: no turn before the deadline", context.DeadlineExceeded)
	}
	if t.first() != w {
		return untilWoken, false, nil
	}
	if turn.After(now) {
		return turn.Sub(now), false, nil
	}
	t.next = now.Add(t.interval)
	t.remove(w)
	return 0, true, nil
}

func (t *turns) earliestTurn(w *waiter, now time.Time) time.Time {
	turn := latest(now, t.next, t.pausedUntil)
	for _, queue := range [][]*waiter{t.interactive, t.background} {
		for _, ahead := range queue {
			if ahead == w {
				return turn
			}
			if !ahead.expiresBefore(turn) {
				turn = turn.Add(t.interval)
			}
		}
	}
	return turn
}

func (t *turns) first() *waiter {
	if len(t.interactive) > 0 {
		return t.interactive[0]
	}
	if len(t.background) > 0 {
		return t.background[0]
	}
	return nil
}

func (t *turns) pause(d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pausedUntil = time.Now().Add(d)
	t.wakeFirst()
}

func (t *turns) wakeFirst() {
	w := t.first()
	if w == nil {
		return
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func latest(times ...time.Time) time.Time {
	return slices.MaxFunc(times, time.Time.Compare)
}
