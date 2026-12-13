package spec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func example(t *testing.T) Document {
	t.Helper()
	d, e := Load("../../examples/create-user.json")
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestRoundTripExtensionsAndPrecision(t *testing.T) {
	d := example(t)
	d["future"] = map[string]any{"large": json.Number("9007199254740993"), "null": nil, "nested": []any{true, "x"}}
	Map(List(d["operations"])[0])["future_operation"] = map[string]any{"x": "preserved"}
	b, e := Bytes(d)
	if e != nil {
		t.Fatal(e)
	}
	again, e := Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(d, again) {
		t.Fatal("round trip lost data")
	}
}
func TestParsingRejectsAmbiguity(t *testing.T) {
	for _, s := range []string{`{"name":"a","name":"b"}`, `{} {}`, `[]`, `{"x":{"y":1,"y":2}}`, strings.Repeat(`[`, 66) + strings.Repeat(`]`, 66)} {
		if _, e := Parse([]byte(s)); e == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
func TestValidation(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(Document)
		fragment string
	}{
		{"duplicate operation", func(d Document) { o := List(d["operations"]); Map(o[1])["id"] = Map(o[0])["id"] }, "duplicate"},
		{"missing operation", func(d Document) { Obj(Map(List(d["connections"])[0]), "to")["operation"] = "absent" }, "unknown operation"},
		{"missing port", func(d Document) { Obj(Map(List(d["connections"])[0]), "to")["port"] = "absent" }, "unknown operation"},
		{"incompatible", func(d Document) { Map(List(Map(List(d["operations"])[0])["inputs"])[0])["type"] = "number" }, "incompatible"},
		{"invalid route", func(d Document) { Obj(Map(List(d["connections"])[1]), "condition")["outcome"] = "other" }, "routing"},
		{"unknown version", func(d Document) { d["version"] = "9" }, "must equal"},
		{"required field", func(d Document) { delete(d, "name") }, "required field"},
		{"bad requirement", func(d Document) {
			Obj(Obj(d, "requirements"), "performance")["x"] = map[string]any{"value": -1, "unit": "ms", "status": "known"}
		}, ">="},
		{"bad shape", func(d Document) { d["operations"] = "oops" }, "expected"},
		{"unknown model", func(d Document) { Obj(Map(List(d["operations"])[1]), "model")["id"] = "nope" }, "unknown model"},
	}
	exists := func(id, v string) bool { return (id == "time-linear" || id == "memory-linear") && v == "1.0" }
	if issues := Validate(example(t), false, exists); HasErrors(issues) {
		t.Fatalf("example: %+v", issues)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := example(t)
			tc.mutate(d)
			issues := Validate(d, false, exists)
			if !HasErrors(issues) {
				t.Fatal("expected error")
			}
			found := false
			for _, issue := range issues {
				if strings.Contains(issue.Message, tc.fragment) {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing %q: %+v", tc.fragment, issues)
			}
		})
	}
}
func TestDraftAndRequiredInputs(t *testing.T) {
	d := example(t)
	d["connections"] = []any{}
	if !HasErrors(Validate(d, false, nil)) {
		t.Fatal("strict accepted missing required inputs")
	}
	if HasErrors(Validate(d, true, nil)) {
		t.Fatal("draft rejected missing inputs")
	}
}
func TestSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spec.json")
	d := example(t)
	if e := Save(path, d); e != nil {
		t.Fatal(e)
	}
	d["name"] = "Changed"
	if e := Save(path, d); e != nil {
		t.Fatal(e)
	}
	loaded, e := Load(path)
	if e != nil || loaded["name"] != "Changed" {
		t.Fatalf("save/reload: %v", e)
	}
	before, _ := os.ReadFile(path)
	d["invalid"] = make(chan int)
	if e = Save(path, d); e == nil {
		t.Fatal("expected marshal failure")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("failed save damaged original")
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	if len(files) != 1 {
		t.Fatal("temporary files leaked")
	}
	link := filepath.Join(filepath.Dir(path), "link")
	if e = os.Symlink(path, link); e != nil {
		t.Fatal(e)
	}
	if e = Save(link, New("test")); e == nil {
		t.Fatal("replaced symlink")
	}
}
