package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/render"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
)

// Directory snapshots the allowed filenames at startup. A request only selects
// a preconfigured server, never a filesystem path supplied by the browser.
func Directory(dir string, registry model.Registry, host string) (http.Handler, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	servers := map[string]*Server{}
	var plans []render.Plan
	for _, file := range files {
		name := file.Name()
		if !file.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		path := filepath.Join(dir, name)
		d, err := spec.Load(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, issue := range analysis.Validate(d, true, registry) {
			if issue.Severity == "error" {
				return nil, fmt.Errorf("%s: %s: %s", name, issue.Path, issue.Message)
			}
		}
		s, err := New(path, registry, host)
		if err != nil {
			return nil, err
		}
		s.plan = name
		servers[name] = s
		plans = append(plans, render.Plan{File: name, Migration: spec.Str(d["kind"]) == "migration"})
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("no JSON plans in %s", dir)
	}
	for _, s := range servers {
		s.plans = plans
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("plan")
		if name == "" && r.Method == http.MethodGet {
			name = plans[0].File
		}
		s := servers[name]
		if s == nil {
			http.NotFound(w, r)
			return
		}
		s.ServeHTTP(w, r)
	}), nil
}
