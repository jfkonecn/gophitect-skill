// Package model discovers metadata and executes mathematical Lua in bounded workers.
package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"github.com/jfkonecn/gophitect-skill/models"
	lua "github.com/yuin/gopher-lua"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Parameter struct {
	Unit        string   `json:"unit"`
	Description string   `json:"description"`
	Minimum     *float64 `json:"minimum,omitempty"`
	Maximum     *float64 `json:"validated_maximum,omitempty"`
	Coefficient bool     `json:"coefficient,omitempty"`
}
type Metadata struct {
	ID               string               `json:"id"`
	Version          string               `json:"version"`
	Description      string               `json:"description"`
	Predicts         string               `json:"predicts"`
	OutputUnit       string               `json:"output_unit"`
	Parameters       map[string]Parameter `json:"parameters"`
	Conditions       []string             `json:"conditions"`
	Coefficients     []string             `json:"coefficients"`
	Source           string               `json:"source"`
	ValidationStatus string               `json:"validation_status"`
	Uncertainty      string               `json:"uncertainty"`
	References       []string             `json:"references"`
	Script           string               `json:"script"`
}
type Model struct {
	Metadata
	Code string `json:"-"`
}
type Registry map[string]Model

func key(id, v string) string               { return id + "@" + v }
func (r Registry) Exists(id, v string) bool { _, ok := r[key(id, v)]; return ok }
func (r Registry) Get(id string) (Model, error) {
	if m, ok := r[id]; ok {
		return m, nil
	}
	var found []Model
	for _, m := range r {
		if m.ID == id {
			found = append(found, m)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return Model{}, fmt.Errorf("unknown or ambiguous model %q; use id@version", id)
}
func (r Registry) List() []Metadata {
	a := []Metadata{}
	for _, m := range r {
		a = append(a, m.Metadata)
	}
	sort.Slice(a, func(i, j int) bool { return key(a[i].ID, a[i].Version) < key(a[j].ID, a[j].Version) })
	return a
}
func Discover(dir string) (Registry, error) {
	r := Registry{}
	if e := r.read(models.Files); e != nil {
		return nil, e
	}
	r.addCurves()
	if dir != "" {
		if e := r.read(os.DirFS(dir)); e != nil {
			return nil, e
		}
	}
	return r, nil
}
func (r Registry) read(f fs.FS) error {
	entries, e := fs.ReadDir(f, ".")
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		b, e := readBounded(f, entry.Name(), 65536)
		if e != nil {
			return e
		}
		var m Model
		if e = json.Unmarshal(b, &m.Metadata); e != nil {
			return fmt.Errorf("%s: %w", entry.Name(), e)
		}
		if m.ID == "" || m.Version == "" || m.Description == "" || m.Predicts == "" || m.OutputUnit == "" || m.Source == "" || m.ValidationStatus == "" || len(m.Conditions) == 0 || m.Parameters == nil {
			return fmt.Errorf("%s: incomplete model metadata", entry.Name())
		}
		if filepath.Base(m.Script) != m.Script || !strings.HasSuffix(m.Script, ".lua") {
			return fmt.Errorf("invalid model script filename")
		}
		for n, p := range m.Parameters {
			if n == "" || p.Unit == "" {
				return fmt.Errorf("parameter name and unit required")
			}
			if p.Minimum != nil && (math.IsNaN(*p.Minimum) || math.IsInf(*p.Minimum, 0)) {
				return fmt.Errorf("invalid minimum")
			}
			if p.Maximum != nil && p.Minimum != nil && *p.Maximum < *p.Minimum {
				return fmt.Errorf("invalid parameter range")
			}
		}
		code, e := readBounded(f, m.Script, 65536)
		if e != nil {
			return e
		}
		m.Code = string(code)
		k := key(m.ID, m.Version)
		if _, ok := r[k]; ok {
			return fmt.Errorf("duplicate model %s", k)
		}
		r[k] = m
	}
	return nil
}
func readBounded(f fs.FS, name string, n int64) ([]byte, error) {
	h, e := f.Open(name)
	if e != nil {
		return nil, e
	}
	defer h.Close()
	b, e := io.ReadAll(io.LimitReader(h, n+1))
	if int64(len(b)) > n {
		return nil, fmt.Errorf("%s exceeds size limit", name)
	}
	return b, e
}

type Result struct {
	MemoryBytes      *float64       `json:"memory_bytes,omitempty"`
	Model            string         `json:"model"`
	Parameters       map[string]any `json:"parameters"`
	Value            *float64       `json:"value"`
	Unit             string         `json:"unit"`
	Applicability    string         `json:"applicability"`
	ValidationStatus string         `json:"validation_status"`
	Missing          []string       `json:"missing"`
	Warnings         []string       `json:"warnings"`
	Error            string         `json:"error,omitempty"`
}

func (m Model) Inputs(params map[string]any) (map[string]float64, []string, []string, error) {
	values := map[string]float64{}
	missing, warnings := []string{}, []string{}
	for n := range params {
		if _, ok := m.Parameters[n]; !ok {
			return nil, nil, nil, fmt.Errorf("unknown parameter %s", n)
		}
	}
	for n, p := range m.Parameters {
		q := spec.Map(params[n])
		if _, exists := params[n]; exists && q == nil {
			return nil, nil, nil, fmt.Errorf("%s must be a quantity object", n)
		}
		if q == nil {
			missing = append(missing, n)
			continue
		}
		if spec.Str(q["unit"]) != p.Unit {
			return nil, nil, nil, fmt.Errorf("%s requires unit %s", n, p.Unit)
		}
		status := spec.Str(q["status"])
		if status != "known" && status != "estimated" && status != "unknown" {
			return nil, nil, nil, fmt.Errorf("%s requires known, estimated or unknown status", n)
		}
		if q["value"] == nil {
			if status != "unknown" {
				return nil, nil, nil, fmt.Errorf("%s: null value requires unknown status", n)
			}
			missing = append(missing, n)
			continue
		}
		if status == "unknown" {
			return nil, nil, nil, fmt.Errorf("%s: unknown status requires null value", n)
		}
		v, ok := spec.Number(q["value"])
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, nil, nil, fmt.Errorf("%s must be finite numeric", n)
		}
		if p.Minimum != nil && v < *p.Minimum {
			return nil, nil, nil, fmt.Errorf("%s below minimum %g", n, *p.Minimum)
		}
		if p.Maximum != nil && v > *p.Maximum {
			warnings = append(warnings, n+": outside declared operating range; extrapolation is unvalidated")
		}
		if status == "estimated" {
			warnings = append(warnings, n+": estimated input")
		}
		values[n] = v
	}
	sort.Strings(missing)
	sort.Strings(warnings)
	return values, missing, warnings, nil
}
func (m Model) Predict(ctx context.Context, params map[string]any) Result {
	r := Result{Model: key(m.ID, m.Version), Parameters: params, Unit: m.OutputUnit, Applicability: "unconfirmed", ValidationStatus: m.ValidationStatus, Missing: []string{}, Warnings: []string{}}
	v, missing, warnings, e := m.Inputs(params)
	r.Missing = missing
	r.Warnings = warnings
	if e != nil {
		r.Error = e.Error()
		return r
	}
	r.Warnings = append(r.Warnings, "Operating conditions require human confirmation: "+strings.Join(m.Conditions, "; "), "Uncertainty: "+m.Uncertainty)
	if m.ValidationStatus != "validated" {
		r.Warnings = append(r.Warnings, "No reliable empirical prediction: model is "+m.ValidationStatus)
	}
	if len(missing) > 0 {
		return r
	}
	output, e := execute(ctx, m.Code, v)
	if e != nil {
		r.Error = e.Error()
		return r
	}
	r.Value = &output.Value
	r.MemoryBytes = output.MemoryBytes
	return r
}

