package balancer

import (
	"net/url"
	"testing"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

func newPool(n int) (*pool.ServerPool, []*pool.Backend) {
	p := pool.NewServerPool()
	var bs []*pool.Backend
	for i := range n {
		b := pool.NewBackend(&url.URL{Scheme: "http", Host: string(rune('a' + i))}, true)
		p.AddBackend(b)
		bs = append(bs, b)
	}
	return p, bs
}

func count(lb LoadBalancer, n int) map[*pool.Backend]int {
	c := map[*pool.Backend]int{}
	for range n {
		c[lb.Next(nil)]++
	}
	return c
}

func TestRoundRobinIsEven(t *testing.T) {
	p, bs := newPool(4)
	lb := NewRoundRobin(p)
	for b, n := range count(lb, 400) {
		if n != 100 {
			t.Errorf("%s got %d of 400", b.URL(), n)
		}
	}
	// It must stay even when one is down: no neighbour may inherit its share.
	bs[1].SetAlive(false)
	c := count(lb, 300)
	for _, i := range []int{0, 2, 3} {
		if c[bs[i]] != 100 {
			t.Errorf("backend %d got %d of 300 with one down", i, c[bs[i]])
		}
	}
}

func TestLeastConn(t *testing.T) {
	p, bs := newPool(3)
	lb := NewLeastConn(p)
	bs[0].IncConn()
	bs[0].IncConn()
	bs[1].IncConn()
	if got := lb.Next(nil); got != bs[2] {
		t.Errorf("got %v", got.URL())
	}
	bs[2].SetAlive(false)
	if got := lb.Next(nil); got != bs[1] {
		t.Errorf("got %v, want the least loaded healthy backend", got.URL())
	}
}

func TestExcludeAndEmpty(t *testing.T) {
	for _, s := range []string{"round-robin", "least-conn"} {
		p, bs := newPool(2)
		lb, err := New(s, p)
		if err != nil {
			t.Fatal(err)
		}
		if got := lb.Next(map[*pool.Backend]bool{bs[0]: true}); got != bs[1] {
			t.Errorf("%s: excluded backend was not skipped", s)
		}
		if got := lb.Next(map[*pool.Backend]bool{bs[0]: true, bs[1]: true}); got != nil {
			t.Errorf("%s: got %v, want nil", s, got.URL())
		}
	}
	if _, err := New("random", pool.NewServerPool()); err == nil {
		t.Error("an unknown strategy was accepted")
	}
}
