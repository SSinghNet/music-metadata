package httpx

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"
)

const (
	untilWoken         = time.Duration(math.MaxInt64)
	refusalsInARow     = 2
	shiftAfterRefusals = 0.236
	answersBeforeProbe = 5
	stepToStart        = 100 * time.Millisecond
	timerError         = 50 * time.Millisecond
	timeForAnAnswer    = 150 * time.Millisecond
)

type turns struct {
	interval time.Duration
	renewal  time.Duration

	mu          sync.Mutex
	next        time.Time
	pausedUntil time.Time
	interactive []*waiter
	background  []*waiter
	retrying    []*waiter
	refusals    int
	answers     int
	lastGood    time.Time
	busy        bool
	movedBack   bool
	atStart     bool
}

func newTurns(interval, renewal time.Duration) turns {
	if renewal <= interval+timeForAnAnswer {
		renewal = 0
	}
	return turns{interval: interval, renewal: renewal}
}

type waiter struct {
	deadline time.Time
	due      time.Time
	wake     chan struct{}
}

func (w *waiter) expiresBefore(at time.Time) bool {
	return !w.deadline.IsZero() && w.deadline.Before(at)
}

func (t *turns) wait(ctx context.Context, delay time.Duration) error {
	w := &waiter{wake: make(chan struct{}, 1), due: time.Now().Add(delay)}
	w.deadline, _ = ctx.Deadline()
	if w.expiresBefore(w.due) {
		return fmt.Errorf("%w: no retry before the deadline", context.DeadlineExceeded)
	}
	defer t.leave(w)
	if delay > 0 && !IsBackground(ctx) {
		t.announceRetry(w)
	}
	if err := sleepUnlessWoken(ctx, delay, nil); err != nil {
		return err
	}
	t.join(w, IsBackground(ctx))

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

func (t *turns) announceRetry(w *waiter) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.retrying = append(t.retrying, w)
	slices.SortStableFunc(t.retrying, func(a, b *waiter) int { return a.due.Compare(b.due) })
}

func (t *turns) join(w *waiter, background bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.retrying = slices.DeleteFunc(t.retrying, func(other *waiter) bool { return other == w })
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
	t.retrying = slices.DeleteFunc(t.retrying, isLeaving)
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
	turn := t.whenLikelyAnswered(latest(now, t.next, t.pausedUntil))
	for _, ahead := range t.interactive {
		if ahead == w {
			return turn
		}
		if !ahead.expiresBefore(turn) {
			turn = turn.Add(t.interval)
		}
	}
	for _, retry := range t.retrying {
		if retry.due.Before(turn.Add(t.interval)) {
			turn = latest(turn, retry.due).Add(t.interval)
		}
	}
	for _, ahead := range t.background {
		if ahead == w {
			return turn
		}
		if !ahead.expiresBefore(turn) {
			turn = turn.Add(t.interval)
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
	t.pausedUntil = latest(t.pausedUntil, time.Now().Add(d))
	t.wakeFirst()
}

func (t *turns) answered(sent time.Time, refused bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if refused {
		t.refused(sent)
		return
	}
	t.refusals = 0
	t.answers++
	if t.busy && t.missesRenewalIfRefused(sent) {
		t.busy, t.atStart = false, false
	}
	if t.busy && t.sinceRenewal(sent) < timerError {
		t.movedBack = false
	}
	if !t.busy {
		t.lastGood = sent
	}
}

func (t *turns) refused(sent time.Time) {
	t.refusals++
	t.answers = 0
	shift := time.Duration(shiftAfterRefusals * float64(t.interval))
	knowsRenewal := t.renewal > 0 && !t.lastGood.IsZero()
	switch {
	case knowsRenewal && t.refusals < refusalsInARow:
		t.moveTowardsStart(sent)
		t.busy = true
	case knowsRenewal && t.refusals == refusalsInARow:
		t.lastGood = t.lastGood.Add(-shift)
	case t.refusals >= refusalsInARow:
		t.lastGood, t.busy, t.atStart = time.Time{}, false, false
		t.next = t.next.Add(shift)
	}
}

func (t *turns) moveTowardsStart(sent time.Time) {
	atFullSpeed := !t.busy || t.missesRenewalIfRefused(sent)
	switch {
	case atFullSpeed && !t.atStart:
		t.lastGood = t.lastGood.Add(-stepToStart)
		t.movedBack = true
	case !atFullSpeed && t.movedBack && t.sinceRenewal(sent) < timerError:
		t.lastGood = t.lastGood.Add(stepToStart)
		t.movedBack, t.atStart = false, true
	}
}

func (t *turns) whenLikelyAnswered(turn time.Time) time.Time {
	if !t.busy || t.answers >= answersBeforeProbe || !t.missesRenewalIfRefused(turn) {
		return turn
	}
	return turn.Add(t.renewal - t.sinceRenewal(turn))
}

func (t *turns) missesRenewalIfRefused(sent time.Time) bool {
	return t.sinceRenewal(sent) > t.renewal-t.interval-timeForAnAnswer
}

func (t *turns) sinceRenewal(at time.Time) time.Duration {
	since := at.Sub(t.lastGood) % t.renewal
	if since < 0 {
		since += t.renewal
	}
	return since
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
