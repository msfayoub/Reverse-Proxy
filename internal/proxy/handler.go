// Package proxy forwards client requests to a backend.
package proxy

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"syscall"
	"time"

	"github.com/msfayoub/Reverse-Proxy/internal/balancer"
	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

type Handler struct {
	LB        balancer.LoadBalancer
	Transport http.RoundTripper
	Timeout   time.Duration // for the whole request, including retries; 0 means none
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, h.Timeout)
		defer cancel()
	}
	r = r.WithContext(ctx) // also a copy, so the caller's request is not modified
	if r.Body != nil {
		// Forwarding closes the body even if nothing was sent. Keep it open for a retry; the
		// server closes it after the handler returns.
		r.Body = io.NopCloser(r.Body)
	}
	tried := map[*pool.Backend]bool{}
	for {
		b := h.LB.Next(tried)
		if b == nil {
			http.Error(w, "no healthy backend", http.StatusServiceUnavailable)
			return
		}
		tried[b] = true
		if h.forward(w, r, b) {
			return
		}
		log.Printf("[proxy] backend down, trying another: %s", b.URL())
		b.SetAlive(false)
	}
}

// forward returns false if the backend refused the connection. Nothing has been written to
// w in that case.
func (h *Handler) forward(w http.ResponseWriter, r *http.Request, b *pool.Backend) bool {
	// The request counts as open until its body has been copied, not just until the headers
	// arrive. Otherwise slow downloads would be invisible to least-connections.
	b.IncConn()
	defer b.DecConn()

	refused := false
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(b.URL())
			pr.SetXForwarded()
		},
		Transport: h.Transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			switch {
			case errors.Is(err, syscall.ECONNREFUSED):
				refused = true
			case errors.Is(err, context.Canceled):
				// The client left; there is nobody to answer.
			case isTimeout(err):
				http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
			default:
				log.Printf("[proxy] %s: %v", b.URL(), err)
				http.Error(w, "bad gateway", http.StatusBadGateway)
			}
		},
	}
	rp.ServeHTTP(w, r)
	return !refused
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &t) && t.Timeout())
}
