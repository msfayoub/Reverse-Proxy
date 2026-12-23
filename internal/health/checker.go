// Package health checks periodically which backends respond.
package health

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

type Checker struct {
	Pool     *pool.ServerPool
	Interval time.Duration
	Client   *http.Client // its Timeout limits each check
}

// Run checks all backends at once and then every Interval, until ctx is done.
func (c *Checker) Run(ctx context.Context) {
	ticker := time.NewTicker(c.Interval)
	defer ticker.Stop()
	for {
		c.CheckAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CheckAll checks the backends in parallel, so a slow one does not delay the others.
func (c *Checker) CheckAll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, b := range c.Pool.Snapshot() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			alive := c.ping(ctx, b)
			if ctx.Err() == nil && alive != b.IsAlive() {
				b.SetAlive(alive)
				log.Printf("[health] %s alive=%t", b.URL(), alive)
			}
		}()
	}
	wg.Wait()
}

func (c *Checker) ping(ctx context.Context, b *pool.Backend) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.URL().String(), nil)
	if err != nil {
		return false
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}
