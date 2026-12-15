package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"time"

	"luduslog/internal/models"
)

// ---- comments ----

const commentCols = `c.id,c.user_id,c.subject_type,c.subject_id,c.parent_id,c.body,c.remote_actor,c.remote_name,
c.remote_avatar,c.ap_id,c.in_reply_to,c.deleted_at,c.created_at`

func scanComment(row scanner) (*models.Comment, error) {
	var c models.Comment
	var userID, parent sql.NullInt64
	var deleted sql.NullString
	var created string
	err := row.Scan(&c.ID, &userID, &c.SubjectType, &c.SubjectID, &parent, &c.Body, &c.RemoteActor, &c.RemoteName,
		&c.RemoteAvatar, &c.APID, &c.InReplyTo, &deleted, &created)
	if err != nil {
		return nil, err
	}
	if userID.Valid {
		c.UserID = &userID.Int64
	}
	if parent.Valid {
		c.ParentID = &parent.Int64
	}
	c.Deleted = deleted.Valid
	c.CreatedAt = parseTime(created)
	c.Remote = c.RemoteActor != ""
	return &c, nil
}

func (s *Store) CommentsFor(ctx context.Context, subjectType string, subjectID int64) ([]*models.Comment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+commentCols+` FROM comments c
		WHERE c.subject_type=? AND c.subject_id=? ORDER BY c.created_at ASC`, subjectType, subjectID)
	if err != nil {
		return nil, err
	}
	var all []*models.Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	users := map[int64]*models.User{}
	for _, c := range all {
		if c.UserID == nil {
			continue
		}
		u, ok := users[*c.UserID]
		if !ok {
			u, _ = s.UserByID(ctx, *c.UserID)
			users[*c.UserID] = u
		}
		c.User = u
	}
	var roots []*models.Comment
	byParent := map[int64][]*models.Comment{}
	for _, c := range all {
		if c.ParentID != nil {
			byParent[*c.ParentID] = append(byParent[*c.ParentID], c)
		} else {
			roots = append(roots, c)
		}
	}
	var attach func(c *models.Comment)
	attach = func(c *models.Comment) {
		c.Replies = byParent[c.ID]
		c.ReplyCount = len(c.Replies)
		for _, r := range c.Replies {
			attach(r)
			c.ReplyCount += r.ReplyCount
		}
	}
	for _, c := range roots {
		attach(c)
	}
	return roots, nil
}

// CommentSubjectOwner resolves who owns a commentable object.
func (s *Store) CommentSubjectOwner(ctx context.Context, subjectType string, subjectID int64) (int64, bool) {
	var owner int64
	switch subjectType {
	case "profile":
		owner = subjectID
	case "log":
		if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM logs WHERE id=? AND deleted_at IS NULL`, subjectID).Scan(&owner); err != nil {
			return 0, false
		}
	case "list":
		if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM lists WHERE id=? AND deleted_at IS NULL`, subjectID).Scan(&owner); err != nil {
			return 0, false
		}
	case "post":
		if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM posts WHERE id=? AND deleted_at IS NULL`, subjectID).Scan(&owner); err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return owner, true
}

// CommentAllowed applies the subject owner's CommentPrivacy setting.
func (s *Store) CommentAllowed(ctx context.Context, commenterID, ownerID int64) bool {
	if commenterID == ownerID {
		return true
	}
	var privacy string
	if err := s.DB.QueryRowContext(ctx, `SELECT comment_privacy FROM users WHERE id=?`, ownerID).Scan(&privacy); err != nil {
		return true
	}
	switch privacy {
	case "none":
		return false
	case "friends":
		return s.Mutual(ctx, commenterID, ownerID)
	}
	return true
}

func (s *Store) CreateComment(ctx context.Context, userID *int64, subjectType string, subjectID int64, parentID *int64, body, remoteActor, remoteName, remoteAvatar string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO comments(user_id,subject_type,subject_id,parent_id,body,remote_actor,remote_name,remote_avatar,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, userID, subjectType, subjectID, parentID, body, remoteActor, remoteName, remoteAvatar, Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) CommentByID(ctx context.Context, id int64) (*models.Comment, error) {
	c, err := scanComment(s.DB.QueryRowContext(ctx, `SELECT `+commentCols+` FROM comments c WHERE c.id=?`, id))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.UserID != nil {
		c.User, _ = s.UserByID(ctx, *c.UserID)
	}
	return c, nil
}

func (s *Store) DeleteComment(ctx context.Context, id, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE comments SET deleted_at=? WHERE id=? AND user_id=?`, Now(), id, userID)
	return err
}

