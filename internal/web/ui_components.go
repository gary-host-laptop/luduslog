package web

import (
	"bytes"
	"html/template"
	"strings"

	"luduslog/internal/models"
	"luduslog/internal/ui"
)

// componentFuncs exposes the shadcn-templ components to the html/template pages.
func (s *Server) componentFuncs() template.FuncMap {
	return template.FuncMap{
		"uiAvatar": func(u *models.User, size string) template.HTML {
			if size == "" {
				size = "sm"
			}
			return ui.Avatar(avatarURL(u), displayNameOf(u), size)
		},
		"uiKindBadge":   uiKindBadge,
		"uiStars":       uiStars,
		"uiEmpty":       ui.Empty,
		"uiButton":      ui.Button,
		"feedComposer":  s.feedComposerCard,
		"shadcnScripts": ui.Scripts,
	}
}

func displayNameOf(u *models.User) string {
	if u == nil {
		return "?"
	}
	return u.DisplayNameOrUsername()
}

var kindTones = map[string]string{
	"review":  "primary",
	"log":     "success",
	"session": "info",
	"shelf":   "secondary",
	"like":    "danger",
	"rating":  "warning",
	"list":    "secondary",
	"boost":   "default",
	"follow":  "default",
}

var kindBadgeLabels = map[string]string{
	"review":  "Review",
	"log":     "Log",
	"session": "Session",
	"shelf":   "Shelf",
	"like":    "Like",
	"rating":  "Rating",
	"list":    "List",
	"boost":   "Boost",
	"follow":  "Follow",
}

// uiKindBadge renders the activity kind as a shadcn badge.
func uiKindBadge(kind string) template.HTML {
	label, ok := kindBadgeLabels[kind]
	if !ok {
		return ""
	}
	return ui.Badge(label, kindTones[kind])
}

// uiStars renders a rating with the site's star row.
func uiStars(value float64, scale int) template.HTML {
	if value <= 0 {
		return ""
	}
	return starsHTML(value, scale)
}

// feedComposerCard wraps the feed composer form in a card.
func (s *Server) feedComposerCard(data feedComposerData) template.HTML {
	partials, ok := s.pages["partials"]
	if !ok {
		return ""
	}
	var form bytes.Buffer
	if err := partials.ExecuteTemplate(&form, "feed_composer_form", data); err != nil {
		s.log.Error("render composer form", "err", err)
		return ""
	}
	name := displayNameOf(data.User)
	identity := ui.Identity(ui.Avatar(avatarURL(data.User), name, "md"), name, s.handleFor(data.User))
	var b strings.Builder
	b.WriteString(`<div class="feed-composer-card rounded-[10px] border border-border bg-card p-4 shadow-sm">`)
	b.WriteString(string(identity))
	b.WriteString(form.String())
	b.WriteString(`</div>`)
	return template.HTML(b.String())
}

// handleFor renders the fediverse handle used in the composer identity row.
func (s *Server) handleFor(u *models.User) string {
	if u == nil {
		return ""
	}
	host := strings.TrimPrefix(strings.TrimPrefix(s.cfg.BaseURL, "https://"), "http://")
	host = strings.TrimRight(host, "/")
	return u.Username + "@" + host
}
