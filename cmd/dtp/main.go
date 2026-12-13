// dtp is a local, file-backed software data-flow planning tool.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/jfkonecn/gophitect-skill/internal/analysis"
	"github.com/jfkonecn/gophitect-skill/internal/model"
	"github.com/jfkonecn/gophitect-skill/internal/prompt"
	"github.com/jfkonecn/gophitect-skill/internal/render"
	"github.com/jfkonecn/gophitect-skill/internal/server"
	"github.com/jfkonecn/gophitect-skill/internal/spec"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

const usage = `DTP — Data Transport Phenomena

  dtp spec init <name> [-o file.json] [--migration] [--from plan.json] [--to plan.json]
  dtp spec validate <file> [--draft] [--models directory]
  dtp spec analyze <file> [-o report.json] [--models directory]
  dtp spec render <file> [-o pipeline.html | pipeline.mmd] [--models directory]
  dtp spec prompt <file> [-o implementation.md] [--models directory]
  dtp serve <file-or-directory> [--port 8080] [--models directory]
  dtp model list [--models directory]
  dtp model describe <id[@version]> [--models directory]
  dtp model predict <id[@version]> --params '{"n":{"value":1024,"unit":"byte","status":"known"},"k":{"value":0.001,"unit":"ms/byte","status":"estimated"}}'

Flags follow positional arguments. --params-file can replace --params.
Default outputs: init writes <name>.json; other commands write stdout.
Example: dtp serve examples/create-user.json
`

func main() {
	if e := run(os.Args[1:], os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, "dtp:", e)
		os.Exit(1)
	}
}
func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		_, e := io.WriteString(out, usage)
		return e
	}
	group := args[0]
	args = args[1:]
	action := ""
	if group == "spec" || group == "model" {
		if len(args) == 0 {
			return fmt.Errorf("missing subcommand\n%s", usage)
		}
		action = args[0]
		args = args[1:]
	} else if group != "serve" {
		return fmt.Errorf("unknown command %q", group)
	}
	needArg := group == "serve" || group == "spec" || group == "model" && action != "list"
	arg := ""
	if needArg {
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("missing name, file or model identifier")
		}
		arg = args[0]
		args = args[1:]
	}
	fs := flag.NewFlagSet("dtp", flag.ContinueOnError)
	fs.SetOutput(out)
	var migration bool
	var from, to string
	if group == "spec" && action == "init" {
		fs.BoolVar(&migration, "migration", false, "initialize a migration plan")
		fs.StringVar(&from, "from", "", "source plan")
		fs.StringVar(&to, "to", "", "target plan")
	}
	dest := fs.String("o", "", "output file")
	draft := fs.Bool("draft", false, "warn on incomplete designs")
	dir := fs.String("models", "", "additional model directory")
	port := fs.Int("port", 8080, "local HTTP port (0 for automatic)")
	params := fs.String("params", "{}", "JSON model parameters with units and status")
	paramsFile := fs.String("params-file", "", "JSON parameter file")
	if e := fs.Parse(args); e != nil {
		return e
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	r, e := model.Discover(*dir)
	if e != nil {
		return e
	}
	write := func(b []byte) error {
		if *dest != "" {
			return os.WriteFile(*dest, b, 0600)
		}
		_, e := out.Write(b)
		return e
	}
	jsonOut := func(v any) error {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		return write(append(b, '\n'))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if group == "model" {
		switch action {
		case "list":
			return jsonOut(r.List())
		case "describe", "predict":
			m, e := r.Get(arg)
			if e != nil {
				return e
			}
			if action == "describe" {
				return jsonOut(m.Metadata)
			}
			b := []byte(*params)
			if *paramsFile != "" {
				b, e = os.ReadFile(*paramsFile)
				if e != nil {
					return e
				}
			}
			p, e := spec.Parse(b)
			if e != nil {
				return e
			}
			result := m.Predict(ctx, p)
			if e = jsonOut(result); e != nil {
				return e
			}
			if result.Error != "" {
				return fmt.Errorf("model prediction failed: %s", result.Error)
			}
			if len(result.Missing) > 0 {
				return fmt.Errorf("model inputs incomplete")
			}
			return nil
		default:
			return fmt.Errorf("unknown model command %q", action)
		}
	}
	if group == "spec" && action == "init" {
		path := *dest
		if path == "" {
			if strings.ContainsAny(arg, "/\\") || arg == "." || arg == ".." {
				return fmt.Errorf("use -o for a path; name must not contain separators")
			}
			path = arg + ".json"
		}
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			return fmt.Errorf("destination already exists or cannot be inspected")
		}
		initial := spec.New(arg)
		if migration || from != "" || to != "" {
			initial = spec.NewMigration(arg, from, to)
		}
		if e := spec.Save(path, initial); e != nil {
			return e
		}
		fmt.Fprintln(out, path)
		return nil
	}
	info, e := os.Stat(arg)
	if e != nil {
		return e
	}
	directory := group == "serve" && info.IsDir()
	var d spec.Document
	if !directory {
		d, e = spec.Load(arg)
		if e != nil {
			return e
		}
	}
	if group == "serve" {
		if !directory {
			issues := analysis.Validate(d, true, r)
			if spec.HasErrors(issues) {
				_ = jsonOut(issues)
				return fmt.Errorf("fix structural errors before serving")
			}
		}
		if *port < 0 || *port > 65535 {
			return fmt.Errorf("invalid port")
		}
		ln, e := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
		if e != nil {
			return e
		}
		defer ln.Close()
		var handler http.Handler
		if directory {
			handler, e = server.Directory(arg, r, ln.Addr().String())
		} else {
			handler, e = server.New(arg, r, ln.Addr().String())
		}
		if e != nil {
			return e
		}
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
		fmt.Fprintf(out, "DTP: http://%s\n", ln.Addr())
		stop, done := signal.NotifyContext(context.Background(), os.Interrupt)
		defer done()
		go func() {
			<-stop.Done()
			shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdown)
		}()
		e = srv.Serve(ln)
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return e
	}
	issues := analysis.Validate(d, *draft || action != "validate", r)
	if action == "validate" {
		if e = jsonOut(issues); e != nil {
			return e
		}
		if spec.HasErrors(issues) {
			return fmt.Errorf("specification validation failed")
		}
		return nil
	}
	if spec.HasErrors(issues) {
		_ = jsonOut(issues)
		return fmt.Errorf("specification validation failed")
	}
	report := analysis.Run(ctx, d, r)
	if action == "render" && strings.HasSuffix(strings.ToLower(*dest), ".mmd") {
		return write([]byte(render.Mermaid(d, report)))
	}
	switch action {
	case "analyze":
		return jsonOut(report)
	case "render":
		var b strings.Builder
		if e = render.HTML(&b, render.State{Models: r.List(), Spec: d, Analysis: report, Issues: issues}); e != nil {
			return e
		}
		return write([]byte(b.String()))
	case "prompt":
		return write([]byte(prompt.Generate(d, report)))
	default:
		return fmt.Errorf("unknown spec command %q", action)
	}
}
