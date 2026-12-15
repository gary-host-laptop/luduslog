package web

import (
	"bytes"
	"html/template"
	"math"
	"strings"

	"luduslog/internal/models"
	"luduslog/internal/ui"
)

// goshtosoFuncs exposes the goshtoso components to the html/template pages.
func (s *Server) goshtosoFuncs() template.FuncMap {
	return template.FuncMap{
		"uiAvatar": func(u *models.User, size string) template.HTML {
			if size == "" {
				size = "sm"
			}
			return ui.Avatar(displayNameOf(u), size)
		},
		"uiKindBadge":  uiKindBadge,
		"uiStars":      uiStars,
		"uiEmpty":      ui.Empty,
		"uiButton":     ui.Button,
		"feedComposer": s.feedComposerCard,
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

// uiKindBadge renders the activity kind as a goshtoso badge.
func uiKindBadge(kind string) template.HTML {
	label, ok := kindBadgeLabels[kind]
	if !ok {
		return ""
	}
	return ui.Badge(label, kindTones[kind])
}

// uiStars renders a rating as a goshtoso star row.
func uiStars(value float64, scale int) template.HTML {
	if value <= 0 {
		return ""
	}
	stars := int(math.Round(value / 2))
	if scale != 10 {
		stars = int(math.Round(value))
	}
	if stars > 5 {
		stars = 5
	}
	return ui.Stars(stars, 5, ratingText(value, scale)+" out of 5")
}

// feedComposerCard wraps the feed composer form in a goshtoso card.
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
	identity := ui.Identity(ui.Avatar(name, "md"), name, s.handleFor(data.User))
	return ui.Card(ui.CardProps{
		RootClass: "feed-composer-card",
		Body:      template.HTML(string(identity) + form.String()),
	})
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
