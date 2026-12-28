package web

import (
	"net/url"
	"strconv"

	"github.com/a-h/templ"
	"luduslog/internal/store"
)

// gamesToolbarHidden is a hidden form field carried by the shared games filter
// toolbar. Search uses it to preserve the query and tab; profiles use it to
// preserve the tab, library view and sort state.
type gamesToolbarHidden struct {
	Name  string
	Value string
}

// gamesToolbarData is the shared state rendered by gamesToolbar. Both the
// profile Games/Library tab and the catalog search Games tab use the same
// controls and filter grid.
type gamesToolbarData struct {
	Action       string
	FormAttrs    templ.Attributes
	IsHX         bool
	UseHX        bool
	IsMe         bool
	GameView     string
	Hidden       []gamesToolbarHidden
	GameFiltered int
	StarScale    int
	HasFilters   bool

	GameToggleGamesHref   string
	GameToggleLibraryHref string
	GameResetHref         string

	GameStatus            string
	GamePlayed            string
	GameRating            string
	GameMaxRating         string
	GameOwnership         string
	GameMedium            string
	GameReleasedPlatform  string
	GamePlayedPlatform    string
	GameLoggedPlatform    string
	GamePlayedYear        string
	GameReleaseYear       string
	GameReleaseStatus     string
	GameCategories        []string
	GameTags              []string
	GameMastered          string
	GameCustomCover       string
	GameReleasedPlatforms []string
	GamePlayedPlatforms   []string
	GameLoggedPlatforms   []string
	GamePlayedYears       []int
	GameReleaseYears      []int
	GameCategoryOptions   []string
	GameTagOptions        []string
}

func gamesToolbarHxAttrs(href string, useHX bool) templ.Attributes {
	if !useHX {
		return templ.Attributes{}
	}
	return profileBodyHxAttrs(href)
}

// profileToolbar projects profileData onto the shared toolbar. Keeping this in
// Go keeps the profile template focused on its unique sort/header markup.
func (d profileData) gamesToolbar() gamesToolbarData {
	hidden := []gamesToolbarHidden{{Name: "tab", Value: "games"}}
	if d.GameView == "library" {
		hidden = append(hidden, gamesToolbarHidden{Name: "view", Value: "library"})
	}
	if d.GameSort != "recent" {
		hidden = append(hidden, gamesToolbarHidden{Name: "sort", Value: d.GameSort})
	}
	if d.GameDir != gameSortDefaultDir(d.GameSort) {
		hidden = append(hidden, gamesToolbarHidden{Name: "dir", Value: d.GameDir})
	}
	action := "/users/" + d.Profile.Username
	return gamesToolbarData{
		Action: action,
		FormAttrs: templ.Attributes{
			"hx-get":       action,
			"hx-target":    "#profile-body",
			"hx-select":    "#profile-body",
			"hx-swap":      "outerHTML",
			"hx-push-url":  "true",
			"hx-indicator": "#profile-body",
			"hx-trigger":   "submit",
		},
		IsHX:                  d.IsHX,
		UseHX:                 true,
		IsMe:                  d.IsMe,
		GameView:              d.GameView,
		Hidden:                hidden,
		GameFiltered:          d.GameFiltered,
		StarScale:             d.StarScale,
		GameToggleGamesHref:   d.GameToggleGamesHref,
		GameToggleLibraryHref: d.GameToggleLibraryHref,
		GameResetHref:         d.GameResetHref,
		GameStatus:            d.GameStatus,
		GamePlayed:            d.GamePlayed,
		GameRating:            d.GameRating,
		GameMaxRating:         d.GameMaxRating,
		GameOwnership:         d.GameOwnership,
		GameMedium:            d.GameMedium,
		GameReleasedPlatform:  d.GameReleasedPlatform,
		GamePlayedPlatform:    d.GamePlayedPlatform,
		GameLoggedPlatform:    d.GameLoggedPlatform,
		GamePlayedYear:        d.GamePlayedYear,
		GameReleaseYear:       d.GameReleaseYear,
		GameReleaseStatus:     d.GameReleaseStatus,
		GameCategories:        d.GameCategories,
		GameTags:              d.GameTags,
		GameMastered:          d.GameMastered,
		GameCustomCover:       d.GameCustomCover,
		GameReleasedPlatforms: d.GameReleasedPlatforms,
		GamePlayedPlatforms:   d.GamePlayedPlatforms,
		GameLoggedPlatforms:   d.GameLoggedPlatforms,
		GamePlayedYears:       d.GamePlayedYears,
		GameReleaseYears:      d.GameReleaseYears,
		GameCategoryOptions:   d.GameCategoryOptions,
		GameTagOptions:        d.GameTagOptions,
	}
}

