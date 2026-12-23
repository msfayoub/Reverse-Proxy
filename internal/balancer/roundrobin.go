package balancer

import (
	"sync/atomic"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

// RoundRobin hands out healthy backends in turn.
type RoundRobin struct {
	pool *pool.ServerPool
	next atomic.Uint64
}

func NewRoundRobin(p *pool.ServerPool) *RoundRobin { return &RoundRobin{pool: p} }

func (b *RoundRobin) Next(exclude map[*pool.Backend]bool) *pool.Backend {
	// Filter first and count afterwards. Skipping dead backends while counting would send
	// the share of a dead backend entirely to its successor.
	var healthy []*pool.Backend
	for _, s := range b.pool.Snapshot() {
		if s.IsAlive() && !exclude[s] {
			healthy = append(healthy, s)
		}
	}
	if len(healthy) == 0 {
		return nil
	}
	return healthy[(b.next.Add(1)-1)%uint64(len(healthy))]
}
