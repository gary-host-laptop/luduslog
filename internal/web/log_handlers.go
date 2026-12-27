package web

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

// maxLogsPerGame keeps one game's journal navigable and mirrors the cap a
// Backloggd log list has.
const maxLogsPerGame = 100

var logTabs = map[string]bool{"logs": true, "journal": true, "review": true, "library": true}

// Old editor links used game/play/log/time/details for what is now the Logs
// tab. An unknown tab falls back to Logs too.
func logTab(raw string) string {
	switch raw {
	case "game", "play", "log", "time", "details":
		return "logs"
	}
	if logTabs[raw] {
		return raw
	}
	return "logs"
}

func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	_ = r.ParseForm()
	shelf, newForm := r.Form["shelf"]
	selected := ""
	if newForm {
		selected = shelf[0]
	} else if flag := r.FormValue("flag"); flag != "" {
		// Older status forms toggle one flag; removal clears the shelf.
		if r.FormValue("on") != "0" {
			selected = flag
		}
	}
	selected = strings.ToLower(strings.TrimSpace(selected))
	if selected == "__remove__" {
		selected = ""
	}
	if !store.ValidShelf(selected) {
		s.notFound(w, r)
		return
	}
	if err := s.st.SetShelf(r.Context(), u.ID, g.ID, selected); err != nil {
		s.serverError(w, r, err)
		return
	}
	if selected != "" {
		s.st.AddActivity(r.Context(), u.ID, "status", &g.ID, nil, nil, selected+":1", "public")
		label := "Added to " + selected
		if selected == "playing" {
			label = "Started playing"
		}
		s.deliverStatusActivity(r, u, g, label)
	}
	if s.isHTMX(r) {
		if fresh, err := s.st.GameBySlug(r.Context(), g.Slug); err == nil {
			g = fresh
		}
		csrf, _ := r.Context().Value(ctxCSRF).(string)
		s.renderFragment(w, "game", "shelf_status", map[string]any{
			"Slug": g.Slug, "CSRF": csrf, "Shelf": selected, "Game": g,
		})
		return
	}
	if back := safeReturnTo(r.FormValue("return_to")); back != "" {
		s.redirect(w, r, back)
		return
	}
	s.redirect(w, r, "/games/"+g.Slug)
}

