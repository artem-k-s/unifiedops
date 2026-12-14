package audit

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
)

func TestCorrelation(t *testing.T) {
	external := "11111111-1111-4111-8111-111111111111"
	parent := context.WithValue(context.Background(), "correlation_id", external)
	for _, ctx := range []context.Context{nil, parent, context.WithValue(parent, correlationKey{}, "bad")} {
		if _, ok := CorrelationID(ctx); ok {
			t.Fatal("trusted missing or invalid ID")
		}
	}
	if _, err := NewCorrelation(nil); err == nil {
		t.Fatal("nil parent")
	}
	ctx, err := NewCorrelation(parent)
	if err != nil {
		t.Fatal(err)
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	id, ok := CorrelationID(child)
	if !ok || id == external {
		t.Fatal("propagation")
	}
	next, err := NewCorrelation(child)
	if err != nil {
		t.Fatal(err)
	}
	if other, _ := CorrelationID(next); other == id {
		t.Fatal("reused parent ID")
	}
	if original, _ := CorrelationID(ctx); original != id {
		t.Fatal("mutated parent")
	}
	if id, err := generateID(iotest.ErrReader(errors.New("canary"))); err == nil || id != "" || strings.Contains(err.Error(), "canary") {
		t.Fatal("unsafe entropy failure")
	}
}

func TestConcurrentRequests(t *testing.T) {
	parent := context.Background()
	ids := make(chan string, 128)
	var wg sync.WaitGroup
	for range cap(ids) {
		wg.Go(func() {
			ctx, err := NewCorrelation(parent)
			if err != nil {
				t.Error(err)
				return
			}
			id, ok := CorrelationID(ctx)
			if !ok {
				t.Error("missing ID")
			}
			ids <- id
		})
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatal("duplicate")
		}
		seen[id] = true
	}
}
