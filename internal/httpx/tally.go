package httpx

import (
	"log"
	"sync"
	"time"
)

const reportEvery = 5 * time.Minute

type tally struct {
	mu       sync.Mutex
	started  bool
	requests int
	refused  int
}

func (t *tally) count(host string, refused bool, zone string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if refused && !t.started {
		t.started = true
		time.AfterFunc(reportEvery, func() { t.report(host, zone) })
	}
	if !t.started {
		return
	}
	t.requests++
	if refused {
		t.refused++
	}
}

func (t *tally) report(host, zone string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	log.Printf("%s refused %d of %d requests in %v, limit %q", host, t.refused, t.requests, reportEvery, zone)
	t.started, t.requests, t.refused = false, 0, 0
}
