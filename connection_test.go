package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestManualDisconnectSurvivesRestart(t *testing.T) {
	started := make(chan struct{}, 3)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	marker := filepath.Join(t.TempDir(), "config.json.disconnected")
	makeControl := func() *connection {
		return &connection{ctx: ctx, t: newTunnel(), marker: marker, run: func(ctx context.Context) error { started <- struct{}{}; <-ctx.Done(); return nil }}
	}
	c := makeControl()
	if err := c.restore(); err != nil {
		t.Fatal(err)
	}
	<-started
	for i := 0; i < 2; i++ {
		if err := c.set(false); err != nil {
			t.Fatal(err)
		}
	}
	c = makeControl()
	if err := c.restore(); err != nil {
		t.Fatal(err)
	}
	if c.t.snapshot().Phase != phaseDisconnected || c.t.client(time.Second) != nil {
		t.Fatal("did not stay disconnected")
	}
	select {
	case <-started:
		t.Fatal("unexpected dial")
	default:
	}
	if err := c.set(true); err != nil {
		t.Fatal(err)
	}
	<-started
	c.stop()
}
