package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"luduslog/internal/models"
)

const logCols = `l.id,l.user_id,l.game_id,l.name,l.review_title,l.rating,l.review,l.spoiler,l.status,l.replay,l.mastered,
l.difficulty,l.platform_id,l.played_on_id,l.ownership,l.medium,l.storefront,l.edition_game_id,COALESCE(l.started_at,''),
COALESCE(l.finished_at,''),l.time_to_finish,l.time_to_extras,l.time_to_master,l.playtime,l.sync_sessions,l.primary_rating,
l.language,l.draft,l.auto_created,l.created_at,l.updated_at`

func scanLog(row scanner) (*models.Log, error) {
	var l models.Log
	var spoiler, replay, mastered, sync, primary, draft, autoCreated int
	var platform, playedOn, edition sql.NullInt64
	var created, updated string
	err := row.Scan(&l.ID, &l.UserID, &l.GameID, &l.Name, &l.ReviewTitle, &l.Rating, &l.Review, &spoiler, &l.Status, &replay,
		&mastered, &l.Difficulty, &platform, &playedOn, &l.Ownership, &l.Medium, &l.Storefront, &edition, &l.StartedAt,
		&l.FinishedAt, &l.TimeToFinish, &l.TimeToExtras, &l.TimeToMaster, &l.Playtime, &sync, &primary, &l.Language, &draft,
		&autoCreated, &created, &updated)
	if err != nil {
		return nil, err
	}
	if platform.Valid {
		l.PlatformID = &platform.Int64
	}
	if playedOn.Valid {
		l.PlayedOnID = &playedOn.Int64
	}
	if edition.Valid {
		l.EditionGameID = &edition.Int64
	}
	l.Spoiler = spoiler == 1
	l.Replay = replay == 1
	l.Mastered = mastered == 1
	l.SyncSessions = sync == 1
	l.PrimaryRating = primary == 1
	l.Draft = draft == 1
	l.AutoCreated = autoCreated == 1
	l.CreatedAt = parseTime(created)
	l.UpdatedAt = parseTime(updated)
	return &l, nil
}

func (s *Store) hydrateLog(ctx context.Context, l *models.Log) {
	if g, err := s.GameByID(ctx, l.GameID); err == nil {
		l.Game = g
	}
	if u, err := s.UserByID(ctx, l.UserID); err == nil {
		l.User = u
	}
	if l.PlatformID != nil {
		s.DB.QueryRowContext(ctx, `SELECT name FROM platforms WHERE id=?`, *l.PlatformID).Scan(&l.PlatformName)
	}
	if l.PlayedOnID != nil {
		s.DB.QueryRowContext(ctx, `SELECT name FROM platforms WHERE id=?`, *l.PlayedOnID).Scan(&l.PlayedOnName)
	}
	if l.EditionGameID != nil {
		s.DB.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(edition_name,''),title) FROM games WHERE id=?`, *l.EditionGameID).Scan(&l.EditionName)
	}
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM log_likes WHERE log_id=?`, l.ID).Scan(&n)
	l.Likes = n
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, l.ID).Scan(&n)
	l.CommentCount = n
}

func (s *Store) LogByID(ctx context.Context, id int64) (*models.Log, error) {
	l, err := scanLog(s.DB.QueryRowContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.id=? AND l.deleted_at IS NULL`, id))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateLog(ctx, l)
	return l, nil
}

func (s *Store) ReviewByGameAndID(ctx context.Context, gameID, id int64) (*models.Log, error) {
	l, err := scanLog(s.DB.QueryRowContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.id=? AND l.game_id=? AND l.review<>'' AND l.draft=0 AND l.deleted_at IS NULL`, id, gameID))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateLog(ctx, l)
	return l, nil
}

type LogInput struct {
	UserID        int64
	GameID        int64
	Name          string
	ReviewTitle   string
	Rating        float64
	PrimaryRating bool
	Review        string
	Spoiler       bool
	Status        string
	Replay        bool
	Mastered      bool
	Difficulty    string
	PlatformID    *int64
	PlayedOnID    *int64
	Ownership     string
	Medium        string
	Storefront    string
	EditionGameID *int64
	StartedAt     string
	FinishedAt    string
	TimeToFinish  float64
	TimeToExtras  float64
	TimeToMaster  float64
	Playtime      float64
	SyncSessions  bool
	Language      string
	Draft         bool
	AutoCreated   bool
}

func (in LogInput) statusOr() string {
	if in.Status == "" {
		return "played"
	}
	return in.Status
}

// PlayedStatuses are the playthrough outcomes the editor offers. Game shelf
// values (playing/played/backlog/wishlist) live on the statuses table.
var PlayedStatuses = []string{"played", "completed", "abandoned", "retired", "shelved", "replayed"}

// NormalizePlayedStatus maps legacy/free-form values onto the supported set.
// Old shelf flags are reclassified as a plain played log.
func NormalizePlayedStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "played", "", "playing", "backlog", "wishlist":
		return "played"
	case "completed", "complete", "finished", "beaten":
		return "completed"
	case "abandoned", "dropped":
		return "abandoned"
	case "retired":
		return "retired"
	case "shelved", "paused", "on hold", "on_hold":
		return "shelved"
	case "replayed", "replay":
		return "replayed"
	}
	return "played"
}

// ValidShelf reports whether v is a selectable game shelf. The empty string
// means the game has been removed from all shelves.
func ValidShelf(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "playing", "played", "backlog", "wishlist":
		return true
	}
	return false
}

// syncGameRatingFromLogs mirrors the rating of the user's chosen playthrough
// into game_ratings. A pinned published log wins; otherwise the newest
// published rated log does. With no published rated log the existing game
// rating is left untouched.
func (s *Store) syncGameRatingFromLogs(ctx context.Context, userID, gameID int64) error {
	var rating float64
	err := s.DB.QueryRowContext(ctx, `SELECT l.rating FROM logs l
		WHERE l.user_id=? AND l.game_id=? AND l.deleted_at IS NULL AND l.draft=0 AND l.rating>0
		ORDER BY l.primary_rating DESC, l.created_at DESC, l.id DESC LIMIT 1`, userID, gameID).Scan(&rating)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return s.SetRating(ctx, userID, gameID, rating)
}