func (s *Server) likeGame(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	liked, err := s.st.ToggleGameLike(r.Context(), u.ID, g.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if liked {
		s.st.AddActivity(r.Context(), u.ID, "liked", &g.ID, nil, nil, "", "public")
	} else {
		s.st.RemoveActivity(r.Context(), u.ID, "liked", g.ID)
	}
	if s.isHTMX(r) {
		likes, _ := s.st.GameLikes(r.Context(), g.ID, 0)
		csrf, _ := r.Context().Value(ctxCSRF).(string)
		s.renderFragment(w, "game", "game_like_fragment", map[string]any{
			"Slug": g.Slug, "Liked": liked, "Likes": likes, "CSRF": csrf,
		})
		return
	}
	s.redirect(w, r, "/games/"+g.Slug)
}

// rateGame stores a half-step 5-star rating (1–10) without opening the log
// form. Clearing only removes the rating; it never lowers the play counter.
func (s *Server) rateGame(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	rating := 0.0
	if r.FormValue("clear") != "1" {
		rating = atof(strings.TrimSpace(r.FormValue("rating")))
		if rating <= 0 || rating > 10 {
			s.flash(w, r, "error", "Choose a rating between 1 and 10.")
			s.redirect(w, r, "/games/"+g.Slug)
			return
		}
	}
	if err := s.st.RateGame(r.Context(), u.ID, g.ID, rating); err != nil {
		s.serverError(w, r, err)
		return
	}
	if rating > 0 {
		s.st.AddActivity(r.Context(), u.ID, "rated", &g.ID, nil, nil, strconv.FormatFloat(rating, 'f', -1, 64), "public")
	} else {
		s.st.RemoveActivity(r.Context(), u.ID, "rated", g.ID)
	}
	if s.isHTMX(r) {
		csrf, _ := r.Context().Value(ctxCSRF).(string)
		s.renderFragment(w, "game", "quick_rate", map[string]any{
			"Slug": g.Slug, "UserRating": rating, "StarScale": u.StarScale, "CSRF": csrf,
		})
		return
	}
	if rating > 0 {
		s.flash(w, r, "success", "Rating saved.")
	} else {
		s.flash(w, r, "success", "Rating cleared.")
	}
	s.redirect(w, r, "/games/"+g.Slug)
}

type logFormData struct {
	Page
	Game              *models.Game
	Log               *models.Log
	Logs              []*models.Log
	Rating            float64
	Platforms         []models.Platform
	PlayedOnPlatforms []models.Platform
	Played            int
	Error             string
	Action            string
	Tab               string
	Sessions          []models.Session
	JournalDays       []string
	JournalDay        string
	JournalToday      string
	JournalLatest     string
	JournalStartedAt  string
	JournalFinishedAt string
	JournalMonth      int
	JournalYear       int
	JournalStartYear  int
	JournalEndYear    int
	JournalCalendar   *journalCalendar
	Library           *models.LibraryEntry
	Cover             string
	GameStatus        models.Status
	DefaultStatus     string
	LogCount          int
	MaxLogs           int
	IsNew             bool
	Lists             []*models.List
}

// logPlatformOptions limits the platform pickers to systems the game actually
// released on, keeping a saved value visible if the catalog no longer lists it.
func logPlatformOptions(g *models.Game, l *models.Log) []models.Platform {
	opts := append([]models.Platform{}, g.Platforms...)
	if l == nil {
		return opts
	}
	has := func(id int64) bool {
		for _, p := range opts {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	if l.PlatformID != nil && !has(*l.PlatformID) {
		opts = append(opts, models.Platform{ID: *l.PlatformID, Name: l.PlatformName})
	}
	if l.PlayedOnID != nil && !has(*l.PlayedOnID) {
		opts = append(opts, models.Platform{ID: *l.PlayedOnID, Name: l.PlayedOnName})
	}
	return opts
}

func playedLogStatus(status string) bool {
	return status == "played" || status == "replayed" || status == "completed"
}

// Old defaults used the combined game/played status select. Map those game
// values to played so the new log-only select always has a valid selection.
func playedStatusForForm(v string) string {
	switch v {
	case "playing", "backlog", "wishlist":
		return "played"
	}
	return store.NormalizePlayedStatus(v)
}

// logFormPlayed shows the real counter, defaulting a fresh play-like log to 1.
func (s *Server) logFormPlayed(ctx context.Context, userID, gameID int64, l *models.Log) int {
	st, _ := s.st.StatusFor(ctx, userID, gameID)
	if st.Played > 0 {
		return st.Played
	}
	if l == nil || l.Status == "" || playedLogStatus(l.Status) {
		return 1
	}
	return 0
}

func playedCountFrom(r *http.Request) (int, bool) {
	raw := strings.TrimSpace(r.FormValue("played"))
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	if n < 0 {
		n = 0
	}
	return n, true
}

// formDuration reads the paired hours/minutes fields used by the editor. When
// neither half is present it falls back to the older decimal-hours field so
// API clients and bookmarks keep working.
func formDuration(r *http.Request, name string) float64 {
	_ = r.ParseForm()
	_, hasHours := r.Form[name+"_hours"]
	_, hasMinutes := r.Form[name+"_minutes"]
	if !hasHours && !hasMinutes {
		return atof(r.FormValue(name))
	}
	hours := atof(r.FormValue(name + "_hours"))
	minutes := atof(r.FormValue(name + "_minutes"))
	if hours < 0 {
		hours = 0
	}
	if minutes < 0 {
		minutes = 0
	}
	return (hours*60 + minutes) / 60
}

func formDurationPresent(r *http.Request, name string) bool {
	_ = r.ParseForm()
	if _, ok := r.Form[name+"_hours"]; ok {
		return true
	}
	if _, ok := r.Form[name+"_minutes"]; ok {
		return true
	}
	_, ok := r.Form[name]
	return ok
}

// logEditorData fills the shared parts of the create and edit editors: every
// log for the game, the selected log's journal and library state, and the
// header status the game carries across all logs.
func (s *Server) logEditorData(r *http.Request, u *models.User, g *models.Game, selected *models.Log, tab string) logFormData {
	ctx := r.Context()
	g, _ = s.st.GameDetail(ctx, g)
	data := logFormData{
		Page:          s.page(r, "Log "+g.Title),
		Game:          g,
		Tab:           logTab(tab),
		DefaultStatus: playedStatusForForm(u.DefaultPlayedStatus),
		MaxLogs:       maxLogsPerGame,
	}
	data.Logs, _ = s.st.UserGameLogs(ctx, u.ID, g.ID, true)
	// The editor opens on the original playthrough. Only this view is
	// reordered; the store keeps newest-first for the log page and export.
	sort.SliceStable(data.Logs, func(i, j int) bool {
		if data.Logs[i].CreatedAt.Equal(data.Logs[j].CreatedAt) {
			return data.Logs[i].ID < data.Logs[j].ID
		}
		return data.Logs[i].CreatedAt.Before(data.Logs[j].CreatedAt)
	})
	data.LogCount = len(data.Logs)
	data.Lists, _ = s.st.ListsForUser(ctx, u.ID, true, 100, 0)
	if selected == nil && len(data.Logs) > 0 {
		selected = data.Logs[0]
	}
	data.Log = selected
	data.IsNew = selected == nil || selected.ID == 0
	if !data.IsNew {
		data.Sessions, _ = s.st.SessionsFor(ctx, selected.ID)
		data.Library, _ = s.st.LibraryEntry(ctx, u.ID, g.ID)
		data.Cover = s.st.CoverFor(ctx, u.ID, g.ID)
	}
	data.Platforms = logPlatformOptions(g, selected)
	data.PlayedOnPlatforms = s.st.Platforms(ctx)
	data.Played = s.logFormPlayed(ctx, u.ID, g.ID, selected)
	data.GameStatus, _ = s.st.StatusFor(ctx, u.ID, g.ID)
	if selected != nil {
		data.Rating = selected.Rating
	}
	setJournalCalendar(&data, g.ReleaseYear)
	return data
}

// validCalendarDay normalizes an optional stored date, dropping values that
// cannot be placed on the calendar.
func validCalendarDay(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return ""
	}
	return raw
}

// setJournalCalendar prepares the per-log calendar. Session days, the
// playthrough's start and finish dates and today are marked, and the year
// picker reaches every marked day as well as the game's release.
func setJournalCalendar(data *logFormData, releaseYear int) {
	seen := make(map[string]bool)
	for _, sess := range data.Sessions {
		for _, day := range sess.Days {
			if day = validCalendarDay(day); day != "" && !seen[day] {
				seen[day] = true
				data.JournalDays = append(data.JournalDays, day)
			}
		}
	}
	sort.Strings(data.JournalDays)

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	started := validCalendarDay(logStarted(data.Log))
	finished := validCalendarDay(logFinished(data.Log))
	data.JournalToday = today
	data.JournalStartedAt = started
	data.JournalFinishedAt = finished

	latest := ""
	if len(data.JournalDays) > 0 {
		latest = data.JournalDays[len(data.JournalDays)-1]
	}
	if started > latest {
		latest = started
	}
	if finished > latest {
		latest = finished
	}
	data.JournalLatest = latest

	at := now
	if latest != "" {
		if parsed, err := time.Parse("2006-01-02", latest); err == nil {
			at = parsed
		}
	}
	if data.JournalDay == "" {
		data.JournalDay = latest
		if data.JournalDay == "" {
			data.JournalDay = today
		}
	}
	data.JournalYear = at.Year()
	data.JournalMonth = int(at.Month())

	years := []int{now.Year(), at.Year()}
	for _, day := range data.JournalDays {
		if parsed, err := time.Parse("2006-01-02", day); err == nil {
			years = append(years, parsed.Year())
		}
	}
	for _, day := range []string{started, finished, today} {
		if parsed, err := time.Parse("2006-01-02", day); err == nil {
			years = append(years, parsed.Year())
		}
	}
	minYear, maxYear := years[0], years[0]
	for _, year := range years[1:] {
		if year < minYear {
			minYear = year
		}
		if year > maxYear {
			maxYear = year
		}
	}
	if releaseYear > 0 && releaseYear < minYear {
		minYear = releaseYear
	}
	data.JournalStartYear = minYear
	data.JournalEndYear = maxYear
	if data.JournalEndYear < data.JournalStartYear {
		data.JournalEndYear = data.JournalStartYear
	}

	playDays := make([]store.PlayDay, 0, len(data.JournalDays))
	for _, day := range data.JournalDays {
		playDays = append(playDays, store.PlayDay{Day: day})
	}
	data.JournalCalendar = buildJournalCalendarWithDates(playDays, at, started, finished)
}

func (s *Server) logForm(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	q := r.URL.Query()
	newLog := q.Get("new") == "1"
	tab := q.Get("tab")
	if q.Get("review") == "1" {
		tab = "review"
	}
	var selected *models.Log
	if !newLog {
		if raw := q.Get("log"); raw != "" {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
				if l, err := s.st.LogByID(r.Context(), id); err == nil && l.UserID == u.ID && l.GameID == g.ID {
					selected = l
				}
			}
		}
	}
	data := s.logEditorData(r, u, g, selected, tab)
	if newLog {
		data.Log = &models.Log{UserID: u.ID, GameID: g.ID, Status: data.DefaultStatus}
		data.IsNew = true
		data.Sessions = nil
		data.Library = nil
		data.Cover = ""
		data.Platforms = logPlatformOptions(data.Game, nil)
		data.Played = s.logFormPlayed(r.Context(), u.ID, g.ID, nil)
	}
	if data.IsNew {
		data.Action = "/games/" + g.Slug + "/log"
	} else {
		data.Action = "/logs/" + itoa(data.Log.ID) + "/edit"
	}
	s.render(w, r, "log_form", data)
}

func (s *Server) logEditForm(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	g, _ := s.st.GameByID(r.Context(), l.GameID)
	data := s.logEditorData(r, u, g, l, r.URL.Query().Get("tab"))
	data.Page = s.page(r, "Edit log")
	data.Action = "/logs/" + itoa(id) + "/edit"
	s.render(w, r, "log_form", data)
}

func logInputFrom(r *http.Request, u *models.User, gameID int64) store.LogInput {
	in := store.LogInput{
		UserID:        u.ID,
		GameID:        gameID,
		Name:          strings.TrimSpace(r.FormValue("name")),
		ReviewTitle:   strings.TrimSpace(r.FormValue("review_title")),
		Rating:        atof(r.FormValue("rating")),
		PrimaryRating: r.FormValue("primary_rating") == "1",
		Review:        strings.TrimSpace(r.FormValue("review")),
		Spoiler:       r.FormValue("spoiler") == "1",
		Status:        r.FormValue("status"),
		Replay:        r.FormValue("replay") == "1",
		Mastered:      r.FormValue("mastered") == "1",
		Difficulty:    r.FormValue("difficulty"),
		Ownership:     r.FormValue("ownership"),
		Medium:        r.FormValue("medium"),
		Storefront:    r.FormValue("storefront"),
		StartedAt:     r.FormValue("started_at"),
		FinishedAt:    r.FormValue("finished_at"),
		Playtime:      formDuration(r, "playtime"),
		TimeToFinish:  formDuration(r, "time_to_finish"),
		TimeToExtras:  formDuration(r, "time_to_extras"),
		TimeToMaster:  formDuration(r, "time_to_master"),
		SyncSessions:  r.FormValue("sync_sessions") == "1",
		Language:      r.FormValue("language"),
		Draft:         r.FormValue("draft") == "1",
	}
	in.Status = store.NormalizePlayedStatus(in.Status)
	if v := r.FormValue("platform_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.PlatformID = &id
		}
	}
	if v := r.FormValue("played_on_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.PlayedOnID = &id
		}
	}
	if v := r.FormValue("edition_game_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.EditionGameID = &id
		}
	}
	if in.Rating < 0 {
		in.Rating = 0
	}
	return in
}

