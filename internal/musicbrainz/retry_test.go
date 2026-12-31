package musicbrainz

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type busyMusicBrainz struct {
	refusals int
	sent     []time.Time
}

func (b *busyMusicBrainz) RoundTrip(r *http.Request) (*http.Response, error) {
	b.sent = append(b.sent, time.Now())
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"count":1,"artists":[]}`)), Request: r}
	if len(b.sent) <= b.refusals {
		resp.StatusCode = 503
		resp.Header.Set("Retry-After", "1")
	}
	return resp, nil
}

func searchBusyMusicBrainz(t *testing.T, busy *busyMusicBrainz) error {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = busy
	defer func() { http.DefaultTransport = original }()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	_, err := New(DefaultBaseURL, "").SearchArtists(ctx, "radiohead", 25, 0)
	return err
}

func TestSearchOutlastsFifteenRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		busy := &busyMusicBrainz{refusals: 15}
		if err := searchBusyMusicBrainz(t, busy); err != nil || len(busy.sent) != 16 {
			t.Fatalf("err = %v after %d requests", err, len(busy.sent))
		}
	})
}

func TestSearchOfAnUnavailableMusicBrainzStopsAtTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		busy := &busyMusicBrainz{refusals: 1000}
		if err := searchBusyMusicBrainz(t, busy); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
		if elapsed := time.Since(start); elapsed > 30*time.Second {
			t.Errorf("gave up after %v", elapsed)
		}
		for i := 1; i < len(busy.sent); i++ {
			if gap := busy.sent[i].Sub(busy.sent[i-1]); gap < time.Second {
				t.Errorf("request %d came %v after the previous one", i, gap)
			}
		}
	})
}
