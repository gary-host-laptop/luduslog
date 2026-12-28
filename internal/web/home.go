package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

type homeData struct {
	Page
	Trending    []models.Game
	ComingSoon  []comingSoonItem
	Sleepers    []models.Game
	Anticipated []models.Game
	Reviews     []*models.Log
	Lists       []*models.List
	News        []models.News
	GamesCount  int
}

type comingSoonItem struct {
	Game       models.Game
	Wishlisted bool
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	allowAdult := u != nil && u.AdultOptIn
	trending, _ := s.st.RecentlyTrending(r.Context(), 7)
	sleepers, _ := s.st.SleeperHits(r.Context(), 6)
	coming, _ := s.st.UpcomingGames(r.Context(), 8, allowAdult)
	var comingSoon []comingSoonItem
	for _, g := range coming {
		wishlisted := false
		if u != nil {
			if status, err := s.st.StatusFor(r.Context(), u.ID, g.ID); err == nil {
				wishlisted = status.Wishlist
			}
		}
		comingSoon = append(comingSoon, comingSoonItem{Game: g, Wishlisted: wishlisted})
	}
	anticipated, _ := s.st.RecentlyAnticipated(r.Context(), 6, 30, allowAdult)
	reviews, _ := s.st.RecentReviews(r.Context(), 4)
	lists, _ := s.st.PopularLists(r.Context(), 4)
	var news []models.News
	if nrows, nerr := s.st.DB.QueryContext(r.Context(), `SELECT id,title,body,created_at FROM news ORDER BY created_at DESC LIMIT 1`); nerr == nil {
		defer nrows.Close()
		for nrows.Next() {
			var n models.News
			var created string
			if nrows.Scan(&n.ID, &n.Title, &n.Body, &created) == nil {
				n.CreatedAt = parseTimeSafe(created)
				news = append(news, n)
			}
		}
	}
	data := homeData{
		Page:        s.page(r, ""),
		Trending:    trending,
		ComingSoon:  comingSoon,
		Sleepers:    sleepers,
		Anticipated: anticipated,
		Reviews:     reviews,
		Lists:       lists,
		News:        news,
	}
	s.render(w, r, "home", data)
}

type gamesData struct {
	Page
	Games       []models.Game
	Total       int
	Facets      store.Facets
	Q           string
	Tags        []string
	Platforms   []string
	Categories  []string
	Statuses    []string
	Years       []string
	YearFrom    string
	YearTo      string
	Release     string
	Company     string
	Sort        string
	Dir         string
	MinRating   string
	MaxRating   string
	View        string
	YearGroups  []yearGroup
	RatingFrom  string
	RatingTo    string
	SortOptions []sortLink
	SortDirHref string
	SortDirAsc  bool

	FriendsOnly bool
	HideOwned   bool
	NoStatus    bool
	PageNum     int
	Pages       int
	BaseQuery   string
	Friends     []*models.User
	LoggedIn    bool
}

type sortLink struct {
	Label string
	Href  string
	On    bool
}

type yearGroup struct {
	Label string
	Years []int
}