// syncLogLibrary keeps the ownership library in step with a saved log: an
// ownership or medium value on the log means the game is in the user's library.
func (s *Server) syncLogLibrary(ctx context.Context, userID, gameID int64, in store.LogInput) {
	if in.Ownership == "" && in.Medium == "" {
		return
	}
	edition := ""
	if in.EditionGameID != nil {
		if eg, err := s.st.GameByID(ctx, *in.EditionGameID); err == nil {
			edition = eg.EditionName
			if edition == "" {
				edition = eg.Title
			}
		}
	}
	s.st.SaveLibraryEntry(ctx, userID, gameID, in.PlatformID, in.Ownership, in.Medium, in.Storefront, edition)
}

func (s *Server) logSubmit(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	in := logInputFrom(r, u, g.ID)
	if strings.TrimSpace(r.FormValue("status")) == "" {
		in.Status = u.DefaultPlayedStatus
	}
	if existing, _ := s.st.UserGameLogs(r.Context(), u.ID, g.ID, true); len(existing) >= maxLogsPerGame && !in.Draft {
		s.flash(w, r, "error", "This game already has the maximum number of logs (100). Delete an old log first.")
		s.redirect(w, r, "/games/"+g.Slug+"/log")
		return
	}
	l, err := s.st.CreateLog(r.Context(), in)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !in.Draft {
		s.syncLogLibrary(r.Context(), u.ID, g.ID, in)
		s.st.CheckBadges(r.Context(), u.ID)
		if in.Review != "" {
			s.notifyMentions(r, u, "log", l.ID, in.Review, "/users/"+u.Username+"/reviews/"+itoa(l.ID))
		}
	}
	s.flash(w, r, "success", "Your log for "+g.Title+" was saved.")
	s.deliverLogActivity(r, u, l)
	if back := safeReturnTo(r.FormValue("return_to")); back != "" {
		s.redirect(w, r, back)
		return
	}
	s.redirect(w, r, "/games/"+g.Slug+"/log?log="+itoa(l.ID)+"&tab=logs")
}