func hasProfileGameFilters(f profileGameFilters) bool {
	return f.Shelf != "" || f.PlayedStatus != "" || f.Rating != "" || f.MaxRating != "" ||
		f.Ownership != "" || f.Medium != "" || f.ReleasedPlatform != "" || f.PlayedPlatform != "" ||
		f.LoggedPlatform != "" || f.PlayedYear != "" || f.ReleaseYear != "" || f.ReleaseStatus != "" ||
		f.Mastered != "" || f.CustomCover != "" || len(f.Categories) > 0 || len(f.Tags) > 0
}

// searchGamesFilterValues encodes the search query, tab, view and active
// toolbar filters. Pagination and the view/reset links all derive from it.
func searchGamesFilterValues(q, view string, f profileGameFilters) url.Values {
	v := url.Values{}
	v.Set("q", q)
	v.Set("tab", "games")
	if view == "library" {
		v.Set("view", "library")
	}
	set := func(key, val string) {
		if val != "" {
			v.Set(key, val)
		}
	}
	set("status", f.Shelf)
	set("played", f.PlayedStatus)
	set("rating", f.Rating)
	set("max_rating", f.MaxRating)
	set("ownership", f.Ownership)
	set("medium", f.Medium)
	set("released_platform", f.ReleasedPlatform)
	set("played_platform", f.PlayedPlatform)
	set("logged_platform", f.LoggedPlatform)
	set("year", f.PlayedYear)
	set("release_year", f.ReleaseYear)
	set("release_status", f.ReleaseStatus)
	set("mastered", f.Mastered)
	set("custom_cover", f.CustomCover)
	for _, c := range f.Categories {
		v.Add("category", c)
	}
	for _, t := range f.Tags {
		v.Add("tag", t)
	}
	return v
}

func searchGamesFilterHref(q, view string, f profileGameFilters, mutate func(url.Values)) string {
	v := searchGamesFilterValues(q, view, f)
	if mutate != nil {
		mutate(v)
	}
	return "/search?" + v.Encode()
}

