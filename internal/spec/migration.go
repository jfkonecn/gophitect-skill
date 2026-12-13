package spec

// NewMigration uses the same typed ports, models, tests and code references as
// any other plan. The connections express the order of the migration steps.
func NewMigration(name, from, to string) Document {
	d := New(name)
	d["id"] = "migration"
	d["kind"] = "migration"
	if from != "" {
		d["from_plan"] = from
	}
	if to != "" {
		d["to_plan"] = to
	}
	d["questions"] = []any{"Which checks authorize each step, and when is rollback no longer possible?"}
	port := func() []any { return []any{map[string]any{"id": "state", "type": "object"}} }
	d["inputs"], d["outputs"] = port(), port()
	var operations, connections []any
	previous := "$pipeline"
	connect := func(next string) {
		id := "after-" + previous
		if previous == "$pipeline" {
			id = "start"
		}
		connections = append(connections, map[string]any{
			"id":        id,
			"from":      map[string]any{"operation": previous, "port": "state"},
			"to":        map[string]any{"operation": next, "port": "state"},
			"delivery":  "Pass the verified state once on success.",
			"ordering":  "Start only after the previous step passes.",
			"ownership": "The next operation owns the handoff.",
		})
		previous = next
	}
	for _, step := range []struct{ id, description string }{
		{"prepare", "Check the source state and establish a recovery point."},
		{"migrate", "Apply the planned change to the prepared state."},
		{"verify", "Verify the target state before completing the migration."},
	} {
		connect(step.id)
		operations = append(operations, map[string]any{"id": step.id, "type": "Migration", "description": step.description, "inputs": port(), "outputs": port(), "preconditions": "", "verification": "", "rollback": ""})
	}
	connect("$pipeline")

	d["operations"], d["connections"] = operations, connections
	return d
}
