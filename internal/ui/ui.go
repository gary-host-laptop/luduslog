// Package ui renders shadcn-templ components for the html/template pages.
//
// The shadcn components are templ components, while most app pages are still
// html/template, so this package renders them to strings and returns
// template.HTML.
package ui

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"strings"

	"github.com/a-h/templ"
	"luduslog/components/avatar"
	"luduslog/components/badge"
	"luduslog/components/button"
)

// Render returns the markup of a component, ready to insert in a page.
func Render(c templ.Component) template.HTML {
	return render(c, nil)
}

// RenderWith returns the markup of a component with child content.
func RenderWith(c templ.Component, children templ.Component) template.HTML {
	return render(c, children)
}

func render(c templ.Component, children templ.Component) template.HTML {
	if c == nil {
		return ""
	}
	ctx := context.Background()
	if children != nil {
		ctx = templ.WithChildren(ctx, children)
	}
	var b bytes.Buffer
	if err := c.Render(ctx, &b); err != nil {
		slog.Error("render ui component", "err", err)
		return ""
	}
	return template.HTML(b.String())
}

// Avatar renders a user avatar with an initial fallback.
func Avatar(src, name, size string) template.HTML {
	return Render(avatarView(src, name, avatarSize(size)))
}

// Badge renders a small status pill. Tone is one of default, primary,
// secondary, info, success, warning or danger.
func Badge(label, tone string) template.HTML {
	return Render(kindBadge(label, badgeVariant(tone)))
}

// Empty renders an empty-state panel.
func Empty(title, description string) template.HTML {
	return Render(emptyPanel(title, description))
}

// Button renders a button with a label. Variant is solid or plain.
func Button(label, variant, tone string, attrs map[string]any) template.HTML {
	// The class belongs on the component prop; spreading it as an attribute
	// would emit a second class attribute.
	class, _ := attrs["class"].(string)
	rest := templ.Attributes{}
	for k, v := range attrs {
		if k != "class" {
			rest[k] = v
		}
	}
	return Render(actionButton(label, buttonVariant(variant, tone), class, rest))
}

// Scripts renders the shadcn component script tag.
func Scripts() template.HTML {
	return Render(scriptsTag())
}

// CardProps describes a content card.
type CardProps struct {
	// RootClass adds classes to the card root.
	RootClass string
	// Meta is the small line above the title.
	Meta string
	// Title is the card title.
	Title string
	// Body holds pre-rendered content.
	Body template.HTML
}

// Card renders a card with arbitrary pre-rendered content.
func Card(p CardProps) template.HTML {
	var b strings.Builder
	b.WriteString(`<div class="card`)
	if p.RootClass != "" {
		b.WriteString(" ")
		b.WriteString(template.HTMLEscapeString(p.RootClass))
	}
	b.WriteString(`">`)
	if p.Meta != "" {
		b.WriteString(`<div class="muted">`)
		b.WriteString(template.HTMLEscapeString(p.Meta))
		b.WriteString(`</div>`)
	}
	if p.Title != "" {
		b.WriteString(`<h3>`)
		b.WriteString(template.HTMLEscapeString(p.Title))
		b.WriteString(`</h3>`)
	}
	b.WriteString(string(p.Body))
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

// Identity is a user row: avatar, name and handle.
func Identity(avatarHTML template.HTML, name, handle string) template.HTML {
	var b strings.Builder
	b.WriteString(`<div class="composer-identity mb-[0.8rem] flex items-center gap-[0.65rem] border-b border-border pb-[0.8rem] leading-[1.25]">`)
	b.WriteString(string(avatarHTML))
	b.WriteString(`<div><strong>`)
	b.WriteString(template.HTMLEscapeString(name))
	b.WriteString(`</strong><div class="muted text-[0.78rem] text-muted-foreground">`)
	b.WriteString(template.HTMLEscapeString(handle))
	b.WriteString(`</div></div></div>`)
	return template.HTML(b.String())
}

func avatarSize(size string) avatar.Size {
	switch size {
	case "lg", "md":
		return avatar.SizeLg
	case "xs", "sm", "":
		return avatar.SizeSm
	default:
		return avatar.SizeDefault
	}
}

func badgeVariant(tone string) badge.Variant {
	switch tone {
	case "danger", "destructive":
		return badge.VariantDestructive
	case "primary":
		return badge.VariantDefault
	case "warning":
		return badge.VariantOutline
	default:
		return badge.VariantSecondary
	}
}

func buttonVariant(variant, tone string) button.Variant {
	if variant == "plain" {
		return button.VariantGhost
	}
	switch tone {
	case "danger", "destructive":
		return button.VariantDestructive
	case "warning":
		return button.VariantOutline
	case "secondary", "info":
		return button.VariantSecondary
	default:
		return button.VariantDefault
	}
}

// initials returns up to two initials for an avatar fallback.
func initials(name string) string {
	fields := strings.Fields(name)
	var b strings.Builder
	for _, f := range fields {
		if b.Len() >= 2 {
			break
		}
		r := []rune(f)
		if len(r) > 0 {
			b.WriteRune(r[0])
		}
	}
	if b.Len() == 0 {
		return "?"
	}
	return strings.ToUpper(b.String())
}
