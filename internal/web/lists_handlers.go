package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

type listData struct {
	Page
	List        *models.List
	Entries     []models.ListEntry
	IsOwner     bool
	Liked       bool
	Games       []models.Game
	Note        string
	Error       string
	Action      string
	Folders     []models.Folder
	Query       string
	Results     []models.Game
	PublicURL   string
	View        string
	Sort        string
	Dir         string
	SortOptions []sortLink
	ViewOptions []listViewOption
	DirOptions  []listViewOption
	Played      map[int64]bool
	PlayedCount int
	ProgressPct int
	GaugeOffset float64
	SortDirHref string
	SortDirAsc  bool
	Comments    []*models.Comment
	CanReply    bool
}

type listViewOption struct {
	Value  string
	Label  string
	Href   string
	Active bool
}

type listsData struct {
	Page
	Lists       []*models.List
	Total       int
	Tab         string
	Sort        string
	Dir         string
	PageNum     int
	Pages       int
	Base        string
	BaseQuery   string
	LoggedIn    bool
	SortOptions []sortLink
	SortDirHref string
	SortDirAsc  bool
}

func listTab(raw string) string {
	switch raw {
	case "friends", "following":
		return raw
	default:
		return "all"
	}
}

// listSort maps the current sort keys and legacy URLs to a public key and
// direction. Only whitelisted keys and directions reach the store.
func listSort(rawSort, rawDir string) (key, dir string) {
	key, dir = "popularity", "desc"
	switch rawSort {
	case "popularity", "date":
		key = rawSort
	case "popular", "likes":
		key, dir = "popularity", "desc"
	case "newest", "new":
		key, dir = "date", "desc"
	case "oldest":
		key, dir = "date", "asc"
	}
	if rawDir == "asc" || rawDir == "desc" {
		dir = rawDir
	}
	return key, dir
}

func (s *Server) listsDiscover(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	tab := listTab(r.URL.Query().Get("tab"))
	sortKey, dir := listSort(r.URL.Query().Get("sort"), r.URL.Query().Get("dir"))
	page := atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	var viewer int64
	if u != nil {
		viewer = u.ID
	}
	lists, total, err := s.st.ListsFeedSorted(r.Context(), viewer, tab, sortKey, dir, 30, (page-1)*30)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	base := url.Values{"tab": {tab}, "sort": {sortKey}, "dir": {dir}}
	data := listsData{
		Page:      s.page(r, "Lists"),
		Lists:     lists,
		Total:     total,
		Tab:       tab,
		Sort:      sortKey,
		Dir:       dir,
		PageNum:   page,
		Pages:     (total + 29) / 30,
		Base:      "/lists",
		BaseQuery: base.Encode(),
		LoggedIn:  u != nil,
	}
	data.SortOptions = listSortOptions("/lists", tab, sortKey, dir)
	data.SortDirHref = reviewSortDirHref("/lists", tab, sortKey, dir)
	data.SortDirAsc = dir == "asc"
	s.render(w, r, "lists_discover", data)
}

func listViewMode(r *http.Request) string {
	if c, err := r.Cookie("luduslog_list_view"); err == nil {
		switch c.Value {
		case "grid", "list", "table":
			return c.Value
		}
	}
	return "grid"
}

func normalizeListPageSort(sort string) string {
	switch sort {
	case "user", "title", "popularity", "release", "trending", "user_rating", "game_rating", "playtime":
		return sort
	default:
		return ""
	}
}

func normalizeListPageDir(sort, dir string) string {
	if sort == "user" {
		return "asc"
	}
	if dir == "asc" || dir == "desc" {
		return dir
	}
	switch sort {
	case "title":
		return "asc"
	default:
		return "desc"
	}
}

func listPageSortOptions(base, current, dir string) []sortLink {
	opts := []struct{ value, label string }{
		{"user", "User order"},
		{"title", "Game title"},
		{"popularity", "Popularity"},
		{"release", "Release date"},
		{"trending", "Trending"},
		{"user_rating", "User's rating"},
		{"game_rating", "Game rating"},
		{"playtime", "Time played"},
	}
	out := make([]sortLink, 0, len(opts))
	for _, o := range opts {
		v := url.Values{}
		v.Set("sort", o.value)
		d := dir
		if o.value == "user" {
			d = "asc"
		}
		v.Set("dir", d)
		out = append(out, sortLink{Label: o.label, Href: base + "?" + v.Encode(), On: o.value == current})
	}
	return out
}

func listPageDirHref(base, sort, dir string) string {
	v := url.Values{}
	v.Set("sort", sort)
	if dir == "asc" {
		v.Set("dir", "desc")
	} else {
		v.Set("dir", "asc")
	}
	return base + "?" + v.Encode()
}