// pinLogRating makes one log the source of the game rating and clears the pin
// on every other log the user has for that game.
func (s *Store) pinLogRating(ctx context.Context, logID, userID, gameID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE logs SET primary_rating=0
		WHERE user_id=? AND game_id=? AND id<>?`, userID, gameID, logID)
	return err
}

// logRatingInput clamps the per-playthrough rating and ignores a pin without
// a rating to pin.
func logRatingInput(in LogInput) (float64, bool) {
	rating := clampRating(in.Rating)
	return rating, rating > 0 && in.PrimaryRating
}

func (s *Store) CreateLog(ctx context.Context, in LogInput) (*models.Log, error) {
	now := Now()
	rating, primary := logRatingInput(in)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO logs(user_id,game_id,name,review_title,rating,review,spoiler,status,replay,mastered,
		difficulty,platform_id,played_on_id,ownership,medium,storefront,edition_game_id,started_at,finished_at,time_to_finish,
		time_to_extras,time_to_master,playtime,sync_sessions,primary_rating,language,draft,auto_created,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		in.UserID, in.GameID, in.Name, in.ReviewTitle, rating, in.Review, b2i(in.Spoiler), NormalizePlayedStatus(in.statusOr()), b2i(in.Replay),
		b2i(in.Mastered), in.Difficulty, in.PlatformID, in.PlayedOnID, in.Ownership, in.Medium, in.Storefront, in.EditionGameID,
		nullStr(in.StartedAt), nullStr(in.FinishedAt), in.TimeToFinish, in.TimeToExtras, in.TimeToMaster, in.Playtime,
		b2i(in.SyncSessions), b2i(primary), in.Language, b2i(in.Draft), b2i(in.AutoCreated), now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if primary {
		if err := s.pinLogRating(ctx, id, in.UserID, in.GameID); err != nil {
			return nil, err
		}
	}
	if err := s.syncGameRatingFromLogs(ctx, in.UserID, in.GameID); err != nil {
		return nil, err
	}
	s.RefreshGameStats(ctx, in.GameID)
	return s.LogByID(ctx, id)
}

// UpdateLogDates updates only the playthrough's started/finished dates.
func (s *Store) UpdateLogDates(ctx context.Context, id, userID int64, startedAt, finishedAt string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE logs SET started_at=?, finished_at=?, updated_at=? WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		nullStr(startedAt), nullStr(finishedAt), Now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateLog(ctx context.Context, id int64, in LogInput) (*models.Log, error) {
	rating, primary := logRatingInput(in)
	_, err := s.DB.ExecContext(ctx, `UPDATE logs SET name=?,review_title=?,rating=?,review=?,spoiler=?,status=?,replay=?,mastered=?,
		difficulty=?,platform_id=?,played_on_id=?,ownership=?,medium=?,storefront=?,edition_game_id=?,started_at=?,finished_at=?,
		time_to_finish=?,time_to_extras=?,time_to_master=?,playtime=?,sync_sessions=?,primary_rating=?,language=?,draft=?,updated_at=? WHERE id=? AND user_id=?`,
		in.Name, in.ReviewTitle, rating, in.Review, b2i(in.Spoiler), NormalizePlayedStatus(in.statusOr()), b2i(in.Replay), b2i(in.Mastered),
		in.Difficulty, in.PlatformID, in.PlayedOnID, in.Ownership, in.Medium, in.Storefront, in.EditionGameID,
		nullStr(in.StartedAt), nullStr(in.FinishedAt), in.TimeToFinish, in.TimeToExtras, in.TimeToMaster, in.Playtime,
		b2i(in.SyncSessions), b2i(primary), in.Language, b2i(in.Draft), Now(), id, in.UserID)
	if err != nil {
		return nil, err
	}
	if primary {
		if err := s.pinLogRating(ctx, id, in.UserID, in.GameID); err != nil {
			return nil, err
		}
	}
	if err := s.syncGameRatingFromLogs(ctx, in.UserID, in.GameID); err != nil {
		return nil, err
	}
	s.RefreshGameStats(ctx, in.GameID)
	return s.LogByID(ctx, id)
}

// ReviewInput is the per-playthrough review written by the editor's Review
// tab. It never changes the log's playthrough fields.
type ReviewInput struct {
	Title   string
	Body    string
	Spoiler bool
	Draft   bool
}

// SetLogReview writes only the review columns of one log.
func (s *Store) SetLogReview(ctx context.Context, logID, userID int64, in ReviewInput) (*models.Log, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	if in.Title == "" && in.Body == "" {
		if err := s.ClearLogReview(ctx, logID, userID); err != nil {
			return nil, err
		}
		return nil, ErrNotFound
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE logs SET review_title=?,review=?,spoiler=?,draft=?,updated_at=?
		WHERE id=? AND user_id=? AND deleted_at IS NULL`,
		in.Title, in.Body, b2i(in.Spoiler), b2i(in.Draft), Now(), logID, userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	l, err := s.LogByID(ctx, logID)
	if err != nil {
		return nil, err
	}
	if err := s.syncGameRatingFromLogs(ctx, userID, l.GameID); err != nil {
		return nil, err
	}
	if err := s.RefreshGameStats(ctx, l.GameID); err != nil {
		return nil, err
	}
	return l, nil
}