func (s *Store) ModDeleteComment(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE comments SET deleted_at=? WHERE id=?`, Now(), id)
	return err
}

func (s *Store) CountComments(ctx context.Context, subjectType string, subjectID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE subject_type=? AND subject_id=? AND deleted_at IS NULL`, subjectType, subjectID).Scan(&n)
	return n
}

// ---- notifications ----

func (s *Store) Notify(ctx context.Context, userID int64, kind string, actorID *int64, objectType string, objectID int64, text, url string) error {
	if actorID != nil && *actorID == userID {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO notifications(user_id,type,actor_id,object_type,object_id,text,url,created_at)
		VALUES(?,?,?,?,?,?,?,?)`, userID, kind, actorID, objectType, objectID, text, url, Now())
	return err
}

func (s *Store) Notifications(ctx context.Context, userID int64, limit, offset int) ([]*models.Notification, int) {
	var total, unread int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id=?`, userID).Scan(&total)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id=? AND read_at IS NULL`, userID).Scan(&unread)
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,type,actor_id,remote_actor,object_type,object_id,text,url,read_at,created_at
		FROM notifications WHERE user_id=? ORDER BY created_at DESC LIMIT ? OFFSET ?`, userID, limit, offset)
	if err != nil {
		return nil, unread
	}
	var out []*models.Notification
	for rows.Next() {
		n := &models.Notification{}
		var actorID sql.NullInt64
		var readAt sql.NullString
		var created string
		rows.Scan(&n.ID, &n.UserID, &n.Type, &actorID, &n.RemoteActor, &n.ObjectType, &n.ObjectID, &n.Text, &n.URL, &readAt, &created)
		if actorID.Valid {
			n.ActorID = &actorID.Int64
		}
		n.ReadAt = parseNullTime(readAt)
		n.CreatedAt = parseTime(created)
		out = append(out, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, unread
	}
	actors := map[int64]*models.User{}
	for _, n := range out {
		if n.ActorID == nil {
			continue
		}
		u, ok := actors[*n.ActorID]
		if !ok {
			u, _ = s.UserByID(ctx, *n.ActorID)
			actors[*n.ActorID] = u
		}
		n.Actor = u
	}
	return out, unread
}

