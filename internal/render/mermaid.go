package render

import (
	"fmt"
	"strings"

	"github.com/jfkonecn/gophitect-skill/internal/spec"
)

// Mermaid renders a validated pipeline as a standalone Mermaid flowchart.
func Mermaid(d spec.Document) string {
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
			fmt.Fprintf(&b, "    %s[\"%s\"]\n", node, mermaidLabel(label))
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
		fmt.Fprintf(&b, "    %s -->|\"%s\"| %s\n", endpoint(from, "inputs"), mermaidLabel(label), endpoint(to, "outputs"))
	}
	return b.String()
}

func mermaidLabel(s string) string {
	return strings.NewReplacer("#", "#35;", "\"", "#34;", "<", "#60;", ">", "#62;", "&", "#38;", "|", "#124;", "%", "#37;", "`", "#96;", "\n", " ", "\r", " ").Replace(s)
}
