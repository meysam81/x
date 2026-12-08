// Package storetest is a conformance suite for altcha.ReplayStore
// implementations, plus an in-memory reference store.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/meysam81/x/altcha"
)

// Failure is one check a store did not pass.
type Failure struct {
	Check string
	Err   error
}

const (
	checkFirstUse    = "first use is fresh"
	checkReplay      = "replay is not fresh"
	checkIndependent = "signatures are independent"
	checkExpiry      = "expiry does not change the answer"
	checkConcurrent  = "concurrent spends have one winner"
)

// CheckNames lists the checks Check runs, in order.
var CheckNames = []string{checkFirstUse, checkReplay, checkIndependent, checkExpiry, checkConcurrent}

const goroutines = 32

type checkFunc func(ctx context.Context, s altcha.ReplayStore) error

// Check runs every check against stores from newStore (a fresh empty store per
// check) and returns the failures; empty means the store conforms.
func Check(newStore func() altcha.ReplayStore) []Failure {
	checks := map[string]checkFunc{
		checkFirstUse:    firstUse,
		checkReplay:      replay,
		checkIndependent: independent,
		checkExpiry:      expiry,
		checkConcurrent:  concurrent,
	}
	ctx := context.Background()
	var failures []Failure
	for _, name := range CheckNames {
		if err := checks[name](ctx, newStore()); err != nil {
			failures = append(failures, Failure{Check: name, Err: err})
		}
	}
	return failures
}

// Run reports every failure of Check through t.Errorf.
func Run(t *testing.T, newStore func() altcha.ReplayStore) {
	t.Helper()
	for _, f := range Check(newStore) {
		t.Errorf("%s: %v", f.Check, f.Err)
	}
}

func mark(ctx context.Context, s altcha.ReplayStore, sig string, exp time.Time, want bool) error {
	fresh, err := s.MarkUsed(ctx, sig, exp)
	if err != nil {
		return fmt.Errorf("MarkUsed(%q): %w", sig, err)
	}
	if fresh != want {
		return fmt.Errorf("MarkUsed(%q) fresh = %t, want %t", sig, fresh, want)
	}
	return nil
}

func joinErrs(errs ...error) error { return errors.Join(errs...) }

func firstUse(ctx context.Context, s altcha.ReplayStore) error {
	now := time.Now()
	return joinErrs(
		mark(ctx, s, "a", now.Add(time.Hour), true),
		mark(ctx, s, "expired", now.Add(-time.Minute), true),
	)
}

func replay(ctx context.Context, s altcha.ReplayStore) error {
	exp := time.Now().Add(time.Hour)
	return joinErrs(
		mark(ctx, s, "a", exp, true),
		mark(ctx, s, "a", exp, false),
		mark(ctx, s, "b", exp, true),
		mark(ctx, s, "a", exp, false),
	)
}

func independent(ctx context.Context, s altcha.ReplayStore) error {
	exp := time.Now().Add(time.Hour)
	return joinErrs(
		mark(ctx, s, "a", exp, true),
		mark(ctx, s, "b", exp, true),
	)
}

func expiry(ctx context.Context, s altcha.ReplayStore) error {
	now := time.Now()
	return joinErrs(
		mark(ctx, s, "a", now.Add(time.Hour), true),
		mark(ctx, s, "a", now.Add(2*time.Hour), false),
		mark(ctx, s, "a", now.Add(30*time.Minute), false),
	)
}

func concurrent(ctx context.Context, s altcha.ReplayStore) error {
	exp := time.Now().Add(time.Hour)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners int
		errs    []error
		start   = make(chan struct{})
	)
	for range goroutines {
		wg.Go(func() {
			<-start
			fresh, err := s.MarkUsed(ctx, "race", exp)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
			}
			if fresh {
				winners++
			}
		})
	}
	close(start)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("MarkUsed errored: %w", err)
	}
	if winners != 1 {
		return fmt.Errorf("%d of %d concurrent calls were fresh, want exactly 1", winners, goroutines)
	}
	return nil
}