func (s *Store) MarkNotificationsRead(ctx context.Context, userID int64, id int64) error {
	if id > 0 {
		_, err := s.DB.ExecContext(ctx, `UPDATE notifications SET read_at=? WHERE id=? AND user_id=?`, Now(), id, userID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE notifications SET read_at=? WHERE user_id=? AND read_at IS NULL`, Now(), userID)
	return err
}

func (s *Store) UnreadNotifications(ctx context.Context, userID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE user_id=? AND read_at IS NULL`, userID).Scan(&n)
	return n
}

// ---- activity feed ----

func (s *Store) AddActivity(ctx context.Context, userID int64, kind string, gameID, logID, listID *int64, targetName, visibility string) error {
	if visibility == "" {
		visibility = "public"
	}
	if kind == "rated" && gameID != nil {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM activities WHERE user_id=? AND type='rated' AND game_id=?`, userID, *gameID); err != nil {
			return err
		}
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO activities(user_id,type,game_id,log_id,list_id,target_name,visibility,created_at)
		VALUES(?,?,?,?,?,?,?,?)`, userID, kind, gameID, logID, listID, targetName, visibility, Now())
	return err
}

// RemoveActivity removes a content event that no longer applies, such as an
// unlike or a deleted container.
func (s *Store) RemoveActivity(ctx context.Context, userID int64, kind string, gameID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM activities WHERE user_id=? AND type=? AND game_id=?`, userID, kind, gameID)
	return err
}

// ActivityFeed returns activity from the user and their approved follows.
func (s *Store) ActivityFeed(ctx context.Context, viewerID int64, profileID int64, limit, offset int, includeFriends bool) ([]models.Activity, error) {
	var userIDs []int64
	if profileID > 0 {
		userIDs = []int64{profileID}
	} else {
		userIDs = append(userIDs, viewerID)
		userIDs = append(userIDs, s.FriendIDs(ctx, viewerID)...)
	}
	if len(userIDs) == 0 {
		return nil, nil
	}
	where := `a.user_id IN (` + placeholders(len(userIDs)) + `) AND a.type NOT IN ('log','joined')`
	args := int64Args(userIDs)
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,a.user_id,a.type,a.game_id,a.log_id,a.list_id,a.target_name,a.visibility,a.created_at
		FROM activities a WHERE `+where+` ORDER BY a.created_at DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	var out []models.Activity
	for rows.Next() {
		var a models.Activity
		var game, logID, listID sql.NullInt64
		var created string
		rows.Scan(&a.ID, &a.UserID, &a.Type, &game, &logID, &listID, &a.TargetName, &a.Visibility, &created)
		if game.Valid {
			a.GameID = &game.Int64
		}
		if logID.Valid {
			a.LogID = &logID.Int64
		}
		if listID.Valid {
			a.ListID = &listID.Int64
		}
		a.CreatedAt = parseTime(created)
		out = append(out, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	users := map[int64]*models.User{}
	games := map[int64]*models.Game{}
	for i := range out {
		a := &out[i]
		u, ok := users[a.UserID]
		if !ok {
			u, _ = s.UserByID(ctx, a.UserID)
			users[a.UserID] = u
		}
		a.User = u
		if a.GameID == nil {
			continue
		}
		g, ok := games[*a.GameID]
		if !ok {
			g, _ = s.GameByID(ctx, *a.GameID)
			games[*a.GameID] = g
		}
		a.Game = g
	}
	return out, nil
}

func int64Args(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func (s *Store) UserActivities(ctx context.Context, userID int64, limit, offset int) ([]models.Activity, error) {
	return s.ActivityFeed(ctx, userID, userID, limit, offset, false)
}

// ---- stats ----

type StatBucket struct {
	Key       string
	Label     string
	Count     int
	AvgRating float64
}

type RatingBucket struct {
	Value int
	Count int
}

type StatSection struct {
	Title  string
	Column string
	Max    int
	Rows   []StatBucket
}

type UserStats struct {
	GamesPlayed   int
	GamesPlaying  int
	GamesBacklog  int
	GamesWishlist int
	TotalHours    float64
	AvgRating     float64
	Reviews       int
	Lists         int
	PerfectGames  int
	LongestGame   string
	LongestHours  float64
	TopTag        string
	TopTagCount   int
	TopPlatform   string
	ThisYear      int
	RatingCounts  map[int]int
	MonthlyPlays  map[string]int
	TopRated      []*models.Log

	Shelf           []StatBucket
	ShelfTotal      int
	PlayStatuses    []StatBucket
	PlayStatusTotal int
	Valuation       []RatingBucket
	ValuationMax    int
	ValuationTotal  int
	Sections        []StatSection
}

// playedShelfClause restricts a ratings query to games the user has actually
// played. It must be joined as statuses st ON st.user_id=gr.user_id AND
// st.game_id=gr.game_id. Write it as a constant so every breakdown shares the
// same definition of a played game.
const playedShelfClause = `st.shelf IN ('played','playing')`

func titleWord(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	return strings.ToUpper(v[:1]) + v[1:]
}

func (s *Store) StatsFor(ctx context.Context, userID int64) (*UserStats, error) {
	st := &UserStats{RatingCounts: map[int]int{}, MonthlyPlays: map[string]int{}}
	shelfLabels := []struct{ key, label string }{
		{"played", "Played"}, {"playing", "Playing"}, {"backlog", "Backlog"}, {"wishlist", "Wishlist"},
	}
	shelfCounts := map[string]int{}
	if rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(shelf,''),COUNT(*) FROM statuses
		WHERE user_id=? AND shelf IN ('played','playing','backlog','wishlist') GROUP BY 1`, userID); err == nil {
		for rows.Next() {
			var key string
			var n int
			if rows.Scan(&key, &n) == nil {
				shelfCounts[key] = n
			}
		}
		rows.Close()
	}
	for _, s := range shelfLabels {
		st.Shelf = append(st.Shelf, StatBucket{Key: s.key, Label: s.label, Count: shelfCounts[s.key]})
		st.ShelfTotal += shelfCounts[s.key]
	}
	st.GamesPlayed = shelfCounts["played"]
	st.GamesPlaying = shelfCounts["playing"]
	st.GamesBacklog = shelfCounts["backlog"]
	st.GamesWishlist = shelfCounts["wishlist"]

	// Play status counts every log, not distinct games: the same game can be
	// completed once and shelved on another playthrough and both are meaningful.
	statusCounts := map[string]int{}
	if rows, err := s.DB.QueryContext(ctx, `SELECT status,COUNT(*) FROM logs
		WHERE user_id=? AND deleted_at IS NULL GROUP BY status`, userID); err == nil {
		for rows.Next() {
			var key string
			var n int
			if rows.Scan(&key, &n) == nil {
				statusCounts[key] = n
			}
		}
		rows.Close()
	}
	for _, key := range PlayedStatuses {
		n := statusCounts[key]
		if n == 0 {
			continue
		}
		st.PlayStatuses = append(st.PlayStatuses, StatBucket{Key: key, Label: titleWord(key), Count: n})
		st.PlayStatusTotal += n
	}

	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(playtime),0) FROM logs WHERE user_id=? AND deleted_at IS NULL`, userID).Scan(&st.TotalHours)
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(AVG(rating),0) FROM game_ratings WHERE user_id=? AND rating>0`, userID).Scan(&st.AvgRating)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs WHERE user_id=? AND review<>'' AND deleted_at IS NULL`, userID).Scan(&st.Reviews)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM lists WHERE user_id=? AND deleted_at IS NULL`, userID).Scan(&st.Lists)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs WHERE user_id=? AND mastered=1 AND deleted_at IS NULL`, userID).Scan(&st.PerfectGames)
	var longest sql.NullString
	s.DB.QueryRowContext(ctx, `SELECT g.title, MAX(l.playtime) FROM logs l JOIN games g ON g.id=l.game_id WHERE l.user_id=? AND l.deleted_at IS NULL GROUP BY g.id ORDER BY 2 DESC LIMIT 1`, userID).Scan(&longest, &st.LongestHours)
	st.LongestGame = longest.String
	var topTag sql.NullString
	s.DB.QueryRowContext(ctx, `SELECT gt.tag, COUNT(*) n FROM statuses st2 JOIN game_tags gt ON gt.game_id=st2.game_id
		WHERE st2.user_id=? AND st2.played>0 GROUP BY gt.tag ORDER BY n DESC, gt.tag LIMIT 1`, userID).Scan(&topTag, &st.TopTagCount)
	st.TopTag = topTag.String
	var topPlatform sql.NullString
	var topN int
	s.DB.QueryRowContext(ctx, `SELECT p.name, COUNT(*) n FROM logs l JOIN platforms p ON p.id=l.platform_id
		WHERE l.user_id=? AND l.deleted_at IS NULL GROUP BY p.name ORDER BY n DESC LIMIT 1`, userID).Scan(&topPlatform, &topN)
	st.TopPlatform = topPlatform.String
	s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT game_id) FROM logs WHERE user_id=? AND deleted_at IS NULL AND substr(COALESCE(finished_at,started_at,created_at),1,4)=?`, userID, time.Now().UTC().Format("2006")).Scan(&st.ThisYear)

	// Valuation distribution is always ten buckets even if the viewer uses a
	// five-star scale; ratings are stored 1–10 and labelled by the view.
	ratingCounts := map[int]int{}
	if rows, err := s.DB.QueryContext(ctx, `SELECT CAST(ROUND(gr.rating) AS INTEGER) v,COUNT(*)
		FROM game_ratings gr JOIN statuses st ON st.user_id=gr.user_id AND st.game_id=gr.game_id
		WHERE gr.user_id=? AND gr.rating>0 AND `+playedShelfClause+` GROUP BY v`, userID); err == nil {
		for rows.Next() {
			var v, n int
			if rows.Scan(&v, &n) == nil {
				if v < 1 {
					v = 1
				}
				if v > 10 {
					v = 10
				}
				ratingCounts[v] += n
			}
		}
		rows.Close()
	}
	for v := 1; v <= 10; v++ {
		n := ratingCounts[v]
		st.Valuation = append(st.Valuation, RatingBucket{Value: v, Count: n})
		st.RatingCounts[v] = n
		st.ValuationTotal += n
		if n > st.ValuationMax {
			st.ValuationMax = n
		}
	}

	st.Sections = append(st.Sections, s.statSection(ctx, userID, "Ratings by year", "Years", "decade"))
	st.Sections = append(st.Sections, s.statSection(ctx, userID, "Ratings by country", "Country", "country"))
	st.Sections = append(st.Sections, s.statSection(ctx, userID, "Ratings by genre", "Genre", "genre"))

	mrows, _ := s.DB.QueryContext(ctx, `SELECT substr(COALESCE(l.finished_at,l.started_at,l.created_at),1,7),COUNT(*) FROM logs l WHERE l.user_id=? AND l.deleted_at IS NULL GROUP BY 1`, userID)
	if mrows != nil {
		for mrows.Next() {
			var m string
			var n int
			mrows.Scan(&m, &n)
			st.MonthlyPlays[m] = n
		}
		mrows.Close()
	}
	trows, _ := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l
		JOIN game_ratings gr ON gr.user_id=l.user_id AND gr.game_id=l.game_id
		WHERE l.user_id=? AND gr.rating>0 AND l.deleted_at IS NULL
			AND l.id=(SELECT l2.id FROM logs l2 WHERE l2.user_id=l.user_id AND l2.game_id=l.game_id
				AND l2.deleted_at IS NULL ORDER BY l2.updated_at DESC, l2.id DESC LIMIT 1)
		ORDER BY gr.rating DESC, gr.updated_at DESC LIMIT 5`, userID)
	if trows != nil {
		for trows.Next() {
			l, err := scanLog(trows)
			if err == nil {
				st.TopRated = append(st.TopRated, l)
			}
		}
		trows.Close()
	}
	// Hydration issues its own queries, so it must happen after the rows are
	// released or a single-connection pool deadlocks.
	for _, l := range st.TopRated {
		s.hydrateLog(ctx, l)
	}
	return st, nil
}

// statSection builds one Filmaffinity-style breakdown. kind selects the
// grouping column; every variant counts rated games on the played shelves.
func (s *Store) statSection(ctx context.Context, userID int64, title, column, kind string) StatSection {
	section := StatSection{Title: title, Column: column}
	add := func(label string, count int, avg float64) {
		if count == 0 || label == "" {
			return
		}
		section.Rows = append(section.Rows, StatBucket{Label: label, Count: count, AvgRating: avg})
		if count > section.Max {
			section.Max = count
		}
	}
	switch kind {
	case "decade":
		rows, err := s.DB.QueryContext(ctx, `SELECT (g.release_year/10)*10 decade,COUNT(*),AVG(gr.rating)
			FROM game_ratings gr
			JOIN statuses st ON st.user_id=gr.user_id AND st.game_id=gr.game_id
			JOIN games g ON g.id=gr.game_id
			WHERE gr.user_id=? AND gr.rating>0 AND g.release_year>0 AND `+playedShelfClause+`
			GROUP BY decade ORDER BY decade DESC`, userID)
		if err != nil {
			return section
		}
		defer rows.Close()
		for rows.Next() {
			var decade, n int
			var avg float64
			if rows.Scan(&decade, &n, &avg) == nil {
				add(fmt.Sprintf("%d – %d", decade, decade+9), n, avg)
			}
		}
	case "country":
		// Prefer the developer's country; fall back to the publisher only when
		// the game has no credited developer country.
		rows, err := s.DB.QueryContext(ctx, `SELECT country,COUNT(*),AVG(rating) FROM (
				SELECT gr.game_id,gc.country,gr.rating
				FROM game_ratings gr
				JOIN statuses st ON st.user_id=gr.user_id AND st.game_id=gr.game_id
				JOIN game_companies gc ON gc.game_id=gr.game_id AND gc.role='developer' AND gc.country>0
				WHERE gr.user_id=? AND gr.rating>0 AND `+playedShelfClause+`
				UNION
				SELECT gr.game_id,gc.country,gr.rating
				FROM game_ratings gr
				JOIN statuses st ON st.user_id=gr.user_id AND st.game_id=gr.game_id
				JOIN game_companies gc ON gc.game_id=gr.game_id AND gc.role='publisher' AND gc.country>0
				WHERE gr.user_id=? AND gr.rating>0 AND `+playedShelfClause+`
					AND NOT EXISTS (SELECT 1 FROM game_companies d WHERE d.game_id=gr.game_id AND d.role='developer' AND d.country>0)
			) GROUP BY country ORDER BY 2 DESC, country`, userID, userID)
		if err != nil {
			return section
		}
		defer rows.Close()
		for rows.Next() {
			var code, n int
			var avg float64
			if rows.Scan(&code, &n, &avg) == nil {
				add(isoCountryName(code), n, avg)
			}
		}
	case "genre":
		rows, err := s.DB.QueryContext(ctx, `SELECT gt.tag,COUNT(*),AVG(gr.rating)
			FROM game_ratings gr
			JOIN statuses st ON st.user_id=gr.user_id AND st.game_id=gr.game_id
			JOIN game_tags gt ON gt.game_id=gr.game_id AND gt.kind='genre'
			WHERE gr.user_id=? AND gr.rating>0 AND `+playedShelfClause+`
			GROUP BY gt.tag ORDER BY 2 DESC, gt.tag`, userID)
		if err != nil {
			return section
		}
		defer rows.Close()
		for rows.Next() {
			var tag string
			var n int
			var avg float64
			if rows.Scan(&tag, &n, &avg) == nil {
				add(tag, n, avg)
			}
		}
	}
	if len(section.Rows) > 40 {
		section.Rows = section.Rows[:40]
	}
	return section
}

// ---- badges ----

var badgeDefs = []models.Badge{
	{Key: "n00b", Title: "n00b", Desc: "Your account is one day old."},
	{Key: "first_log", Title: "First Steps", Desc: "Log your first game."},
	{Key: "first_review", Title: "Critic", Desc: "Publish your first review."},
	{Key: "ten_games", Title: "Dedicated", Desc: "Play 10 games."},
	{Key: "fifty_games", Title: "Marathoner", Desc: "Play 50 games."},
	{Key: "hundred_games", Title: "Completionist", Desc: "Play 100 games."},
	{Key: "first_list", Title: "Curator", Desc: "Create a list."},
	{Key: "five_lists", Title: "Archivist", Desc: "Create five lists."},
	{Key: "ten_reviews", Title: "Wordsmith", Desc: "Publish ten reviews."},
	{Key: "perfect", Title: "Master", Desc: "Master a game."},
	{Key: "year_in_review", Title: "Recap", Desc: "View your year in review."},
}

func (s *Store) earnedBadges(ctx context.Context, userID int64) (map[string]time.Time, error) {
	earned := map[string]time.Time{}
	rows, err := s.DB.QueryContext(ctx, `SELECT badge,earned_at FROM user_badges WHERE user_id=?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, at string
		rows.Scan(&k, &at)
		earned[k] = parseTime(at)
	}
	return earned, rows.Err()
}

