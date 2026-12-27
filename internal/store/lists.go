package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"luduslog/internal/models"
)

const listCols = `l.id,l.user_id,l.slug,l.title,l.description,l.tags,l.privacy,l.ranked,l.progress,l.default_sort,
l.sort_dir,l.fade_played,l.display_mode,l.immersive,COALESCE(l.ap_id,''),l.created_at,l.updated_at`

func scanList(row scanner) (*models.List, error) {
	var l models.List
	var tags, created, updated string
	var ranked, progress, fade, immersive int
	err := row.Scan(&l.ID, &l.UserID, &l.Slug, &l.Title, &l.Description, &tags, &l.Privacy, &ranked, &progress,
		&l.DefaultSort, &l.SortDir, &fade, &l.DisplayMode, &immersive, &l.APID, &created, &updated)
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(tags), &l.Tags)
	l.Ranked = ranked == 1
	l.Progress = progress == 1
	l.FadePlayed = fade == 1
	l.Immersive = immersive == 1
	l.CreatedAt = parseTime(created)
	l.UpdatedAt = parseTime(updated)
	return &l, nil
}

func (s *Store) hydrateList(ctx context.Context, l *models.List, withEntries bool) {
	if u, err := s.UserByID(ctx, l.UserID); err == nil {
		l.User = u
	}
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_likes WHERE list_id=?`, l.ID).Scan(&n)
	l.Likes = n
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE subject_type='list' AND subject_id=? AND deleted_at IS NULL`, l.ID).Scan(&n)
	l.Comments = n
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_entries WHERE list_id=?`, l.ID).Scan(&l.EntryCount)
	if withEntries {
		l.Entries, _ = s.GamesInList(ctx, l.ID)
	}
	frows, err := s.DB.QueryContext(ctx, `SELECT f.name FROM list_folders f JOIN list_folder_items fi ON fi.folder_id=f.id WHERE fi.list_id=?`, l.ID)
	if err == nil {
		for frows.Next() {
			var name string
			frows.Scan(&name)
			l.Folders = append(l.Folders, name)
		}
		frows.Close()
	}
}

// ListCoverGames loads up to limit newest additions for each list in one
// windowed query. Games are returned newest first with deterministic ties.
func (s *Store) ListCoverGames(ctx context.Context, listIDs []int64, limit int) (map[int64][]models.Game, error) {
	out := make(map[int64][]models.Game, len(listIDs))
	if len(listIDs) == 0 || limit <= 0 {
		return out, nil
	}
	seen := make(map[int64]bool, len(listIDs))
	ids := make([]int64, 0, len(listIDs))
	for _, id := range listIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids), len(ids)+1)
	for i, id := range ids {
		args[i] = id
	}
	args = append(args, limit)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`, le.list_id FROM (
		SELECT list_id, game_id, ROW_NUMBER() OVER (PARTITION BY list_id ORDER BY added_at DESC, game_id DESC) AS rn
		FROM list_entries WHERE list_id IN (`+placeholders(len(ids))+`)
	) le JOIN games g ON g.id=le.game_id
		WHERE le.rn<=? ORDER BY le.list_id, le.rn`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var listID int64
		g, err := scanGameWith(rows, &listID)
		if err != nil {
			return nil, err
		}
		out[listID] = append(out[listID], *g)
	}
	return out, rows.Err()
}

// ListHasAdultGames reports whether a list includes age-restricted entries.
func (s *Store) ListHasAdultGames(ctx context.Context, listID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_entries le JOIN games g ON g.id=le.game_id
		WHERE le.list_id=? AND g.adult=1`, listID).Scan(&n)
	return n > 0
}

func (s *Store) loadListCovers(ctx context.Context, lists []*models.List) {
	ids := make([]int64, 0, len(lists))
	for _, l := range lists {
		ids = append(ids, l.ID)
	}
	covers, err := s.ListCoverGames(ctx, ids, 5)
	if err != nil {
		return
	}
	for _, l := range lists {
		l.CoverGames = covers[l.ID]
	}
}

func (s *Store) ListByID(ctx context.Context, id int64, withEntries bool) (*models.List, error) {
	l, err := scanList(s.DB.QueryRowContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.id=? AND l.deleted_at IS NULL`, id))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateList(ctx, l, withEntries)
	return l, nil
}

func (s *Store) ListByUserSlug(ctx context.Context, userID int64, slug string, withEntries bool) (*models.List, error) {
	l, err := scanList(s.DB.QueryRowContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.user_id=? AND l.slug=? AND l.deleted_at IS NULL`, userID, slug))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateList(ctx, l, withEntries)
	return l, nil
}

