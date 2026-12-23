package pool

import (
	"net/url"
	"sync/atomic"
)

// Backend is one upstream server. Its state is read and written by request
// handlers, the health checker and the admin API at the same time, so it is
// only reachable through atomic operations.
type Backend struct {
	url   *url.URL
	alive atomic.Bool
	conns atomic.Int64
}

func NewBackend(u *url.URL, alive bool) *Backend {
	b := &Backend{url: u}
	b.alive.Store(alive)
	return b
}

func (b *Backend) URL() *url.URL   { return b.url }
func (b *Backend) IsAlive() bool   { return b.alive.Load() }
func (b *Backend) SetAlive(v bool) { b.alive.Store(v) }
func (b *Backend) Conns() int64    { return b.conns.Load() }
func (b *Backend) IncConn()        { b.conns.Add(1) }
func (b *Backend) DecConn()        { b.conns.Add(-1) }