func (s *Store) BadgesFor(ctx context.Context, userID int64) ([]models.Badge, error) {
	earned, err := s.earnedBadges(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []models.Badge
	for _, b := range badgeDefs {
		if at, ok := earned[b.Key]; ok {
			t := at
			b.EarnedAt = &t
			out = append(out, b)
		}
	}
	return out, nil
}

// BadgeCatalogue returns every trophy, with EarnedAt set only for earned ones.
func (s *Store) BadgeCatalogue(ctx context.Context, userID int64) ([]models.Badge, error) {
	earned, err := s.earnedBadges(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]models.Badge, 0, len(badgeDefs))
	for _, b := range badgeDefs {
		if at, ok := earned[b.Key]; ok {
			t := at
			b.EarnedAt = &t
		}
		out = append(out, b)
	}
	return out, nil
}

func (s *Store) AwardBadge(ctx context.Context, userID int64, key string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_badges(user_id,badge,earned_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, userID, key, Now())
	return err
}

// CheckBadges awards any badges the user now qualifies for.
func (s *Store) CheckBadges(ctx context.Context, userID int64) {
	checks := map[string]string{
		"first_log":     `SELECT COUNT(*) FROM logs WHERE user_id=? AND deleted_at IS NULL`,
		"first_review":  `SELECT COUNT(*) FROM logs WHERE user_id=? AND review<>'' AND deleted_at IS NULL`,
		"ten_reviews":   `SELECT COUNT(*) FROM logs WHERE user_id=? AND review<>'' AND deleted_at IS NULL`,
		"ten_games":     `SELECT COUNT(*) FROM statuses WHERE user_id=? AND played>0`,
		"fifty_games":   `SELECT COUNT(*) FROM statuses WHERE user_id=? AND played>0`,
		"hundred_games": `SELECT COUNT(*) FROM statuses WHERE user_id=? AND played>0`,
		"first_list":    `SELECT COUNT(*) FROM lists WHERE user_id=? AND deleted_at IS NULL`,
		"five_lists":    `SELECT COUNT(*) FROM lists WHERE user_id=? AND deleted_at IS NULL`,
		"perfect":       `SELECT COUNT(*) FROM logs WHERE user_id=? AND mastered=1 AND deleted_at IS NULL`,
	}
	thresholds := map[string]int{"first_log": 1, "first_review": 1, "ten_reviews": 10, "ten_games": 10, "fifty_games": 50, "hundred_games": 100, "first_list": 1, "five_lists": 5, "perfect": 1}
	for key, q := range checks {
		var n int
		if err := s.DB.QueryRowContext(ctx, q, userID).Scan(&n); err == nil && n >= thresholds[key] {
			s.AwardBadge(ctx, userID, key)
		}
	}
	var createdAt string
	if err := s.DB.QueryRowContext(ctx, `SELECT created_at FROM users WHERE id=?`, userID).Scan(&createdAt); err == nil {
		if created := parseTime(createdAt); !created.IsZero() && time.Since(created) >= 24*time.Hour {
			s.AwardBadge(ctx, userID, "n00b")
		}
	}
}

