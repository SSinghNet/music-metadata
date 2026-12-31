package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultUserAgent = "music-metadata/0.1 ( https://github.com/SSinghNet/music-metadata )"
	maxResponseBytes = 16 << 20
	maxRetryDelay    = 10 * time.Second
	longestPause     = time.Hour
)

var (
	ErrNotFound = errors.New("not found")
	errTooLarge = errors.New("the answer is too large")
)

type StatusError struct {
	Host       string
	Code       int
	RetryAfter time.Duration
}

func (e *StatusError) Error() string { return fmt.Sprintf("%s returned status %d", e.Host, e.Code) }

type Options struct {
	UserAgent         string
	Interval          time.Duration
	Timeout           time.Duration
	Attempts          int
	Backoff           time.Duration
	FollowRateHeaders bool
	Renewal           time.Duration
}

type Client struct {
	http  *http.Client
	opts  Options
	turns turns
	tally tally
}

func New(opts Options) *Client {
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	opts.Attempts = max(opts.Attempts, 1)
	return &Client{
		http:  &http.Client{Timeout: opts.Timeout},
		opts:  opts,
		turns: newTurns(opts.Interval, opts.Renewal),
	}
}

func (c *Client) Get(ctx context.Context, url string, out any) error {
	return c.do(ctx, http.MethodGet, url, nil, out)
}

func (c *Client) Post(ctx context.Context, url string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, url, body, out)
}

func (c *Client) do(ctx context.Context, method, url string, body []byte, out any) error {
	var err error
	for attempt := range c.opts.Attempts {
		var delay time.Duration
		if attempt > 0 {
			delay = c.retryDelay(attempt, err)
		}
		if waitErr := c.turns.wait(ctx, delay); waitErr != nil {
			return errors.Join(waitErr, err)
		}
		err = c.once(ctx, method, url, body, out)
		if err == nil || ctx.Err() != nil || !retryable(err) {
			return err
		}
	}
	return err
}

type decodeError struct{ err error }

func (e *decodeError) Error() string { return "decode response: " + e.err.Error() }
func (e *decodeError) Unwrap() error { return e.err }

func (c *Client) once(ctx context.Context, method, url string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.opts.UserAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	sent := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	c.recordRateHeaders(resp.Header)
	refused := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable
	c.turns.answered(sent, refused)
	c.tally.count(req.URL.Host, refused, resp.Header.Get("X-RateLimit-Zone"))

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		wait := retryAfter(resp.Header.Get("Retry-After"))
		if wait > maxRetryDelay {
			c.turns.pause(wait)
		}
		return &StatusError{Host: req.URL.Host, Code: resp.StatusCode, RetryAfter: wait}
	}
	limited := &io.LimitedReader{R: resp.Body, N: maxResponseBytes}
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		if limited.N <= 0 {
			return &decodeError{errTooLarge}
		}
		if isPage := strings.Contains(resp.Header.Get("Content-Type"), "html"); isPage || !isBadJSON(err) {
			return fmt.Errorf("read response from %s: %w", req.URL.Host, err)
		}
		return &decodeError{err}
	}
	return nil
}

func (c *Client) recordRateHeaders(h http.Header) {
	if !c.opts.FollowRateHeaders || h.Get("X-RateLimit-Remaining") != "0" {
		return
	}
	seconds, err := strconv.Atoi(h.Get("X-RateLimit-Reset-In"))
	if err != nil {
		return
	}
	c.turns.pause(pauseOf(seconds))
}

func retryAfter(value string) time.Duration {
	if at, err := http.ParseTime(value); err == nil {
		return min(max(time.Until(at), 0), longestPause)
	}
	seconds, _ := strconv.Atoi(value)
	return pauseOf(seconds)
}

func pauseOf(seconds int) time.Duration {
	return time.Duration(min(max(seconds, 0), int(longestPause/time.Second))) * time.Second
}

func (c *Client) retryDelay(attempt int, err error) time.Duration {
	if status, ok := errors.AsType[*StatusError](err); ok && status.RetryAfter > 0 {
		return status.RetryAfter
	}
	delay := c.opts.Backoff << (attempt - 1)
	delay += time.Duration(rand.Int64N(int64(c.opts.Backoff)/2 + 1))
	return min(delay, maxRetryDelay)
}

func isBadJSON(err error) bool {
	_, badSyntax := errors.AsType[*json.SyntaxError](err)
	_, badType := errors.AsType[*json.UnmarshalTypeError](err)
	return badSyntax || badType
}

func IsRejected(err error) bool {
	if _, badBody := errors.AsType[*decodeError](err); badBody {
		return true
	}
	status, ok := errors.AsType[*StatusError](err)
	if !ok || status.Code < 400 || status.Code >= 500 {
		return false
	}
	return !slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests}, status.Code)
}

func retryable(err error) bool {
	if errors.Is(err, ErrNotFound) {
		return false
	}
	if status, ok := errors.AsType[*StatusError](err); ok {
		return status.Code == http.StatusTooManyRequests || status.Code >= 500
	}
	_, badBody := errors.AsType[*decodeError](err)
	return !badBody
}

func sleepUnlessWoken(ctx context.Context, d time.Duration, wake <-chan struct{}) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-wake:
		return nil
	case <-timer.C:
		return nil
	}
}
