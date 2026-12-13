// Package server serves local specifications with optimistic concurrency and CSRF protection.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/render"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Server struct {
	plan        string
	plans       []render.Plan
	path        string
	registry    model.Registry
	host, token string
	mu          sync.Mutex
}

func New(path string, r model.Registry, host string) (*Server, error) {
	if _, e := spec.Load(path); e != nil {
		return nil, e
	}
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return nil, e
	}
	return &Server{path: path, registry: r, host: host, token: hex.EncodeToString(b)}, nil
}
func revision(d spec.Document) string {
	b, _ := spec.Bytes(d)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, e string) {
	send(w, status, map[string]string{"error": e})
}
func (s *Server) state(ctx context.Context, d spec.Document) render.State {
	return render.State{Plan: s.plan, Plans: s.plans, Models: s.registry.List(), Spec: d, Analysis: analysis.Run(ctx, d, s.registry), Issues: analysis.Validate(d, true, s.registry), Live: true, Token: s.token, Revision: revision(d)}
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Host != s.host {
		fail(w, 403, "unrecognized Host; use the printed local URL")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/", "/api/spec":
			s.mu.Lock()
			d, e := spec.Load(s.path)
			s.mu.Unlock()
			if e != nil {
				fail(w, 500, e.Error())
				return
			}
			st := s.state(ctx, d)
			if r.URL.Path == "/api/spec" {
				send(w, 200, st)
				return
			}
			var b bytes.Buffer
			if e = render.HTML(&b, st); e != nil {
				fail(w, 500, e.Error())
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(b.Bytes())
		case "/api/models":
			send(w, 200, s.registry.List())
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method not allowed")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-DTP-Token")), []byte(s.token)) != 1 || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		fail(w, 403, "invalid request token or cross-site request")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.host {
		fail(w, 403, "unexpected origin")
		return
	}
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		fail(w, 415, "application/json required")
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if e != nil {
		fail(w, 413, "request exceeds limit")
		return
	}
	envelope, e := spec.Parse(body)
	if e != nil {
		fail(w, 400, e.Error())
		return
	}
	switch r.URL.Path {
	case "/api/spec", "/api/analyze":
		d := spec.Document(spec.Map(envelope["spec"]))
		if d == nil {
			fail(w, 400, "spec object required")
			return
		}
		issues := analysis.Validate(d, true, s.registry)
		if spec.HasErrors(issues) {
			send(w, 422, map[string]any{"error": "specification validation failed", "issues": issues})
			return
		}
		if r.URL.Path == "/api/spec" {
			s.mu.Lock()
			defer s.mu.Unlock()
			current, e := spec.Load(s.path)
			if e != nil {
				fail(w, 500, e.Error())
				return
			}
			if spec.Str(envelope["revision"]) != revision(current) {
				fail(w, 409, "file changed since loading; reload and merge your edits")
				return
			}
			if e = spec.Save(s.path, d); e != nil {
				fail(w, 500, e.Error())
				return
			}
		}
		send(w, 200, s.state(ctx, d))
	case "/api/predict":
		m, e := s.registry.Get(spec.Str(envelope["model"]))
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		result := m.Predict(ctx, spec.Obj(envelope, "parameters"))
		if result.Error != "" {
			send(w, 422, result)
			return
		}
		send(w, 200, result)
	default:
		http.NotFound(w, r)
	}
}
func (s *Server) String() string { return fmt.Sprintf("DTP specification %s", s.path) }
