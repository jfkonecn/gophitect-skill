package model

// Derive independent scalar models from the existing clock-memory quantities.
// Nonlinear curves use a dimensionless input x, with coefficients calibrated
// at one reference block. Only these fixed expressions enter the Lua source.
func (r Registry) addCurves() {
	base := r["clock-memory@1.0"]
	for _, curve := range []struct{ id, expression, label string }{
		{"linear", "input.n", "n"},
		{"quadratic", "input.scale * x^2", "scale × x²"},
		{"logarithmic", "input.scale * (math.log(1+x) / math.log(2))", "scale × log₂(1 + x)"},
		{"exponential", "input.scale * (2^x - 1)", "scale × (2ˣ − 1)"},
	} {
		for _, resource := range []string{"time", "memory"} {
			m := Model{Metadata: base.Metadata}
			m.ID = resource + "-" + curve.id
			m.Script = ""
			m.Parameters = map[string]Parameter{}
			keys := []string{"n", "clock", "fixed_cycles", "cycles_per_byte", "wait"}
			formula := "(input.fixed_cycles + input.cycles_per_byte * work) / (input.clock * 1000000) + input.wait"
			m.Predicts = "Elapsed time per invocation"
			m.Description = "Time = (fixed cycles + cycles per byte × W) / (GHz × 10⁶) + wait."
			m.Conditions = base.Conditions[:2]
			if resource == "memory" {
				keys = []string{"n", "fixed_bytes", "memory_factor"}
				formula = "math.ceil(input.fixed_bytes + input.memory_factor * work)"
				m.OutputUnit = "byte"
				m.Predicts = "Working memory per invocation"
				m.Description = "Memory = ceil(fixed bytes + memory factor × W)."
				m.Conditions = base.Conditions[2:]
			}
			for _, k := range keys {
				m.Parameters[k] = base.Parameters[k]
			}
			prefix := ""
			if curve.id != "linear" {
				one := 1.0
				m.Parameters["scale"] = Parameter{Unit: "byte", Minimum: &one, Description: "Reference block size for the growth curve"}
				prefix = "local x = input.n / input.scale\n"
				m.Description += " x = n / scale."
			}
			m.Description += " W = " + curve.label + "."
			m.Source = "Illustrative " + curve.id + " " + resource + " model"
			m.Code = "function predict(input)\n" + prefix + "local work = " + curve.expression + "\nreturn " + formula + "\nend"
			r[key(m.ID, m.Version)] = m
		}
	}
}
