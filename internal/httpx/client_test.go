package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestRetriesBusyServerThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != DefaultUserAgent {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"ok":true}`))
	})
	var out struct{ OK bool }
	err := New(Options{Attempts: 3, Backoff: time.Millisecond}).Get(context.Background(), url, &out)
	if err != nil || !out.OK || calls.Load() != 3 {
		t.Fatalf("err=%v ok=%v calls=%d", err, out.OK, calls.Load())
	}
}

func TestDoesNotRetryPermanentFailures(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"not found":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) },
		"bad request": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) },
		"bad JSON":    func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"a" 1}`)) },
		"wrong shape": func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`[]`)) },
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			url := serve(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); h(w, r) })
			err := New(Options{Attempts: 3, Backoff: time.Millisecond}).Get(context.Background(), url, &struct{}{})
			if err == nil || calls.Load() != 1 {
				t.Fatalf("err=%v calls=%d", err, calls.Load())
			}
			if IsRejected(err) == (name == "not found") {
				t.Fatalf("rejected = %v for %v", IsRejected(err), err)
			}
			if errors.Is(err, ErrNotFound) != (name == "not found") {
				t.Fatalf("unexpected error %v", err)
			}
		})
	}
}

func TestRetriesInterruptedAnswers(t *testing.T) {
	for name, interrupt := range map[string]http.HandlerFunc{
		"maintenance page": func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("<!DOCTYPE html>")) },
		"cut off":          func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"a":`)) },
		"dropped connection": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			w.Write([]byte(`{"a":`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			url := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) < 3 {
					interrupt(w, r)
					return
				}
				w.Write([]byte(`{}`))
			})
			client := New(Options{Attempts: 2, Backoff: time.Millisecond})
			if err := client.Get(t.Context(), url, &struct{}{}); err == nil || IsRejected(err) {
				t.Fatalf("err = %v", err)
			}
			if err := client.Get(t.Context(), url, &struct{}{}); err != nil {
				t.Fatalf("after recovery: %v", err)
			}
		})
	}
}

func TestSpacesRequests(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	c := New(Options{Interval: 50 * time.Millisecond})
	start := time.Now()
	for range 3 {
		if err := c.Get(context.Background(), url, &struct{}{}); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 95*time.Millisecond {
		t.Fatalf("three requests took %v", elapsed)
	}
}

func TestLimiterBeyondDeadlineIsDeadlineExceeded(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	c := New(Options{Interval: time.Minute})
	if err := c.Get(context.Background(), url, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Get(ctx, url, &struct{}{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestPausesWhenRateHeadersAreExhausted(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset-In", "60")
		w.Write([]byte(`{}`))
	})
	c := New(Options{FollowRateHeaders: true})
	if err := c.Get(context.Background(), url, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Get(ctx, url, &struct{}{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func TestRetryAfterReplacesExponentialBackoff(t *testing.T) {
	c := New(Options{Backoff: 100 * time.Millisecond})
	busy := &StatusError{Code: 503, RetryAfter: time.Second}
	if d := c.retryDelay(9, busy); d < time.Second || d > 1100*time.Millisecond {
		t.Fatalf("with Retry-After: %v", d)
	}
	if d := c.retryDelay(3, &StatusError{Code: 503}); d < 400*time.Millisecond || d > 500*time.Millisecond {
		t.Fatalf("without Retry-After: %v", d)
	}
	if d := c.retryDelay(9, &StatusError{Code: 503}); d != maxRetryDelay {
		t.Fatalf("cap: %v", d)
	}
}

func TestDoesNotRetryAnAnswerOverTheLimit(t *testing.T) {
	var calls atomic.Int32
	body := []byte(`{"a":"` + strings.Repeat("a", maxResponseBytes) + `"}`)
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.Write(body) })
	err := New(Options{Attempts: 3, Backoff: time.Millisecond}).Get(t.Context(), url, &struct{}{})
	if !IsRejected(err) || calls.Load() != 1 {
		t.Fatalf("err = %v after %d requests", err, calls.Load())
	}
}