func (s *Server) logEdit(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	in := logInputFrom(r, u, l.GameID)
	if strings.TrimSpace(r.FormValue("status")) == "" {
		in.Status = u.DefaultPlayedStatus
	}
	// Older forms and API clients may not send the title or manual timing
	// fields; an absent field must not wipe stored values.
	if _, ok := r.Form["name"]; !ok {
		in.Name = l.Name
	}
	if !formDurationPresent(r, "time_to_finish") {
		in.TimeToFinish = l.TimeToFinish
	}
	if !formDurationPresent(r, "time_to_extras") {
		in.TimeToExtras = l.TimeToExtras
	}
	if !formDurationPresent(r, "time_to_master") {
		in.TimeToMaster = l.TimeToMaster
	}
	if _, ok := r.Form["rating"]; !ok {
		in.Rating = l.Rating
	}
	if _, ok := r.Form["ownership"]; !ok {
		in.Ownership = l.Ownership
	}
	if _, ok := r.Form["medium"]; !ok {
		in.Medium = l.Medium
	}
	if _, ok := r.Form["primary_rating"]; !ok {
		in.PrimaryRating = l.PrimaryRating
	}
	if _, ok := r.Form["edition_game_id"]; !ok {
		in.EditionGameID = l.EditionGameID
	}
	// Review fields live in their own tab. A Logs submit that omits them must
	// leave the review exactly as it was.
	if _, ok := r.Form["review_title"]; !ok {
		in.ReviewTitle = l.ReviewTitle
	}
	if _, ok := r.Form["review"]; !ok {
		in.Review = l.Review
	}
	if _, ok := r.Form["spoiler"]; !ok {
		in.Spoiler = l.Spoiler
	}
	if _, ok := r.Form["draft"]; !ok {
		in.Draft = l.Draft
	}
	updated, err := s.st.UpdateLog(r.Context(), id, in)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !in.Draft {
		s.syncLogLibrary(r.Context(), u.ID, l.GameID, in)
	}
	s.flash(w, r, "success", "Log updated.")
	s.deliverLogActivity(r, u, updated)
	if to := safeReturnTo(r.FormValue("return_to")); to != "" {
		s.redirect(w, r, to)
		return
	}
	g, _ := s.st.GameByID(r.Context(), l.GameID)
	slug := ""
	if g != nil {
		slug = g.Slug
	}
	s.redirect(w, r, "/games/"+slug+"/log?log="+itoa(id)+"&tab=logs")
}

