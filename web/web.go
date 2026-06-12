// Package web embeds the HTML templates and static assets served by the sonic
// front-end. Embedding keeps the binary self-contained so no files need to be
// copied into the runtime image alongside it.
package web

import "embed"

//go:embed templates static
var Files embed.FS