func listPageViewOptions(base, sort, dir, current string) []listViewOption {
	opts := []struct{ value, label string }{{"list", "List"}, {"grid", "Grid"}, {"table", "Table"}}
	out := make([]listViewOption, 0, len(opts))
	for _, o := range opts {
		v := url.Values{}
		v.Set("sort", sort)
		v.Set("dir", dir)
		v.Set("view", o.value)
		out = append(out, listViewOption{Value: o.value, Label: o.label, Href: base + "?" + v.Encode(), Active: o.value == current})
	}
	return out
}

func (s *Server) listPage(w http.ResponseWriter, r *http.Request) {
	owner, err := s.st.UserByUsername(r.Context(), r.PathValue("name"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	l, err := s.st.ListByUserSlug(r.Context(), owner.ID, r.PathValue("slug"), true)
	if err != nil {
		s.notFound(w, r)
		return
	}
	viewer := currentUser(r)
	isOwner := viewer != nil && viewer.ID == owner.ID
	if !s.canViewPrivateProfile(r, owner, viewer) {
		s.notFound(w, r)
		return
	}
	if l.Privacy == "private" && !isOwner {
		s.notFound(w, r)
		return
	}
	if l.Privacy == "personal" && !isOwner {
		ok, approved := false, false
		if viewer != nil {
			ok, approved = s.st.IsFollowing(r.Context(), viewer.ID, owner.ID)
		}
		if !ok || !approved {
			s.notFound(w, r)
			return
		}
	}

	sort := normalizeListPageSort(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = normalizeListPageSort(l.DefaultSort)
		if sort == "" {
			sort = "user"
		}
	}
	dir := r.URL.Query().Get("dir")
	if dir == "" && normalizeListPageSort(r.URL.Query().Get("sort")) == "" {
		dir = l.SortDir
	}
	dir = normalizeListPageDir(sort, dir)
	view := listViewMode(r)
	if v := r.URL.Query().Get("view"); v == "grid" || v == "list" || v == "table" {
		view = v
		http.SetCookie(w, &http.Cookie{Name: "luduslog_list_view", Value: view, Path: "/", MaxAge: 365 * 24 * 60 * 60, HttpOnly: false, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	}

	entries, err := s.st.ListEntriesSorted(r.Context(), l.ID, owner.ID, sort, dir)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	liked := false
	var viewerID int64
	if viewer != nil {
		viewerID = viewer.ID
		liked = s.st.HasLikedList(r.Context(), l.ID, viewer.ID)
	}
	played, playedCount, _ := s.st.ListPlayedGameIDs(r.Context(), l.ID, viewerID)
	progressPct := 0
	if len(entries) > 0 {
		progressPct = (playedCount * 100) / len(entries)
	}
	// 300-degree speedometer arc length for r=48: 2*pi*r*(300/360).
	gaugeOffset := 251.33 * (1 - float64(progressPct)/100.0)
	comments, _ := s.st.CommentsFor(r.Context(), "list", l.ID)
	base := "/users/" + owner.Username + "/lists/" + l.Slug
	data := listData{
		Page:        s.page(r, l.Title),
		List:        l,
		Entries:     entries,
		IsOwner:     isOwner,
		Liked:       liked,
		PublicURL:   s.absolute(base),
		View:        view,
		Sort:        sort,
		Dir:         dir,
		SortOptions: listPageSortOptions(base, sort, dir),
		ViewOptions: listPageViewOptions(base, sort, dir, view),
		Played:      played,
		PlayedCount: playedCount,
		ProgressPct: progressPct,
		GaugeOffset: gaugeOffset,
		SortDirHref: listPageDirHref(base, sort, dir),
		SortDirAsc:  dir == "asc",
		Comments:    comments,
		CanReply:    viewer != nil,
	}
	data.Path = r.URL.RequestURI()
	if isOwner {
		data.Folders, _ = s.st.Folders(r.Context(), owner.ID)
	}
	s.render(w, r, "list", data)
}

type listGamePick struct {
	ID    int64
	Slug  string
	Title string
	Cover string
	Year  int
}

type listFormData struct {
	Page
	List        *models.List
	Action      string
	Error       string
	Games       []listGamePick
	Title       string
	Description string
	Tags        string
	Privacy     string
	DefaultSort string
	SortDir     string
	Ranked      bool
}

func defaultListFormData(p Page, action string) listFormData {
	return listFormData{
		Page:        p,
		Action:      action,
		Privacy:     "public",
		DefaultSort: "user",
		SortDir:     "asc",
	}
}

func (s *Server) listForm(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	data := defaultListFormData(s.page(r, "New list"), "/lists/new")
	if slug := strings.TrimSpace(r.URL.Query().Get("game")); slug != "" {
		if g, err := s.st.GameBySlug(r.Context(), slug); err == nil && g != nil {
			if !g.Adult || (u != nil && u.AdultOptIn) {
				data.Games = []listGamePick{gamePick(g)}
			}
		}
	}
	s.render(w, r, "list_form", data)
}

func splitListTags(raw string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, tag := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	return out
}

func splitFormTags(r *http.Request, name string) []string {
	_ = r.ParseForm()
	var out []string
	for _, raw := range r.Form[name] {
		out = append(out, splitListTags(raw)...)
	}
	return out
}

func (s *Server) listInputFrom(r *http.Request, userID int64) store.ListInput {
	tags := []string{}
	rawTags := splitFormTags(r, "tags")
	if len(rawTags) > 0 {
		if allowed, err := s.st.ListTagsForViewer(r.Context(), userID); err == nil {
			seen := map[string]bool{}
			for _, tag := range rawTags {
				key := strings.ToLower(tag)
				canonical, ok := allowed[key]
				if !ok || seen[key] {
					continue
				}
				seen[key] = true
				tags = append(tags, canonical)
			}
		}
	}
	return store.ListInput{
		UserID:      userID,
		Title:       strings.TrimSpace(r.FormValue("title")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Tags:        tags,
		Privacy:     r.FormValue("privacy"),
		Ranked:      r.FormValue("ranked") == "1",
		DefaultSort: r.FormValue("default_sort"),
		SortDir:     r.FormValue("sort_dir"),
	}
}

func gamePick(g *models.Game) listGamePick {
	return listGamePick{ID: g.ID, Slug: g.Slug, Title: g.Title, Cover: coverURL(g), Year: g.ReleaseYear}
}

func (s *Server) resolveListGame(r *http.Request) (*models.Game, error) {
	if id, _ := strconv.ParseInt(r.FormValue("game_id"), 10, 64); id > 0 {
		g, err := s.st.GameByID(r.Context(), id)
		if err != nil {
			return nil, err
		}
		u := currentUser(r)
		if g.Adult && (u == nil || !u.AdultOptIn) {
			return nil, store.ErrNotFound
		}
		return g, nil
	}
	slug := strings.TrimSpace(r.FormValue("game_slug"))
	if slug == "" {
		return nil, nil
	}
	g, err := s.st.GameBySlug(r.Context(), slug)
	if err != nil {
		return nil, err
	}
	u := currentUser(r)
	if g.Adult && (u == nil || !u.AdultOptIn) {
		return nil, store.ErrNotFound
	}
	return g, nil
}

func (s *Server) resolveListGames(r *http.Request) ([]listGamePick, []int64, error) {
	_ = r.ParseForm()
	seen := map[int64]bool{}
	ids := make([]int64, 0, 8)
	for _, raw := range r.Form["game_id"] {
		id, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	u := currentUser(r)
	games := make([]listGamePick, 0, len(ids))
	for _, id := range ids {
		g, err := s.st.GameByID(r.Context(), id)
		if err != nil {
			return nil, nil, err
		}
		if g.Adult && (u == nil || !u.AdultOptIn) {
			return nil, nil, store.ErrNotFound
		}
		games = append(games, gamePick(g))
	}
	return games, ids, nil
}

func fillListFormDraft(data *listFormData, in store.ListInput, games []listGamePick) {
	data.Title = in.Title
	data.Description = in.Description
	data.Tags = strings.Join(in.Tags, ", ")
	data.Privacy = in.Privacy
	data.DefaultSort = in.DefaultSort
	data.SortDir = in.SortDir
	data.Ranked = in.Ranked
	data.Games = games
}

func (s *Server) listCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	in := s.listInputFrom(r, u.ID)
	data := defaultListFormData(s.page(r, "New list"), "/lists/new")
	games, ids, err := s.resolveListGames(r)
	if err != nil {
		fillListFormDraft(&data, in, games)
		data.Error = "One of the selected games could not be loaded."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	fillListFormDraft(&data, in, games)
	if in.Title == "" {
		data.Error = "Give your list a title."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	if len(ids) == 0 {
		data.Error = "Add at least one game to this list."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	l, err := s.st.CreateListWithGames(r.Context(), in, ids)
	if err != nil {
		if errors.Is(err, store.ErrListNeedsGame) {
			data.Error = "Add at least one game to this list."
			w.WriteHeader(http.StatusBadRequest)
			s.render(w, r, "list_form", data)
			return
		}
		s.serverError(w, r, err)
		return
	}
	for _, id := range ids {
		gid := id
		s.st.AddActivity(r.Context(), u.ID, "list_add", &gid, nil, &l.ID, "", "public")
	}
	s.deliverListActivity(r, u, l)
	s.flash(w, r, "success", "List created.")
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
}

func listFormFromList(p Page, l *models.List) listFormData {
	data := defaultListFormData(p, "/lists/"+itoa(l.ID)+"/edit")
	data.List = l
	data.Title = l.Title
	data.Description = l.Description
	data.Tags = strings.Join(l.Tags, ", ")
	data.Privacy = l.Privacy
	data.DefaultSort = l.DefaultSort
	data.SortDir = l.SortDir
	data.Ranked = l.Ranked
	games := make([]listGamePick, 0, len(l.Entries))
	for i := range l.Entries {
		if l.Entries[i].Game.ID == 0 && l.Entries[i].GameID == 0 {
			continue
		}
		g := l.Entries[i].Game
		if g == nil {
			g = &models.Game{ID: l.Entries[i].GameID}
		}
		games = append(games, gamePick(g))
	}
	data.Games = games
	return data
}

func (s *Server) listEditForm(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, true)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "list_form", listFormFromList(s.page(r, "Edit "+l.Title), l))
}

func (s *Server) listUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, true)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	in := s.listInputFrom(r, u.ID)
	games, ids, err := s.resolveListGames(r)
	data := listFormFromList(s.page(r, "Edit "+l.Title), l)
	if err != nil {
		fillListFormDraft(&data, in, games)
		data.Error = "One of the selected games could not be loaded."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	fillListFormDraft(&data, in, games)
	if in.Title == "" {
		data.Error = "Give your list a title."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	deleted, err := s.st.UpdateListWithGames(r.Context(), id, u.ID, in, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if deleted {
		s.flash(w, r, "warn", "List deleted because it needs at least one game.")
		s.redirect(w, r, "/users/"+u.Username+"?tab=lists")
		return
	}
	updated, _ := s.st.ListByID(r.Context(), id, false)
	s.deliverListActivity(r, u, updated)
	s.flash(w, r, "success", "List updated.")
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+updated.Slug)
}

func (s *Server) listDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	s.st.DeleteList(r.Context(), id, u.ID)
	s.flash(w, r, "success", "List deleted.")
	s.redirect(w, r, "/users/"+u.Username+"?tab=lists")
}

func (s *Server) listAddGame(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	g, err := s.resolveListGame(r)
	if err != nil || g == nil {
		s.flash(w, r, "error", "Choose a game to add.")
		s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
		return
	}
	if err := s.st.AddListEntry(r.Context(), id, g.ID, strings.TrimSpace(r.FormValue("note"))); err != nil && !store.IsUnique(err) {
		s.serverError(w, r, err)
		return
	}
	s.st.AddActivity(r.Context(), u.ID, "list_add", &g.ID, nil, &l.ID, "", "public")
	s.flash(w, r, "success", "Game added to list.")
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
}

func (s *Server) listRemoveGame(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	gameID, _ := strconv.ParseInt(r.FormValue("game_id"), 10, 64)
	deleted, err := s.st.RemoveListEntry(r.Context(), id, u.ID, gameID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if deleted {
		s.flash(w, r, "warn", "Game removed. The list was deleted because it needs at least one game.")
		s.redirect(w, r, "/users/"+u.Username+"?tab=lists")
		return
	}
	s.flash(w, r, "success", "Game removed.")
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
}

func (s *Server) listReorder(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	var ids []int64
	for _, v := range strings.Split(r.FormValue("order"), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			ids = append(ids, n)
		}
	}
	if err := s.st.ReorderList(r.Context(), id, ids); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) likeList(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil {
		s.notFound(w, r)
		return
	}
	like := !s.st.HasLikedList(r.Context(), id, u.ID)
	if err := s.st.LikeList(r.Context(), id, u.ID, like); err != nil {
		s.serverError(w, r, err)
		return
	}
	if like && l.UserID != u.ID {
		s.notifyContext(r, l.UserID, u.ID, "like", "list", id, s.absolute("/users/"+l.User.Username+"/lists/"+l.Slug))
	}
	s.redirect(w, r, "/users/"+l.User.Username+"/lists/"+l.Slug)
}

func (s *Server) listFolderAdd(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	folderID, _ := strconv.ParseInt(r.FormValue("folder_id"), 10, 64)
	if folderID > 0 {
		s.st.AddListToFolder(r.Context(), folderID, id)
		s.flash(w, r, "success", "List added to folder.")
	}
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
}

// gameListAdd adds the current game to one of the user's own lists chosen
// from the game-page picker.
func (s *Server) gameListAdd(w http.ResponseWriter, r *http.Request) {
	g, err := s.st.GameBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	u := currentUser(r)
	listID, _ := strconv.ParseInt(r.FormValue("list_id"), 10, 64)
	l, err := s.st.ListByID(r.Context(), listID, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	if err := s.st.AddListEntry(r.Context(), l.ID, g.ID, strings.TrimSpace(r.FormValue("note"))); err != nil && !store.IsUnique(err) {
		s.serverError(w, r, err)
		return
	}
	s.st.AddActivity(r.Context(), u.ID, "list_add", &g.ID, nil, &l.ID, "", "public")
	s.flash(w, r, "success", "Game added to "+l.Title+".")
	if to := safeReturnTo(r.FormValue("return_to")); to != "" {
		s.redirect(w, r, to)
		return
	}
	s.redirect(w, r, "/games/"+g.Slug)
}

func (s *Server) folderCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		s.flash(w, r, "error", "Give the folder a name.")
		s.redirect(w, r, "/settings?tab=folders")
		return
	}
	if _, err := s.st.CreateFolder(r.Context(), u.ID, name, "user"); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "Folder created.")
	s.redirect(w, r, "/settings?tab=folders")
}

func (s *Server) folderRename(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	name := strings.TrimSpace(r.FormValue("name"))
	if !s.st.OwnsFolder(r.Context(), id, u.ID) {
		s.notFound(w, r)
		return
	}
	if name == "" {
		s.flash(w, r, "error", "Give the folder a name.")
		s.redirect(w, r, "/settings?tab=folders")
		return
	}
	if err := s.st.RenameFolder(r.Context(), id, u.ID, name); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "Folder renamed.")
	s.redirect(w, r, "/settings?tab=folders")
}

func (s *Server) folderDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !s.st.OwnsFolder(r.Context(), id, u.ID) {
		s.notFound(w, r)
		return
	}
	if err := s.st.DeleteFolder(r.Context(), id, u.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "Folder deleted. Its lists are untouched.")
	s.redirect(w, r, "/settings?tab=folders")
}

func (s *Server) folderAddList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !s.st.OwnsFolder(r.Context(), id, u.ID) {
		s.notFound(w, r)
		return
	}
	listID, _ := strconv.ParseInt(r.FormValue("list_id"), 10, 64)
	l, err := s.st.ListByID(r.Context(), listID, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	if err := s.st.AddListToFolder(r.Context(), id, listID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "List added to folder.")
	s.redirect(w, r, "/settings?tab=folders")
}

func (s *Server) folderRemoveList(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !s.st.OwnsFolder(r.Context(), id, u.ID) {
		s.notFound(w, r)
		return
	}
	listID, _ := strconv.ParseInt(r.FormValue("list_id"), 10, 64)
	if err := s.st.RemoveListFromFolder(r.Context(), id, listID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(w, r, "success", "List removed from folder.")
	s.redirect(w, r, "/settings?tab=folders")
}

type listGameOption struct {
	ID    int64
	Slug  string
	Title string
	Cover string
	Year  int
}

func (s *Server) listTagSearch(w http.ResponseWriter, r *http.Request) {
	var viewerID int64
	if u := currentUser(r); u != nil {
		viewerID = u.ID
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	results := []string{}
	if q != "" {
		matches, err := s.st.ListTagSuggestions(r.Context(), viewerID, q, 20)
		if err == nil {
			results = matches
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(results)
}

func (s *Server) listGameSearch(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	type result struct {
		ID          int64  `json:"ID"`
		Slug        string `json:"Slug"`
		Title       string `json:"Title"`
		Cover       string `json:"Cover"`
		ReleaseYear int    `json:"ReleaseYear"`
	}
	results := []result{}
	if len(q) >= 2 {
		games, _, err := s.st.SearchGames(r.Context(), q, 8, 0, u.AdultOptIn)
		if err == nil {
			for i := range games {
				results = append(results, result{ID: games[i].ID, Slug: games[i].Slug, Title: games[i].Title, Cover: coverURL(&games[i]), ReleaseYear: games[i].ReleaseYear})
			}
		}
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(results)
		return
	}
	view := make([]listGameOption, 0, len(results))
	for _, r := range results {
		view = append(view, listGameOption{ID: r.ID, Slug: r.Slug, Title: r.Title, Cover: r.Cover, Year: r.ReleaseYear})
	}
	s.renderFragment(w, "partials", "list_game_search_results", map[string]any{"Q": q, "Results": view})
}
