package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

type composerLogOption struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

type composerTarget struct {
	Game     *models.Game
	Logs     []composerLogOption
	LogLabel string
	Shelf    string
}

type feedComposerData struct {
	User            *models.User
	CSRF            string
	Targets         []composerTarget
	MaxChars        int
	Today           string
	DefaultStatus   string
	DefaultGameID   int64
	DefaultSlug     string
	DefaultLogID    int64
	DefaultLogLabel string
	SearchQuery     string
}

func composerLogLabel(name string, gameTitle string) string {
	if label := strings.TrimSpace(name); label != "" {
		return label
	}
	if t := strings.TrimSpace(gameTitle); t != "" {
		return t + " log"
	}
	return "Playthrough"
}

func composerOptions(logs []store.ComposerLog, gameTitle string) []composerLogOption {
	out := make([]composerLogOption, 0, len(logs))
	for _, l := range logs {
		out = append(out, composerLogOption{ID: l.ID, Label: composerLogLabel(l.Name, gameTitle)})
	}
	return out
}

func (s *Server) composerTargets(ctx context.Context, u *models.User) []composerTarget {
	stored, err := s.st.ComposerTargets(ctx, u.ID, 50)
	if err != nil {
		s.log.Error("composer targets", "err", err)
		return nil
	}
	out := make([]composerTarget, 0, len(stored))
	for _, t := range stored {
		title := ""
		if t.Game != nil {
			title = t.Game.Title
		}
		logs := composerOptions(t.Logs, title)
		label := ""
		if len(logs) > 0 {
			label = logs[0].Label
		}
		out = append(out, composerTarget{Game: t.Game, Shelf: t.Shelf, Logs: logs, LogLabel: label})
	}
	return out
}

func (s *Server) composerData(r *http.Request, u *models.User, targets []composerTarget) feedComposerData {
	maxChars := s.instanceConfig(r.Context()).MaxCommentChars
	if maxChars <= 0 {
		maxChars = 5000
	}
	csrf, _ := r.Context().Value(ctxCSRF).(string)
	data := feedComposerData{
		User:          u,
		CSRF:          csrf,
		Targets:       targets,
		MaxChars:      maxChars,
		Today:         time.Now().Format("2006-01-02"),
		DefaultStatus: playedStatusForForm(u.DefaultPlayedStatus),
		SearchQuery:   strings.TrimSpace(r.URL.Query().Get("q")),
	}
	if len(targets) > 0 {
		t := targets[0]
		if t.Game != nil {
			data.DefaultGameID = t.Game.ID
			data.DefaultSlug = t.Game.Slug
		}
		if len(t.Logs) > 0 {
			data.DefaultLogID = t.Logs[0].ID
			data.DefaultLogLabel = t.Logs[0].Label
		}
	}
	return data
}

// feedComposerTargets renders composer target rows for the search dialog.
func (s *Server) feedComposerTargets(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	targets := []composerTarget{}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) >= 2 {
		games, _, err := s.st.SearchGames(r.Context(), q, 8, 0, u.AdultOptIn)
		if err == nil && len(games) > 0 {
			ids := make([]int64, 0, len(games))
			for i := range games {
				ids = append(ids, games[i].ID)
			}
			logsByGame, logErr := s.st.ComposerLogsForGames(r.Context(), u.ID, ids)
			if logErr != nil {
				s.log.Error("composer search logs", "err", logErr)
			}
			for i := range games {
				game := games[i]
				logs := composerOptions(logsByGame[games[i].ID], game.Title)
				label := ""
				if len(logs) > 0 {
					label = logs[0].Label
				}
				targets = append(targets, composerTarget{Game: &game, Logs: logs, LogLabel: label})
			}
		}
	}
	s.renderFragment(w, "partials", "feed_composer_targets", s.composerData(r, u, targets))
}
