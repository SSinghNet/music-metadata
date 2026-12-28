package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type sentRequest struct {
	name string
	at   time.Duration
}

type upstream struct {
	start time.Time
	mu    sync.Mutex
	sent  []sentRequest
	reply func(name string, nth int) (code int, header http.Header)
}

func (u *upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	name := strings.TrimPrefix(r.URL.Path, "/")
	u.sent = append(u.sent, sentRequest{name, time.Since(u.start)})
	code, header := http.StatusOK, http.Header{}
	if u.reply != nil {
		nth := 0
		for _, s := range u.sent {
			if s.name == name {
				nth++
			}
		}
		code, header = u.reply(name, nth)
	}
	return &http.Response{StatusCode: code, Header: header, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
}

func (u *upstream) names() []string {
	var names []string
	for _, s := range u.sent {
		names = append(names, s.name)
	}
	return names
}

func connect(u *upstream, opts Options) *Client {
	u.start = time.Now()
	c := New(opts)
	c.http.Transport = u
	return c
}

func call(ctx context.Context, c *Client, name string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- c.Get(ctx, "http://upstream/"+name, &struct{}{}) }()
	synctest.Wait()
	return done
}

func expectOrder(t *testing.T, u *upstream, want ...string) {
	t.Helper()
	if got := u.names(); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func expectSpacing(t *testing.T, u *upstream, interval time.Duration) {
	t.Helper()
	for i := 1; i < len(u.sent); i++ {
		if gap := u.sent[i].at - u.sent[i-1].at; gap < interval {
			t.Errorf("%v followed %v after %v", u.sent[i], u.sent[i-1], gap)
		}
	}
}

func expectAllSucceed(t *testing.T, calls ...<-chan error) {
	t.Helper()
	for i, done := range calls {
		if err := <-done; err != nil {
			t.Errorf("call %d: %v", i, err)
		}
	}
}

func TestInteractiveCallsGoFirstAndEachClassIsFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		background := WithBackground(t.Context())
		expectAllSucceed(t,
			call(background, c, "running"),
			call(background, c, "b1"),
			call(background, c, "b2"),
			call(t.Context(), c, "i1"),
			call(background, c, "b3"),
			call(t.Context(), c, "i2"),
			call(t.Context(), c, "i3"),
		)
		expectOrder(t, u, "running", "i1", "i2", "i3", "b1", "b2", "b3")
		expectSpacing(t, u, time.Second)
		if last := u.sent[6].at; last != 6*time.Second {
			t.Errorf("seven calls took %v", last)
		}
	})
}

func TestInteractiveCallOvertakesWhileFirstBackgroundCallWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		background := WithBackground(t.Context())
		first, second := call(background, c, "b1"), call(background, c, "b2")
		time.Sleep(900 * time.Millisecond)
		third := call(t.Context(), c, "i1")
		expectAllSucceed(t, first, second, third)
		expectOrder(t, u, "b1", "i1", "b2")
		expectSpacing(t, u, time.Second)
	})
}

func TestIdleClientSendsBackgroundCallImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		expectAllSucceed(t, call(WithBackground(t.Context()), c, "b1"))
		time.Sleep(5 * time.Second)
		expectAllSucceed(t, call(WithBackground(t.Context()), c, "b2"), call(WithBackground(t.Context()), c, "b3"))
		if u.sent[0].at != 0 || u.sent[1].at != 5*time.Second || u.sent[2].at != 6*time.Second {
			t.Errorf("sent = %v", u.sent)
		}
	})
}

func TestCancelledOrExpiredWaitersLoseNoTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		background := WithBackground(t.Context())
		cancelled, cancel := context.WithCancel(t.Context())
		expiring, stop := context.WithTimeout(background, 2500*time.Millisecond)
		defer stop()

		running := call(background, c, "running")
		first := call(cancelled, c, "cancelled first")
		behind := call(cancelled, c, "cancelled behind")
		overtaken := call(expiring, c, "overtaken")
		last := call(background, c, "b1")
		i1, i2 := call(t.Context(), c, "i1"), call(t.Context(), c, "i2")
		time.Sleep(999 * time.Millisecond)
		cancel()
		for _, done := range []<-chan error{first, behind} {
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("cancelled err = %v", err)
			}
		}
		if err := <-overtaken; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("overtaken err = %v", err)
		}
		expectAllSucceed(t, running, i1, i2, last)
		expectOrder(t, u, "running", "i1", "i2", "b1")
		if at := u.sent[3].at; at != 3*time.Second {
			t.Errorf("a turn was lost: last call sent at %v", at)
		}
	})
}

