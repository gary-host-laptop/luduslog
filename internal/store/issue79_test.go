package store

import (
	"context"
	"testing"

	"luduslog/internal/models"
)

func issue79Fixture(t *testing.T) (*Store, context.Context, *models.User, *models.Game) {
	t.Helper()
	ctx := context.Background()
	st := testStore(t)
	user, _ := st.CreateUser(ctx, "perlog", "perlog@example.test", "hash", false)
	game, _ := st.SaveGame(ctx, &models.Game{Slug: "per-log", Title: "Per Log", ReleaseStatus: "released"})
	return st, ctx, user, game
}

func TestPerLogRatingsStayIndependent(t *testing.T) {
	st, ctx, user, game := issue79Fixture(t)

	first, err := st.CreateLog(ctx, LogInput{UserID: user.ID, GameID: game.ID, Name: "First", Rating: 8, Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateLog(ctx, LogInput{UserID: user.ID, GameID: game.ID, Name: "Second", Rating: 4, Status: "replayed"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Rating != 8 || second.Rating != 4 {
		t.Fatalf("per-log ratings = %v / %v, want 8 / 4", first.Rating, second.Rating)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 4 {
		t.Fatalf("game rating = %v, want the newest log's 4", got)
	}

	// Pinning the older log overrides the newest-log default.
	pinned, err := st.UpdateLog(ctx, first.ID, LogInput{UserID: user.ID, GameID: game.ID, Name: "First", Rating: 8, PrimaryRating: true, Status: "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if !pinned.PrimaryRating {
		t.Fatal("pinned log lost its primary flag")
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 8 {
		t.Fatalf("pinned game rating = %v, want 8", got)
	}
	other, _ := st.LogByID(ctx, second.ID)
	if other.PrimaryRating {
		t.Fatal("pinning one log did not clear the other's pin")
	}

	// Unpinning falls back to the newest rated log.
	if _, err := st.UpdateLog(ctx, first.ID, LogInput{UserID: user.ID, GameID: game.ID, Name: "First", Rating: 8, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 4 {
		t.Fatalf("game rating after unpin = %v, want 4", got)
	}
}

func TestGameRatingSurvivesDeletingLastRatedLog(t *testing.T) {
	st, ctx, user, game := issue79Fixture(t)

	log, err := st.CreateLog(ctx, LogInput{UserID: user.ID, GameID: game.ID, Rating: 7, Status: "played"})
	if err != nil {
		t.Fatal(err)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 7 {
		t.Fatalf("game rating = %v, want 7", got)
	}
	if err := st.DeleteLog(ctx, log.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	if got := st.RatingForUser(ctx, user.ID, game.ID); got != 7 {
		t.Fatalf("deleting the last rated log changed the game rating to %v", got)
	}
}

func TestLogReviewTouchesOnlyReviewColumns(t *testing.T) {
	st, ctx, user, game := issue79Fixture(t)

	log, err := st.CreateLog(ctx, LogInput{
		UserID: user.ID, GameID: game.ID, Name: "Log title", Rating: 6, Status: "completed",
		StartedAt: "2024-01-02", Playtime: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	review, err := st.SetLogReview(ctx, log.ID, user.ID, ReviewInput{
		Title: "Review title", Body: "Review body", Spoiler: true, Draft: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if review.ReviewTitle != "Review title" || review.Review != "Review body" || !review.Spoiler || !review.Draft {
		t.Fatalf("review fields not saved: %+v", review)
	}
	if review.Name != "Log title" || review.Rating != 6 || review.Status != "completed" ||
		review.StartedAt != "2024-01-02" || review.Playtime != 3 {
		t.Fatalf("review save changed playthrough fields: %+v", review)
	}

	if err := st.ClearLogReview(ctx, log.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	cleared, _ := st.LogByID(ctx, log.ID)
	if cleared.ReviewTitle != "" || cleared.Review != "" || cleared.Spoiler || cleared.Draft {
		t.Fatalf("review was not cleared: %+v", cleared)
	}
	if cleared.Name != "Log title" || cleared.Rating != 6 || cleared.Status != "completed" {
		t.Fatalf("clearing the review changed playthrough fields: %+v", cleared)
	}
}

func TestDeletingLogRemovesReviewAndInteractions(t *testing.T) {
	st, ctx, user, game := issue79Fixture(t)

	log, err := st.CreateLog(ctx, LogInput{
		UserID: user.ID, GameID: game.ID, Name: "Log title", ReviewTitle: "Review title",
		Review: "Review body", Status: "played",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO comments(user_id,subject_type,subject_id,body,created_at)
		VALUES(?,?,?,?,?)`, user.ID, "log", log.ID, "nice", Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO posts(user_id,kind,subject_type,subject_id,body,created_at)
		VALUES(?,?,?,?,?,?)`, user.ID, "review", "log", log.ID, "Review body", Now()); err != nil {
		t.Fatal(err)
	}

	if err := st.DeleteLog(ctx, log.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LogByID(ctx, log.ID); err != ErrNotFound {
		t.Fatalf("deleted log is still readable: %v", err)
	}
	if _, err := st.ReviewByGameAndID(ctx, game.ID, log.ID); err != ErrNotFound {
		t.Fatalf("deleted log's review is still readable: %v", err)
	}
	var reviews int
	st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM logs WHERE user_id=? AND review<>'' AND deleted_at IS NULL`, user.ID).Scan(&reviews)
	if reviews != 0 {
		t.Fatalf("review count after delete = %d, want 0", reviews)
	}
	var live int
	st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, log.ID).Scan(&live)
	if live != 0 {
		t.Fatalf("deleted log left %d live comments", live)
	}
	st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE subject_type='log' AND subject_id=? AND deleted_at IS NULL`, log.ID).Scan(&live)
	if live != 0 {
		t.Fatalf("deleted log left %d live posts", live)
	}
}
