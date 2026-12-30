package httpx

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func budget(lasts time.Duration, answered *int) func(string, int) (int, http.Header) {
	return func(string, int) (int, http.Header) {
		now := time.Now()
		time.Sleep(130 * time.Millisecond)
		if now.Sub(now.Truncate(budgetPeriod)) < lasts {
			*answered++
			return http.StatusOK, http.Header{}
		}
		return http.StatusServiceUnavailable, http.Header{"Retry-After": {"1"}, "X-Ratelimit-Zone": {"global"}}
	}
}

func importOneByOne(t *testing.T, renewal, lasts, lasting time.Duration) (answered int, u *upstream) {
	t.Helper()
	u = &upstream{reply: budget(lasts, &answered)}
	c := connect(u, Options{Interval: time.Second, Attempts: 1000, Renewal: renewal})
	background := WithBackground(t.Context())
	for i := 0; time.Since(u.start) < lasting; i++ {
		time.Sleep(time.Duration(i%4) * 170 * time.Millisecond)
		if err := c.Get(background, "http://upstream/"+fmt.Sprint(i), &struct{}{}); err != nil {
			t.Fatal(err)
		}
	}
	return answered, u
}

func TestImportGetsAnAnswerFromAlmostEveryRenewalOfABusyUpstream(t *testing.T) {
	for _, lasts := range []time.Duration{300 * time.Millisecond, 450 * time.Millisecond, 800 * time.Millisecond} {
		t.Run(lasts.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				answered, u := importOneByOne(t, budgetPeriod, lasts, 10*time.Minute)
				renewals := int(10 * time.Minute / budgetPeriod)
				if answered < renewals*8/10 {
					t.Errorf("%d answers in %d renewals", answered, renewals)
				}
				if refused := len(u.sent) - answered; refused > answered/4 {
					t.Errorf("%d of %d requests were refused", refused, len(u.sent))
				}
				expectSpacing(t, u, time.Second)
			})
		})
	}
}

func TestRequestsGoBackToFullSpeedWhenTheUpstreamIsNoLongerBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		busy := time.Now().Add(time.Minute)
		var answered int
		whileBusy := budget(450*time.Millisecond, &answered)
		u := &upstream{reply: func(name string, nth int) (int, http.Header) {
			if time.Now().Before(busy) {
				return whileBusy(name, nth)
			}
			return http.StatusOK, http.Header{}
		}}
		c := connect(u, Options{Interval: time.Second, Attempts: 1000, Renewal: budgetPeriod})
		for i := range 200 {
			expectAllSucceed(t, call(t.Context(), c, fmt.Sprint(i)))
		}
		for i, last := range u.sent[len(u.sent)-100:] {
			if i > 0 && last.at-u.sent[len(u.sent)-100+i-1].at != time.Second {
				t.Fatalf("still slow: %v", u.sent[len(u.sent)-100+i-1:len(u.sent)-100+i+1])
			}
		}
	})
}

func TestTheRenewalIsFoundAgainAfterItMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var answered int
		moved := time.Now().Add(5 * time.Minute)
		u := &upstream{reply: func(string, int) (int, http.Header) {
			now := time.Now()
			time.Sleep(130 * time.Millisecond)
			if now.After(moved) {
				now = now.Add(900 * time.Millisecond)
			}
			if now.Sub(now.Truncate(budgetPeriod)) < budgetLasts {
				answered++
				return http.StatusOK, http.Header{}
			}
			return http.StatusServiceUnavailable, http.Header{"Retry-After": {"1"}}
		}}
		c := connect(u, Options{Interval: time.Second, Attempts: 1000, Renewal: budgetPeriod})
		for i := range 300 {
			expectAllSucceed(t, call(t.Context(), c, fmt.Sprint(i)))
		}
		if refused := len(u.sent) - answered; refused > 60 {
			t.Errorf("%d of %d requests were refused", refused, len(u.sent))
		}
		expectSpacing(t, u, time.Second)
	})
}

func TestRefusalsAreLoggedOnceForAWholePeriod(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	synctest.Test(t, func(t *testing.T) {
		importOneByOne(t, budgetPeriod, 450*time.Millisecond, reportEvery-time.Second)
		time.Sleep(2 * time.Second)
		synctest.Wait()
	})
	if lines := strings.Count(logged.String(), "\n"); lines != 1 || !strings.Contains(logged.String(), "upstream refused ") || !strings.Contains(logged.String(), `"global"`) {
		t.Errorf("logged %q", logged.String())
	}
}

func TestNothingIsLoggedWithoutRefusals(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	synctest.Test(t, func(t *testing.T) {
		importOneByOne(t, budgetPeriod, budgetPeriod, 2*reportEvery)
	})
	if logged.Len() > 0 {
		t.Errorf("logged %q", logged.String())
	}
}