// ---- reports & moderation ----

func (s *Store) CreateReport(ctx context.Context, reporterID *int64, targetType string, targetID int64, targetURL, reason, details string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO reports(reporter_id,target_type,target_id,target_url,reason,details,status,created_at)
		VALUES(?,?,?,?,?,?,'open',?)`, reporterID, targetType, targetID, targetURL, reason, details, Now())
	return err
}

// CreateReportDetailed records a report with optional remote reporter/instance
// metadata and whether a Flag was forwarded to the remote instance.
func (s *Store) CreateReportDetailed(ctx context.Context, reporterID *int64, targetType string, targetID int64, targetURL, reason, details, remoteReporter, sourceInstance string, forwarded bool) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO reports(reporter_id,target_type,target_id,target_url,reason,details,status,remote_reporter,source_instance,forwarded,created_at)
		VALUES(?,?,?,?,?,?,'open',?,?,?,?)`, reporterID, targetType, targetID, targetURL, reason, details, remoteReporter, sourceInstance, b2i(forwarded), Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) MarkReportForwarded(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE reports SET forwarded=1 WHERE id=?`, id)
	return err
}

func (s *Store) Reports(ctx context.Context, status string) ([]*models.Report, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,reporter_id,target_type,target_id,target_url,reason,details,status,created_at,
		remote_reporter,source_instance,forwarded FROM reports WHERE (?='' OR status=?) ORDER BY created_at DESC`, status, status)
	if err != nil {
		return nil, err
	}
	var out []*models.Report
	for rows.Next() {
		r := &models.Report{}
		var reporter sql.NullInt64
		var created string
		var forwarded int
		rows.Scan(&r.ID, &reporter, &r.TargetType, &r.TargetID, &r.TargetURL, &r.Reason, &r.Details, &r.Status, &created,
			&r.RemoteReporter, &r.SourceInstance, &forwarded)
		r.Forwarded = forwarded == 1
		if reporter.Valid {
			r.ReporterID = &reporter.Int64
		}
		r.CreatedAt = parseTime(created)
		out = append(out, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	reporters := map[int64]string{}
	for _, r := range out {
		if r.ReporterID == nil {
			continue
		}
		name, ok := reporters[*r.ReporterID]
		if !ok {
			if u, err := s.UserByID(ctx, *r.ReporterID); err == nil {
				name = u.Username
			}
			reporters[*r.ReporterID] = name
		}
		r.Reporter = name
	}
	for _, r := range out {
		s.hydrateReportTarget(ctx, r)
	}
	return out, nil
}

func (s *Store) hydrateReportTarget(ctx context.Context, r *models.Report) {
	switch r.TargetType {
	case "post":
		p, err := s.PostByID(ctx, r.TargetID, 0)
		if err == nil && p != nil {
			if p.User != nil {
				r.TargetAuthor = p.User.Username
			}
			r.ContentPreview = p.Body
			if p.URL != "" {
				r.TargetURL = p.URL
			}
		}
	case "log", "review":
		if l, err := s.LogByID(ctx, r.TargetID); err == nil {
			if l.User != nil {
				r.TargetAuthor = l.User.Username
			}
			r.ContentPreview = l.Review
		}
	case "comment":
		if c, err := s.CommentByID(ctx, r.TargetID); err == nil {
			if c.User != nil {
				r.TargetAuthor = c.User.Username
			}
			r.ContentPreview = c.Body
		}
	case "user":
		if u, err := s.UserByID(ctx, r.TargetID); err == nil {
			r.TargetAuthor = u.Username
		}
	}
	if raw, err := url.Parse(r.TargetURL); err == nil && raw.Host != "" {
		r.TargetInstance = raw.Host
	}
}

func (s *Store) ResolveReport(ctx context.Context, id int64, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE reports SET status=? WHERE id=?`, status, id)
	return err
}

// ---- lookups used across pages ----

func (s *Store) RecentReviews(ctx context.Context, limit int) ([]*models.Log, error) {
	out, _, err := s.ReviewsFeed(ctx, 0, "all", 0, "new", limit, 0)
	return out, err
}

func (s *Store) ReviewsForUser(ctx context.Context, userID int64, limit int) ([]*models.Log, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.user_id=? AND l.review<>'' AND l.deleted_at IS NULL
		ORDER BY l.updated_at DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err == nil {
			out = append(out, l)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, nil
}

func (s *Store) CountReviews(ctx context.Context, userID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs WHERE user_id=? AND review<>'' AND deleted_at IS NULL`, userID).Scan(&n)
	return n
}

