// Package pool holds the set of backends and their state.
package pool

import (
	"net/url"
	"sync"
)

// ServerPool is a set of backends, unique by URL. It is safe for concurrent use.
type ServerPool struct {
	mu       sync.RWMutex
	backends []*Backend
}

func NewServerPool() *ServerPool { return &ServerPool{} }

// AddBackend returns false if a backend with the same URL exists already.
func (p *ServerPool) AddBackend(b *Backend) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.find(b.URL()) >= 0 {
		return false
	}
	p.backends = append(p.backends, b)
	return true
}

func (p *ServerPool) RemoveBackend(target *url.URL) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := p.find(target)
	if i < 0 {
		return false
	}
	p.backends = append(p.backends[:i], p.backends[i+1:]...)
	return true
}

// Snapshot returns a copy of the list, so callers can iterate over it while
// backends are added or removed.
func (p *ServerPool) Snapshot() []*Backend {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]*Backend(nil), p.backends...)
}

func (p *ServerPool) find(target *url.URL) int {
	for i, b := range p.backends {
		if b.URL().String() == target.String() {
			return i
		}
	}
	return -1
}
