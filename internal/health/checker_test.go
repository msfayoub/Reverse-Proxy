package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

func TestBackendGoesDownAndComesBack(t *testing.T) {
	var broken atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if broken.Load() {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	b := pool.NewBackend(u, true)
	p := pool.NewServerPool()
	p.AddBackend(b)
	c := &Checker{Pool: p, Client: &http.Client{Timeout: time.Second}}

	for _, want := range []bool{true, false, true} {
		broken.Store(!want)
		c.CheckAll(context.Background())
		if b.IsAlive() != want {
			t.Fatalf("alive = %t, want %t", b.IsAlive(), want)
		}
	}
}

func TestSlowBackendsAreCheckedInParallel(t *testing.T) {
	p := pool.NewServerPool()
	for range 5 {
		s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		defer s.Close()
		u, _ := url.Parse(s.URL)
		p.AddBackend(pool.NewBackend(u, true))
	}
	c := &Checker{Pool: p, Client: &http.Client{Timeout: 200 * time.Millisecond}}
	start := time.Now()
	c.CheckAll(context.Background())
	if d := time.Since(start); d > 700*time.Millisecond {
		t.Errorf("took %v; five sequential checks would take 1s", d)
	}
	for _, b := range p.Snapshot() {
		if b.IsAlive() {
			t.Error("a backend that never answers is marked alive")
		}
	}
}

func TestRunStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		(&Checker{Pool: pool.NewServerPool(), Interval: time.Hour, Client: http.DefaultClient}).Run(ctx)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop")
	}
}