func (s *Store) ListBySlugGlobal(ctx context.Context, slug string) (*models.List, error) {
	l, err := scanList(s.DB.QueryRowContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.slug=? AND l.deleted_at IS NULL ORDER BY l.id LIMIT 1`, slug))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateList(ctx, l, false)
	return l, nil
}

// ListTagsForViewer returns every distinct tag available to the viewer: tags
// already used on their own or public lists plus catalog game tags.
// Keys are lowercase and existing list tag spellings take precedence.
func (s *Store) ListTagsForViewer(ctx context.Context, viewerID int64) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT tags FROM lists
		WHERE deleted_at IS NULL AND (user_id=? OR privacy='public')`, viewerID)
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			continue
		}
		var tags []string
		if json.Unmarshal([]byte(raw), &tags) != nil {
			continue
		}
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			key := strings.ToLower(tag)
			if _, ok := seen[key]; !ok {
				seen[key] = tag
			}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	gameRows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT tag FROM game_tags WHERE TRIM(tag) <> ''`)
	if err != nil {
		return nil, err
	}
	defer gameRows.Close()
	for gameRows.Next() {
		var tag string
		if err := gameRows.Scan(&tag); err != nil {
			continue
		}
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, ok := seen[key]; !ok {
			seen[key] = tag
		}
	}
	if err := gameRows.Err(); err != nil {
		return nil, err
	}
	return seen, nil
}

// ListTagSuggestions returns distinct tags from lists visible to the viewer
// matching the query.
func (s *Store) ListTagSuggestions(ctx context.Context, viewerID int64, query string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 20
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return []string{}, nil
	}
	all, err := s.ListTagsForViewer(ctx, viewerID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(all))
	for key, tag := range all {
		if strings.Contains(key, q) {
			out = append(out, tag)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i]), strings.ToLower(out[j])
		pi, pj := strings.HasPrefix(li, q), strings.HasPrefix(lj, q)
		if pi != pj {
			return pi
		}
		return li < lj
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) ListsForUser(ctx context.Context, userID int64, includePrivate bool, limit, offset int) ([]*models.List, int) {
	extra := ""
	if !includePrivate {
		extra = " AND l.privacy='public'"
	}
	var total int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM lists l WHERE l.user_id=? AND l.deleted_at IS NULL`+extra, userID).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.user_id=? AND l.deleted_at IS NULL`+extra+`
		ORDER BY l.updated_at DESC LIMIT ? OFFSET ?`, userID, limit, offset)
	if err != nil {
		return nil, total
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, total
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	return out, total
}

// VisibleListsFor shows the owner's private lists to themselves, friends-only
// lists to mutual follows, and public lists to everyone.
func (s *Store) VisibleListsFor(ctx context.Context, ownerID, viewerID int64) ([]*models.List, error) {
	visibility := "l.privacy='public'"
	switch {
	case viewerID == ownerID:
		visibility = "1=1"
	case viewerID != 0:
		if s.Mutual(ctx, viewerID, ownerID) {
			visibility = "l.privacy IN ('public','personal')"
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.user_id=? AND l.deleted_at IS NULL AND `+visibility+`
		ORDER BY l.updated_at DESC LIMIT 100`, ownerID)
	if err != nil {
		return nil, err
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	s.loadListCovers(ctx, out)
	return out, nil
}

func (s *Store) CreatedLists(ctx context.Context, userID, viewerID int64) ([]*models.List, error) {
	out, _ := s.ListsForUser(ctx, userID, userID == viewerID, 100, 0)
	return out, nil
}

var ErrListNeedsGame = errors.New("list needs at least one game")

type ListInput struct {
	UserID      int64
	Title       string
	Description string
	Tags        []string
	Privacy     string
	Ranked      bool
	Progress    bool
	DefaultSort string
	SortDir     string
	FadePlayed  bool
	DisplayMode string
	Immersive   bool
}

func normalizeListPrivacy(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "personal", "friends":
		return "personal"
	case "private", "none", "unlisted":
		return "private"
	default:
		return "public"
	}
}

func (in ListInput) privacy() string {
	return normalizeListPrivacy(in.Privacy)
}

func normalizeListSort(sortKey string) string {
	switch sortKey {
	case "user", "title", "popularity", "release", "trending", "user_rating", "game_rating", "playtime":
		return sortKey
	default:
		return "user"
	}
}

