// Package dashboard embeds the usage dashboard's static files.
package dashboard

import "embed"

// Files holds static/index.html, app.js and style.css.
//
//go:embed static
var Files embed.FS