// ClearLogReview empties the review columns of one log and leaves the
// playthrough itself in place.
func (s *Store) ClearLogReview(ctx context.Context, logID, userID int64) error {
	var gameID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT game_id FROM logs WHERE id=? AND user_id=? AND deleted_at IS NULL`, logID, userID).Scan(&gameID); err != nil {
		return ErrNotFound
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE logs SET review_title='',review='',spoiler=0,draft=0,updated_at=?
		WHERE id=? AND user_id=?`, Now(), logID, userID); err != nil {
		return err
	}
	s.DB.ExecContext(ctx, `UPDATE posts SET deleted_at=? WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, Now(), logID)
	if err := s.syncGameRatingFromLogs(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// RateGame records a 0-10 rating on the game itself. It never creates a log,
// changes a shelf, or changes the play counter. A zero rating clears it.
func (s *Store) RateGame(ctx context.Context, userID, gameID int64, rating float64) error {
	return s.SetRating(ctx, userID, gameID, rating)
}

// RenameLog changes the review/log title without touching any other field.
func (s *Store) RenameLog(ctx context.Context, id, userID int64, name string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE logs SET name=?,updated_at=? WHERE id=? AND user_id=? AND deleted_at IS NULL`, name, Now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteLog(ctx context.Context, id, userID int64) error {
	var gameID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT game_id FROM logs WHERE id=? AND user_id=?`, id, userID).Scan(&gameID); err != nil {
		return ErrNotFound
	}
	now := Now()
	if _, err := s.DB.ExecContext(ctx, `UPDATE logs SET deleted_at=? WHERE id=?`, now, id); err != nil {
		return err
	}
	s.DB.ExecContext(ctx, `DELETE FROM activities WHERE log_id=?`, id)
	s.hideLogInteractions(ctx, id, now)
	if err := s.syncGameRatingFromLogs(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// hideLogInteractions retires the posts and comments that pointed at a deleted
// log so its review no longer appears anywhere.
func (s *Store) hideLogInteractions(ctx context.Context, logID int64, now string) {
	s.DB.ExecContext(ctx, `UPDATE posts SET deleted_at=? WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, now, logID)
	s.DB.ExecContext(ctx, `UPDATE comments SET deleted_at=? WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, now, logID)
}

// ModDeleteLog removes any user's log after a moderator review.
func (s *Store) ModDeleteLog(ctx context.Context, id int64) error {
	var gameID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT game_id FROM logs WHERE id=? AND deleted_at IS NULL`, id).Scan(&gameID); err != nil {
		return ErrNotFound
	}
	now := Now()
	if _, err := s.DB.ExecContext(ctx, `UPDATE logs SET deleted_at=? WHERE id=?`, now, id); err != nil {
		return err
	}
	s.DB.ExecContext(ctx, `DELETE FROM activities WHERE log_id=?`, id)
	s.hideLogInteractions(ctx, id, now)
	var userID int64
	s.DB.QueryRowContext(ctx, `SELECT user_id FROM logs WHERE id=?`, id).Scan(&userID)
	if err := s.syncGameRatingFromLogs(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

func (s *Store) RestoreLog(ctx context.Context, id, userID int64) error {
	var gameID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT game_id FROM logs WHERE id=? AND user_id=?`, id, userID).Scan(&gameID); err != nil {
		return ErrNotFound
	}
	s.DB.ExecContext(ctx, `UPDATE logs SET deleted_at=NULL WHERE id=?`, id)
	if err := s.syncGameRatingFromLogs(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

func (s *Store) PurgeLog(ctx context.Context, id, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM logs WHERE id=? AND user_id=?`, id, userID)
	if err == nil {
		s.DB.ExecContext(ctx, `DELETE FROM activities WHERE log_id=?`, id)
	}
	return err
}

// ComposerLog is a lightweight playthrough record for the feed composer.
type ComposerLog struct {
	ID        int64
	GameID    int64
	Name      string
	Status    string
	UpdatedAt time.Time
}

// ComposerTarget is a game the composer can post about, with its playthroughs.
type ComposerTarget struct {
	Game  *models.Game
	Shelf string
	Logs  []ComposerLog
}

// EnsureLogForGame returns the newest non-draft log for a user+game, creating
// a minimal auto-created log when none exists. It ensures games never have no
// log, as required by the Playing shelf and composer flows.
func (s *Store) EnsureLogForGame(ctx context.Context, userID, gameID int64) (*models.Log, error) {
	l, err := s.latestNonDraftLogFor(ctx, userID, gameID)
	if err == nil {
		return l, nil
	}
	if err != ErrNotFound {
		return nil, err
	}
	return s.CreateLog(ctx, LogInput{UserID: userID, GameID: gameID, Status: "playing", AutoCreated: true})
}

func (s *Store) latestNonDraftLogFor(ctx context.Context, userID, gameID int64) (*models.Log, error) {
	l, err := scanLog(s.DB.QueryRowContext(ctx, `SELECT `+logCols+` FROM logs l
		WHERE l.user_id=? AND l.game_id=? AND l.deleted_at IS NULL AND l.draft=0
		ORDER BY l.created_at DESC, l.id DESC LIMIT 1`, userID, gameID))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateLog(ctx, l)
	return l, nil
}

// SessionLogFor returns the log that should contain a game-page session. If
// the user has never logged the game it creates a minimal container log with
// auto_created set so the log itself does not appear as a duplicate card.
func (s *Store) SessionLogFor(ctx context.Context, userID, gameID int64) (*models.Log, error) {
	latest, err := s.LatestLogFor(ctx, userID, gameID)
	if err == nil {
		return latest, nil
	}
	if err != ErrNotFound {
		return nil, err
	}
	// Shelf state is separate from a log's played status, so an auto-created
	// session log always uses the neutral played outcome.
	return s.CreateLog(ctx, LogInput{UserID: userID, GameID: gameID, Status: "played", AutoCreated: true})
}

// ComposerTargets returns the games currently on the user's Playing shelf,
// newest first, with each game's non-draft playthroughs. Recently logged games
// that are not on the Playing shelf stay out of this list; the composer search
// is the way to post about them.
func (s *Store) ComposerTargets(ctx context.Context, userID int64, playingLimit int) ([]ComposerTarget, error) {
	if playingLimit <= 0 {
		playingLimit = 50
	}
	var targets []ComposerTarget
	seen := map[int64]bool{}

	playing, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`
		FROM statuses st JOIN games g ON g.id=st.game_id
		WHERE st.user_id=? AND st.shelf='playing'
		ORDER BY COALESCE(st.shelf_at,st.updated_at) DESC, g.id DESC LIMIT ?`, userID, playingLimit)
	if err != nil {
		return nil, err
	}
	for playing.Next() {
		game, err := scanGame(playing)
		if err != nil {
			playing.Close()
			return nil, err
		}
		if game == nil || seen[game.ID] {
			continue
		}
		seen[game.ID] = true
		targets = append(targets, ComposerTarget{Game: game, Shelf: "playing"})
	}
	if err := playing.Err(); err != nil {
		playing.Close()
		return nil, err
	}
	playing.Close()

	ids := make([]int64, 0, len(targets))
	for _, t := range targets {
		if t.Game != nil {
			ids = append(ids, t.Game.ID)
		}
	}
	logs, err := s.ComposerLogsForGames(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	for i := range targets {
		if targets[i].Game != nil {
			targets[i].Logs = logs[targets[i].Game.ID]
			if len(targets[i].Logs) == 0 && targets[i].Shelf == "playing" {
				if l, err := s.EnsureLogForGame(ctx, userID, targets[i].Game.ID); err == nil && l != nil {
					targets[i].Logs = []ComposerLog{{ID: l.ID, GameID: l.GameID, Name: l.Name, Status: l.Status, UpdatedAt: l.CreatedAt}}
					logs[targets[i].Game.ID] = targets[i].Logs
				}
			}
		}
	}
	return targets, nil
}

// ComposerLogsForGames loads non-draft playthroughs for a set of games in one
// query. Results are keyed by game ID and ordered by creation time, newest first.
func (s *Store) ComposerLogsForGames(ctx context.Context, userID int64, gameIDs []int64) (map[int64][]ComposerLog, error) {
	out := map[int64][]ComposerLog{}
	seen := map[int64]bool{}
	ids := make([]any, 0, len(gameIDs))
	placeholders := make([]string, 0, len(gameIDs))
	for _, id := range gameIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		placeholders = append(placeholders, "?")
	}
	if len(ids) == 0 {
		return out, nil
	}
	args := append([]any{userID}, ids...)
	rows, err := s.DB.QueryContext(ctx, `SELECT id,game_id,COALESCE(name,''),status,created_at
		FROM logs
		WHERE user_id=? AND deleted_at IS NULL AND draft=0 AND game_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l ComposerLog
		var created string
		if err := rows.Scan(&l.ID, &l.GameID, &l.Name, &l.Status, &created); err != nil {
			return nil, err
		}
		l.UpdatedAt = parseTime(created)
		out[l.GameID] = append(out[l.GameID], l)
	}
	return out, rows.Err()
}

func (s *Store) LatestLogFor(ctx context.Context, userID, gameID int64) (*models.Log, error) {
	l, err := scanLog(s.DB.QueryRowContext(ctx, `SELECT `+logCols+` FROM logs l
		WHERE l.user_id=? AND l.game_id=? AND l.deleted_at IS NULL ORDER BY l.updated_at DESC, l.id DESC LIMIT 1`, userID, gameID))
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateLog(ctx, l)
	return l, nil
}

// PlaytimeForGame returns the total logged playtime for one user and game.
func (s *Store) PlaytimeForGame(ctx context.Context, userID, gameID int64) (float64, error) {
	var hours float64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(playtime),0) FROM logs
		WHERE user_id=? AND game_id=? AND deleted_at IS NULL`, userID, gameID).Scan(&hours)
	return hours, err
}