func normalizeSortDir(sortKey, dir string) string {
	if sortKey == "user" {
		return "asc"
	}
	if dir == "asc" || dir == "desc" {
		return dir
	}
	switch sortKey {
	case "title":
		return "asc"
	default:
		return "desc"
	}
}

func uniqueInt64s(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (s *Store) CreateList(ctx context.Context, in ListInput) (*models.List, error) {
	id, err := s.createList(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.ListByID(ctx, id, false)
}

// CreateListWithGames creates a list and adds the given games as entries.
func (s *Store) CreateListWithGames(ctx context.Context, in ListInput, gameIDs []int64) (*models.List, error) {
	gameIDs = uniqueInt64s(gameIDs)
	if len(gameIDs) == 0 {
		return nil, ErrListNeedsGame
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.createListTx(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	now := Now()
	for i, gameID := range gameIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO list_entries(list_id,game_id,position,note,added_at) VALUES(?,?,?,?,?)`,
			id, gameID, i+1, "", now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListByID(ctx, id, false)
}

func (s *Store) createList(ctx context.Context, in ListInput) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := s.createListTx(ctx, tx, in)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) createListTx(ctx context.Context, tx execer, in ListInput) (int64, error) {
	slug := Slugify(in.Title)
	base := slug
	for i := 2; ; i++ {
		var n int
		tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lists WHERE user_id=? AND slug=?`, in.UserID, slug).Scan(&n)
		if n == 0 {
			break
		}
		slug = base + "-" + itoa(i)
	}
	sort := normalizeListSort(in.DefaultSort)
	tags, _ := json.Marshal(in.Tags)
	now := Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO lists(user_id,slug,title,description,tags,privacy,ranked,progress,
		default_sort,sort_dir,fade_played,display_mode,immersive,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		in.UserID, slug, in.Title, in.Description, string(tags), in.privacy(), b2i(in.Ranked), b2i(in.Progress),
		sort, normalizeSortDir(sort, in.SortDir), b2i(in.FadePlayed),
		defaultOr(in.DisplayMode, "grid"), b2i(in.Immersive), now, now)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

func (s *Store) UpdateList(ctx context.Context, id, userID int64, in ListInput) error {
	_, err := s.updateList(ctx, s.DB, id, userID, in)
	return err
}

func (s *Store) updateList(ctx context.Context, tx execer, id, userID int64, in ListInput) (bool, error) {
	tags, _ := json.Marshal(in.Tags)
	if in.Title != "" {
		slug := Slugify(in.Title)
		var n int
		tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lists WHERE user_id=? AND slug=? AND id<>?`, userID, slug, id).Scan(&n)
		if n == 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE lists SET slug=? WHERE id=?`, slug, id); err != nil {
				return false, err
			}
		}
	}
	sort := normalizeListSort(in.DefaultSort)
	res, err := tx.ExecContext(ctx, `UPDATE lists SET title=?,description=?,tags=?,privacy=?,ranked=?,progress=?,
		default_sort=?,sort_dir=?,fade_played=?,display_mode=?,immersive=?,updated_at=? WHERE id=? AND user_id=?`,
		in.Title, in.Description, string(tags), in.privacy(), b2i(in.Ranked), b2i(in.Progress),
		sort, normalizeSortDir(sort, in.SortDir), b2i(in.FadePlayed),
		defaultOr(in.DisplayMode, "grid"), b2i(in.Immersive), Now(), id, userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UpdateListWithGames updates list metadata and reconciles its games. The
// submitted order becomes the list position order (1..n). Existing entries keep
// their note and added_at. If the final game set is empty, the list is
// soft-deleted.
func (s *Store) UpdateListWithGames(ctx context.Context, id, userID int64, in ListInput, gameIDs []int64) (deleted bool, err error) {
	gameIDs = uniqueInt64s(gameIDs)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if _, err := s.updateList(ctx, tx, id, userID, in); err != nil {
		return false, err
	}

	rows, err := tx.QueryContext(ctx, `SELECT game_id, note, added_at FROM list_entries WHERE list_id=?`, id)
	if err != nil {
		return false, err
	}
	type entry struct {
		note    string
		addedAt string
	}
	existing := map[int64]entry{}
	for rows.Next() {
		var gid int64
		var e entry
		if err := rows.Scan(&gid, &e.note, &e.addedAt); err != nil {
			rows.Close()
			return false, err
		}
		existing[gid] = e
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	want := make(map[int64]bool, len(gameIDs))
	for _, gid := range gameIDs {
		want[gid] = true
	}
	for gid := range existing {
		if !want[gid] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM list_entries WHERE list_id=? AND game_id=?`, id, gid); err != nil {
				return false, err
			}
		}
	}
	now := Now()
	for i, gid := range gameIDs {
		pos := i + 1
		if e, ok := existing[gid]; ok {
			if _, err := tx.ExecContext(ctx, `UPDATE list_entries SET position=? WHERE list_id=? AND game_id=?`, pos, id, gid); err != nil {
				return false, err
			}
			_ = e
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO list_entries(list_id,game_id,position,note,added_at) VALUES(?,?,?,?,?)`, id, gid, pos, "", now); err != nil {
			return false, err
		}
	}

	var remaining int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_entries WHERE list_id=?`, id).Scan(&remaining); err != nil {
		return false, err
	}
	if remaining == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET deleted_at=? WHERE id=? AND user_id=?`, Now(), id, userID); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM activities WHERE list_id=?`, id); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE lists SET updated_at=? WHERE id=?`, Now(), id); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

func (s *Store) DeleteList(ctx context.Context, id, userID int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE lists SET deleted_at=? WHERE id=? AND user_id=?`, Now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		s.DB.ExecContext(ctx, `DELETE FROM activities WHERE list_id=?`, id)
	}
	return nil
}

// ModDeleteList removes any user's list after a moderator review.
func (s *Store) ModDeleteList(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE lists SET deleted_at=? WHERE id=? AND deleted_at IS NULL`, Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		s.DB.ExecContext(ctx, `DELETE FROM activities WHERE list_id=?`, id)
	}
	return nil
}

func (s *Store) AddListEntry(ctx context.Context, listID, gameID int64, note string) error {
	var pos int
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(position),0)+1 FROM list_entries WHERE list_id=?`, listID).Scan(&pos)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO list_entries(list_id,game_id,position,note,added_at) VALUES(?,?,?,?,?)
		ON CONFLICT(list_id,game_id) DO UPDATE SET note=excluded.note`, listID, gameID, pos, note, Now())
	if err == nil {
		s.DB.ExecContext(ctx, `UPDATE lists SET updated_at=? WHERE id=?`, Now(), listID)
	}
	return err
}

