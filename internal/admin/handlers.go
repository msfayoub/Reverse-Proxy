// Package admin is the HTTP API for inspecting and changing the pool at run time.
package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/msfayoub/Reverse-Proxy/internal/pool"
)

type BackendStatus struct {
	URL                string `json:"url"`
	Alive              bool   `json:"alive"`
	CurrentConnections int64  `json:"current_connections"`
}

type StatusResponse struct {
	TotalBackends  int             `json:"total_backends"`
	ActiveBackends int             `json:"active_backends"`
	Backends       []BackendStatus `json:"backends"`
}

type Handler struct {
	Pool *pool.ServerPool
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", h.status)
	mux.HandleFunc("POST /backends", h.add)
	mux.HandleFunc("DELETE /backends", h.remove)
	return mux
}

func (h *Handler) status(w http.ResponseWriter, _ *http.Request) {
	resp := StatusResponse{Backends: []BackendStatus{}}
	for _, b := range h.Pool.Snapshot() {
		s := BackendStatus{b.URL().String(), b.IsAlive(), b.Conns()}
		resp.TotalBackends++
		if s.Alive {
			resp.ActiveBackends++
		}
		resp.Backends = append(resp.Backends, s)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	u, err := ParseURL(req.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.Pool.AddBackend(pool.NewBackend(u, true)) {
		writeError(w, http.StatusConflict, "backend exists already")
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	u, err := ParseURL(r.URL.Query().Get("url"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.Pool.RemoveBackend(u) {
		writeError(w, http.StatusNotFound, "backend not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ParseURL accepts absolute http and https URLs.
func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("url must look like http://host:port")
	}
	return u, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