// UserGameLogs returns every log a user made for one game, newest first.
// Drafts are included only when includeDrafts is set (the owner's view).
func (s *Store) UserGameLogs(ctx context.Context, userID, gameID int64, includeDrafts bool) ([]*models.Log, error) {
	where := `l.user_id=? AND l.game_id=? AND l.deleted_at IS NULL`
	if !includeDrafts {
		where += ` AND l.draft=0`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l WHERE `+where+`
		ORDER BY l.created_at DESC, l.id DESC`, userID, gameID)
	if err != nil {
		return nil, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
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

// LogsForGame lists public journal entries for a game. viewerID may be 0.
func (s *Store) LogsForGame(ctx context.Context, gameID, viewerID int64, limit, offset int) ([]*models.Log, int, error) {
	var total int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs l JOIN users u ON u.id=l.user_id
		WHERE l.game_id=? AND l.deleted_at IS NULL AND l.draft=0 AND u.private_profile=0`, gameID).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l JOIN users u ON u.id=l.user_id
		WHERE l.game_id=? AND l.deleted_at IS NULL AND l.draft=0 AND u.private_profile=0
		ORDER BY l.updated_at DESC LIMIT ? OFFSET ?`, gameID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, total, nil
}

func reviewOrder(sortKey, direction string) string {
	dir := "DESC"
	if direction == "asc" {
		dir = "ASC"
	}
	switch sortKey {
	case "rating":
		return "COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=l.user_id AND gr.game_id=l.game_id),l.rating) " + dir + ", l.created_at " + dir + ", l.id " + dir
	case "popularity":
		return "(SELECT COUNT(*) FROM log_likes ll WHERE ll.log_id=l.id) " + dir + ", l.created_at " + dir + ", l.id " + dir
	default:
		return "l.created_at " + dir + ", l.id " + dir
	}
}

func legacyReviewSort(sortKey string) (string, string) {
	switch sortKey {
	case "likes", "popular":
		return "popularity", "desc"
	case "rating":
		return "rating", "desc"
	case "oldest":
		return "date", "asc"
	default:
		return "date", "desc"
	}
}

// ReviewsForGame lists only reviews (not bare logs).
func (s *Store) ReviewsForGame(ctx context.Context, gameID int64, sortKey string, limit, offset int) ([]*models.Log, int, error) {
	var total int
	key, dir := legacyReviewSort(sortKey)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs l JOIN users u ON u.id=l.user_id
		WHERE l.game_id=? AND l.review<>'' AND l.draft=0 AND l.deleted_at IS NULL AND u.private_profile=0`, gameID).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l JOIN users u ON u.id=l.user_id
		WHERE l.game_id=? AND l.review<>'' AND l.draft=0 AND l.deleted_at IS NULL AND u.private_profile=0
		ORDER BY `+reviewOrder(key, dir)+` LIMIT ? OFFSET ?`, gameID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, total, nil
}

// ReviewsFeed lists public reviews, optionally scoped to a game and to the
// viewer's friends or approved followees.
func (s *Store) ReviewsFeed(ctx context.Context, viewerID int64, tab string, gameID int64, sortKey string, limit, offset int) ([]*models.Log, int, error) {
	key, dir := legacyReviewSort(sortKey)
	return s.ReviewsFeedSorted(ctx, viewerID, tab, gameID, key, dir, limit, offset)
}

// ReviewsFeedSorted applies the public sort keys and explicit direction.
func (s *Store) ReviewsFeedSorted(ctx context.Context, viewerID int64, tab string, gameID int64, sortKey, direction string, limit, offset int) ([]*models.Log, int, error) {
	conds := []string{"l.review<>''", "l.draft=0", "l.deleted_at IS NULL", "u.private_profile=0", "u.deactivated_at IS NULL"}
	args := []any{}
	if gameID > 0 {
		conds = append(conds, "l.game_id=?")
		args = append(args, gameID)
	}
	if tab == "friends" || tab == "following" {
		if viewerID == 0 {
			return nil, 0, nil
		}
		var ids []int64
		if tab == "friends" {
			ids = s.FriendIDs(ctx, viewerID)
		} else {
			ids = s.FollowingIDs(ctx, viewerID)
		}
		if len(ids) == 0 {
			return nil, 0, nil
		}
		conds = append(conds, "l.user_id IN ("+placeholders(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
	}
	where := " WHERE " + strings.Join(conds, " AND ")
	var total int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs l JOIN users u ON u.id=l.user_id`+where, args...).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l JOIN users u ON u.id=l.user_id`+where+`
		ORDER BY `+reviewOrder(sortKey, direction)+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, total, nil
}

// SearchReviews searches published review titles and bodies, plus the game
// title so a game-name query finds reviews of that game.
func (s *Store) SearchReviews(ctx context.Context, q string, limit, offset int, includeAdult bool) ([]*models.Log, int, error) {
	if strings.TrimSpace(q) == "" {
		return nil, 0, nil
	}
	conds := []string{
		"l.review<>''", "l.draft=0", "l.deleted_at IS NULL",
		"u.private_profile=0", "u.deactivated_at IS NULL",
	}
	args := []any{}
	match := ftsQuery(q)
	title := "%" + escapeLike(q) + "%"
	if match != "" {
		conds = append(conds, `(l.id IN (SELECT rowid FROM logs_fts WHERE logs_fts MATCH ?) OR l.review_title LIKE ? ESCAPE '\' OR g.title LIKE ? ESCAPE '\')`)
		args = append(args, match, title, title)
	} else {
		conds = append(conds, `(l.review_title LIKE ? ESCAPE '\' OR g.title LIKE ? ESCAPE '\')`)
		args = append(args, title, title)
	}
	if !includeAdult {
		conds = append(conds, "g.adult=0")
	}
	where := " WHERE " + strings.Join(conds, " AND ")
	from := ` FROM logs l JOIN users u ON u.id=l.user_id JOIN games g ON g.id=l.game_id`
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+from+where+`
		ORDER BY l.updated_at DESC, l.id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, total, nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// UserLogs returns a user's journal respecting profile privacy for viewers.
func (s *Store) UserLogs(ctx context.Context, userID int64, hasReview bool, limit, offset int) ([]*models.Log, int, error) {
	extra := ""
	if hasReview {
		extra = " AND l.review<>''"
	}
	var total int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs l WHERE l.user_id=? AND l.deleted_at IS NULL`+extra, userID).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.user_id=? AND l.deleted_at IS NULL`+extra+`
		ORDER BY l.updated_at DESC LIMIT ? OFFSET ?`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	for _, l := range out {
		s.hydrateLog(ctx, l)
	}
	return out, total, nil
}

func (s *Store) DraftsFor(ctx context.Context, userID int64) ([]*models.Log, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+logCols+` FROM logs l WHERE l.user_id=? AND l.draft=1 AND l.deleted_at IS NULL ORDER BY l.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	var out []*models.Log
	for rows.Next() {
		l, err := scanLog(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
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

func (s *Store) LikeLog(ctx context.Context, logID, userID int64, like bool) error {
	var err error
	if like {
		_, err = s.DB.ExecContext(ctx, `INSERT INTO log_likes(log_id,user_id,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, logID, userID, Now())
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM log_likes WHERE log_id=? AND user_id=?`, logID, userID)
	}
	return err
}

func (s *Store) HasLikedLog(ctx context.Context, logID, userID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM log_likes WHERE log_id=? AND user_id=?`, logID, userID).Scan(&n)
	return n > 0
}

// ---- statuses ----

func (s *Store) StatusFor(ctx context.Context, userID, gameID int64) (models.Status, error) {
	st := models.Status{UserID: userID, GameID: gameID}
	var liked int
	var shelf, playedAt, shelfAt, updated string
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(shelf,''),played,updated_at,
		COALESCE(played_at,''),COALESCE(shelf_at,'')
		FROM statuses WHERE user_id=? AND game_id=?`, userID, gameID).
		Scan(&shelf, &st.Played, &updated, &playedAt, &shelfAt)
	if err != nil && err != sql.ErrNoRows {
		return st, err
	}
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_likes WHERE user_id=? AND game_id=?`, userID, gameID).Scan(&liked)
	st.Shelf = strings.TrimSpace(shelf)
	st.Playing = st.Shelf == "playing"
	st.Backlog = st.Shelf == "backlog"
	st.Wishlist = st.Shelf == "wishlist"
	st.Liked = liked > 0
	if err == nil {
		st.UpdatedAt = parseTime(updated)
		st.PlayedAt = parseTime(playedAt)
		st.ShelfAt = parseTime(shelfAt)
		st.PlayingAt = parseTime(shelfAt)
		st.BacklogAt = parseTime(shelfAt)
		st.WishlistAt = parseTime(shelfAt)
		if !st.Playing {
			st.PlayingAt = time.Time{}
		}
		if !st.Backlog {
			st.BacklogAt = time.Time{}
		}
		if !st.Wishlist {
			st.WishlistAt = time.Time{}
		}
	}
	return st, nil
}

// SetShelf replaces the user's shelf for a game. Removing a shelf leaves the
// times-played counter alone. Playing and played shelves imply at least one
// play, so the counter is raised when needed.
func (s *Store) SetShelf(ctx context.Context, userID, gameID int64, shelf string) error {
	shelf = strings.ToLower(strings.TrimSpace(shelf))
	if !ValidShelf(shelf) {
		return ErrNotFound
	}
	now := Now()
	var shelfAt any
	if shelf != "" {
		shelfAt = now
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO statuses(user_id,game_id,shelf,shelf_at,updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(user_id,game_id) DO UPDATE SET
		shelf=excluded.shelf,
		shelf_at=CASE WHEN excluded.shelf='' THEN NULL
			WHEN statuses.shelf=excluded.shelf THEN statuses.shelf_at
			ELSE excluded.shelf_at END,
		updated_at=excluded.updated_at`, userID, gameID, shelf, shelfAt, now)
	if err != nil {
		return err
	}
	if shelf == "playing" || shelf == "played" {
		if err := s.EnsurePlayed(ctx, userID, gameID); err != nil {
			return err
		}
	}
	if shelf == "playing" {
		if _, err := s.EnsureLogForGame(ctx, userID, gameID); err != nil {
			return err
		}
	}
	if err := s.cleanupEmptyStatus(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// SetStatusFlag is a compatibility wrapper for older callers. There is only
// one shelf now, so switching a flag replaces the shelf and clearing a flag
// removes the shelf only when it is the selected one.
func (s *Store) SetStatusFlag(ctx context.Context, userID, gameID int64, flag string, on bool) error {
	switch flag {
	case "playing", "backlog", "wishlist":
	default:
		return ErrNotFound
	}
	if on {
		return s.SetShelf(ctx, userID, gameID, flag)
	}
	st, err := s.StatusFor(ctx, userID, gameID)
	if err != nil {
		return err
	}
	if st.Shelf != flag {
		return nil
	}
	return s.SetShelf(ctx, userID, gameID, "")
}

// SetPlayedCount sets the user's play counter exactly, clamping it at zero.
func (s *Store) SetPlayedCount(ctx context.Context, userID, gameID int64, count int) error {
	if count < 0 {
		count = 0
	}
	now := Now()
	var playedAt any
	if count > 0 {
		playedAt = now
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO statuses(user_id,game_id,played,played_at,updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(user_id,game_id) DO UPDATE SET played=excluded.played,
		played_at=CASE WHEN excluded.played=0 THEN NULL
			WHEN statuses.played=0 THEN excluded.updated_at ELSE statuses.played_at END,
		updated_at=excluded.updated_at`,
		userID, gameID, count, playedAt, now)
	if err != nil {
		return err
	}
	if err := s.cleanupEmptyStatus(ctx, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// EnsurePlayed raises the play counter to at least one. It never changes the
// shelf: play counts and game shelves are independent.
func (s *Store) EnsurePlayed(ctx context.Context, userID, gameID int64) error {
	now := Now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO statuses(user_id,game_id,played,played_at,updated_at)
		VALUES(?,?,1,?,?)
		ON CONFLICT(user_id,game_id) DO UPDATE SET played=MAX(statuses.played,1),
		played_at=CASE WHEN statuses.played=0 THEN excluded.played_at ELSE statuses.played_at END,
		updated_at=excluded.updated_at`,
		userID, gameID, now, now)
	if err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

func (s *Store) cleanupEmptyStatus(ctx context.Context, userID, gameID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM statuses
		WHERE user_id=? AND game_id=? AND COALESCE(shelf,'')='' AND played=0`, userID, gameID)
	return err
}

// ToggleGameLike flips a game like and reports the new state. Likes stay
// separate from shelf flags and play counts.
func (s *Store) ToggleGameLike(ctx context.Context, userID, gameID int64) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var existing int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_likes WHERE user_id=? AND game_id=?`, userID, gameID).Scan(&existing); err != nil {
		return false, err
	}
	liked := existing == 0
	if liked {
		_, err = tx.ExecContext(ctx, `INSERT INTO game_likes(user_id,game_id,created_at) VALUES(?,?,?)`, userID, gameID, Now())
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM game_likes WHERE user_id=? AND game_id=?`, userID, gameID)
	}
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if err := s.RefreshGameStats(ctx, gameID); err != nil {
		return false, err
	}
	return liked, nil
}

// SetStatuses replaces a user's shelf in one write. Imports use this so a
// single game refresh maps their old flags onto one shelf. A played import
// keeps any higher play count the user has already recorded.
func (s *Store) SetStatuses(ctx context.Context, userID, gameID int64, played, playing, backlog, wishlist, liked bool) error {
	now := Now()
	shelf := ""
	switch {
	case playing:
		shelf = "playing"
	case played:
		shelf = "played"
	case backlog:
		shelf = "backlog"
	case wishlist:
		shelf = "wishlist"
	}
	playedCount := 0
	var playedAt, shelfAt any
	if played {
		playedCount = 1
		playedAt = now
	}
	if shelf != "" {
		shelfAt = now
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO statuses(user_id,game_id,played,played_at,shelf,shelf_at,updated_at)
		VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(user_id,game_id) DO UPDATE SET
		played=CASE WHEN excluded.played>0 THEN MAX(statuses.played,1) ELSE statuses.played END,
		played_at=CASE WHEN excluded.played>0 AND statuses.played=0 THEN excluded.played_at ELSE statuses.played_at END,
		shelf=excluded.shelf,
		shelf_at=CASE WHEN excluded.shelf='' THEN NULL
			WHEN statuses.shelf=excluded.shelf THEN statuses.shelf_at
			ELSE excluded.shelf_at END,
		updated_at=excluded.updated_at`,
		userID, gameID, playedCount, playedAt, shelf, shelfAt, now)
	if err != nil {
		return err
	}
	if shelf == "playing" {
		if _, err := s.EnsureLogForGame(ctx, userID, gameID); err != nil {
			return err
		}
	}
	if err := s.cleanupEmptyStatus(ctx, userID, gameID); err != nil {
		return err
	}
	if liked {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO game_likes(user_id,game_id,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, userID, gameID, now); err != nil {
			return err
		}
	} else if _, err := s.DB.ExecContext(ctx, `DELETE FROM game_likes WHERE user_id=? AND game_id=?`, userID, gameID); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

func (s *Store) ClearStatus(ctx context.Context, userID, gameID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM statuses WHERE user_id=? AND game_id=?`, userID, gameID)
	if err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// GameStatusCounts returns counts per shelf and the viewer's status.
func (s *Store) GameStatusCounts(ctx context.Context, gameID int64) map[string]int {
	out := map[string]int{}
	rows, err := s.DB.QueryContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN shelf='played' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN shelf='playing' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN shelf='backlog' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN shelf='wishlist' THEN 1 ELSE 0 END),0)
		FROM statuses WHERE game_id=?`, gameID)
	if err != nil {
		return out
	}
	var p, pl, b, w int
	if rows.Next() {
		rows.Scan(&p, &pl, &b, &w)
	}
	rows.Close()
	out["played"] = p
	out["playing"] = pl
	out["backlog"] = b
	out["wishlist"] = w
	var likes int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_likes WHERE game_id=?`, gameID).Scan(&likes)
	out["liked"] = likes
	return out
}

// RatingDistribution returns counts keyed by 1-10 scores, which map to half
// stars on the five-star scale used by game pages.
func (s *Store) RatingDistribution(ctx context.Context, gameID int64) map[int]int {
	out := map[int]int{}
	rows, err := s.DB.QueryContext(ctx, `SELECT rating,COUNT(*) FROM game_ratings WHERE game_id=? AND rating>0 GROUP BY rating`, gameID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r float64
		var n int
		rows.Scan(&r, &n)
		bucket := int(r + 0.5)
		if bucket < 1 {
			bucket = 1
		} else if bucket > 10 {
			bucket = 10
		}
		out[bucket] += n
	}
	return out
}

// RecentlyPlayed is a game on the user's played or currently-playing shelf,
// with the time it entered that shelf and their primary rating, if any.
type RecentlyPlayed struct {
	Game    *models.Game
	Rating  float64
	Event   string
	EventAt time.Time
}

// RecentlyPlayedGames returns played and currently-playing games newest first.
// Backlog and wishlist changes do not affect the event time.
func (s *Store) RecentlyPlayedGames(ctx context.Context, userID int64, limit int) ([]RecentlyPlayed, error) {
	if limit <= 0 {
		limit = 6
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`,
		CASE WHEN st.shelf='playing' THEN 'Playing' ELSE 'Played' END,
		COALESCE(st.shelf_at,st.updated_at),
		COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=st.user_id AND gr.game_id=st.game_id AND gr.rating>0),0)
		FROM statuses st JOIN games g ON g.id=st.game_id
		WHERE st.user_id=? AND st.shelf IN ('playing','played')
		ORDER BY COALESCE(st.shelf_at,st.updated_at) DESC, g.id DESC
		LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RecentlyPlayed
	for rows.Next() {
		var entry RecentlyPlayed
		var eventAt string
		game, err := scanGameWith(rows, &entry.Event, &eventAt, &entry.Rating)
		if err != nil {
			return nil, err
		}
		entry.Game = game
		entry.EventAt = parseTime(eventAt)
		out = append(out, entry)
	}
	return out, rows.Err()
}

// UserShelfCounts returns how many games are on each of the user's shelves.
func (s *Store) UserShelfCounts(ctx context.Context, userID int64) map[string]int {
	counts := map[string]int{"playing": 0, "played": 0, "backlog": 0, "wishlist": 0}
	rows, err := s.DB.QueryContext(ctx, `SELECT shelf,COUNT(*) FROM statuses WHERE user_id=? AND COALESCE(shelf,'')<>'' GROUP BY shelf`, userID)
	if err != nil {
		return counts
	}
	defer rows.Close()
	for rows.Next() {
		var shelf string
		var n int
		if rows.Scan(&shelf, &n) == nil {
			counts[shelf] = n
		}
	}
	return counts
}

// ShelfGame is one game on a profile shelf and when it arrived there.
type ShelfGame struct {
	Game    *models.Game
	Rating  float64
	AddedAt time.Time
}

// ShelfGames returns the most recently added games for one shelf.
func (s *Store) ShelfGames(ctx context.Context, userID int64, shelf string, limit int) ([]ShelfGame, error) {
	if limit <= 0 {
		limit = 3
	}
	shelf = strings.ToLower(strings.TrimSpace(shelf))
	if shelf == "" || !ValidShelf(shelf) {
		return nil, ErrNotFound
	}
	condition := "st.shelf=?"
	eventAt := "COALESCE(st.shelf_at,st.updated_at)"
	rows, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`,`+eventAt+`,
		COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=st.user_id AND gr.game_id=st.game_id AND gr.rating>0),0)
		FROM statuses st JOIN games g ON g.id=st.game_id
		WHERE st.user_id=? AND `+condition+`
		ORDER BY `+eventAt+` DESC, g.id DESC LIMIT ?`, userID, shelf, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShelfGame
	for rows.Next() {
		var entry ShelfGame
		var addedAt string
		game, err := scanGameWith(rows, &addedAt, &entry.Rating)
		if err != nil {
			return nil, err
		}
		entry.Game = game
		entry.AddedAt = parseTime(addedAt)
		out = append(out, entry)
	}
	return out, rows.Err()
}

// ---- sessions ----

func (s *Store) SessionsFor(ctx context.Context, logID int64) ([]models.Session, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,note,note_privacy,playtime,COALESCE(started_on,''),COALESCE(ended_on,''),created_at
		FROM play_sessions WHERE log_id=? ORDER BY COALESCE(started_on,created_at) DESC`, logID)
	if err != nil {
		return nil, err
	}
	var out []models.Session
	for rows.Next() {
		var x models.Session
		var created string
		x.LogID = logID
		rows.Scan(&x.ID, &x.Note, &x.NotePrivacy, &x.Playtime, &x.StartedOn, &x.EndedOn, &created)
		x.CreatedAt = parseTime(created)
		out = append(out, x)
	}
	err = rows.Err()
	// Days and tags need their own queries, so release the cursor first.
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Days, _ = s.sessionStrings(ctx, "play_session_days", "day", out[i].ID)
		out[i].Tags, _ = s.sessionStrings(ctx, "play_session_tags", "tag", out[i].ID)
	}
	return out, nil
}

func (s *Store) sessionStrings(ctx context.Context, table, col string, id int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+col+` FROM `+table+` WHERE session_id=? ORDER BY 1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		rows.Scan(&v)
		out = append(out, v)
	}
	return out, rows.Err()
}

