package web

import "embed"

//go:generate go run ../internal/buildassets -dir .

//go:embed page.html dist/app.js dist/style.css
var Files embed.FS
