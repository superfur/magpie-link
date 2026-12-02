package main

import (
	"context"
	"errors"
	"os"
	"sync"
)

// connection owns the retry loop independently of the local panel and listeners.
type connection struct {
	mu     sync.Mutex
	ctx    context.Context
	t      *tunnel
	marker string
	run    func(context.Context) error
	cancel context.CancelFunc
	done   chan struct{}
}

func (c *connection) start() {
	ctx, cancel := context.WithCancel(c.ctx)
	c.cancel = cancel
	done := make(chan struct{})
	c.done = done
	c.t.enter(phaseConnecting, nil)
	go func() {
		defer close(done)
		if err := c.run(ctx); err != nil && ctx.Err() == nil {
			c.t.enter(phaseStopped, func(s *tunnelState) { s.LastError = err.Error() })
			c.t.logf("%v", err)
		}
	}()
}
func (c *connection) stop() {
	if c.cancel != nil {
		c.cancel()
		<-c.done
		c.cancel = nil
	}
}
func (c *connection) offline() {
	c.t.enter(phaseDisconnected, func(s *tunnelState) { s.LastError = "" })
}
func (c *connection) restore() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := os.Stat(c.marker)
	switch {
	case err == nil:
		c.offline()
	case errors.Is(err, os.ErrNotExist):
		c.start()
	default:
		return err
	}
	return nil
}
func (c *connection) set(online bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if online {
		if err := os.Remove(c.marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		c.stop()
		select {
		case <-c.t.kick:
		default:
		}
		c.start()
	} else {
		if err := os.WriteFile(c.marker, nil, 0600); err != nil {
			return err
		}
		c.stop()
		c.offline()
	}
	return nil
}