// SessionByID loads one session row without its days or tags.
func (s *Store) SessionByID(ctx context.Context, id int64) (*models.Session, error) {
	var x models.Session
	var created string
	err := s.DB.QueryRowContext(ctx, `SELECT id,log_id,note,note_privacy,playtime,COALESCE(started_on,''),COALESCE(ended_on,''),created_at
		FROM play_sessions WHERE id=?`, id).
		Scan(&x.ID, &x.LogID, &x.Note, &x.NotePrivacy, &x.Playtime, &x.StartedOn, &x.EndedOn, &created)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	x.CreatedAt = parseTime(created)
	x.Days, _ = s.sessionStrings(ctx, "play_session_days", "day", id)
	x.Tags, _ = s.sessionStrings(ctx, "play_session_tags", "tag", id)
	return &x, nil
}

// SessionsForViewer returns sessions with notes hidden from viewers who are
// not allowed to read them.
func (s *Store) SessionsForViewer(ctx context.Context, logID, viewerID int64) ([]models.Session, error) {
	var owner int64
	if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM logs WHERE id=? AND deleted_at IS NULL`, logID).Scan(&owner); err != nil {
		return nil, ErrNotFound
	}
	sessions, err := s.SessionsFor(ctx, logID)
	if err != nil {
		return nil, err
	}
	friend := viewerID != 0 && viewerID != owner && s.Mutual(ctx, viewerID, owner)
	for i := range sessions {
		if viewerID == owner || noteVisibleTo(sessions[i].NotePrivacy, friend) {
			continue
		}
		sessions[i].Note = ""
		sessions[i].NoteHTML = ""
	}
	return sessions, nil
}

// noteVisibleTo implements the documented note privacy set: everyone, friends
// and none (private). An empty value follows the old default of friends.
func noteVisibleTo(privacy string, friend bool) bool {
	switch privacy {
	case "everyone", "public":
		return true
	case "none", "private":
		return false
	default:
		return friend
	}
}

// NormalizeNotePrivacy maps legacy values onto everyone/friends/none.
func NormalizeNotePrivacy(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "everyone", "public":
		return "everyone"
	case "none", "private":
		return "none"
	case "friends", "":
		return "friends"
	}
	return "friends"
}

// UpdateSessionFor updates a session only when the log belongs to userID.
func (s *Store) UpdateSessionFor(ctx context.Context, id, userID int64, in SessionInput) error {
	var logID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT ps.log_id FROM play_sessions ps JOIN logs l ON l.id=ps.log_id
		WHERE ps.id=? AND l.user_id=?`, id, userID).Scan(&logID); err != nil {
		return ErrNotFound
	}
	in.LogID = logID
	return s.UpdateSession(ctx, id, in)
}

