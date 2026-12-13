// Package spec preserves the complete JSON document, including extension fields.
package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/jfkonecn/gophitect-skill/schema"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

type Document map[string]any
type Issue struct {
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Message  string `json:"message"`
}

func Map(v any) map[string]any {
	m, _ := v.(map[string]any)
	if d, ok := v.(Document); ok {
		return map[string]any(d)
	}
	return m
}
func List(v any) []any                              { a, _ := v.([]any); return a }
func Str(v any) string                              { s, _ := v.(string); return s }
func Obj(m map[string]any, k string) map[string]any { return Map(m[k]) }
func Parse(b []byte) (Document, error) {
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("specification must be valid UTF-8")
	}
	if len(b) > 2<<20 {
		return nil, fmt.Errorf("specification exceeds 2 MiB")
	}
	// Reject duplicate keys: otherwise a specification's apparent contract can differ from its meaning.
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	v, err := decode(dec)
	if err != nil {
		return nil, err
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("expected one JSON document")
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("specification must be an object")
	}
	return Document(m), nil
}
func decode(d *json.Decoder) (any, error) { return decodeDepth(d, 0) }
func decodeDepth(d *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, fmt.Errorf("JSON nesting exceeds 64")
	}
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	if delim, ok := t.(json.Delim); ok {
		switch delim {
		case '{':
			m := map[string]any{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return nil, e
				}
				s := k.(string)
				if _, ok := m[s]; ok {
					return nil, fmt.Errorf("duplicate JSON key %q", s)
				}
				v, e := decodeDepth(d, depth+1)
				if e != nil {
					return nil, e
				}
				m[s] = v
			}
			_, e = d.Token()
			return m, e
		case '[':
			a := []any{}
			for d.More() {
				v, e := decodeDepth(d, depth+1)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			_, e = d.Token()
			return a, e
		}
		return nil, fmt.Errorf("unexpected delimiter")
	}
	return t, nil
}
func Load(path string) (Document, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if e != nil {
		return nil, e
	}
	return Parse(b)
}
func Bytes(d Document) ([]byte, error) {
	b, e := json.MarshalIndent(d, "", "  ")
	return append(b, '\n'), e
}
func Save(path string, d Document) error {
	b, e := Bytes(d)
	if e != nil {
		return e
	}
	if _, e = Parse(b); e != nil {
		return e
	}
	mode := os.FileMode(0600)
	if st, e := os.Lstat(path); e == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular file")
		}
		mode = st.Mode().Perm()
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".dtp-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(mode); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = os.Rename(name, path); e != nil {
		return e
	}
	dir, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func New(name string) Document {
	return Document{"version": "0.1", "id": "pipeline", "name": name, "description": "", "inputs": []any{}, "outputs": []any{}, "operations": []any{}, "connections": []any{}, "questions": []any{"Define the pipeline contracts and performance requirements."}}
}
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == "error" {
			return true
		}
	}
	return false
}

var schemaRoot map[string]any

func init() {
	if e := json.Unmarshal(schema.JSON, &schemaRoot); e != nil {
		panic(e)
	}
}

// validateShape implements only the JSON Schema keywords used by the bundled schema.
func validateShape(v any, s map[string]any, path string, out *[]Issue) {
	fail := func(msg string) { *out = append(*out, Issue{"error", path, msg}) }
	if r := Str(s["$ref"]); r != "" {
		validateShape(v, Map(Obj(schemaRoot, "$defs")[strings.TrimPrefix(r, "#/$defs/")]), path, out)
		return
	}
	if c, ok := s["const"]; ok && v != c {
		fail(fmt.Sprintf("must equal %v", c))
		return
	}
	if enums, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range enums {
			if v == x {
				found = true
			}
		}
		if !found {
			fail("not an allowed value")
			return
		}
	}
	match := func(t string) bool {
		switch t {
		case "null":
			return v == nil
		case "object":
			return Map(v) != nil
		case "array":
			_, ok := v.([]any)
			return ok
		case "string":
			_, ok := v.(string)
			return ok
		case "boolean":
			_, ok := v.(bool)
			return ok
		case "number", "integer":
			n, ok := Number(v)
			return ok && (t != "integer" || n == float64(int64(n)))
		}
		return false
	}
	if typ, ok := s["type"]; ok {
		valid := false
		if t, ok := typ.(string); ok {
			valid = match(t)
		} else {
			for _, t := range List(typ) {
				valid = valid || match(Str(t))
			}
		}
		if !valid {
			fail(fmt.Sprintf("expected %v", typ))
			return
		}
	}
	if pattern := Str(s["pattern"]); pattern != "" {
		if text, ok := v.(string); ok && !regexp.MustCompile(pattern).MatchString(text) {
			fail("invalid identifier; use letters, digits, dot, underscore or hyphen, starting with a letter")
		}
	}
	if min, ok := s["minLength"].(float64); ok && len(Str(v)) < int(min) {
		fail("must not be empty")
	}
	if min, ok := s["minimum"].(float64); ok {
		if n, ok := Number(v); ok && n < min {
			fail(fmt.Sprintf("must be >= %g", min))
		}
	}
	if m := Map(v); m != nil {
		for _, k := range List(s["required"]) {
			if _, ok := m[Str(k)]; !ok {
				*out = append(*out, Issue{"error", path + "." + Str(k), "required field missing"})
			}
		}
		props := Obj(s, "properties")
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if p := Map(props[k]); p != nil {
				validateShape(m[k], p, path+"."+k, out)
			} else if p := Map(s["additionalProperties"]); p != nil {
				validateShape(m[k], p, path+"."+k, out)
			}
		}
	}
	if items := Obj(s, "items"); items != nil {
		for i, x := range List(v) {
			validateShape(x, items, fmt.Sprintf("%s[%d]", path, i), out)
		}
	}
}
func Number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, e := n.Float64()
		return f, e == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}
