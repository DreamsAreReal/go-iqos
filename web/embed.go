// Package web holds the WebHID page that runs the IQOS gate in Chrome.
package web

import "embed"

// Files is the static page: index.html and protocol.js.
//
//go:embed index.html protocol.js
var Files embed.FS