func (s *Store) YearRecap(ctx context.Context, userID int64, year int) (map[string]any, []*models.Log, error) {
	out := map[string]any{}
	var games, hours float64
	var reviews int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT game_id),COALESCE(SUM(playtime),0),COALESCE(SUM(CASE WHEN review<>'' THEN 1 ELSE 0 END),0)
		FROM logs WHERE user_id=? AND deleted_at IS NULL AND substr(COALESCE(finished_at,started_at,created_at),1,4)=?`, userID, itoa(year)).Scan(&games, &hours, &reviews)
	out["games"] = int(games)
	out["hours"] = hours
	out["reviews"] = reviews
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.user_id=? AND l.deleted_at IS NULL AND substr(COALESCE(l.finished_at,l.started_at,l.created_at),1,4)=? ORDER BY COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=l.user_id AND gr.game_id=l.game_id),l.rating) DESC`, userID, itoa(year))
	if err != nil {
		return out, nil, err
	}
	var logs []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err == nil {
			logs = append(logs, l)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, nil, err
	}
	for _, l := range logs {
		s.hydrateLog(ctx, l)
	}
	return out, logs, nil
}

func (s *Store) HasAnyLogs(ctx context.Context, userID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs WHERE user_id=? AND deleted_at IS NULL`, userID).Scan(&n)
	return n > 0
}

type DomainRule struct {
	Domain    string
	Reason    string
	CreatedAt time.Time
}

func (s *Store) MentionUsers(ctx context.Context, body string, limit int) []*models.User {
	var out []*models.User
	words := strings.Fields(body)
	seen := map[string]bool{}
	for _, w := range words {
		if !strings.HasPrefix(w, "@") {
			continue
		}
		name := strings.Trim(w[1:], ".,!?):;\"'")
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		if u, err := s.UserByUsername(ctx, name); err == nil && len(out) < limit {
			out = append(out, u)
		}
	}
	return out
}

func normalizeDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
	domain = strings.Trim(domain, "/")
	return domain
}

// BlockDomain adds a server-wide federation block.
func (s *Store) BlockDomain(ctx context.Context, domain, reason string) error {
	domain = normalizeDomain(domain)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO domain_blocks(domain,reason,created_at) VALUES(?,?,?) ON CONFLICT(domain) DO UPDATE SET reason=excluded.reason`, domain, reason, Now())
	return err
}

