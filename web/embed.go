// Package web embeds the panel's front-end assets into the binary so the
// panel works offline inside the VPN (design doc §3: go:embed).
//
// Vendor libraries (xterm.js, CodeMirror 6) are placed under vendor/ and js/
// when they are vendored; they are not fetched at runtime.
package web

import "embed"

// FS holds the embedded front-end files: index.html, css/, js/ and locales/.
//
//go:embed index.html css js locales vendor
var FS embed.FS
