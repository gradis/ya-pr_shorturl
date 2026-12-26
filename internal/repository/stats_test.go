package repository

import (
	"context"
	"errors"
	"testing"
)

// Cancel during traversal without relying on scheduling or map iteration order.
type cancelDuringScan struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *cancelDuringScan) Err() error {
	c.checks++
	if c.checks == 3 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestCountStatsStopsDuringScan(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	scan := &cancelDuringScan{Context: ctx, cancel: cancel}
	records := map[string]URLRecord{"a": {UserID: "one"}, "b": {UserID: "two"}, "c": {UserID: "one"}}
	urls, users, err := countStats(scan, records)
	if !errors.Is(err, context.Canceled) || urls != 0 || users != 0 {
		t.Fatalf("got (%d, %d, %v), want no partial counts and cancellation", urls, users, err)
	}
}
