package render

import (
	"fmt"
	"strings"

	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
)

// Mermaid renders a validated pipeline as a standalone Mermaid flowchart.
func Mermaid(d spec.Document, report analysis.Report) string {
	annotations := make(map[string]string)
	for _, entry := range report.Entries {
		for _, p := range []*model.Result{entry.Prediction, entry.Memory} {
			if p == nil {
				continue
			}
			result := "Prediction unavailable"
			if len(p.Missing) > 0 {
				result = "Missing " + strings.Join(p.Missing, ", ")
			} else if p.Value != nil {
				result = fmt.Sprintf("%.8g %s", *p.Value, p.Unit)
				if p.MemoryBytes != nil {
					result += fmt.Sprintf(" · %.0f bytes", *p.MemoryBytes)
				}
				if p.Model == "first-order@1.0" {
					k, n := spec.Obj(p.Parameters, "k"), spec.Obj(p.Parameters, "n")
					result = fmt.Sprintf("%v %s × %v %s = %s", k["value"], k["unit"], n["value"], n["unit"], result)
				}
			}
			annotations[entry.Kind+"/"+entry.ID] += "<br/>" + mermaidLabel(p.Model+" ("+p.ValidationStatus+", "+p.Applicability+")") + "<br/>" + mermaidLabel(result)
		}

	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	// Generated IDs keep spec identifiers (including Mermaid keywords) in labels only.
	nodes := make(map[string]string)
	for _, group := range []string{"inputs", "operations", "outputs"} {
		for _, raw := range spec.List(d[group]) {
			item := spec.Map(raw)
			id := spec.Str(item["id"])
			node := fmt.Sprintf("n%d", len(nodes))
			nodes[group+"/"+id] = node
			label := id + " (" + spec.Str(item["type"]) + ")"
			switch group {
			case "inputs":
				label = "Input: " + label
			case "outputs":
				label = "Output: " + label
			}
			fmt.Fprintf(&b, "    %s[\"%s\"]\n", node, mermaidLabel(label)+annotations[group+"/"+id]+implementationLabels(item))
		}
	}
	endpoint := func(ep map[string]any, group string) string {
		op := spec.Str(ep["operation"])
		if op == "$pipeline" {
			return nodes[group+"/"+spec.Str(ep["port"])]
		}
		return nodes["operations/"+op]
	}
	for _, raw := range spec.List(d["connections"]) {
		c := spec.Map(raw)
		from, to := spec.Obj(c, "from"), spec.Obj(c, "to")
		label, target := spec.Str(from["port"]), spec.Str(to["port"])
		if label != target {
			label += " → " + target
		}
		fmt.Fprintf(&b, "    %s -->|\"%s\"| %s\n", endpoint(from, "inputs"), mermaidLabel(label)+annotations["connections/"+spec.Str(c["id"])], endpoint(to, "outputs"))
	}
	return b.String()
}

func mermaidLabel(s string) string {
	return strings.NewReplacer("#", "#35;", "\"", "#34;", "<", "#60;", ">", "#62;", "&", "#38;", "|", "#124;", "%", "#37;", "`", "#96;", "\n", " ", "\r", " ").Replace(s)
}

func implementationLabels(item map[string]any) string {
	var b strings.Builder
	for _, raw := range spec.List(item["implementation"]) {
		location := spec.Map(raw)
		for _, kind := range []string{"file", "class", "function"} {
			if ref := spec.Obj(location, kind); ref != nil {
				b.WriteString("<br/>")
				b.WriteString(mermaidLabel(kind + " " + spec.Str(ref["name"]) + " (" + spec.Str(ref["status"]) + ")"))
			}
		}
	}
	if details := strings.TrimSpace(spec.Str(item["implementation_details"])); details != "" {
		first, _, _ := strings.Cut(details, "\n")
		b.WriteString("<br/>" + mermaidLabel(first))
	}
	if n := len(spec.List(spec.Obj(item, "tests")["cases"])); n > 0 {
		label := "planned tests"
		if n == 1 {
			label = "planned test"
		}
		fmt.Fprintf(&b, "<br/>%d %s", n, label)
	}
	return b.String()
}