// RemoveListEntry removes a game from a list. If that was the last game, the
// list is soft-deleted because lists must contain at least one game.
func (s *Store) RemoveListEntry(ctx context.Context, listID, userID, gameID int64) (deleted bool, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM list_entries WHERE list_id=? AND game_id=?`, listID, gameID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, tx.Commit()
	}
	var remaining int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_entries WHERE list_id=?`, listID).Scan(&remaining); err != nil {
		return false, err
	}
	if remaining == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET deleted_at=? WHERE id=? AND user_id=?`, Now(), listID, userID); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM activities WHERE list_id=?`, listID); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE lists SET updated_at=? WHERE id=?`, Now(), listID); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

func (s *Store) ReorderList(ctx context.Context, listID int64, gameIDs []int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, gid := range gameIDs {
		tx.ExecContext(ctx, `UPDATE list_entries SET position=? WHERE list_id=? AND game_id=?`, i+1, listID, gid)
	}
	tx.ExecContext(ctx, `UPDATE lists SET updated_at=? WHERE id=?`, Now(), listID)
	return tx.Commit()
}

func (s *Store) LikeList(ctx context.Context, listID, userID int64, like bool) error {
	if like {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO list_likes(list_id,user_id,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, listID, userID, Now())
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM list_likes WHERE list_id=? AND user_id=?`, listID, userID)
	return err
}

func listEntryOrder(sortKey, direction string) string {
	sort := normalizeListSort(sortKey)
	dir := "DESC"
	if strings.EqualFold(direction, "asc") {
		dir = "ASC"
	}
	switch sort {
	case "title":
		return "COALESCE(g.sort_title, g.title) " + dir + ", g.id ASC"
	case "popularity", "trending":
		return "g.popularity " + dir + ", g.title ASC, g.id ASC"
	case "release":
		return "COALESCE(g.release_date,'') " + dir + ", g.title ASC, g.id ASC"
	case "user_rating":
		return "owner_rating " + dir + ", COALESCE(g.sort_title, g.title) ASC, g.id ASC"
	case "game_rating":
		return "g.avg_rating " + dir + ", g.rating_count " + dir + ", COALESCE(g.sort_title, g.title) ASC, g.id ASC"
	case "playtime":
		return "owner_playtime " + dir + ", COALESCE(g.sort_title, g.title) ASC, g.id ASC"
	default:
		return "le.position ASC, g.id ASC"
	}
}

