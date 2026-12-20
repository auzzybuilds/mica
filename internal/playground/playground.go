// Package playground serves the embedded browser playground and its bounded
// code execution API.
package playground

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/verkstaddev/mica/internal/engine"
	"github.com/verkstaddev/mica/internal/vm"
)

//go:embed web
var webFS embed.FS

// Execution limits for the public playground endpoint.
const (
	MaxBodyBytes  = 64 << 10
	MaxCodeBytes  = 32 << 10
	RunMaxSteps   = 2_000_000
	RunMaxDepth   = 256
	RunMaxOutput  = 64 << 10
	RunTimeout    = 2 * time.Second
	MaxConcurrent = 16
)

// RunRequest is the JSON body accepted by POST /api/run.
type RunRequest struct {
	Code string `json:"code"`
}

// RunResponse is the JSON body returned by POST /api/run.
type RunResponse struct {
	OK         bool    `json:"ok"`
	Output     string  `json:"output"`
	Error      string  `json:"error,omitempty"`
	Steps      int     `json:"steps"`
	DurationMS float64 `json:"duration_ms"`
}

var staticContentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".svg":  "image/svg+xml",
	".png":  "image/png",
}

type server struct {
	sem chan struct{}
}

// NewHandler returns the HTTP handler for the playground UI and API.
func NewHandler() http.Handler {
	s := &server{sem: make(chan struct{}, MaxConcurrent)}
	mux := http.NewServeMux()
	assets, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, RunResponse{OK: false, Error: "method not allowed"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSON(w, http.StatusMethodNotAllowed, RunResponse{OK: false, Error: "method not allowed; use POST /api/run"})
			return
		}
		s.handleRun(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		if strings.Contains(name, "..") || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(assets, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		contentType := staticContentTypes[filepath.Ext(name)]
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(data)
	})
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *server) handleRun(w http.ResponseWriter, r *http.Request) {
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		writeJSON(w, http.StatusServiceUnavailable, RunResponse{OK: false, Error: "server is busy, try again"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var req RunRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, RunResponse{OK: false, Error: "request body too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, RunResponse{OK: false, Error: "invalid JSON request body"})
		return
	}
	if len(req.Code) > MaxCodeBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, RunResponse{OK: false, Error: "source code is too large (32 KiB maximum)"})
		return
	}

	start := time.Now()
	type outcome struct {
		resp RunResponse
	}
	done := make(chan outcome, 1)
	go func() {
		var out bytes.Buffer
		v := vm.New(vm.Options{
			Out:       &out,
			MaxSteps:  RunMaxSteps,
			MaxDepth:  RunMaxDepth,
			MaxOutput: RunMaxOutput,
		})
		_, err := engine.RunCode(v, req.Code)
		resp := RunResponse{
			OK:         err == nil,
			Output:     out.String(),
			Steps:      v.Steps,
			DurationMS: float64(time.Since(start).Microseconds()) / 1000.0,
		}
		if err != nil {
			resp.Error = strings.TrimSpace(err.Error())
		}
		done <- outcome{resp: resp}
	}()

	select {
	case res := <-done:
		writeJSON(w, http.StatusOK, res.resp)
	case <-time.After(RunTimeout):
		writeJSON(w, http.StatusOK, RunResponse{
			OK:         false,
			Error:      "execution timed out after " + RunTimeout.String(),
			DurationMS: float64(RunTimeout.Microseconds()) / 1000.0,
		})
	case <-r.Context().Done():
		writeJSON(w, http.StatusRequestTimeout, RunResponse{OK: false, Error: "request cancelled"})
	}
}