func Validate(d Document, draft bool, modelExists func(string, string) bool) []Issue {
	out := []Issue{}
	validateShape(d, schemaRoot, "$", &out)
	if HasErrors(out) {
		return out
	}
	add := func(sev, path, msg string) { out = append(out, Issue{sev, path, msg}) }
	incomplete := "error"
	if draft {
		incomplete = "warning"
	}
	ids := map[string]bool{}
	ports := map[string]map[string]any{}
	register := func(id, path string) {
		if id == "$pipeline" || ids[id] {
			add("error", path, "duplicate or reserved identifier: "+id)
		}
		ids[id] = true
	}
	register(Str(d["id"]), "$.id")
	types := Obj(d, "types")
	known := map[string]bool{"string": true, "number": true, "integer": true, "boolean": true, "bytes": true, "object": true, "any": true}
	for t := range types {
		known[t] = true
	}
	portset := func(op, dir string, a []any) {
		seen := map[string]bool{}
		for _, v := range a {
			p := Map(v)
			id := Str(p["id"])
			path := op + "." + dir + "." + id
			if seen[id] {
				add("error", path, "duplicate port identifier")
			}
			seen[id] = true
			ports[op+"/"+dir+"/"+id] = p
			if !known[Str(p["type"])] {
				add(incomplete, path, "undefined data type: "+Str(p["type"]))
			}
		}
	}
	portset("$pipeline", "outputs", List(d["inputs"]))
	portset("$pipeline", "inputs", List(d["outputs"]))
	checkModel := func(m map[string]any, path string) {
		if m == nil {
			return
		}
		if modelExists != nil && !modelExists(Str(m["id"]), Str(m["version"])) {
			add("error", path, "unknown model identifier/version")
		}
		for k, v := range Obj(m, "parameters") {
			q := Map(v)
			if q["value"] == nil && q["status"] != "unknown" {
				add("error", path+".parameters."+k, "null value requires unknown status")
			}
			if q["value"] != nil && q["status"] == "unknown" {
				add("error", path+".parameters."+k, "unknown status requires null value")
			}
		}
	}
	for _, v := range List(d["operations"]) {
		o := Map(v)
		id := Str(o["id"])
		register(id, "operations."+id)
		if Str(d["kind"]) == "migration" {
			for _, field := range []string{"preconditions", "verification", "rollback"} {
				if strings.TrimSpace(Str(o[field])) == "" {
					add("warning", "operations."+id+"."+field, "migration step needs "+field)
				}
			}
		}
		portset(id, "inputs", List(o["inputs"]))
		portset(id, "outputs", List(o["outputs"]))
		checkModel(Obj(o, "model"), "operations."+id+".model")
		checkModel(Obj(o, "memory_model"), "operations."+id+".memory_model")
	}
	connected := map[string]bool{}
	for _, v := range List(d["connections"]) {
		c := Map(v)
		id := Str(c["id"])
		register(id, "connections."+id)
		f, t := Obj(c, "from"), Obj(c, "to")
		fk := Str(f["operation"]) + "/outputs/" + Str(f["port"])
		tk := Str(t["operation"]) + "/inputs/" + Str(t["port"])
		fp, tp := ports[fk], ports[tk]
		if fp == nil {
			add("error", id+".from", "unknown operation/output port: "+fk)
		}
		if tp == nil {
			add("error", id+".to", "unknown operation/input port: "+tk)
		}
		if fp != nil && tp != nil {
			connected[tk] = true
			if fp["type"] != tp["type"] && tp["type"] != "any" {
				add("error", id, "incompatible port types")
			}
		}
		if cond := Obj(c, "condition"); cond != nil && cond["outcome"] != f["port"] {
			add("error", id+".condition", "routing outcome must name the source output port")
		}
		for _, k := range []string{"delivery", "ordering", "ownership"} {
			if Str(c[k]) == "" {
				add("warning", id+"."+k, "transport semantics unspecified")
			}
		}
		checkModel(Obj(c, "model"), "connections."+id+".model")
		checkModel(Obj(c, "memory_model"), "connections."+id+".memory_model")
	}
	for key, p := range ports {
		if strings.Contains(key, "/inputs/") && p["required"] != false && !connected[key] {
			add(incomplete, key, "required input is unconnected")
		}
	}
	for k, v := range Obj(Obj(d, "requirements"), "performance") {
		q := Map(v)
		if q["value"] == nil {
			if q["status"] != "unknown" {
				add("error", "requirements."+k, "null value requires unknown status")
			}
			add(incomplete, "requirements."+k, "performance requirement is unknown")
		} else if q["status"] == "unknown" {
			add("error", "requirements."+k, "unknown status requires null value")
		}
	}
	if len(List(d["operations"])) == 0 {
		add("warning", "operations", "pipeline has no operations")
	}
	for i := range List(d["questions"]) {
		add("warning", fmt.Sprintf("questions[%d]", i), "unresolved design question")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