// logDates updates only a playthrough's start and finish dates. It accepts
// either regular form posts (redirecting back to the journal) or fetch
// requests from the journal calendar.
func (s *Server) logDates(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		if wantsFetch(r) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Log not found."}, "application/json")
			return
		}
		s.notFound(w, r)
		return
	}
	back := safeReturnTo(r.FormValue("return_to"))
	if back == "" {
		back = "/logs/" + itoa(id) + "/edit?tab=journal"
	}
	started := strings.TrimSpace(r.FormValue("started_at"))
	finished := strings.TrimSpace(r.FormValue("finished_at"))
	for _, day := range []string{started, finished} {
		if day == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", day); err != nil {
			s.logDatesError(w, r, "Use a valid date.", back)
			return
		}
	}
	if started != "" && finished != "" && finished < started {
		s.logDatesError(w, r, "Finished date can’t be before the started date.", back)
		return
	}
	if err := s.st.UpdateLogDates(r.Context(), id, u.ID, started, finished); err != nil {
		if err == store.ErrNotFound {
			if wantsFetch(r) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "Log not found."}, "application/json")
				return
			}
			s.notFound(w, r)
			return
		}
		if wantsFetch(r) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save dates."}, "application/json")
			return
		}
		s.serverError(w, r, err)
		return
	}
	if wantsFetch(r) {
		writeJSON(w, http.StatusOK, map[string]string{"started_at": started, "finished_at": finished}, "application/json")
		return
	}
	s.flash(w, r, "success", "Playthrough dates updated.")
	s.redirect(w, r, back)
}