// Worker protocol is deliberately inaccessible over HTTP: clients may only select registered models.
type request struct {
	Code   string             `json:"code"`
	Inputs map[string]float64 `json:"inputs"`
}
type response struct {
	MemoryBytes *float64 `json:"memory_bytes,omitempty"`
	Value       float64  `json:"value"`
	Error       string   `json:"error,omitempty"`
}

var slots = make(chan struct{}, 2)

func Execute(ctx context.Context, code string, inputs map[string]float64) (float64, error) {
	out, err := execute(ctx, code, inputs)
	return out.Value, err
}

func execute(ctx context.Context, code string, inputs map[string]float64) (response, error) {
	if len(code) > 65536 {
		return response{}, fmt.Errorf("Lua source exceeds 64 KiB")
	}
	for _, v := range inputs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return response{}, fmt.Errorf("nonfinite input")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return response{}, ctx.Err()
	}
	exe, e := os.Executable()
	if e != nil {
		return response{}, e
	}
	b, e := json.Marshal(request{code, inputs})
	if e != nil {
		return response{}, e
	}
	cmd := exec.CommandContext(ctx, exe, "__dtp_model_worker")
	cmd.Stdin = bytes.NewReader(b)
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=64MiB", "GODEBUG=asyncpreemptoff=0"}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if e = cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return response{}, fmt.Errorf("model execution deadline exceeded")
		}
		return response{}, fmt.Errorf("model worker failed or exceeded resource limits: %w", e)
	}
	var r response
	if e = json.Unmarshal(out.Bytes(), &r); e != nil {
		return response{}, fmt.Errorf("invalid worker response: %w", e)
	}
	if r.Error != "" {
		return response{}, fmt.Errorf("%s", r.Error)
	}
	if math.IsNaN(r.Value) || math.IsInf(r.Value, 0) {
		return response{}, fmt.Errorf("nonfinite model result")
	}
	return r, nil
}
func init() {
	if len(os.Args) == 2 && os.Args[1] == "__dtp_model_worker" {
		worker()
		os.Exit(0)
	}
}
func worker() {
	r := response{}
	defer func() {
		if x := recover(); x != nil {
			r.Error = fmt.Sprint(x)
		}
		_ = json.NewEncoder(os.Stdout).Encode(r)
	}()
	if e := limitWorker(); e != nil {
		r.Error = e.Error()
		return
	}
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 128*1024+1))
	if e != nil || len(b) > 128*1024 {
		r.Error = "worker request too large"
		return
	}
	var req request
	if e = json.Unmarshal(b, &req); e != nil {
		r.Error = e.Error()
		return
	}
	r.Value, e = runLua(req, &r)
	if e != nil {
		r.Error = e.Error()
	}
}
func runLua(req request, out *response) (float64, error) {
	if len(req.Code) > 65536 {
		return 0, fmt.Errorf("script too large")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	l := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 128, RegistrySize: 1024, RegistryMaxSize: 8192, RegistryGrowStep: 1024})
	defer l.Close()
	l.SetContext(ctx)
	lua.OpenMath(l)
	mathTable := l.GetGlobal("math").(*lua.LTable)
	mathTable.RawSetString("random", lua.LNil)
	mathTable.RawSetString("randomseed", lua.LNil)
	if e := l.DoString(req.Code); e != nil {
		return 0, e
	}
	f := l.GetGlobal("predict")
	if f.Type() != lua.LTFunction {
		return 0, fmt.Errorf("script must define predict(input)")
	}
	t := l.NewTable()
	for k, v := range req.Inputs {
		t.RawSetString(k, lua.LNumber(v))
	}
	if e := l.CallByParam(lua.P{Fn: f, NRet: 2, Protect: true}, t); e != nil {
		return 0, e
	}
	// A single-result Lua model is padded with nil by the VM.
	if second := l.Get(-1); second != lua.LNil {
		n, ok := second.(lua.LNumber)
		bytes := float64(n)
		if !ok || bytes < 0 || math.IsNaN(bytes) || math.IsInf(bytes, 0) || math.Trunc(bytes) != bytes {
			return 0, fmt.Errorf("memory must be a finite nonnegative whole number of bytes")
		}
		out.MemoryBytes = &bytes
	}
	v, ok := l.Get(-2).(lua.LNumber)
	if !ok || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0, fmt.Errorf("predict must return a finite number")
	}
	return float64(v), nil
}
