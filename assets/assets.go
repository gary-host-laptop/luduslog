// Package assets embeds the built Tailwind CSS and shadcn component script
// bundle so the binary can serve them from /assets/.
package assets

import "embed"

//go:embed all:css all:js
var FS embed.FS