// PlayDay is one day that has a play session.
type PlayDay struct {
	Day      string
	Sessions int
	Hours    float64
}

// PlayCalendar returns the days a user logged sessions on, newest first.
func (s *Store) PlayCalendar(ctx context.Context, userID int64, limit int) ([]PlayDay, error) {
	if limit <= 0 {
		limit = 400
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT psd.day,COUNT(DISTINCT ps.id),COALESCE(SUM(ps.playtime),0)
		FROM play_session_days psd JOIN play_sessions ps ON ps.id=psd.session_id
		JOIN logs l ON l.id=ps.log_id AND l.deleted_at IS NULL
		WHERE l.user_id=? GROUP BY psd.day ORDER BY psd.day DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlayDay
	for rows.Next() {
		var d PlayDay
		if err := rows.Scan(&d.Day, &d.Sessions, &d.Hours); err != nil {
			continue
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type SessionInput struct {
	LogID       int64
	Note        string
	NotePrivacy string
	Playtime    float64
	Days        []string
	Tags        []string
}

// capSessionTags enforces the documented 8-tag limit and removes duplicates.
func capSessionTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) == 8 {
			break
		}
	}
	return out
}

func (s *Store) CreateSession(ctx context.Context, in SessionInput) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	in.NotePrivacy = NormalizeNotePrivacy(in.NotePrivacy)
	res, err := tx.ExecContext(ctx, `INSERT INTO play_sessions(log_id,note,note_privacy,playtime,created_at) VALUES(?,?,?,?,?)`,
		in.LogID, in.Note, in.NotePrivacy, in.Playtime, Now())
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	for _, d := range in.Days {
		if d != "" {
			tx.ExecContext(ctx, `INSERT OR IGNORE INTO play_session_days(session_id,day) VALUES(?,?)`, id, d)
		}
	}
	for _, t := range capSessionTags(in.Tags) {
		tx.ExecContext(ctx, `INSERT OR IGNORE INTO play_session_tags(session_id,tag) VALUES(?,?)`, id, t)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.recalcPlaytime(ctx, in.LogID)
	return id, nil
}

func (s *Store) UpdateSession(ctx context.Context, id int64, in SessionInput) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	in.NotePrivacy = NormalizeNotePrivacy(in.NotePrivacy)
	if _, err := tx.ExecContext(ctx, `UPDATE play_sessions SET note=?,note_privacy=?,playtime=? WHERE id=?`, in.Note, in.NotePrivacy, in.Playtime, id); err != nil {
		return err
	}
	tx.ExecContext(ctx, `DELETE FROM play_session_days WHERE session_id=?`, id)
	tx.ExecContext(ctx, `DELETE FROM play_session_tags WHERE session_id=?`, id)
	for _, d := range in.Days {
		if d != "" {
			tx.ExecContext(ctx, `INSERT OR IGNORE INTO play_session_days(session_id,day) VALUES(?,?)`, id, d)
		}
	}
	for _, t := range capSessionTags(in.Tags) {
		tx.ExecContext(ctx, `INSERT OR IGNORE INTO play_session_tags(session_id,tag) VALUES(?,?)`, id, t)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.recalcPlaytime(ctx, in.LogID)
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, id, userID int64) error {
	var logID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT ps.log_id FROM play_sessions ps JOIN logs l ON l.id=ps.log_id WHERE ps.id=? AND l.user_id=?`, id, userID).Scan(&logID); err != nil {
		return ErrNotFound
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM play_sessions WHERE id=?`, id); err != nil {
		return err
	}
	s.recalcPlaytime(ctx, logID)
	return nil
}

