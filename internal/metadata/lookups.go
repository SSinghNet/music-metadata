package metadata

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/SSinghNet/music-metadata/internal/httpx"
)

const lookupTimeout = 30 * time.Second

type lookups struct {
	mu      sync.Mutex
	running map[string]*lookup
}

type lookup struct {
	callers int
	cancel  context.CancelFunc
	done    chan struct{}
	value   any
	err     error
}

func share[T any](ctx context.Context, group *lookups, key string, fetch func(context.Context) (T, error)) (T, error) {
	if httpx.IsBackground(ctx) {
		key = "background/" + key
	}
	for {
		l, started := group.join(ctx, key, func(ctx context.Context) (any, error) { return fetch(ctx) })
		value, err := l.wait(ctx)
		group.leave(key, l)
		if !started && errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			continue
		}
		if err != nil {
			var zero T
			return zero, err
		}
		return value.(T), nil
	}
}

func (g *lookups) join(ctx context.Context, key string, fetch func(context.Context) (any, error)) (l *lookup, started bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l, ok := g.running[key]; ok {
		l.callers++
		return l, false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookupTimeout)
	l = &lookup{callers: 1, cancel: cancel, done: make(chan struct{})}
	if g.running == nil {
		g.running = map[string]*lookup{}
	}
	g.running[key] = l
	go func() {
		l.err = Guard(func() (err error) {
			l.value, err = fetch(ctx)
			return err
		})()
		g.forget(key, l)
		close(l.done)
	}()
	return l, true
}

func (g *lookups) leave(key string, l *lookup) {
	g.mu.Lock()
	l.callers--
	abandoned := l.callers == 0
	if abandoned && g.running[key] == l {
		delete(g.running, key)
	}
	g.mu.Unlock()
	if abandoned {
		l.cancel()
	}
}

func (g *lookups) forget(key string, l *lookup) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running[key] == l {
		delete(g.running, key)
	}
}

func (l *lookup) wait(ctx context.Context) (any, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-l.done:
		return l.value, l.err
	}
}