// UnblockDomain removes a federation block.
func (s *Store) UnblockDomain(ctx context.Context, domain string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM domain_blocks WHERE domain=?`, normalizeDomain(domain))
	return err
}

// IsDomainBlocked reports whether federation with a host is disabled.
func (s *Store) IsDomainBlocked(ctx context.Context, domain string) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM domain_blocks WHERE domain=?`, normalizeDomain(domain)).Scan(&n)
	return n > 0
}

// AllowDomain adds a domain to the federation allowlist.
func (s *Store) AllowDomain(ctx context.Context, domain, reason string) error {
	domain = normalizeDomain(domain)
	_, err := s.DB.ExecContext(ctx, `INSERT INTO domain_allows(domain,reason,created_at) VALUES(?,?,?) ON CONFLICT(domain) DO UPDATE SET reason=excluded.reason`, domain, reason, Now())
	return err
}

func (s *Store) UnallowDomain(ctx context.Context, domain string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM domain_allows WHERE domain=?`, normalizeDomain(domain))
	return err
}

func (s *Store) IsDomainAllowed(ctx context.Context, domain string) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM domain_allows WHERE domain=?`, normalizeDomain(domain)).Scan(&n)
	return n > 0
}

func (s *Store) ListDomainBlocks(ctx context.Context) ([]DomainRule, error) {
	return s.listDomainRules(ctx, `SELECT domain,reason,created_at FROM domain_blocks ORDER BY created_at DESC`)
}

func (s *Store) ListDomainAllows(ctx context.Context) ([]DomainRule, error) {
	return s.listDomainRules(ctx, `SELECT domain,reason,created_at FROM domain_allows ORDER BY created_at DESC`)
}

func (s *Store) listDomainRules(ctx context.Context, q string) ([]DomainRule, error) {
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DomainRule
	for rows.Next() {
		var d DomainRule
		var created string
		if err := rows.Scan(&d.Domain, &d.Reason, &created); err != nil {
			return nil, err
		}
		d.CreatedAt = parseTime(created)
		out = append(out, d)
	}
	return out, rows.Err()
}
