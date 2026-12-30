package httpx

import (
	"log"
	"maps"
	"slices"
	"sync"
	"time"
)

const reportEvery = 5 * time.Minute

type tally struct {
	mu    sync.Mutex
	hosts map[string]*hostTally
}

type hostTally struct {
	requests int
	refused  map[string]int
}

func (t *tally) count(host string, refused bool, limit string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	counted := t.hosts[host]
	if counted == nil {
		if !refused {
			return
		}
		if t.hosts == nil {
			t.hosts = map[string]*hostTally{}
		}
		counted = &hostTally{refused: map[string]int{}}
		t.hosts[host] = counted
		time.AfterFunc(reportEvery, func() { t.report(host) })
	}
	counted.requests++
	if refused {
		counted.refused[limit]++
	}
}

func (t *tally) report(host string) {
	t.mu.Lock()
	counted := t.hosts[host]
	delete(t.hosts, host)
	t.mu.Unlock()
	for _, limit := range slices.Sorted(maps.Keys(counted.refused)) {
		log.Printf("%s refused %d of %d requests in %v, limit %q", host, counted.refused[limit], counted.requests, reportEvery, limit)
	}
}
