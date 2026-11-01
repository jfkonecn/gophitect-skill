package analysis

import (
	"context"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
)

type Entry struct {
	ID         string        `json:"id"`
	Kind       string        `json:"kind"`
	Prediction *model.Result `json:"prediction,omitempty"`
	Missing    string        `json:"missing,omitempty"`
}
type Report struct {
	Entries  []Entry  `json:"entries"`
	Warnings []string `json:"warnings"`
}

func Run(ctx context.Context, d spec.Document, r model.Registry) Report {
	out := Report{Entries: []Entry{}, Warnings: []string{"Pipeline latency and throughput requirements remain unproven. Operation estimates do not account for critical paths, concurrency, queueing or contention."}}
	for _, kind := range []string{"operations", "connections"} {
		for _, v := range spec.List(d[kind]) {
			o := spec.Map(v)
			entry := Entry{ID: spec.Str(o["id"]), Kind: kind}
			ref := spec.Obj(o, "model")
			if ref == nil {
				entry.Missing = "No performance model selected; cost unknown"
			} else {
				m, e := r.Get(spec.Str(ref["id"]) + "@" + spec.Str(ref["version"]))
				if e != nil {
					entry.Missing = e.Error()
				} else {
					p := m.Predict(ctx, spec.Obj(ref, "parameters"))
					entry.Prediction = &p
				}
			}
			out.Entries = append(out.Entries, entry)
		}
	}
	return out
}
func Validate(d spec.Document, draft bool, r model.Registry) []spec.Issue {
	issues := spec.Validate(d, draft, r.Exists)
	if spec.HasErrors(issues) {
		return issues
	}
	for _, kind := range []string{"operations", "connections"} {
		for _, v := range spec.List(d[kind]) {
			o := spec.Map(v)
			ref := spec.Obj(o, "model")
			if ref == nil {
				continue
			}
			m, e := r.Get(spec.Str(ref["id"]) + "@" + spec.Str(ref["version"]))
			if e != nil {
				continue
			}
			_, missing, _, e := m.Inputs(spec.Obj(ref, "parameters"))
			path := kind + "." + spec.Str(o["id"]) + ".model"
			if e != nil {
				issues = append(issues, spec.Issue{Severity: "error", Path: path, Message: e.Error()})
			}
			for _, p := range missing {
				issues = append(issues, spec.Issue{Severity: "warning", Path: path + "." + p, Message: "missing model parameter; prediction unavailable"})
			}
		}
	}
	return issues
}
