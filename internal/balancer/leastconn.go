package balancer

import "github.com/msfayoub/Reverse-Proxy/internal/pool"

// LeastConn picks the healthy backend with the fewest open requests.
type LeastConn struct {
	pool *pool.ServerPool
}

func NewLeastConn(p *pool.ServerPool) *LeastConn { return &LeastConn{pool: p} }

func (b *LeastConn) Next(exclude map[*pool.Backend]bool) *pool.Backend {
	var best *pool.Backend
	for _, s := range b.pool.Snapshot() {
		if s.IsAlive() && !exclude[s] && (best == nil || s.Conns() < best.Conns()) {
			best = s
		}
	}
	return best
}