// DeleteSessionsForLog clears a log's journal so an import can restore it
// exactly without duplicating sessions on a re-import.
func (s *Store) DeleteSessionsForLog(ctx context.Context, logID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM play_sessions WHERE log_id=?`, logID)
	if err != nil {
		return err
	}
	s.recalcPlaytime(ctx, logID)
	return nil
}

func (s *Store) recalcPlaytime(ctx context.Context, logID int64) {
	var total float64
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(playtime),0) FROM play_sessions WHERE log_id=?`, logID).Scan(&total)
	if total > 0 {
		s.DB.ExecContext(ctx, `UPDATE logs SET playtime=? WHERE id=? AND sync_sessions=1`, total, logID)
	}
}

// PlayDays returns the set of days the user played a game, for the calendar.
func (s *Store) PlayDays(ctx context.Context, userID, gameID int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT psd.day FROM play_session_days psd
		JOIN play_sessions ps ON ps.id=psd.session_id JOIN logs l ON l.id=ps.log_id
		WHERE l.user_id=? AND l.game_id=? ORDER BY psd.day`, userID, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		rows.Scan(&d)
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---- library ----

func (s *Store) LibraryFor(ctx context.Context, userID int64) ([]models.LibraryEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,user_id,game_id,platform_id,ownership,medium,storefront,edition,created_at
		FROM library_entries WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	var out []models.LibraryEntry
	for rows.Next() {
		var e models.LibraryEntry
		var platform sql.NullInt64
		var created string
		rows.Scan(&e.ID, &e.UserID, &e.GameID, &platform, &e.Ownership, &e.Medium, &e.Storefront, &e.Edition, &created)
		if platform.Valid {
			e.PlatformID = &platform.Int64
		}
		e.CreatedAt = parseTime(created)
		out = append(out, e)
	}
	err = rows.Err()
	// The cursor must be released before the per-row lookups use a connection.
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].PlatformID != nil {
			var name string
			s.DB.QueryRowContext(ctx, `SELECT name FROM platforms WHERE id=?`, *out[i].PlatformID).Scan(&name)
			out[i].Platform = name
		}
		if g, err := s.GameByID(ctx, out[i].GameID); err == nil {
			out[i].Game = g
		}
	}
	return out, nil
}

func (s *Store) LibraryEntry(ctx context.Context, userID, gameID int64) (*models.LibraryEntry, error) {
	var e models.LibraryEntry
	var platform sql.NullInt64
	var created string
	err := s.DB.QueryRowContext(ctx, `SELECT id,user_id,game_id,platform_id,ownership,medium,storefront,edition,created_at
		FROM library_entries WHERE user_id=? AND game_id=?`, userID, gameID).
		Scan(&e.ID, &e.UserID, &e.GameID, &platform, &e.Ownership, &e.Medium, &e.Storefront, &e.Edition, &created)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if platform.Valid {
		e.PlatformID = &platform.Int64
	}
	e.CreatedAt = parseTime(created)
	return &e, nil
}

func (s *Store) SaveLibraryEntry(ctx context.Context, userID, gameID int64, platformID *int64, ownership, medium, storefront, edition string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO library_entries(user_id,game_id,platform_id,ownership,medium,storefront,edition,created_at)
		VALUES(?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, userID, gameID, platformID, ownership, medium, storefront, edition, Now())
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE library_entries SET platform_id=?,ownership=?,medium=?,storefront=?,edition=? WHERE user_id=? AND game_id=?`,
		platformID, ownership, medium, storefront, edition, userID, gameID)
	return err
}

