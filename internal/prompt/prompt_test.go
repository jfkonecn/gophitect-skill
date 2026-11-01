package prompt

import (
	"context"
	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"strings"
	"testing"
)

func TestSelfContainedPrompt(t *testing.T) {
	d, e := spec.Load("../../examples/create-user.json")
	if e != nil {
		t.Fatal(e)
	}
	r, _ := model.Discover("")
	text := Generate(d, analysis.Run(context.Background(), d, r))
	for _, want := range []string{"unique normalized-email constraint", "side_effects", "latency_p99", "Verification requirements", "Unresolved assumptions", "No performance model selected", "questions", "first-order", "not requirements"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt missing %s", want)
		}
	}
}