func TestCancellingAtTheMomentOfATurnLosesNoTurns(t *testing.T) {
	for range 200 {
		synctest.Test(t, func(t *testing.T) {
			u := &upstream{}
			c := connect(u, Options{Interval: time.Second})
			running := call(t.Context(), c, "running")
			racing, cancel := context.WithCancel(t.Context())
			raced := call(racing, c, "racing")
			next := call(t.Context(), c, "next")
			time.AfterFunc(time.Second, cancel)
			<-raced
			expectAllSucceed(t, running, next)
			if at, want := u.sent[len(u.sent)-1].at, time.Duration(len(u.sent)-1)*time.Second; at != want {
				t.Fatalf("sent = %v", u.sent)
			}
			expectSpacing(t, u, time.Second)
		})
	}
}

func TestCallThatCannotMakeItsDeadlineFailsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		short, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer cancel()
		running, waiting := call(t.Context(), c, "running"), call(t.Context(), c, "waiting")
		hopeless := call(short, c, "hopeless")
		if err := <-hopeless; !errors.Is(err, context.DeadlineExceeded) || time.Since(u.start) != 0 {
			t.Errorf("err = %v after %v", err, time.Since(u.start))
		}
		expectAllSucceed(t, running, waiting)
		expectOrder(t, u, "running", "waiting")
	})
}

func TestInteractiveDeadlineIgnoresWaitingBackgroundCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		background := WithBackground(t.Context())
		var calls []<-chan error
		for i := range 5 {
			calls = append(calls, call(background, c, fmt.Sprint("b", i)))
		}
		short, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer cancel()
		expectAllSucceed(t, append(calls, call(short, c, "i1"))...)
		expectOrder(t, u, "b0", "i1", "b1", "b2", "b3", "b4")
	})
}

func TestDeadlineEstimateSkipsWaitersThatWillExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{}
		c := connect(u, Options{Interval: time.Second})
		background := WithBackground(t.Context())
		expiring, stop := context.WithTimeout(background, 1500*time.Millisecond)
		defer stop()
		short, cancel := context.WithTimeout(background, 2500*time.Millisecond)
		defer cancel()
		running := call(background, c, "running")
		expired := call(expiring, c, "expired")
		interactive := call(t.Context(), c, "i1")
		reachable := call(short, c, "reachable")
		expectAllSucceed(t, running, interactive, reachable)
		if err := <-expired; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("expired err = %v", err)
		}
		expectOrder(t, u, "running", "i1", "reachable")
	})
}

func TestRetriesQueueAgainAndBackgroundCallsYieldToInteractiveOnes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{reply: func(name string, nth int) (int, http.Header) {
			if nth == 1 && (name == "i1" || name == "b1") {
				return http.StatusServiceUnavailable, http.Header{"Retry-After": {"2"}}
			}
			return http.StatusOK, http.Header{}
		}}
		c := connect(u, Options{Interval: 1500 * time.Millisecond, Attempts: 3})
		background := WithBackground(t.Context())
		calls := []<-chan error{call(background, c, "b1"), call(t.Context(), c, "i1")}
		for _, name := range []string{"b2", "b3", "b4"} {
			calls = append(calls, call(background, c, name))
		}
		expectAllSucceed(t, calls...)
		expectOrder(t, u, "b1", "i1", "i1", "b2", "b3", "b4", "b1")
		expectSpacing(t, u, 1500*time.Millisecond)
		if last := u.sent[len(u.sent)-1].at; last != 9500*time.Millisecond {
			t.Errorf("a turn was lost: last call sent at %v", last)
		}
	})
}

func TestPauseKeepsPriorityAndSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := &upstream{reply: func(name string, _ int) (int, http.Header) {
			if name == "exhausting" {
				return http.StatusOK, http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset-In": {"10"}}
			}
			return http.StatusOK, http.Header{}
		}}
		c := connect(u, Options{Interval: time.Second, FollowRateHeaders: true})
		background := WithBackground(t.Context())
		expectAllSucceed(t,
			call(background, c, "exhausting"),
			call(background, c, "b1"),
			call(t.Context(), c, "i1"),
		)
		expectOrder(t, u, "exhausting", "i1", "b1")
		if u.sent[1].at != 10*time.Second || u.sent[2].at != 11*time.Second {
			t.Errorf("sent = %v", u.sent)
		}
	})
}
