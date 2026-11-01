package server

import (
	"bytes"
	"encoding/json"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) (*Server, string, spec.Document) {
	t.Helper()
	d, e := spec.Load("../../examples/create-user.json")
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "spec.json")
	if e = spec.Save(path, d); e != nil {
		t.Fatal(e)
	}
	r, e := model.Discover("")
	if e != nil {
		t.Fatal(e)
	}
	s, e := New(path, r, "127.0.0.1:8080")
	if e != nil {
		t.Fatal(e)
	}
	return s, path, d
}
func call(s *Server, method, path string, body any, token bool) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	if token {
		r.Header.Set("X-DTP-Token", s.token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestReadHandlers(t *testing.T) {
	s, _, _ := setup(t)
	for _, path := range []string{"/", "/api/spec", "/api/models"} {
		w := call(s, "GET", path, nil, false)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal("missing CSP")
		}
	}
	if w := call(s, "GET", "/missing", nil, false); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
func TestSaveAndStaleRevision(t *testing.T) {
	s, path, d := setup(t)
	rev := revision(d)
	d["name"] = "Changed in UI"
	d["extension"] = map[string]any{"keep": true}
	body := map[string]any{"spec": d, "revision": rev}
	w := call(s, "POST", "/api/spec", body, true)
	if w.Code != 200 {
		t.Fatalf("save %d %s", w.Code, w.Body)
	}
	loaded, e := spec.Load(path)
	if e != nil || loaded["name"] != "Changed in UI" || spec.Obj(loaded, "extension")["keep"] != true {
		t.Fatalf("reload: %v", e)
	}
	if w = call(s, "POST", "/api/spec", body, true); w.Code != 409 {
		t.Fatal("stale write accepted")
	}
	before, _ := os.ReadFile(path)
	d["operations"] = "invalid"
	body["revision"] = revision(loaded)
	if w = call(s, "POST", "/api/spec", body, true); w.Code != 422 {
		t.Fatal("invalid save accepted")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("invalid save changed file")
	}
}
func TestRequestProtection(t *testing.T) {
	s, _, d := setup(t)
	body := map[string]any{"spec": d, "revision": revision(d)}
	if w := call(s, "POST", "/api/spec", body, false); w.Code != 403 {
		t.Fatal("CSRF token not required")
	}
	for _, tc := range []struct{ header, value string }{{"Origin", "http://evil.example"}, {"Sec-Fetch-Site", "cross-site"}, {"Content-Type", "text/plain"}, {"Host", "evil.example"}} {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "http://127.0.0.1:8080/api/spec", bytes.NewReader(b))
		r.Header.Set("X-DTP-Token", s.token)
		r.Header.Set("Content-Type", "application/json")
		if tc.header == "Host" {
			r.Host = tc.value
		} else {
			r.Header.Set(tc.header, tc.value)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 && w.Code != 415 {
			t.Errorf("accepted %s: %d", tc.header, w.Code)
		}
	}
	if w := call(s, "PUT", "/api/spec", nil, true); w.Code != http.StatusMethodNotAllowed {
		t.Fatal("PUT accepted")
	}
}
func TestAnalyzeAndPredict(t *testing.T) {
	s, path, d := setup(t)
	before, _ := os.ReadFile(path)
	w := call(s, "POST", "/api/analyze", map[string]any{"spec": d}, true)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("analysis mutated file")
	}
	w = call(s, "POST", "/api/predict", map[string]any{"model": "first-order", "parameters": map[string]any{"n": map[string]any{"value": 10, "unit": "byte", "status": "known"}, "k": map[string]any{"value": 0.5, "unit": "ms/byte", "status": "estimated"}}}, true)
	if w.Code != 200 {
		t.Fatalf("prediction: %d %s", w.Code, w.Body)
	}
	var result model.Result
	json.Unmarshal(w.Body.Bytes(), &result)
	if result.Value == nil || *result.Value != 5 {
		t.Fatal("wrong prediction")
	}
	w = call(s, "POST", "/api/predict", map[string]any{"model": "unregistered"}, true)
	if w.Code != 400 {
		t.Fatal("unknown model accepted")
	}
}