// searchGamesToolbar builds the shared toolbar for the search Games tab. When
// the viewer is signed in, the filter options come from their game rows; guests
// still get the catalog-only filters but no library view switch.
func searchGamesToolbar(q, view string, f profileGameFilters, rows []store.UserGameRow, starScale int, signedIn bool, total int) gamesToolbarData {
	_, opts := applyProfileGameFilters(rows, profileGameFilters{}, "recent", "desc")
	hidden := []gamesToolbarHidden{
		{Name: "q", Value: q},
		{Name: "tab", Value: "games"},
	}
	if view == "library" {
		hidden = append(hidden, gamesToolbarHidden{Name: "view", Value: "library"})
	}
	return gamesToolbarData{
		Action:                "/search",
		IsMe:                  signedIn,
		GameView:              view,
		Hidden:                hidden,
		GameFiltered:          total,
		StarScale:             starScale,
		GameToggleGamesHref:   searchGamesFilterHref(q, view, f, func(v url.Values) { v.Del("view") }),
		GameToggleLibraryHref: searchGamesFilterHref(q, view, f, func(v url.Values) { v.Set("view", "library") }),
		GameResetHref: searchGamesFilterHref(q, view, f, func(v url.Values) {
			for _, key := range []string{"view", "status", "played", "rating", "max_rating", "ownership", "medium", "released_platform", "played_platform", "logged_platform", "year", "release_year", "release_status", "mastered", "custom_cover", "category", "tag"} {
				v.Del(key)
			}
		}),
		GameStatus:            f.Shelf,
		GamePlayed:            f.PlayedStatus,
		GameRating:            f.Rating,
		GameMaxRating:         f.MaxRating,
		GameOwnership:         f.Ownership,
		GameMedium:            f.Medium,
		GameReleasedPlatform:  f.ReleasedPlatform,
		GamePlayedPlatform:    f.PlayedPlatform,
		GameLoggedPlatform:    f.LoggedPlatform,
		GamePlayedYear:        f.PlayedYear,
		GameReleaseYear:       f.ReleaseYear,
		GameReleaseStatus:     f.ReleaseStatus,
		GameCategories:        f.Categories,
		GameTags:              f.Tags,
		GameMastered:          f.Mastered,
		GameCustomCover:       f.CustomCover,
		GameReleasedPlatforms: opts.ReleasedPlatforms,
		GamePlayedPlatforms:   opts.PlayedPlatforms,
		GameLoggedPlatforms:   opts.LoggedPlatforms,
		GamePlayedYears:       opts.PlayedYears,
		GameReleaseYears:      opts.ReleaseYears,
		GameCategoryOptions:   opts.Categories,
		GameTagOptions:        opts.Tags,
	}
}

// profileGameMatches reports whether one game row passes the profile Games-tab
// filters. Search reuses it so the shared toolbar behaves identically in both
// places.
func profileGameMatches(row store.UserGameRow, f profileGameFilters) bool {
	rating, _ := strconv.Atoi(f.Rating)
	maxRating, _ := strconv.Atoi(f.MaxRating)
	playedYear, _ := strconv.Atoi(f.PlayedYear)
	releaseYear, _ := strconv.Atoi(f.ReleaseYear)
	switch f.Shelf {
	case "played":
		if row.Played < 1 {
			return false
		}
	case "playing":
		if !row.Playing {
			return false
		}
	case "backlog":
		if !row.Backlog {
			return false
		}
	case "wishlist":
		if !row.Wishlist {
			return false
		}
	}
	if f.PlayedStatus != "" && row.PlayedStatus != f.PlayedStatus {
		return false
	}
	if rating > 0 && row.Rating < float64(rating) {
		return false
	}
	if maxRating > 0 && (row.Rating <= 0 || row.Rating > float64(maxRating)) {
		return false
	}
	if f.Ownership != "" && row.Ownership != f.Ownership {
		return false
	}
	if f.Medium != "" && row.Medium != f.Medium {
		return false
	}
	if f.ReleasedPlatform != "" && !containsStr(row.ReleasedPlatforms, f.ReleasedPlatform) {
		return false
	}
	if f.PlayedPlatform != "" && !containsStr(row.PlayedPlatforms, f.PlayedPlatform) {
		return false
	}
	if f.LoggedPlatform != "" && !containsStr(row.LoggedPlatforms, f.LoggedPlatform) {
		return false
	}
	if playedYear > 0 && row.PlayedYear != playedYear {
		return false
	}
	if releaseYear > 0 && (row.Game == nil || row.Game.ReleaseYear != releaseYear) {
		return false
	}
	if f.ReleaseStatus != "" && profileReleaseBucket(row.Game) != f.ReleaseStatus {
		return false
	}
	if len(f.Categories) > 0 && (row.Game == nil || !containsStr(f.Categories, row.Game.Category)) {
		return false
	}
	for _, t := range f.Tags {
		if !containsStr(row.Tags, t) {
			return false
		}
	}
	switch f.Mastered {
	case "only":
		if !row.Mastered {
			return false
		}
	case "none":
		if row.Mastered {
			return false
		}
	}
	switch f.CustomCover {
	case "only":
		if !row.CustomCover {
			return false
		}
	case "none":
		if row.CustomCover {
			return false
		}
	}
	return true
}
