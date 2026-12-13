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
	if e != nil || m.Version != "1.0" || m.Source == "" || !r.Exists("clock-memory", "1.0") {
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

func TestClockMemory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded workers require Linux")
	}
	m, err := registry(t).Get("clock-memory")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ clock, n, elapsed, memory float64 }{
		{2, 1000, 2.001, 1510},
		{4, 1000, 2.0005, 1510},
		{2, 2000, 2.0015, 3010},
		{2, 1, 2.0005005, 12},
	} {
		p := map[string]any{}
		for name, v := range map[string]float64{"clock": tc.clock, "n": tc.n, "fixed_cycles": 1000, "cycles_per_byte": 1, "wait": 2, "fixed_bytes": 10, "memory_factor": 1.5} {
			p[name] = map[string]any{"unit": m.Parameters[name].Unit, "value": v, "status": "estimated"}
		}
		r := m.Predict(context.Background(), p)
		if r.Value == nil || math.Abs(*r.Value-tc.elapsed) > 1e-12 || r.MemoryBytes == nil || *r.MemoryBytes != tc.memory {
			t.Fatalf("case %+v: %+v", tc, r)
		}
		p["clock"].(map[string]any)["value"] = 0.0
		if _, _, _, err := m.Inputs(p); err == nil {
			t.Fatal("accepted zero clock speed")
		}
	}
}

func TestIndependentCurves(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bounded workers require Linux")
	}
	r := registry(t)
	values := map[string]float64{"n": 768, "scale": 256, "clock": 2, "fixed_cycles": 100, "cycles_per_byte": 2, "wait": 0.5, "fixed_bytes": 128, "memory_factor": 1.5}
	for curve, work := range map[string]float64{"linear": 768, "quadratic": 2304, "logarithmic": 512, "exponential": 1792} {
		for _, resource := range []string{"time", "memory"} {
			t.Run(resource+"-"+curve, func(t *testing.T) {
				m, err := r.Get(resource + "-" + curve)
				if err != nil {
					t.Fatal(err)
				}
				p := map[string]any{}
				for name, meta := range m.Parameters {
					p[name] = map[string]any{"value": values[name], "unit": meta.Unit, "status": "estimated"}
				}
				expected, unit := 0.5+(100+2*work)/2e6, "ms"
				if resource == "memory" {
					expected, unit = 128+1.5*work, "byte"
				}
				result := m.Predict(context.Background(), p)
				if result.Value == nil || math.Abs(*result.Value-expected) > 1e-10 || result.Unit != unit || result.MemoryBytes != nil {
					t.Fatalf("expected %v %s, got %+v", expected, unit, result)
				}
			})
		}
	}
}
