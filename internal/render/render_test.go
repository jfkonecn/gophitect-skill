package render

import (
	"bytes"
	"context"
	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/prompt"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"strings"
	"testing"
)

func TestEndToEnd(t *testing.T) {
	d, e := spec.Load("../../examples/create-user.json")
	if e != nil {
		t.Fatal(e)
	}
	r, e := model.Discover("")
	if e != nil {
		t.Fatal(e)
	}
	if issues := analysis.Validate(d, false, r); spec.HasErrors(issues) {
		t.Fatalf("invalid example: %+v", issues)
	}
	report := analysis.Run(context.Background(), d, r)
	if len(report.Entries) != 28 {
		t.Fatalf("expected 28 estimates, got %d", len(report.Entries))
	}
	found := false
	for _, e := range report.Entries {
		if e.Prediction == nil || e.Prediction.Value == nil || e.Memory == nil || e.Memory.Value == nil {
			t.Fatalf("incomplete estimate for %s: %+v", e.ID, e.Prediction)
		}
		if e.ID == "decode" {
			if *e.Prediction.Value != 0.01104 || *e.Memory.Value != 2304 {
				t.Fatalf("prediction: %+v", e.Prediction)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("decode absent")
	}
	var b bytes.Buffer
	if e = HTML(&b, State{Spec: d, Analysis: report, Issues: analysis.Validate(d, true, r)}); e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{"dtp-diagram", "dtp-inspector", "CreateUser", "0.01104", "memory-linear", "createElementNS"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("render missing %s", want)
		}
	}
	if !strings.Contains(prompt.Generate(d, report), "email-conflict") {
		t.Fatal("prompt omitted error route")
	}
}
func TestEscapesEmbeddedJSON(t *testing.T) {
	d := spec.New(`</script><img src=x onerror=alert(1)>`)
	var b bytes.Buffer
	e := HTML(&b, State{Spec: d, Analysis: analysis.Report{Entries: []analysis.Entry{}, Warnings: []string{}}})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(b.String(), `</script><img`) {
		t.Fatal("script injection")
	}
	if !strings.Contains(b.String(), `\u003c/script\u003e`) {
		t.Fatal("JSON was not escaped")
	}
}

func TestMermaidCalculations(t *testing.T) {
	d, err := spec.Load("../../examples/create-user.json")
	if err != nil {
		t.Fatal(err)
	}
	value := 1.024
	report := analysis.Report{Entries: []analysis.Entry{
		{Kind: "operations", ID: "decode", Prediction: &model.Result{Model: "first-order@1.0", Parameters: map[string]any{"k": map[string]any{"value": 0.001, "unit": "ms/byte"}, "n": map[string]any{"value": 1024, "unit": "byte"}}, Value: &value, Unit: "ms", ValidationStatus: "illustrative", Applicability: "unconfirmed"}},
		{Kind: "connections", ID: "request-in", Prediction: &model.Result{Model: "transfer@1", Missing: []string{"rate"}, ValidationStatus: "illustrative", Applicability: "unconfirmed"}},
	}}
	got := Mermaid(d, report)
	for _, want := range []string{"2 planned tests", "file internal/users/input.go (new)<br/>function decodeUser (new)", "class Decoder (existing)<br/>function Decode (existing)", "decode (Transform)<br/>first-order@1.0 (illustrative, unconfirmed)<br/>0.001 ms/byte × 1024 byte = 1.024 ms", `request<br/>transfer@1 (illustrative, unconfirmed)<br/>Missing rate"|`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}