func (s *Server) logDatesError(w http.ResponseWriter, r *http.Request, message, back string) {
	if wantsFetch(r) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": message}, "application/json")
		return
	}
	s.flash(w, r, "error", message)
	s.redirect(w, r, back)
}

// gameSave changes only the game-level Times played counter from the editor's
// game strip. Ratings, shelves and logs are saved by their own actions.
func (s *Server) gameSave(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	ajax := strings.EqualFold(r.Header.Get("X-Requested-With"), "fetch")
	if played, ok := playedCountFrom(r); ok {
		if err := s.st.SetPlayedCount(r.Context(), u.ID, g.ID, played); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if ajax {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.flash(w, r, "success", "Game saved.")
	if back := safeReturnTo(r.FormValue("return_to")); back != "" {
		s.redirect(w, r, back)
		return
	}
	s.redirect(w, r, "/games/"+g.Slug+"/log?tab=logs")
}

// logReviewSave writes the Review tab's fields to one log. It never touches the
// playthrough's dates, status, platform or playtime.
func (s *Server) logReviewSave(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	back := safeReturnTo(r.FormValue("return_to"))
	if back == "" {
		slug := ""
		if l.Game != nil {
			slug = l.Game.Slug
		}
		back = "/games/" + slug + "/log?log=" + itoa(id) + "&tab=review"
	}
	if r.FormValue("clear") == "1" {
		if err := s.st.ClearLogReview(r.Context(), id, u.ID); err != nil {
			s.serverError(w, r, err)
			return
		}
		s.flash(w, r, "success", "Review cleared.")
		s.redirect(w, r, back)
		return
	}
	review, err := s.st.SetLogReview(r.Context(), id, u.ID, store.ReviewInput{
		Title:   strings.TrimSpace(r.FormValue("review_title")),
		Body:    strings.TrimSpace(r.FormValue("review")),
		Spoiler: r.FormValue("spoiler") == "1",
		Draft:   r.FormValue("draft") == "1",
	})
	if err != nil && err != store.ErrNotFound {
		s.serverError(w, r, err)
		return
	}
	if review != nil && !review.Draft {
		s.st.EnsurePosts(r.Context(), []int64{u.ID})
		s.notifyMentions(r, u, "log", review.ID, review.Review, reviewPath(review))
		s.deliverLogActivity(r, u, review)
	}
	if review == nil {
		s.flash(w, r, "success", "Review cleared.")
	} else {
		s.flash(w, r, "success", "Review saved.")
	}
	s.redirect(w, r, back)
}

func (s *Server) logDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || (l.UserID != u.ID && !u.CanModerate()) {
		s.notFound(w, r)
		return
	}
	if l.UserID != u.ID {
		if err := s.st.ModDeleteLog(r.Context(), id); err != nil {
			s.serverError(w, r, err)
			return
		}
		s.deleteCanonicalPost(r, u, "log", id)
		if err := s.st.LogModAction(r.Context(), u.ID, "remove_review", &l.UserID, r.FormValue("reason"), nil); err != nil {
			s.serverError(w, r, err)
			return
		}
		s.flash(w, r, "success", "Log removed.")
		s.redirect(w, r, "/users/"+l.User.Username)
		return
	}
	s.st.DeleteLog(r.Context(), id, l.UserID)
	s.deleteCanonicalPost(r, u, "log", id)
	s.st.RefreshGameStats(r.Context(), l.GameID)
	s.flash(w, r, "success", "Log deleted.")
	s.redirect(w, r, "/users/"+u.Username)
}

func (s *Server) likeLog(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil {
		s.notFound(w, r)
		return
	}
	wasLiked := s.st.HasLikedLog(r.Context(), id, u.ID)
	if err := s.st.LikeLog(r.Context(), id, u.ID, !wasLiked); err != nil {
		s.serverError(w, r, err)
		return
	}
	liked := !wasLiked
	if liked && l.UserID != u.ID {
		s.notifyContext(r, l.UserID, u.ID, "like", "log", id, s.absolute("/users/"+u.Username+"/reviews/"+itoa(id)))
	}
	if s.isHTMX(r) {
		count := s.st.CountLogLikes(r.Context(), id)
		csrf, _ := r.Context().Value(ctxCSRF).(string)
		s.renderFragment(w, "partials", "like_button", map[string]any{"Count": count, "On": liked, "Action": "/logs/" + itoa(id) + "/like", "CSRF": csrf})
		return
	}
	s.redirect(w, r, "/users/"+l.User.Username+"/reviews/"+itoa(id))
}

type sessionsData struct {
	Page
	Log      *models.Log
	Game     *models.Game
	Sessions []models.Session
	Error    string
}

func (s *Server) sessionList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	g, _ := s.st.GameByID(r.Context(), l.GameID)
	sessions, _ := s.st.SessionsForViewer(r.Context(), id, u.ID)
	s.render(w, r, "sessions", sessionsData{Page: s.page(r, "Play sessions"), Log: l, Game: g, Sessions: sessions})
}