func (s *Store) RemoveLibraryEntry(ctx context.Context, userID, gameID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM library_entries WHERE user_id=? AND game_id=?`, userID, gameID)
	return err
}

// UserGameRow is one game on the profile Games tab: shelf flags, the primary
// rating, totals, and the latest log's played status.
type UserGameRow struct {
	Game              *models.Game
	Shelf             string
	Played            int
	Playing           bool
	Backlog           bool
	Wishlist          bool
	Rating            float64
	Playtime          float64
	Mastered          bool
	HasReview         bool
	Drafts            int
	Logs              int
	LastLogID         int64
	PlayedStatus      string
	Ownership         string
	Medium            string
	Platform          string
	PlatformID        int64
	Storefront        string
	Edition           string
	InLibrary         bool
	PlayedYear        int
	ReleasedPlatforms []string
	PlayedPlatforms   []string
	LoggedPlatforms   []string
	Tags              []string
	CustomCover       bool
	UpdatedAt         time.Time
}

// UserGameRows returns every game the user has a status, log or library entry
// for, newest activity first. Filtering happens in the web layer so the same
// rows serve every Games-tab filter.
func (s *Store) UserGameRows(ctx context.Context, userID int64) ([]UserGameRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+gameCols+`,
		COALESCE(st.shelf,''),COALESCE(st.played,0),
		COALESCE(st.updated_at,g.updated_at),
		COALESCE((SELECT gr.rating FROM game_ratings gr WHERE gr.user_id=x.user_id AND gr.game_id=x.game_id AND gr.rating>0),0),
		COALESCE((SELECT SUM(l.playtime) FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL),0),
		COALESCE((SELECT MAX(l.mastered) FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL),0),
		COALESCE((SELECT MAX(CASE WHEN l.review<>'' THEN 1 ELSE 0 END) FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL),0),
		COALESCE((SELECT COUNT(*) FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL AND l.draft=1),0),
		COALESCE((SELECT COUNT(*) FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL),0),
		COALESCE((SELECT l.id FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL ORDER BY l.updated_at DESC LIMIT 1),0),
		COALESCE((SELECT l.status FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL ORDER BY l.updated_at DESC LIMIT 1),''),
		COALESCE((SELECT le.ownership FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),''),
		COALESCE((SELECT le.medium FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),''),
		COALESCE((SELECT p.name FROM library_entries le JOIN platforms p ON p.id=le.platform_id
			WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),''),
		COALESCE((SELECT MAX(CAST(substr(COALESCE(l.started_at,l.finished_at,st.played_at),1,4) AS INTEGER))
			FROM logs l WHERE l.user_id=x.user_id AND l.game_id=x.game_id AND l.deleted_at IS NULL),0),
		COALESCE((SELECT le.storefront FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),''),
		COALESCE((SELECT le.edition FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),''),
		COALESCE((SELECT le.platform_id FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),0),
		COALESCE((SELECT 1 FROM library_entries le WHERE le.user_id=x.user_id AND le.game_id=x.game_id LIMIT 1),0),
		COALESCE((SELECT 1 FROM covers c WHERE c.user_id=x.user_id AND c.game_id=x.game_id AND c.url<>'' LIMIT 1),0)
		FROM (SELECT user_id,game_id FROM statuses WHERE user_id=?
			UNION SELECT user_id,game_id FROM library_entries WHERE user_id=?
			UNION SELECT user_id,game_id FROM logs WHERE user_id=? AND deleted_at IS NULL) x
		JOIN games g ON g.id=x.game_id
		LEFT JOIN statuses st ON st.user_id=x.user_id AND st.game_id=x.game_id
		ORDER BY COALESCE(st.updated_at,g.updated_at) DESC, g.id DESC`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	var out []UserGameRow
	for rows.Next() {
		var row UserGameRow
		var mastered, review, inLibrary, customCover int
		var updated, playedStatus, ownership, medium, platform, storefront, edition string
		var platformID int64
		g, err := scanGameWith(rows, &row.Shelf, &row.Played, &updated,
			&row.Rating, &row.Playtime, &mastered, &review, &row.Drafts, &row.Logs, &row.LastLogID,
			&playedStatus, &ownership, &medium, &platform, &row.PlayedYear,
			&storefront, &edition, &platformID, &inLibrary, &customCover)
		if err != nil {
			rows.Close()
			return nil, err
		}
		row.Game = g
		row.Playing = row.Shelf == "playing"
		row.Backlog = row.Shelf == "backlog"
		row.Wishlist = row.Shelf == "wishlist"
		row.Mastered = mastered == 1
		row.HasReview = review == 1
		// No log means no playthrough outcome; leave it blank so a shelf-only
		// game doesn't read as played.
		if playedStatus != "" {
			row.PlayedStatus = NormalizePlayedStatus(playedStatus)
		}
		row.Ownership = ownership
		row.Medium = medium
		row.Platform = platform
		row.PlatformID = platformID
		row.Storefront = storefront
		row.Edition = edition
		row.InLibrary = inLibrary == 1
		row.CustomCover = customCover == 1
		row.UpdatedAt = parseTime(updated)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	// Platform associations live in three places: the catalog's released-on
	// platforms, and the log's played-on / release platforms. Load them in
	// three grouped lookups so the filter options and matching use the same
	// names.
	released, err := s.userGamePlatformMap(ctx, `SELECT gp.game_id, p.name
		FROM game_platforms gp JOIN platforms p ON p.id=gp.platform_id
		WHERE gp.game_id IN (SELECT game_id FROM statuses WHERE user_id=?
			UNION SELECT game_id FROM library_entries WHERE user_id=?
			UNION SELECT game_id FROM logs WHERE user_id=? AND deleted_at IS NULL)
		ORDER BY p.name`, userID)
	if err != nil {
		return nil, err
	}
	played, err := s.userGamePlatformMap(ctx, `SELECT DISTINCT l.game_id, p.name
		FROM logs l JOIN platforms p ON p.id=l.played_on_id
		WHERE l.user_id=? AND l.deleted_at IS NULL AND l.played_on_id IS NOT NULL
		ORDER BY p.name`, userID)
	if err != nil {
		return nil, err
	}
	logged, err := s.userGamePlatformMap(ctx, `SELECT DISTINCT l.game_id, p.name
		FROM logs l JOIN platforms p ON p.id=l.platform_id
		WHERE l.user_id=? AND l.deleted_at IS NULL AND l.platform_id IS NOT NULL
		ORDER BY p.name`, userID)
	if err != nil {
		return nil, err
	}
	tags, err := s.userGamePlatformMap(ctx, `SELECT gt.game_id, gt.tag
		FROM game_tags gt
		WHERE gt.game_id IN (SELECT game_id FROM statuses WHERE user_id=?
			UNION SELECT game_id FROM library_entries WHERE user_id=?
			UNION SELECT game_id FROM logs WHERE user_id=? AND deleted_at IS NULL)
		ORDER BY gt.tag`, userID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		id := out[i].Game.ID
		out[i].ReleasedPlatforms = released[id]
		out[i].PlayedPlatforms = played[id]
		out[i].LoggedPlatforms = logged[id]
		out[i].Tags = tags[id]
	}
	return out, nil
}

func (s *Store) userGamePlatformMap(ctx context.Context, query string, userID int64) (map[int64][]string, error) {
	args := []any{userID}
	if strings.Count(query, "?") == 3 {
		args = []any{userID, userID, userID}
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var gameID int64
		var name string
		if err := rows.Scan(&gameID, &name); err != nil {
			return nil, err
		}
		if name == "" {
			continue
		}
		out[gameID] = append(out[gameID], name)
	}
	return out, rows.Err()
}

// DeleteGameData removes the user's logs, journal, library, cover, status and
// likes for one game. It is the editor's "delete all data for this game".
func (s *Store) DeleteGameData(ctx context.Context, userID, gameID int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	for _, stmt := range []string{
		`UPDATE posts SET deleted_at=? WHERE subject_type='log' AND subject_id IN (SELECT id FROM logs WHERE user_id=? AND game_id=?)`,
		`UPDATE comments SET deleted_at=? WHERE subject_type='log' AND subject_id IN (SELECT id FROM logs WHERE user_id=? AND game_id=?)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, now, userID, gameID); err != nil {
			return err
		}
	}
	for _, stmt := range []string{
		`DELETE FROM play_sessions WHERE log_id IN (SELECT id FROM logs WHERE user_id=? AND game_id=?)`,
		`DELETE FROM logs WHERE user_id=? AND game_id=?`,
		`DELETE FROM library_entries WHERE user_id=? AND game_id=?`,
		`DELETE FROM covers WHERE user_id=? AND game_id=?`,
		`DELETE FROM hidden_games WHERE user_id=? AND game_id=?`,
		`DELETE FROM statuses WHERE user_id=? AND game_id=?`,
		`DELETE FROM activities WHERE user_id=? AND game_id=?`,
		`DELETE FROM game_ratings WHERE user_id=? AND game_id=?`,
		`DELETE FROM game_likes WHERE user_id=? AND game_id=?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, userID, gameID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.RefreshGameStats(ctx, gameID)
}

// ---- covers / hidden games ----

func (s *Store) SetCover(ctx context.Context, userID, gameID int64, url string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO covers(user_id,game_id,url) VALUES(?,?,?)
		ON CONFLICT(user_id,game_id) DO UPDATE SET url=excluded.url`, userID, gameID, url)
	return err
}

func (s *Store) CoverFor(ctx context.Context, userID, gameID int64) string {
	var url string
	s.DB.QueryRowContext(ctx, `SELECT url FROM covers WHERE user_id=? AND game_id=?`, userID, gameID).Scan(&url)
	return url
}

// PlayerCovers shows which cover each user picked on the game page.
func (s *Store) PlayerCovers(ctx context.Context, gameID int64) map[int64]string {
	out := map[int64]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT user_id,url FROM covers WHERE game_id=?`, gameID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var url string
		rows.Scan(&uid, &url)
		out[uid] = url
	}
	return out
}

func (s *Store) HideGame(ctx context.Context, userID, gameID int64, hide bool) error {
	if hide {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO hidden_games(user_id,game_id,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING`, userID, gameID, Now())
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM hidden_games WHERE user_id=? AND game_id=?`, userID, gameID)
	return err
}

func (s *Store) IsGameHidden(ctx context.Context, userID, gameID int64) bool {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM hidden_games WHERE user_id=? AND game_id=?`, userID, gameID).Scan(&n)
	return n > 0
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// CountLogLikes returns the number of likes on a log.
func (s *Store) CountLogLikes(ctx context.Context, logID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM log_likes WHERE log_id=?`, logID).Scan(&n)
	return n
}

// GameLikes returns recent users who liked a game and the total count.
func (s *Store) GameLikes(ctx context.Context, gameID int64, limit int) (int, []*models.User) {
	var total int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_likes WHERE game_id=?`, gameID).Scan(&total)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+prefixedUserCols("u")+` FROM game_likes gl JOIN users u ON u.id=gl.user_id
		WHERE gl.game_id=? ORDER BY gl.created_at DESC LIMIT ?`, gameID, limit)
	if err != nil {
		return total, nil
	}
	defer rows.Close()
	var out []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return total, out
		}
		out = append(out, u)
	}
	return total, out
}
