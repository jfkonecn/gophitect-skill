// Command buildassets bundles the browser assets using esbuild's Go API.
package main

import (
	"flag"
	"os"

	"github.com/evanw/esbuild/pkg/api"
)

func main() {
	dir := flag.String("dir", "web", "directory containing app.ts and style.css")
	flag.Parse()
	result := api.Build(api.BuildOptions{
		EntryPoints:       []string{*dir + "/app.ts", *dir + "/style.css"},
		Outdir:            *dir + "/dist",
		Bundle:            true,
		Write:             true,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		Format:            api.FormatIIFE,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		// These bundles are inlined in both live and standalone HTML.
		Supported:     map[string]bool{"inline-script": false, "inline-style": false},
		LegalComments: api.LegalCommentsInline,
		LogLevel:      api.LogLevelInfo,
	})
	if len(result.Errors) != 0 {
		os.Exit(1)
	}
}
