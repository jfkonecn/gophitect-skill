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

func TestRenderFormats(t *testing.T) {
	args := []string{"spec", "render", "../../examples/create-user.json"}
	var out bytes.Buffer
	if err := run(args, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("flowchart LR\n")) || bytes.Count(out.Bytes(), []byte(" -->")) != 17 || !bytes.Contains(out.Bytes(), []byte(`n5 -->|"duplicate → error"| n8`)) {
		t.Fatalf("unexpected flowchart:\n%s", out.String())
	}
	for _, ext := range []string{".mmd", ".html"} {
		path := filepath.Join(t.TempDir(), "review"+ext)
		if err := run(append(args, "-o", path), &out); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if ext == ".mmd" && !bytes.Equal(data, out.Bytes()) || ext == ".html" && !bytes.Contains(data, []byte("<html")) {
			t.Errorf("unexpected %s export", ext)
		}
	}
}
