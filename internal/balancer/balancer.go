// Package balancer chooses the backend for each request.
package balancer

import (
	"fmt"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

type LoadBalancer interface {
	// Next returns a healthy backend that is not in exclude, or nil if there is none.
	Next(exclude map[*pool.Backend]bool) *pool.Backend
}

func New(strategy string, p *pool.ServerPool) (LoadBalancer, error) {
	switch strategy {
	case "round-robin":
		return NewRoundRobin(p), nil
	case "least-conn":
		return NewLeastConn(p), nil
	default:
		return nil, fmt.Errorf("unknown strategy: %q", strategy)
	}
}
