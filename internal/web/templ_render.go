package web

import (
	"bytes"
	"context"

	"github.com/a-h/templ"
)

// pageRenderers maps the html/template page names to templ page components.
var pageRenderers = map[string]func(any) templ.Component{}

// fragmentRenderers maps page and fragment names to templ components.
var fragmentRenderers = map[string]map[string]func(any) templ.Component{}

func renderToString(ctx context.Context, c templ.Component) ([]byte, error) {
	var buf bytes.Buffer
	if err := c.Render(ctx, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
