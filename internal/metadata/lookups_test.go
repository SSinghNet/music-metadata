package metadata

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestLookupStopsWhenItsLastCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var group lookups
		stopped := make(chan time.Duration, 1)
		start := time.Now()
		fetch := func(ctx context.Context) (int, error) {
			<-ctx.Done()
			stopped <- time.Since(start)
			return 0, ctx.Err()
		}
		for _, patience := range []time.Duration{time.Second, 3 * time.Second} {
			go func() {
				ctx, cancel := context.WithTimeout(t.Context(), patience)
				defer cancel()
				share(ctx, &group, "key", fetch)
			}()
		}
		if at := <-stopped; at != 3*time.Second {
			t.Errorf("lookup stopped after %v", at)
		}
		synctest.Wait()
		value, err := share(t.Context(), &group, "key", func(context.Context) (int, error) { return 1, nil })
		if value != 1 || err != nil {
			t.Errorf("next caller got %d, %v", value, err)
		}
	})
}

func TestCallerThatJoinedLateDoesNotInheritTheEarlierDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var group lookups
		fetches := 0
		fetch := func(ctx context.Context) (int, error) {
			fetches++
			if fetches > 1 {
				return fetches, nil
			}
			<-ctx.Done()
			return 0, ctx.Err()
		}
		first := make(chan error, 1)
		go func() { _, err := share(t.Context(), &group, "key", fetch); first <- err }()
		time.Sleep(lookupTimeout - time.Second)
		value, err := share(t.Context(), &group, "key", fetch)
		if value != 2 || err != nil {
			t.Errorf("late caller got %d, %v", value, err)
		}
		if err := <-first; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("first caller got %v", err)
		}
	})
}
