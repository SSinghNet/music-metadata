package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

const (
	budgetPeriod = 2 * time.Second
	budgetLasts  = 450 * time.Millisecond
)

func sharedBudget(refusals *int) func(string, int) (int, http.Header) {
	return func(string, int) (int, http.Header) {
		now := time.Now()
		if now.Sub(now.Truncate(budgetPeriod)) < budgetLasts {
			return http.StatusOK, http.Header{}
		}
		*refusals++
		return http.StatusServiceUnavailable, http.Header{"Retry-After": {"1"}}
	}
}

func TestBusyQueueDoesNotKeepMissingTheSharedBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(700 * time.Millisecond)
		var refusals int
		u := &upstream{reply: sharedBudget(&refusals)}
		c := connect(u, Options{Interval: time.Second, Attempts: 200})
		var calls []<-chan error
		for i := range 50 {
			calls = append(calls, call(WithBackground(t.Context()), c, fmt.Sprint(i)))
		}
		expectAllSucceed(t, calls...)
		expectSpacing(t, u, time.Second)
		if refusals > 60 {
			t.Errorf("%d of %d requests were refused", refusals, len(u.sent))
		}
	})
}

func TestInteractiveRetryIsNotKeptWaitingByBackgroundCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var refusals int
		u := &upstream{reply: sharedBudget(&refusals)}
		c := connect(u, Options{Interval: time.Second, Attempts: 200})
		background := WithBackground(t.Context())
		var calls []<-chan error
		for i := range 50 {
			calls = append(calls, call(background, c, fmt.Sprint(i)))
		}
		time.Sleep(10500 * time.Millisecond)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		expectAllSucceed(t, call(ctx, c, "interactive"))
		expectAllSucceed(t, calls...)
		expectSpacing(t, u, time.Second)
	})
}

func TestLongRetryAfterIsKeptForEveryCall(t *testing.T) {
	for name, value := range map[string]func() string{
		"seconds": func() string { return "60" },
		"date":    func() string { return time.Now().Add(time.Minute).UTC().Format(http.TimeFormat) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				u := &upstream{reply: func(name string, nth int) (int, http.Header) {
					if name == "blocked" && nth == 1 {
						return http.StatusTooManyRequests, http.Header{"Retry-After": {value()}}
					}
					return http.StatusOK, http.Header{}
				}}
				c := connect(u, Options{Interval: time.Second, Attempts: 3, Backoff: time.Second})
				expectAllSucceed(t, call(t.Context(), c, "blocked"), call(t.Context(), c, "other"))
				if u.sent[1].at < time.Minute || len(u.sent) != 3 {
					t.Errorf("sent = %v", u.sent)
				}
			})
		})
	}
}

func TestShorterPauseDoesNotReplaceALongerOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		c.turns.pause(time.Minute)
		c.turns.pause(time.Second)
		expectAllSucceed(t, call(t.Context(), c, "after both"))
		if at := u.sent[0].at; at != time.Minute {
			t.Errorf("sent after %v", at)
		}
	})
}

func TestRetryThatIsDueAfterTheDeadlineFailsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{reply: func(string, int) (int, http.Header) {
			return http.StatusServiceUnavailable, http.Header{"Retry-After": {"5"}}
		}}
		c := connect(u, Options{Attempts: 3})
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		if err := <-call(ctx, c, "busy"); !errors.Is(err, context.DeadlineExceeded) || time.Since(u.start) != 0 {
			t.Errorf("err = %v after %v", err, time.Since(u.start))
		}
	})
}
