package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/msfayoub/Reverse-Proxy/internal/balancer"
	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

func backendFor(t testing.TB, h http.HandlerFunc) *pool.Backend {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	return pool.NewBackend(u, true)
}

// deadBackend points to a port on which nothing listens.
func deadBackend() *pool.Backend {
	s := httptest.NewServer(nil)
	s.Close()
	u, _ := url.Parse(s.URL)
	return pool.NewBackend(u, true)
}

func proxyFor(t testing.TB, strategy string, timeout time.Duration, backends ...*pool.Backend) *httptest.Server {
	p := pool.NewServerPool()
	for _, b := range backends {
		p.AddBackend(b)
	}
	lb, err := balancer.New(strategy, p)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(&Handler{LB: lb, Transport: &http.Transport{MaxIdleConnsPerHost: 64}, Timeout: timeout})
	t.Cleanup(s.Close)
	return s
}

func echo(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("X-Got-Forwarded-For", r.Header.Get("X-Forwarded-For"))
	io.WriteString(w, r.Method+" "+r.URL.RequestURI()+" "+string(body))
}

func TestForwardsRequest(t *testing.T) {
	s := proxyFor(t, "round-robin", time.Second, backendFor(t, echo))
	resp, err := http.Post(s.URL+"/a/b?x=1", "text/plain", strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if string(got) != "POST /a/b?x=1 hello" {
		t.Errorf("got %q", got)
	}
	if resp.Header.Get("X-Got-Forwarded-For") == "" {
		t.Error("X-Forwarded-For is missing")
	}
}

func TestRetriesOnRefusedConnectionWithBody(t *testing.T) {
	dead := deadBackend()
	s := proxyFor(t, "round-robin", time.Second, dead, backendFor(t, echo))
	resp, err := http.Post(s.URL+"/", "text/plain", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(got) != "POST / payload" {
		t.Errorf("got %d %q", resp.StatusCode, got)
	}
	if dead.IsAlive() {
		t.Error("the refusing backend is still marked alive")
	}
}

func TestDoesNotRetryAfterBackendAccepted(t *testing.T) {
	var calls atomic.Int32
	abort := func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
		panic(http.ErrAbortHandler) // drops the connection without a response
	}
	s := proxyFor(t, "round-robin", time.Second, backendFor(t, abort), backendFor(t, abort))
	resp, err := http.Post(s.URL, "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway || calls.Load() != 1 {
		t.Errorf("status %d after %d calls, want 502 after 1", resp.StatusCode, calls.Load())
	}
}

func TestStatusCodes(t *testing.T) {
	slow := func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	for name, tc := range map[string]struct {
		backends []*pool.Backend
		want     int
	}{
		"no backends":   {nil, 503},
		"all refuse":    {[]*pool.Backend{deadBackend(), deadBackend()}, 503},
		"slow backend":  {[]*pool.Backend{backendFor(t, slow)}, 504},
		"backend error": {[]*pool.Backend{backendFor(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })}, 500},
	} {
		s := proxyFor(t, "round-robin", 100*time.Millisecond, tc.backends...)
		resp, err := http.Get(s.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: got %d, want %d", name, resp.StatusCode, tc.want)
		}
	}
}

// A request must stay counted while its body is still being sent.
func TestConnectionCountedUntilBodyIsSent(t *testing.T) {
	release := make(chan struct{})
	b := backendFor(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("first"))
		w.(http.Flusher).Flush()
		<-release
	})
	s := proxyFor(t, "least-conn", 5*time.Second, b)
	resp, err := http.Get(s.URL) // returns as soon as the headers arrive
	if err != nil {
		t.Fatal(err)
	}
	if b.Conns() != 1 {
		t.Errorf("open connections while streaming: %d, want 1", b.Conns())
	}
	close(release)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	waitFor(t, func() bool { return b.Conns() == 0 })
}

func TestClientCancelDoesNotMarkBackendDown(t *testing.T) {
	started := make(chan struct{})
	b := backendFor(t, func(_ http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() })
	s := proxyFor(t, "round-robin", 5*time.Second, b)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	req, _ := http.NewRequestWithContext(ctx, "GET", s.URL, nil)
	if _, err := http.DefaultClient.Do(req); err == nil {
		t.Fatal("expected a cancelled request")
	}
	waitFor(t, func() bool { return b.Conns() == 0 })
	if !b.IsAlive() {
		t.Error("the backend was marked down because a client left")
	}
}

// Run with -race: requests, health changes and pool changes at the same time.
func TestConcurrentUse(t *testing.T) {
	for _, strategy := range []string{"round-robin", "least-conn"} {
		stable, flapping, dead := backendFor(t, echo), backendFor(t, echo), deadBackend()
		p := pool.NewServerPool()
		p.AddBackend(stable)
		lb, _ := balancer.New(strategy, p)
		h := &Handler{LB: lb, Transport: &http.Transport{MaxIdleConnsPerHost: 64}, Timeout: 5 * time.Second}

		stop := make(chan struct{})
		var changes sync.WaitGroup
		changes.Add(1)
		go func() {
			defer changes.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
					p.AddBackend(flapping)
					p.AddBackend(dead)
					dead.SetAlive(true)
					flapping.SetAlive(i%2 == 0)
					p.RemoveBackend(dead.URL())
					p.RemoveBackend(flapping.URL())
				}
			}
		}()
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 100 {
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
					if rec.Code != 200 {
						t.Errorf("%s: got %d although one backend always works", strategy, rec.Code)
						return
					}
				}
			}()
		}
		wg.Wait()
		close(stop)
		changes.Wait()
		for _, b := range []*pool.Backend{stable, flapping, dead} {
			if b.Conns() != 0 {
				t.Errorf("%s: connection count leaked: %d", strategy, b.Conns())
			}
		}
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not reached in time")
}

func BenchmarkProxy(b *testing.B) {
	hello := func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "hello") }
	s := proxyFor(b, "round-robin", 5*time.Second, backendFor(b, hello), backendFor(b, hello))
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			resp, err := client.Get(s.URL)
			if err != nil {
				b.Error(err)
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	})
}
