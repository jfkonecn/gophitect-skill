package render

import (
	"encoding/json"
	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"github.com/jfkonecn/gophitect-skill/web"
	"html/template"
	"io"
)

type Plan struct {
	File      string `json:"file"`
	Migration bool   `json:"migration"`
}

type State struct {
	Plans    []Plan           `json:"plans,omitempty"`
	Plan     string           `json:"plan,omitempty"`
	Models   []model.Metadata `json:"models"`
	Spec     spec.Document    `json:"spec"`
	Analysis analysis.Report  `json:"analysis"`
	Issues   []spec.Issue     `json:"issues"`
	Live     bool             `json:"live"`
	Token    string           `json:"token"`
	Revision string           `json:"revision"`
}

func HTML(w io.Writer, s State) error {
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	page, _ := web.Files.ReadFile("page.html")
	css, _ := web.Files.ReadFile("dist/style.css")
	js, _ := web.Files.ReadFile("dist/app.js")
	t, e := template.New("page").Parse(string(page))
	if e != nil {
		return e
	}
	return t.Execute(w, struct {
		Name string
		Data template.JS
		CSS  template.CSS
		JS   template.JS
	}{spec.Str(s.Spec["name"]), template.JS(b), template.CSS(css), template.JS(js)})
}