// ListEntriesSorted returns list entries ordered by the requested key. User's
// rating and time played are scoped to ownerID (the list owner).
func (s *Store) ListEntriesSorted(ctx context.Context, listID, ownerID int64, sortKey, direction string) ([]models.ListEntry, error) {
	sort := normalizeListSort(sortKey)
	dir := normalizeSortDir(sort, direction)
	order := listEntryOrder(sort, dir)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`, le.list_id, le.game_id, le.position, le.note, le.added_at,
		COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=? AND gr.game_id=le.game_id AND gr.rating>0),
			(SELECT MAX(l.rating) FROM logs l WHERE l.user_id=? AND l.game_id=le.game_id AND l.deleted_at IS NULL AND l.draft=0 AND l.rating>0), 0) AS owner_rating,
		COALESCE((SELECT SUM(l.playtime) FROM logs l WHERE l.user_id=? AND l.game_id=le.game_id AND l.deleted_at IS NULL), 0) AS owner_playtime
		FROM list_entries le
		JOIN games g ON g.id=le.game_id
		WHERE le.list_id=?
		ORDER BY `+order, ownerID, ownerID, ownerID, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ListEntry
	for rows.Next() {
		e := models.ListEntry{}
		var added string
		g, err := scanGameWith(rows, &e.ListID, &e.GameID, &e.Position, &e.Note, &added, &e.OwnerRating, &e.OwnerPlaytime)
		if err != nil {
			return nil, err
		}
		e.Game = g
		e.AddedAt = parseTime(added)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListPlayedGameIDs returns the IDs of games in the list that the viewer has on
// their played shelf.
func (s *Store) ListPlayedGameIDs(ctx context.Context, listID, viewerID int64) (map[int64]bool, int, error) {
	played := map[int64]bool{}
	if viewerID == 0 {
		return played, 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT le.game_id
		FROM list_entries le
		JOIN statuses st ON st.game_id=le.game_id AND st.user_id=?
		WHERE le.list_id=? AND st.shelf='played'`, viewerID, listID)
	if err != nil {
		return played, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var gid int64
		if err := rows.Scan(&gid); err != nil {
			return played, 0, err
		}
		played[gid] = true
	}
	return played, len(played), rows.Err()
}

func (s *Store) SearchLists(ctx context.Context, q string, limit, offset int) ([]models.List, int, error) {
	match := ftsQuery(q)
	if match == "" {
		return nil, 0, nil
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM lists l WHERE l.deleted_at IS NULL AND l.privacy='public'
		AND l.id IN (SELECT rowid FROM lists_fts WHERE lists_fts MATCH ?)`, match).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.deleted_at IS NULL AND l.privacy='public'
		AND l.id IN (SELECT rowid FROM lists_fts WHERE lists_fts MATCH ?) ORDER BY l.updated_at DESC, l.id DESC LIMIT ? OFFSET ?`, match, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var out []models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, *l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		s.hydrateList(ctx, &out[i], false)
	}
	ptrs := make([]*models.List, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	s.loadListCovers(ctx, ptrs)
	return out, total, nil
}

func listOrder(sortKey, direction string) string {
	dir := "DESC"
	if direction == "asc" {
		dir = "ASC"
	}
	switch sortKey {
	case "date":
		return "l.created_at " + dir + ", l.id " + dir
	case "entries":
		return "(SELECT COUNT(*) FROM list_entries le WHERE le.list_id=l.id) " + dir + ", l.updated_at " + dir + ", l.id " + dir
	default:
		return "(SELECT COUNT(*) FROM list_likes ll WHERE ll.list_id=l.id) " + dir + ", l.updated_at " + dir + ", l.id " + dir
	}
}

// ListsFeedSorted lists discoverable lists for the Everyone, Friends, or
// Following tabs. Private lists never enter discovery feeds, and Friends-only
// lists only appear for mutual follows.
func (s *Store) ListsFeedSorted(ctx context.Context, viewerID int64, tab, sortKey, direction string, limit, offset int) ([]*models.List, int, error) {
	conds := []string{"l.deleted_at IS NULL", "u.deactivated_at IS NULL"}
	args := []any{}
	switch tab {
	case "friends":
		if viewerID == 0 {
			return nil, 0, nil
		}
		ids := s.FriendIDs(ctx, viewerID)
		if len(ids) == 0 {
			return nil, 0, nil
		}
		conds = append(conds, "l.user_id IN ("+placeholders(len(ids))+")", "l.privacy IN ('public','personal')")
		for _, id := range ids {
			args = append(args, id)
		}
	case "following":
		if viewerID == 0 {
			return nil, 0, nil
		}
		ids := s.FollowingIDs(ctx, viewerID)
		if len(ids) == 0 {
			return nil, 0, nil
		}
		conds = append(conds, "l.user_id IN ("+placeholders(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
		if friends := s.FriendIDs(ctx, viewerID); len(friends) > 0 {
			conds = append(conds, "(l.privacy='public' OR (l.privacy='personal' AND l.user_id IN ("+placeholders(len(friends))+")) )")
			for _, id := range friends {
				args = append(args, id)
			}
		} else {
			conds = append(conds, "l.privacy='public'")
		}
	default:
		conds = append(conds, "l.privacy='public'")
	}

	from := ` FROM lists l JOIN users u ON u.id=l.user_id WHERE ` + strings.Join(conds, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+from+` ORDER BY `+listOrder(sortKey, direction)+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	s.loadListCovers(ctx, out)
	return out, total, nil
}

func (s *Store) PopularLists(ctx context.Context, limit int) ([]*models.List, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l WHERE l.deleted_at IS NULL AND l.privacy='public'
		ORDER BY (SELECT COUNT(*) FROM list_likes ll WHERE ll.list_id=l.id) DESC, l.updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	s.loadListCovers(ctx, out)
	return out, nil
}

func (s *Store) ListsContainingGame(ctx context.Context, gameID int64, limit int) ([]*models.List, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l JOIN list_entries le ON le.list_id=l.id
		WHERE le.game_id=? AND l.deleted_at IS NULL AND l.privacy='public' ORDER BY l.updated_at DESC LIMIT ?`, gameID, limit)
	if err != nil {
		return nil, err
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	s.loadListCovers(ctx, out)
	return out, nil
}

// Folders

func (s *Store) Folders(ctx context.Context, userID int64) ([]models.Folder, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id,f.user_id,f.name,f.sort,f.pos,
		(SELECT COUNT(*) FROM list_folder_items fi WHERE fi.folder_id=f.id) FROM list_folders f WHERE f.user_id=? ORDER BY f.pos,f.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Folder
	for rows.Next() {
		var f models.Folder
		rows.Scan(&f.ID, &f.UserID, &f.Name, &f.Sort, &f.Pos, &f.Count)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateFolder(ctx context.Context, userID int64, name, sortKey string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO list_folders(user_id,name,sort,pos,created_at) VALUES(?,?,?,0,?)`, userID, name, defaultOr(sortKey, "user"), Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// OwnsFolder reports whether a folder belongs to the user.
func (s *Store) OwnsFolder(ctx context.Context, id, userID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_folders WHERE id=? AND user_id=?`, id, userID).Scan(&n)
	return n > 0
}

func (s *Store) RenameFolder(ctx context.Context, id, userID int64, name string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE list_folders SET name=? WHERE id=? AND user_id=?`, name, id, userID)
	return err
}

func (s *Store) DeleteFolder(ctx context.Context, id, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM list_folders WHERE id=? AND user_id=?`, id, userID)
	return err
}

func (s *Store) FolderLists(ctx context.Context, folderID int64) ([]*models.List, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listCols+` FROM lists l JOIN list_folder_items fi ON fi.list_id=l.id
		WHERE fi.folder_id=? AND l.deleted_at IS NULL ORDER BY l.updated_at DESC`, folderID)
	if err != nil {
		return nil, err
	}
	var out []*models.List
	for rows.Next() {
		l, err := scanList(rows)
		if err != nil {
			continue
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, l := range out {
		s.hydrateList(ctx, l, false)
	}
	return out, nil
}

func (s *Store) AddListToFolder(ctx context.Context, folderID, listID int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO list_folder_items(folder_id,list_id) VALUES(?,?) ON CONFLICT DO NOTHING`, folderID, listID)
	return err
}

func (s *Store) RemoveListFromFolder(ctx context.Context, folderID, listID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM list_folder_items WHERE folder_id=? AND list_id=?`, folderID, listID)
	return err
}

func defaultOr(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// Slugify makes URL-safe slugs from titles.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-' || r == '_' || r == '\'' || r == ':' || r == '/':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "item"
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// HasLikedList reports whether a user liked a list.
func (s *Store) HasLikedList(ctx context.Context, listID, userID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_likes WHERE list_id=? AND user_id=?`, listID, userID).Scan(&n)
	return n > 0
}
