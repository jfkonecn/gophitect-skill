package model

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func registry(t *testing.T) Registry {
	t.Helper()
	r, e := Discover("")
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func params() map[string]any {
	return map[string]any{"n": map[string]any{"value": 1024.0, "unit": "byte", "status": "known"}, "k": map[string]any{"value": 0.001, "unit": "ms/byte", "status": "estimated"}}
}
func TestDiscoveryAndMetadata(t *testing.T) {
	r := registry(t)
	m, e := r.Get("first-order")
	if e != nil || m.Version != "1.0" || m.Source == "" || len(r.List()) != 1 {
		t.Fatalf("metadata: %v", e)
	}
	if _, e = r.Get("missing"); e == nil {
		t.Fatal("unknown model accepted")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"id":"bad"}`), 0600)
	if _, e = Discover(dir); e == nil {
		t.Fatal("invalid metadata accepted")
	}
}
func TestInputs(t *testing.T) {
	m, _ := registry(t).Get("first-order")
	for _, tc := range []struct {
		name, key string
		value     any
	}{
		{"unit", "unit", "seconds"}, {"negative", "value", -1.0}, {"NaN", "value", math.NaN()}, {"infinity", "value", math.Inf(1)}, {"text", "value", "10"}, {"bad status", "status", "measured"}, {"unknown with value", "status", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := params()
			p["n"].(map[string]any)[tc.key] = tc.value
			if _, _, _, e := m.Inputs(p); e == nil {
				t.Fatal("bad input accepted")
			}
		})
	}
	p := params()
	delete(p, "k")
	r := m.Predict(context.Background(), p)
	if r.Value != nil || len(r.Missing) != 1 {
		t.Fatal("missing coefficient got prediction")
	}
	p = params()
	p["n"].(map[string]any)["value"] = 70000.0
	_, _, w, e := m.Inputs(p)
	if e != nil || !strings.Contains(strings.Join(w, " "), "extrapolation") {
		t.Fatal("extrapolation not flagged")
	}
}
func TestLuaExecution(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded workers require Linux")
	}
	m, _ := registry(t).Get("first-order")
	r := m.Predict(context.Background(), params())
	if r.Error != "" || r.Value == nil || *r.Value != 1.024 {
		t.Fatalf("prediction: %+v", r)
	}
	if r.ValidationStatus != "illustrative" || len(r.Warnings) == 0 {
		t.Fatal("missing uncertainty")
	}
}
func TestInvalidAndNonterminatingLua(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded workers require Linux")
	}
	scripts := []string{
		`this isn't lua`, `function predict(x) return "oops" end`, `function predict(x) return 0/0 end`, `function predict(x) return 1/0 end`, `function predict(x) return os.execute("echo bad") end`, `function predict(x) return require("io") end`, `function predict(x) return loadstring("return 2")() end`, `while true do end`, `function predict(x) while true do end end`, `function predict(x) local t={} while true do t[#t+1]={1,2,3,4,5,6,7,8} end end`,
	}
	for i, s := range scripts {
		start := time.Now()
		if _, e := Execute(context.Background(), s, map[string]float64{}); e == nil {
			t.Errorf("script %d accepted", i)
		}
		if time.Since(start) > 4*time.Second {
			t.Fatalf("script %d exceeded bounded time", i)
		}
	}
}
func TestMathOnlyAndCancellation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded workers require Linux")
	}
	v, e := Execute(context.Background(), `function predict(x) return math.sqrt(x.n) end`, map[string]float64{"n": 9})
	if e != nil || v != 3 {
		t.Fatalf("math: %v %v", v, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = Execute(ctx, `while true do end`, nil); e == nil {
		t.Fatal("cancel ignored")
	}
}
