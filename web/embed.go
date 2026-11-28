package web

import "embed"

// Assets embeds the frontend HTML, JS, and CSS files into the Go binary.
//
//go:embed index.html app.js styles.css
var Assets embed.FS
