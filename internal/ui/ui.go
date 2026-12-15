// Package ui renders goshtoso components for the html/template pages.
//
// Goshtoso components are templ components. The app pages are html/template, so
// this package renders a component to a string and returns it as template.HTML.
package ui

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"strings"

	"github.com/a-h/templ"
	"github.com/araihu/goshtoso/components/avatar"
	"github.com/araihu/goshtoso/components/badge"
	"github.com/araihu/goshtoso/components/button"
	"github.com/araihu/goshtoso/components/card"
	"github.com/araihu/goshtoso/components/emptystate"
	"github.com/araihu/goshtoso/components/rating"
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

// Avatar renders an initials avatar. The goshtoso image layer needs Alpine.js to
// show and hide, so the app passes no image yet.
func Avatar(name string, size string) template.HTML {
	return Render(avatar.Avatar(avatar.Config{Name: name, Size: avatar.Size(size)}))
}

// Badge renders a small status pill. Tone is one of default, inverse, primary,
// secondary, info, success, warning, danger.
func Badge(label, tone string) template.HTML {
	return Render(badge.Badge(badge.Config{Label: label, Tone: badge.Tone(tone), Size: badge.SizeSM}))
}

// Stars renders a read-only star row. Value is the number of filled stars.
func Stars(value, max int, label string) template.HTML {
	if value <= 0 {
		return ""
	}
	return Render(rating.RatingDisplay(rating.DisplayConfig{
		Value: value,
		Max:   max,
		Label: label,
		Size:  rating.SizeSM,
	}))
}

// Empty renders an empty-state panel.
func Empty(title, description string) template.HTML {
	return Render(emptystate.EmptyState(emptystate.Config{Title: title, Description: description}))
}

// Button renders a button with a label. Variant is solid or plain. Tone is one
// of primary, secondary, alternate, inverse, info, danger, warning, success.
func Button(label, variant, tone string, attrs map[string]any) template.HTML {
	toneName := button.Tone(tone)
	if toneName == "" {
		toneName = button.TonePrimary
	}
	opts := []button.Option{button.WithTone(toneName)}
	if variant == "plain" {
		opts = append(opts, button.WithAppearance(button.AppearancePlain))
	}
	if len(attrs) > 0 {
		opts = append(opts, button.WithAttrs(templ.Attributes(attrs)))
	}
	return RenderWith(button.Button(opts...), templ.Raw(template.HTMLEscapeString(label)))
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
	return Render(card.Card(card.Config{
		RootClass:   p.RootClass,
		Tag:         p.Meta,
		Title:       p.Title,
		Body:        templ.Raw(string(p.Body)),
		Description: "",
	}))
}

// Identity is a user row: avatar, name and handle.
func Identity(avatarHTML template.HTML, name, handle string) template.HTML {
	var b strings.Builder
	b.WriteString(`<div class="composer-identity">`)
	b.WriteString(string(avatarHTML))
	b.WriteString(`<div><strong>`)
	b.WriteString(template.HTMLEscapeString(name))
	b.WriteString(`</strong><div class="muted">`)
	b.WriteString(template.HTMLEscapeString(handle))
	b.WriteString(`</div></div></div>`)
	return template.HTML(b.String())
}