func sessionDays(r *http.Request) ([]string, error) {
	days := []string{}
	seen := make(map[string]bool)
	for _, raw := range r.Form["days"] {
		d := strings.TrimSpace(raw)
		if d == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return nil, errors.New("invalid day")
		}
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return nil, errors.New("a session needs at least one day")
	}
	return days, nil
}

func wantsFetch(r *http.Request) bool {
	return r.Header.Get("X-Requested-With") == "fetch"
}

func (s *Server) rejectSessionDays(w http.ResponseWriter, r *http.Request, fallback string) {
	const message = "Add at least one day for this session."
	if wantsFetch(r) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": message}, "application/json")
		return
	}
	s.flash(w, r, "error", message)
	s.redirect(w, r, sessionReturn(r, fallback))
}

func sessionTags(r *http.Request) []string {
	_ = r.ParseForm()
	var tags []string
	for _, raw := range r.Form["tags"] {
		for _, t := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
	}
	return tags
}

// sessionPrivacy honors an explicit choice from the older editors and falls
// back to the account's session activity visibility. Session notes mirror the
// Session visibility setting: private stays private, followers maps to friends,
// and everyone stays public.
func (s *Server) sessionPrivacy(r *http.Request, u *models.User) string {
	if v := r.FormValue("privacy"); v != "" {
		return store.NormalizeNotePrivacy(v)
	}
	visibility := store.DefaultActivityVisibility["session"]
	if m, err := s.st.ActivityVisibility(r.Context(), u.ID); err == nil {
		if v := m["session"]; v != "" {
			visibility = v
		}
	}
	switch visibility {
	case "private":
		return "none"
	case "followers":
		return "friends"
	default:
		return "everyone"
	}
}

// sessionUpdate edits a session after confirming the log belongs to the user.
func (s *Server) sessionUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	sess, err := s.st.SessionByID(r.Context(), id)
	if err != nil {
		s.notFound(w, r)
		return
	}
	days, err := sessionDays(r)
	if err != nil {
		s.rejectSessionDays(w, r, "/logs/"+itoa(sess.LogID)+"/sessions")
		return
	}
	// The journal editor no longer exposes per-session privacy or tags. Keep
	// the values already saved on the session when those fields are absent;
	// older clients that still submit them keep working.
	_ = r.ParseForm()
	notePrivacy := sess.NotePrivacy
	if r.Form.Has("privacy") {
		notePrivacy = s.sessionPrivacy(r, u)
	}
	tags := sess.Tags
	if r.Form.Has("tags") {
		tags = sessionTags(r)
	}
	err = s.st.UpdateSessionFor(r.Context(), id, u.ID, store.SessionInput{
		Note:        strings.TrimSpace(r.FormValue("note")),
		NotePrivacy: notePrivacy,
		Playtime:    formDuration(r, "playtime"),
		Days:        days,
		Tags:        tags,
	})
	if err != nil {
		s.notFound(w, r)
		return
	}
	if wantsFetch(r) {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "log_id": sess.LogID, "days": days}, "application/json")
		return
	}
	s.flash(w, r, "success", "Session updated.")
	s.redirect(w, r, sessionReturn(r, "/logs/"+itoa(sess.LogID)+"/sessions"))
}

