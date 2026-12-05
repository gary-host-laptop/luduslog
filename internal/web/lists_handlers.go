package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

type listData struct {
	Page
	List      *models.List
	Entries   []models.ListEntry
	IsOwner   bool
	Liked     bool
	Games     []models.Game
	Note      string
	Error     string
	Action    string
	Folders   []models.Folder
	Query     string
	Results   []models.Game
	PublicURL string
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
	if l.Privacy == "private" && !isOwner {
		s.notFound(w, r)
		return
	}
	if l.Privacy == "personal" && (viewer == nil || (!isOwner && !(func() bool { ok, _ := s.st.IsFollowing(r.Context(), viewer.ID, owner.ID); return ok })())) {
		s.notFound(w, r)
		return
	}
	entries, _ := s.st.GamesInList(r.Context(), l.ID)
	liked := false
	if viewer != nil {
		liked = s.st.HasLikedList(r.Context(), l.ID, viewer.ID)
	}
	data := listData{
		Page:      s.page(r, l.Title),
		List:      l,
		Entries:   entries,
		IsOwner:   isOwner,
		Liked:     liked,
		PublicURL: s.absolute("/users/" + owner.Username + "/lists/" + l.Slug),
	}
	if isOwner {
		data.Folders, _ = s.st.Folders(r.Context(), owner.ID)
	}
	s.render(w, r, "list", data)
}

type listFormData struct {
	Page
	List      *models.List
	Action    string
	Error     string
	GameID    int64
	GameSlug  string
	GameTitle string
	GameCover string
	GameYear  int
}

func (s *Server) listForm(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	data := listFormData{Page: s.page(r, "New list"), Action: "/lists/new"}
	if slug := strings.TrimSpace(r.URL.Query().Get("game")); slug != "" {
		if g, err := s.st.GameBySlug(r.Context(), slug); err == nil && g != nil {
			if !g.Adult || (u != nil && u.AdultOptIn) {
				s.fillListGame(&data, g)
			}
		}
	}
	s.render(w, r, "list_form", data)
}

func listInputFrom(r *http.Request, userID int64) store.ListInput {
	tags := []string{}
	for _, t := range strings.Split(r.FormValue("tags"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return store.ListInput{
		UserID:      userID,
		Title:       strings.TrimSpace(r.FormValue("title")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Tags:        tags,
		Privacy:     r.FormValue("privacy"),
		Ranked:      r.FormValue("ranked") == "1",
		Progress:    r.FormValue("progress") == "1",
		DefaultSort: r.FormValue("default_sort"),
		SortDir:     r.FormValue("sort_dir"),
		FadePlayed:  r.FormValue("fade_played") == "1",
		DisplayMode: r.FormValue("display_mode"),
		Immersive:   r.FormValue("immersive") == "1",
	}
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

func (s *Server) fillListGame(data *listFormData, g *models.Game) {
	if data == nil || g == nil {
		return
	}
	data.GameID = g.ID
	data.GameSlug = g.Slug
	data.GameTitle = g.Title
	data.GameCover = coverURL(g)
	data.GameYear = g.ReleaseYear
}

func (s *Server) listCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	in := listInputFrom(r, u.ID)
	data := listFormData{Page: s.page(r, "New list"), Action: "/lists/new"}
	g, err := s.resolveListGame(r)
	if err != nil {
		data.Error = "Choose a valid game to start this list."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	s.fillListGame(&data, g)
	if in.Title == "" {
		data.Error = "Give your list a title."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	if g == nil {
		data.Error = "Choose a game to start this list."
		w.WriteHeader(http.StatusBadRequest)
		s.render(w, r, "list_form", data)
		return
	}
	l, err := s.st.CreateListWithGame(r.Context(), in, g.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.st.AddActivity(r.Context(), u.ID, "list_add", &g.ID, nil, &l.ID, "", "public")
	s.deliverListActivity(r, u, l)
	s.flash(w, r, "success", "List created.")
	s.redirect(w, r, "/users/"+u.Username+"/lists/"+l.Slug)
}

func (s *Server) listEditForm(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	s.render(w, r, "list_form", listFormData{Page: s.page(r, "Edit "+l.Title), List: l, Action: "/lists/" + itoa(id) + "/edit"})
}

func (s *Server) listUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u := currentUser(r)
	l, err := s.st.ListByID(r.Context(), id, false)
	if err != nil || l.UserID != u.ID {
		s.notFound(w, r)
		return
	}
	in := listInputFrom(r, u.ID)
	if err := s.st.UpdateList(r.Context(), id, u.ID, in); err != nil {
		s.serverError(w, r, err)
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
	Slug  string
	Title string
	Cover string
	Year  int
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
		view = append(view, listGameOption{Slug: r.Slug, Title: r.Title, Cover: r.Cover, Year: r.ReleaseYear})
	}
	s.renderFragment(w, "partials", "list_game_search_results", map[string]any{"Q": q, "Results": view})
}
