package singleflight

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrGoexit = errors.New("singleflight: runtime.Goexit")

type call struct {
	done chan struct{}
	val  any
	err  error
}

type Group struct {
	calls map[string]*call
	mu    sync.Mutex
}

func (c *call) wait(ctx context.Context) (any, error) {
	select {
	case <-c.done:
		return c.val, c.err

	case <-ctx.Done():
		select {
		case <-c.done:
			return c.val, c.err
		default:
			return nil, ctx.Err()
		}
	}
}

func (g *Group) Get(
	ctx context.Context,
	key string,
	fn func(context.Context) (any, error),
) (value any, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	g.mu.Lock()

	if g.calls == nil {
		g.calls = make(map[string]*call)
	}

	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		return c.wait(ctx)
	}

	c := &call{
		done: make(chan struct{}),
	}

	g.calls[key] = c
	g.mu.Unlock()

	completed := false

	defer func() {
		if r := recover(); r != nil {
			value = nil
			err = fmt.Errorf("singleflight: panic: %v", r)
		} else if !completed {
			value = nil
			err = ErrGoexit
		}

		c.val = value
		c.err = err

		g.mu.Lock()
		delete(g.calls, key)
		close(c.done)
		g.mu.Unlock()
	}()

	value, err = fn(ctx)
	completed = true

	return value, err
}
