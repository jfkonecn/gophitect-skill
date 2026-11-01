package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIWorkflow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "spec.json")
	var out bytes.Buffer
	if e := run([]string{"spec", "init", "Test", "-o", path}, &out); e != nil {
		t.Fatal(e)
	}
	if e := run([]string{"spec", "validate", path}, &out); e != nil {
		t.Fatal(e)
	}
	for _, action := range []string{"validate", "analyze", "render", "prompt"} {
		out.Reset()
		if e := run([]string{"spec", action, "../../examples/create-user.json"}, &out); e != nil {
			t.Fatalf("%s: %v", action, e)
		}
		if out.Len() == 0 {
			t.Fatal("empty output")
		}
	}
	out.Reset()
	if e := run([]string{"model", "predict", "first-order", "--params", `{"n":{"value":2,"unit":"byte","status":"known"},"k":{"value":3,"unit":"ms/byte","status":"estimated"}}`}, &out); e != nil {
		t.Fatal(e)
	}
	if e := run([]string{"spec", "init", "Overwrite", "-o", path}, &out); e == nil {
		t.Fatal("overwrote file")
	}
	if _, e := os.Stat(path); e != nil {
		t.Fatal(e)
	}
}