func (s *Server) gamesIndex(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	q := r.URL.Query()
	tags := nonEmpty(q["tag"])
	tags = append(tags, nonEmpty(q["genre"])...)
	tags = append(tags, nonEmpty(q["theme"])...)
	f := store.GameFilter{
		Q:               strings.TrimSpace(q.Get("q")),
		Tags:            tags,
		Categories:      nonEmpty(q["category"]),
		YearFrom:        atoi(q.Get("from")),
		YearTo:          atoi(q.Get("to")),
		Release:         q.Get("release"),
		Company:         q.Get("company"),
		MinRating:       atof(q.Get("min_rating")),
		MaxRating:       atof(q.Get("max_rating")),
		Statuses:        nonEmpty(q["status"]),
		Ownership:       q.Get("ownership"),
		Medium:          q.Get("medium"),
		Sort:            q.Get("sort"),
		Dir:             q.Get("dir"),
		FriendsOnly:     q.Get("friends") == "1",
		HideOwned:       q.Get("hide_owned") == "1",
		NoStatus:        q.Get("no_status") == "1",
		ExcludeEditions: true,
		Limit:           60,
	}
	for _, p := range q["platform"] {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil {
			f.Platforms = append(f.Platforms, id)
		}
	}
	if u != nil {
		f.UserID = u.ID
		f.IncludeAdult = u.AdultOptIn
	}
	page := atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	f.Offset = (page - 1) * f.Limit
	games, total, err := s.st.ListGames(r.Context(), f)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	facets := s.st.GameFacets(r.Context())
	pages := (total + f.Limit - 1) / f.Limit
	base := url.Values{}
	for k, v := range q {
		if k == "page" {
			continue
		}
		for _, x := range v {
			base.Add(k, x)
		}
	}
	data := gamesData{
		Page:        s.page(r, "Games"),
		Games:       games,
		Total:       total,
		Facets:      facets,
		Q:           f.Q,
		Tags:        f.Tags,
		Categories:  f.Categories,
		Statuses:    f.Statuses,
		YearFrom:    q.Get("from"),
		YearTo:      q.Get("to"),
		Release:     f.Release,
		Company:     f.Company,
		Sort:        f.Sort,
		Dir:         f.Dir,
		MinRating:   q.Get("min_rating"),
		MaxRating:   q.Get("max_rating"),
		RatingFrom:  strconv.FormatFloat(f.MinRating/2, 'f', -1, 64),
		RatingTo:    "5",
		FriendsOnly: f.FriendsOnly,
		HideOwned:   f.HideOwned,
		NoStatus:    f.NoStatus,
		PageNum:     page,
		Pages:       pages,
		BaseQuery:   base.Encode(),
		LoggedIn:    u != nil,
	}
	for _, p := range f.Platforms {
		data.Platforms = append(data.Platforms, strconv.FormatInt(p, 10))
	}
	if f.MaxRating > 0 {
		data.RatingTo = strconv.FormatFloat(f.MaxRating/2, 'f', -1, 64)
	}
	for i := len(facets.Years) - 1; i >= 0; i-- {
		y := facets.Years[i]
		n := len(data.YearGroups)
		if n > 0 && y/10 == data.YearGroups[n-1].Years[0]/10 {
			data.YearGroups[n-1].Years = append(data.YearGroups[n-1].Years, y)
			continue
		}
		data.YearGroups = append(data.YearGroups, yearGroup{Years: []int{y}})
	}
	for i := range data.YearGroups {
		data.YearGroups[i].Label = strconv.Itoa(data.YearGroups[i].Years[0]/10*10) + "s"
	}
	curSort := f.Sort
	if curSort == "" {
		curSort = "popular"
	}
	curDir := f.Dir
	if curDir == "" {
		curDir = "desc"
	}
	filterBase := url.Values{}
	for k, v := range q {
		if k == "page" || k == "sort" || k == "dir" {
			continue
		}
		for _, x := range v {
			filterBase.Add(k, x)
		}
	}
	sortHref := func(sortKey, dir string) string {
		values := url.Values{}
		for k, vv := range filterBase {
			for _, x := range vv {
				values.Add(k, x)
			}
		}
		values.Set("sort", sortKey)
		values.Set("dir", dir)
		return "/games?" + values.Encode()
	}
	for _, opt := range []struct{ key, label string }{
		{"popular", "Popularity"},
		{"rating", "Rating"},
		{"released", "Release date"},
		{"trending", "Trending"},
	} {
		data.SortOptions = append(data.SortOptions, sortLink{Label: opt.label, Href: sortHref(opt.key, curDir), On: curSort == opt.key})
	}
	flipDir := "asc"
	if curDir == "asc" {
		flipDir = "desc"
		data.SortDirAsc = true
	}
	data.SortDirHref = sortHref(curSort, flipDir)
	if u != nil {
		data.Friends, _ = s.st.Following(r.Context(), u.ID, 50, 0)
	}
	if s.isHTMX(r) {
		s.renderFragment(w, "games", "games_layout", data)
		return
	}
	s.render(w, r, "games", data)
}

type gameData struct {
	Page
	Game         *models.Game
	Status       models.Status
	UserLog      *models.Log
	UserRating   float64
	Histogram    map[int]int
	HistogramMax int
	Reviews      []*models.Log
	ReviewTotal  int
	Lists        []*models.List
	Friends      []friendInteraction
	Covers       map[int64]string
	MyCover      string
	AdultBlocked bool
	LoggedIn     bool
	Owned        *models.LibraryEntry
	InLists      []*models.List
	MyLists      []*models.List
	Hidden       bool
}

type friendInteraction struct {
	User        *models.User
	Rating      float64
	Status      models.Status
	Description string
}

