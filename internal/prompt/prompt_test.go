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
	for _, want := range []string{"### Tests for persist", "#### Case 1", "#### Case 2", "Test plans are optional", "internal/users/store_test.go", "TestInsertUserConcurrentDuplicate", "Concurrent duplicate", "Use an isolated test database", "Read implementation_details", "INSERT INTO users", "VALUES ($1, $2, $3, $4)", "email = ValidatedUser.email", "Reuse existing functions by default", "internal/users/input.go", "Decoder", "Decode", `"status": "existing"`, `"status": "new"`, "unique normalized-email constraint", "side_effects", "latency_p99", "Verification requirements", "Unresolved assumptions", "memory-linear", "questions", "time-linear", "not requirements"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt missing %s", want)
		}
	}
}
