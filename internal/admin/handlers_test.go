package admin

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

func TestAPI(t *testing.T) {
	h := (&Handler{Pool: pool.NewServerPool()}).Routes()
	for _, step := range []struct {
		method, target, body string
		want                 int
	}{
		{"POST", "/backends", `{"url":"http://localhost:9001"}`, 201},
		{"POST", "/backends", `{"url":"http://localhost:9001"}`, 409},
		{"POST", "/backends", `{"url":"localhost:9001"}`, 400},
		{"POST", "/backends", `{"url":"ftp://localhost"}`, 400},
		{"POST", "/backends", `not json`, 400},
		{"GET", "/backends", "", 405},
		{"GET", "/status", "", 200},
		{"DELETE", "/backends?url=http://localhost:9999", "", 404},
		{"DELETE", "/backends", "", 400},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(step.method, step.target, strings.NewReader(step.body)))
		if rec.Code != step.want {
			t.Errorf("%s %s %s: got %d, want %d", step.method, step.target, step.body, rec.Code, step.want)
		}
	}

	status := func() (s StatusResponse) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/status", nil))
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := status(); s.TotalBackends != 1 || s.ActiveBackends != 1 || s.Backends[0].URL != "http://localhost:9001" {
		t.Errorf("unexpected status: %+v", s)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("DELETE", "/backends?url=http://localhost:9001", nil))
	if s := status(); rec.Code != 204 || s.TotalBackends != 0 || s.Backends == nil {
		t.Errorf("after delete: code %d, status %+v", rec.Code, s)
	}
}