func friendInteractionDescription(username string, rating float64, scale int, st models.Status) string {
	parts := make([]string, 0, 3)
	if rating > 0 {
		outOf := "5"
		if scale == 10 {
			outOf = "10"
		}
		parts = append(parts, "rated it "+ratingText(rating, scale)+"/"+outOf)
	}
	switch st.Shelf {
	case "playing":
		parts = append(parts, "is playing it")
	case "played":
		parts = append(parts, "has played it")
	case "backlog":
		parts = append(parts, "has it in their backlog")
	case "wishlist":
		parts = append(parts, "wants it on their wishlist")
	default:
		if st.Played > 0 {
			parts = append(parts, "has played it")
		}
	}
	if len(parts) == 0 {
		return username + " interacted with this game"
	}
	return username + " " + strings.Join(parts, ", ")
}

func (s *Server) gamePage(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	g, err := s.st.GameBySlug(r.Context(), slug)
	if err == store.ErrNotFound {
		s.notFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	u := currentUser(r)
	if g.Adult && (u == nil || !u.AdultOptIn) {
		s.render(w, r, "adult_gate", adultGateData{Page: s.page(r, g.Title), Game: g})
		return
	}
	g, err = s.st.GameDetail(r.Context(), g)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := gameData{
		Page:      s.page(r, g.Title),
		Game:      g,
		Histogram: s.st.RatingDistribution(r.Context(), g.ID),
		Covers:    s.st.PlayerCovers(r.Context(), g.ID),
	}
	for _, n := range data.Histogram {
		if n > data.HistogramMax {
			data.HistogramMax = n
		}
	}
	data.Reviews, data.ReviewTotal, _ = s.st.ReviewsForGame(r.Context(), g.ID, "likes", 4, 0)
	data.Lists, _ = s.st.ListsContainingGame(r.Context(), g.ID, 4)
	if u != nil {
		data.LoggedIn = true
		data.Status, _ = s.st.StatusFor(r.Context(), u.ID, g.ID)
		data.UserRating = s.st.RatingForUser(r.Context(), u.ID, g.ID)
		data.MyCover = s.st.CoverFor(r.Context(), u.ID, g.ID)
		data.Hidden = s.st.IsGameHidden(r.Context(), u.ID, g.ID)
		if l, err := s.st.LatestLogFor(r.Context(), u.ID, g.ID); err == nil {
			data.UserLog = l
		}
		if e, err := s.st.LibraryEntry(r.Context(), u.ID, g.ID); err == nil {
			data.Owned = e
		}
		data.MyLists, _ = s.st.ListsForUser(r.Context(), u.ID, true, 50, 0)
		for _, fi := range s.st.FriendsWhoInteracted(r.Context(), u.ID, g.ID, 8) {
			data.Friends = append(data.Friends, friendInteraction{
				User:        fi.User,
				Rating:      fi.Rating,
				Status:      fi.Status,
				Description: friendInteractionDescription(fi.User.Username, fi.Rating, data.StarScale, fi.Status),
			})
		}
	}
	s.render(w, r, "game", data)
}

// gameRelated shows the full list behind a "See all" link in the related games
// section. Series comes from the franchise; the other groups are the complete
// relation lists already loaded with the game.
func (s *Server) gameRelated(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err == store.ErrNotFound {
		s.notFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	u := currentUser(r)
	if g.Adult && (u == nil || !u.AdultOptIn) {
		s.render(w, r, "adult_gate", adultGateData{Page: s.page(r, g.Title), Game: g})
		return
	}
	g, err = s.st.GameDetail(r.Context(), g)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	var games []models.Game
	var heading string
	switch r.PathValue("kind") {
	case "parents":
		heading = ancestorTab(g.Category)
		for _, p := range g.Parents {
			games = append(games, *p)
		}
	case "series":
		heading = "Series"
		games, _ = s.st.SeriesGames(r.Context(), g.Franchise, 500)
	case "remakes":
		heading, games = "Remakes", g.Remakes
	case "updates":
		heading, games = "Updates", g.Updates
	case "ports":
		heading, games = "Ports", g.Ports
	case "editions":
		heading, games = "Editions & extras", g.Editions
	case "bundles":
		heading, games = "Bundles", g.Bundles
	default:
		s.notFound(w, r)
		return
	}

	s.render(w, r, "game_related", gameRelatedData{Page: s.page(r, heading+" · "+g.Title), Game: g, Heading: heading, Games: games})
}

type reviewsData struct {
	Page
	Reviews     []*models.Log
	Total       int
	Tab         string
	Sort        string
	Dir         string
	PageNum     int
	Pages       int
	Base        string
	BaseQuery   string
	Game        *models.Game
	LoggedIn    bool
	SortOptions []sortLink
	SortDirHref string
	SortDirAsc  bool
}

func reviewTab(raw string) string {
	switch raw {
	case "friends", "following":
		return raw
	default:
		return "all"
	}
}

// reviewSort maps both the current sort keys and legacy URLs to a public key
// plus a store sort key and direction.
func reviewSort(rawSort, rawDir, defaultSort string) (key, dir, storeKey string) {
	key, dir = defaultSort, "desc"
	switch rawSort {
	case "popularity", "date", "rating":
		key = rawSort
	case "popular", "likes":
		key, dir = "popularity", "desc"
	case "oldest":
		key, dir = "date", "asc"
	case "newest", "new":
		key, dir = "date", "desc"
	}
	if rawDir == "asc" || rawDir == "desc" {
		dir = rawDir
	}
	return key, dir, key
}

// sortLinkURL builds a sort URL for the feed-style sort menu. Query params are
// ordered like the rest of the site (tab, sort, dir) for stable links.
func sortLinkURL(base, tab, sortKey, dir string) string {
	return base + "?tab=" + url.QueryEscape(tab) + "&sort=" + url.QueryEscape(sortKey) + "&dir=" + url.QueryEscape(dir)
}

// reviewSortOptions returns the dropdown options for the reviews feed.
func reviewSortOptions(base, tab, sortKey, dir string) []sortLink {
	return []sortLink{
		{Label: "Popularity", Href: sortLinkURL(base, tab, "popularity", dir), On: sortKey == "popularity"},
		{Label: "Date", Href: sortLinkURL(base, tab, "date", dir), On: sortKey == "date"},
		{Label: "Rating", Href: sortLinkURL(base, tab, "rating", dir), On: sortKey == "rating"},
	}
}

// listSortOptions is reviewSortOptions without the rating option.
func listSortOptions(base, tab, sortKey, dir string) []sortLink {
	return []sortLink{
		{Label: "Popularity", Href: sortLinkURL(base, tab, "popularity", dir), On: sortKey == "popularity"},
		{Label: "Date", Href: sortLinkURL(base, tab, "date", dir), On: sortKey == "date"},
	}
}

// reviewSortDirHref flips the current direction while keeping the sort key.
func reviewSortDirHref(base, tab, sortKey, dir string) string {
	flip := "asc"
	if dir == "asc" {
		flip = "desc"
	}
	return sortLinkURL(base, tab, sortKey, flip)
}

func (s *Server) reviewsPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	tab := reviewTab(r.URL.Query().Get("tab"))
	sortKey, dir, storeSort := reviewSort(r.URL.Query().Get("sort"), r.URL.Query().Get("dir"), "date")
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	var viewer int64
	if u != nil {
		viewer = u.ID
	}
	reviews, total, err := s.st.ReviewsFeedSorted(r.Context(), viewer, tab, 0, storeSort, dir, 30, (page-1)*30)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	base := url.Values{"tab": {tab}, "sort": {sortKey}, "dir": {dir}}
	data := reviewsData{
		Page:      s.page(r, "Reviews"),
		Reviews:   reviews,
		Total:     total,
		Tab:       tab,
		Sort:      sortKey,
		Dir:       dir,
		PageNum:   page,
		Pages:     (total + 29) / 30,
		Base:      "/reviews",
		BaseQuery: base.Encode(),
		LoggedIn:  u != nil,
	}
	data.SortOptions = reviewSortOptions("/reviews", tab, sortKey, dir)
	data.SortDirHref = reviewSortDirHref("/reviews", tab, sortKey, dir)
	data.SortDirAsc = dir == "asc"
	s.render(w, r, "reviews", data)
}

func (s *Server) gameReviews(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err == store.ErrNotFound {
		s.notFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	u := currentUser(r)
	if g.Adult && (u == nil || !u.AdultOptIn) {
		s.render(w, r, "adult_gate", adultGateData{Page: s.page(r, g.Title), Game: g})
		return
	}
	tab := reviewTab(r.URL.Query().Get("tab"))
	sortKey, dir, storeSort := reviewSort(r.URL.Query().Get("sort"), r.URL.Query().Get("dir"), "popularity")
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	var viewer int64
	if u != nil {
		viewer = u.ID
	}
	reviews, total, err := s.st.ReviewsFeedSorted(r.Context(), viewer, tab, g.ID, storeSort, dir, 20, (page-1)*20)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	base := url.Values{"tab": {tab}, "sort": {sortKey}, "dir": {dir}}
	data := reviewsData{
		Page:      s.page(r, "Reviews of "+g.Title),
		Reviews:   reviews,
		Total:     total,
		Tab:       tab,
		Sort:      sortKey,
		Dir:       dir,
		Game:      g,
		PageNum:   page,
		Pages:     (total + 19) / 20,
		Base:      "/games/" + g.Slug + "/reviews",
		BaseQuery: base.Encode(),
		LoggedIn:  u != nil,
	}
	data.SortOptions = reviewSortOptions("/games/"+g.Slug+"/reviews", tab, sortKey, dir)
	data.SortDirHref = reviewSortDirHref("/games/"+g.Slug+"/reviews", tab, sortKey, dir)
	data.SortDirAsc = dir == "asc"
	s.render(w, r, "reviews", data)
}

type searchData struct {
	Page
	Q         string
	Tab       string
	PageNum   int
	Pages     int
	Total     int
	BaseQuery string
	Games     []models.Game
	Remote    []models.Game
	Users     []*models.User
	Lists     []models.List
	Reviews   []*models.Log
	Toolbar   gamesToolbarData
}

func (s *Server) searchPage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	tab := query.Get("tab")
	switch tab {
	case "games", "reviews", "people", "lists":
	default:
		tab = "games"
	}
	page := atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	u := currentUser(r)
	includeAdult := u != nil && u.AdultOptIn
	data := searchData{Page: s.page(r, "Search"), Q: q, Tab: tab, PageNum: page}
	data.SearchTab = tab
	base := url.Values{"q": {q}, "tab": {tab}}
	data.BaseQuery = base.Encode()
	if q != "" {
		const limit = 30
		offset := (page - 1) * limit
		var total int
		var err error
		if tab == "games" {
			filters := parseProfileGameFilters(query)
			view := "games"
			if u != nil && query.Get("view") == "library" {
				view = "library"
			}
			var rows []store.UserGameRow
			if u != nil {
				rows, _ = s.st.UserGameRows(r.Context(), u.ID)
			}
			active := view == "library" || hasProfileGameFilters(filters)
			rawTotal := 0
			if active {
				all, _ := s.st.SearchGamesAll(r.Context(), q, includeAdult)
				rawTotal = len(all)
				rowByID := make(map[int64]store.UserGameRow, len(rows))
				for _, row := range rows {
					if row.Game != nil {
						rowByID[row.Game.ID] = row
					}
				}
				filtered := make([]models.Game, 0, len(all))
				for _, g := range all {
					row, ok := rowByID[g.ID]
					if !ok {
						row = store.UserGameRow{Game: &g}
					} else {
						row.Game = &g
					}
					if view == "library" && !row.InLibrary {
						continue
					}
					if !profileGameMatches(row, filters) {
						continue
					}
					filtered = append(filtered, g)
				}
				total = len(filtered)
				if offset < len(filtered) {
					end := offset + limit
					if end > len(filtered) {
						end = len(filtered)
					}
					data.Games = filtered[offset:end]
				}
			} else {
				data.Games, rawTotal, err = s.st.SearchGames(r.Context(), q, limit, offset, includeAdult)
				total = rawTotal
			}
			if err != nil {
				s.serverError(w, r, err)
				return
			}
			data.Total = total
			data.Pages = (total + limit - 1) / limit
			data.BaseQuery = searchGamesFilterValues(q, view, filters).Encode()
			hasFilters := view == "library" || hasProfileGameFilters(filters)
			data.Toolbar = searchGamesToolbar(q, view, filters, rows, data.StarScale, u != nil, total)
			data.Toolbar.HasFilters = hasFilters
			if page == 1 && rawTotal == 0 && s.igdb != nil {
				remote, _ := s.igdb.Search(r.Context(), q, 6)
				for _, g := range remote {
					// Editions belong under their parent, not as separate suggestions.
					if g.ParentIGDBID == 0 {
						data.Remote = append(data.Remote, g)
					}
				}
			}
		} else {
			switch tab {
			case "reviews":
				data.Reviews, total, err = s.st.SearchReviews(r.Context(), q, limit, offset, includeAdult)
			case "people":
				data.Users, total, err = s.st.SearchUsers(r.Context(), q, limit, offset)
			case "lists":
				data.Lists, total, err = s.st.SearchLists(r.Context(), q, limit, offset)
			}
			if err != nil {
				s.serverError(w, r, err)
				return
			}
			data.Total = total
			data.Pages = (total + limit - 1) / limit
		}
	}
	s.render(w, r, "search", data)
}

func (s *Server) about(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "about", struct{ Page }{s.page(r, "About")})
}

func nonEmpty(vals []string) []string {
	var out []string
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