func (s *Server) sessionCreate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	days, err := sessionDays(r)
	if err != nil {
		s.rejectSessionDays(w, r, "/logs/"+itoa(id)+"/sessions")
		return
	}
	newID, err := s.st.CreateSession(r.Context(), store.SessionInput{
		LogID:       id,
		Note:        strings.TrimSpace(r.FormValue("note")),
		NotePrivacy: s.sessionPrivacy(r, u),
		Playtime:    formDuration(r, "playtime"),
		Days:        days,
		Tags:        sessionTags(r),
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if wantsFetch(r) {
		writeJSON(w, http.StatusOK, map[string]any{"id": newID, "log_id": id, "days": days}, "application/json")
		return
	}
	s.flash(w, r, "success", "Session added.")
	s.redirect(w, r, sessionReturn(r, "/logs/"+itoa(id)+"/sessions"))
}

// gameSessionCreate logs a session straight from a game page, creating the
// minimal container log first when the user has never logged that game.
func (s *Server) gameSessionCreate(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	l, err := s.st.SessionLogFor(r.Context(), u.ID, g.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	days, err := sessionDays(r)
	if err != nil {
		s.rejectSessionDays(w, r, "/logs/"+itoa(l.ID)+"/sessions")
		return
	}
	newID, err := s.st.CreateSession(r.Context(), store.SessionInput{
		LogID:       l.ID,
		Note:        strings.TrimSpace(r.FormValue("note")),
		NotePrivacy: s.sessionPrivacy(r, u),
		Playtime:    formDuration(r, "playtime"),
		Days:        days,
		Tags:        sessionTags(r),
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if wantsFetch(r) {
		writeJSON(w, http.StatusOK, map[string]any{"id": newID, "log_id": l.ID, "days": days}, "application/json")
		return
	}
	s.flash(w, r, "success", "Session added.")
	s.redirect(w, r, sessionReturn(r, "/logs/"+itoa(l.ID)+"/sessions"))
}

// sessionReturn keeps journal edits inside the editor when it sent a local
// return path, and falls back to the standalone sessions page otherwise.
func sessionReturn(r *http.Request, fallback string) string {
	if to := safeReturnTo(r.FormValue("return_to")); to != "" {
		return to
	}
	if ref := safeReturnTo(r.Header.Get("Referer")); ref != "" && strings.Contains(ref, "/edit") {
		return ref
	}
	return fallback
}

func (s *Server) sessionDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	sess, err := s.st.SessionByID(r.Context(), id)
	if err != nil {
		s.notFound(w, r)
		return
	}
	if err := s.st.DeleteSession(r.Context(), id, u.ID); err != nil {
		s.notFound(w, r)
		return
	}
	s.deleteCanonicalPost(r, u, "session", id)
	s.redirect(w, r, sessionReturn(r, "/logs/"+itoa(sess.LogID)+"/sessions"))
}

// logRename is the editor's log-bar rename action. It changes only the
// display title so the rest of an in-progress edit cannot be lost.
func (s *Server) logRename(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	if err := s.st.RenameLog(r.Context(), id, u.ID, strings.TrimSpace(r.FormValue("name"))); err != nil {
		s.notFound(w, r)
		return
	}
	s.flash(w, r, "success", "Log renamed.")
	s.redirect(w, r, "/logs/"+itoa(id)+"/edit")
}

// logCover stores a custom cover URL for the game in this user's library.
// An empty value clears it and falls back to the catalog cover.
func (s *Server) logCover(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	url := strings.TrimSpace(r.FormValue("cover_url"))
	if url != "" && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		s.flash(w, r, "error", "Cover URLs must start with http:// or https://.")
		s.redirect(w, r, "/logs/"+itoa(id)+"/edit?tab=library")
		return
	}
	if err := s.st.SetCover(r.Context(), u.ID, l.GameID, url); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "Cover updated.")
	s.redirect(w, r, "/logs/"+itoa(id)+"/edit?tab=library")
}

// logDeleteAll removes every trace of the game in this user's account.
func (s *Server) logDeleteAll(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.LogByID(r.Context(), id)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	g, _ := s.st.GameByID(r.Context(), l.GameID)
	if err := s.st.DeleteGameData(r.Context(), u.ID, l.GameID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "All your logs, sessions and library data for this game were deleted.")
	if g != nil {
		s.redirect(w, r, "/games/"+g.Slug)
		return
	}
	s.redirect(w, r, "/games")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
