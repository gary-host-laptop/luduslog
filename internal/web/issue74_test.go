package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestIssue74CanonicalPostInteractions(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	author, _ := st.CreateUser(ctx, "postauthor", "postauthor@example.test", "hash", false)
	reader, _ := st.CreateUser(ctx, "postreader", "postreader@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7401, Slug: "post-game", Title: "Post Game", Category: "main_game", ReleaseStatus: "released"})
	log, err := st.CreateLog(ctx, store.LogInput{UserID: author.ID, GameID: game.ID, Name: "Post title", Status: "completed", Rating: 8, Review: "A canonical review body"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Follow(ctx, reader.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, reader)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	post, err := st.PostForSubject(ctx, "log", log.ID, reader.ID)
	if err != nil || post == nil {
		t.Fatalf("post backfill = %+v, %v", post, err)
	}
	postPath := "/posts/" + itoa(post.ID)
	for _, want := range []string{`data-post-actions`, `action="` + postPath + `/like"`, `action="` + postPath + `/boost"`, `href="` + postPath + `#comments"`, "/report?target_type=post&amp;target_id=" + itoa(post.ID)} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed missing %q", want)
		}
	}
	for _, want := range []string{`class="linklike post-reply`, `<i class="ph-light ph-arrow-left icon`} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed reply action missing %q", want)
		}
	}
	if reply, like := strings.Index(feed, `href="`+postPath+`#comments"`), strings.Index(feed, `action="`+postPath+`/like"`); reply < 0 || like < 0 || reply > like {
		t.Errorf("reply action should precede like: reply=%d like=%d", reply, like)
	}

	if got := postStatus(t, noRedirectClient(client), ts.URL+postPath+"/like", url.Values{"_csrf": {sess.CSRF}, "return_to": {postPath}}); got != http.StatusSeeOther {
		t.Fatalf("like = %d", got)
	}
	liked, _ := st.PostByID(ctx, post.ID, reader.ID)
	if !liked.Liked || liked.Likes != 1 {
		t.Fatalf("like not recorded: %+v", liked)
	}
	if got := postStatus(t, noRedirectClient(client), ts.URL+postPath+"/boost", url.Values{"_csrf": {sess.CSRF}, "return_to": {postPath}}); got != http.StatusSeeOther {
		t.Fatalf("boost = %d", got)
	}
	boosted, _ := st.PostByID(ctx, post.ID, reader.ID)
	if !boosted.Boosted || boosted.Boosts != 1 {
		t.Fatalf("boost not recorded: %+v", boosted)
	}

	if got := postStatus(t, noRedirectClient(client), ts.URL+"/comments", url.Values{
		"_csrf": {sess.CSRF}, "subject_type": {"post"}, "subject_id": {itoa(post.ID)},
		"body": {"A reply on the canonical post"}, "return_to": {postPath},
	}); got != http.StatusSeeOther {
		t.Fatalf("comment = %d", got)
	}
	withComment, _ := st.PostByID(ctx, post.ID, reader.ID)
	if withComment.Comments != 1 {
		t.Fatalf("comments = %d, want 1", withComment.Comments)
	}

	code, page := getBody(t, client, ts.URL+postPath)
	if code != http.StatusOK {
		t.Fatalf("post page = %d", code)
	}
	for _, want := range []string{"A canonical review body", "A reply on the canonical post", `action="` + postPath + `/like"`, "Comments"} {
		if !strings.Contains(page, want) {
			t.Errorf("post page missing %q", want)
		}
	}

	code, boostFeed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK || !strings.Contains(boostFeed, "boosted a post") {
		t.Errorf("boost missing from feed: %d", code)
	}

	// Toggling the same buttons removes the interactions.
	postStatus(t, noRedirectClient(client), ts.URL+postPath+"/like", url.Values{"_csrf": {sess.CSRF}})
	postStatus(t, noRedirectClient(client), ts.URL+postPath+"/boost", url.Values{"_csrf": {sess.CSRF}})
	final, _ := st.PostByID(ctx, post.ID, reader.ID)
	if final.Liked || final.Boosted || final.Likes != 0 || final.Boosts != 0 {
		t.Fatalf("toggles did not undo: %+v", final)
	}
}

func TestBoostPreviewShowsRatingContext(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	author, _ := st.CreateUser(ctx, "ratingauthor", "ratingauthor@example.test", "hash", false)
	reader, _ := st.CreateUser(ctx, "ratingreader", "ratingreader@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7402, Slug: "celeste", Title: "Celeste", Category: "main_game", ReleaseStatus: "released"})
	if err := st.AddActivity(ctx, author.ID, "rated", &game.ID, nil, nil, "8", "public"); err != nil {
		t.Fatal(err)
	}
	var activityID int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM activities WHERE user_id=? AND type='rated' AND game_id=? ORDER BY id DESC LIMIT 1`, author.ID, game.ID).Scan(&activityID); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsurePosts(ctx, []int64{author.ID}); err != nil {
		t.Fatal(err)
	}
	post, err := st.PostForSubject(ctx, "activity", activityID, reader.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Follow(ctx, reader.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TogglePostBoost(ctx, post.ID, reader.ID); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, reader)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	for _, want := range []string{
		"boosted a post",
		`data-timeline-item="boost"`,
		`data-timeline-copy`,
		`rated <a href="/games/celeste">Celeste</a>`,
		`aria-label="4 out of 5"`,
		`data-timeline-card="activity"`,
	} {
		if !strings.Contains(feed, want) {
			t.Errorf("boost preview missing %q", want)
		}
	}
	for _, unwanted := range []string{`data-timeline-card="boost"`, `class="log-head post-preview-meta"`, "View post →"} {
		if strings.Contains(feed, unwanted) {
			t.Errorf("boost preview still contains %q", unwanted)
		}
	}
	if got := strings.Count(feed, `rated <a href="/games/celeste">Celeste</a>`); got != 2 {
		t.Errorf("rating action should appear in the normal and boosted rows, got %d", got)
	}
}

func TestBoostedReviewShowsPreviewNotWholeReview(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	author, _ := st.CreateUser(ctx, "boostreviewauthor", "boostreviewauthor@example.test", "hash", false)
	reader, _ := st.CreateUser(ctx, "boostreviewreader", "boostreviewreader@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7403, Slug: "boosted-review-game", Title: "Boosted Review Game", Category: "main_game", ReleaseStatus: "released"})
	tail := "UNTRUNCATED_REVIEW_TAIL_SHOULD_NOT_APPEAR"
	review := "The opening scene sets the tone. " + strings.Repeat("More detail about the game. ", 40) + tail
	log, err := st.CreateLog(ctx, store.LogInput{
		UserID: author.ID, GameID: game.ID, Name: "A long review", ReviewTitle: "A long review",
		Review: review, Status: "completed", Rating: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Follow(ctx, reader.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsurePosts(ctx, []int64{author.ID}); err != nil {
		t.Fatal(err)
	}
	post, err := st.PostForSubject(ctx, "log", log.ID, reader.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TogglePostBoost(ctx, post.ID, reader.ID); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, reader)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	for _, want := range []string{
		`data-timeline-item="boost"`,
		`data-timeline-card="review"`,
		`class="prose review-preview `,
		"The opening scene sets the tone.",
	} {
		if !strings.Contains(feed, want) {
			t.Errorf("boosted review preview missing %q", want)
		}
	}
	if strings.Contains(feed, tail) {
		t.Error("boosted review rendered the whole review instead of a preview")
	}
}

func TestBoostedFeedRowsMirrorOriginalRows(t *testing.T) {
	cases := []struct {
		name      string
		postKind  string
		action    string
		cardClass string
		content   string
		unwanted  string
		filter    string
		setup     func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game)
	}{
		{
			name:      "review",
			postKind:  "review",
			action:    `reviewed <a href="/games/mirror-game">Mirror Game</a>`,
			cardClass: `data-timeline-card="review"`,
			content:   "A mirrored review",
			filter:    "reviews",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				if _, err := st.CreateLog(ctx, store.LogInput{
					UserID: author.ID, GameID: game.ID, Name: "A mirrored review", ReviewTitle: "A mirrored review",
					Review: "Review body for the mirrored feed test.", Status: "completed", Rating: 8,
				}); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "log",
			postKind:  "log",
			action:    `completed <a href="/games/mirror-game">Mirror Game</a>`,
			cardClass: `data-timeline-card="log"`,
			content:   "Mirror Game",
			filter:    "logs",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				if _, err := st.CreateLog(ctx, store.LogInput{UserID: author.ID, GameID: game.ID, Name: "Mirror log", Status: "completed"}); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "session",
			postKind:  "session",
			action:    "played a session",
			cardClass: `data-timeline-card="session"`,
			content:   "A session note for the mirror test",
			filter:    "sessions",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				log, err := st.CreateLog(ctx, store.LogInput{UserID: author.ID, GameID: game.ID, Name: "Session log", Status: "playing"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := st.CreateSession(ctx, store.SessionInput{
					LogID: log.ID, Note: "A session note for the mirror test", NotePrivacy: "everyone", Playtime: 2,
				}); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "shelf",
			postKind:  "shelf",
			action:    `started playing <a href="/games/mirror-game">Mirror Game</a>`,
			cardClass: `data-timeline-card="activity"`,
			content:   "A summary used by every mirrored activity.",
			unwanted:  "playing:1",
			filter:    "shelves",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				if err := st.AddActivity(ctx, author.ID, "status", &game.ID, nil, nil, "playing:1", "public"); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "like",
			postKind:  "like",
			action:    `liked <a href="/games/mirror-game">Mirror Game</a>`,
			cardClass: `data-timeline-card="activity"`,
			content:   "A summary used by every mirrored activity.",
			filter:    "social",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				if err := st.AddActivity(ctx, author.ID, "liked", &game.ID, nil, nil, "", "public"); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "rating",
			postKind:  "rating",
			action:    `rated <a href="/games/mirror-game">Mirror Game</a>`,
			cardClass: `data-timeline-card="activity"`,
			content:   "A summary used by every mirrored activity.",
			filter:    "social",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				if err := st.AddActivity(ctx, author.ID, "rated", &game.ID, nil, nil, "8", "public"); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:      "list",
			postKind:  "list",
			action:    `added <a href="/games/mirror-game">Mirror Game</a> to <a href="/users/mirrorauthor/lists/mirror-list">Mirror List</a>`,
			cardClass: `data-timeline-card="activity"`,
			content:   "A summary used by every mirrored activity.",
			filter:    "lists",
			setup: func(t *testing.T, ctx context.Context, st *store.Store, author *models.User, game *models.Game) {
				list, err := st.CreateList(ctx, store.ListInput{UserID: author.ID, Title: "Mirror List"})
				if err != nil {
					t.Fatal(err)
				}
				if err := st.AddActivity(ctx, author.ID, "list_add", &game.ID, nil, &list.ID, "", "public"); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts, st := testServer(t)
			ctx := context.Background()
			author, _ := st.CreateUser(ctx, "mirrorauthor", "mirrorauthor@example.test", "hash", false)
			reader, _ := st.CreateUser(ctx, "mirrorreader", "mirrorreader@example.test", "hash", false)
			game := mustSaveGame(t, st, &models.Game{
				IGDBID: -7410, Slug: "mirror-game", Title: "Mirror Game",
				Summary: "A summary used by every mirrored activity.", Category: "main_game", ReleaseStatus: "released",
			})
			tc.setup(t, ctx, st, author, game)
			if err := st.Follow(ctx, reader.ID, author.ID); err != nil {
				t.Fatal(err)
			}
			if err := st.EnsurePosts(ctx, []int64{author.ID}); err != nil {
				t.Fatal(err)
			}
			var postID int64
			if err := st.DB.QueryRowContext(ctx, `SELECT id FROM posts WHERE user_id=? AND kind=? ORDER BY id DESC LIMIT 1`, author.ID, tc.postKind).Scan(&postID); err != nil {
				t.Fatal(err)
			}
			if _, err := st.TogglePostBoost(ctx, postID, reader.ID); err != nil {
				t.Fatal(err)
			}
			client, _ := authedClient(t, ts, st, reader)

			code, feed := getBody(t, client, ts.URL+"/feed")
			if code != http.StatusOK {
				t.Fatalf("feed status = %d", code)
			}
			for _, want := range []string{
				"boosted a post",
				`data-timeline-item="boost"`,
				`data-timeline-boost`,
				`data-timeline-compact`,
			} {
				if !strings.Contains(feed, want) {
					t.Errorf("boost wrapper missing %q", want)
				}
			}
			cardStart := strings.Index(feed, `data-timeline-boost`)
			if cardStart < 0 {
				t.Fatal("boost card wrapper not found")
			}
			// The boosted row also renders post actions below the boost card.
			rest := feed[cardStart:]
			boostItemEnd := strings.Index(rest, `</article>`)
			if boostItemEnd < 0 {
				boostItemEnd = len(rest)
			}
			card := rest[:boostItemEnd]
			if strings.Contains(card, "@"+author.Username) {
				t.Error("boosted card shows the author handle; compact byline should omit it")
			}
			if !strings.Contains(card, `data-timeline-compact`) {
				t.Error("boosted card should use the compact byline")
			}
			if got := strings.Count(feed, tc.action); got != 2 {
				t.Errorf("action %q appears %d times, want normal and boosted rows", tc.action, got)
			}
			if got := strings.Count(feed, tc.cardClass); got < 2 {
				t.Errorf("card class %q appears %d times, want normal and boosted rows", tc.cardClass, got)
			}
			if got := strings.Count(feed, tc.content); got < 2 {
				t.Errorf("content %q appears %d times, want normal and boosted rows", tc.content, got)
			}
			if strings.Contains(feed, "post-preview") {
				t.Error("feed still renders the old post preview markup")
			}
			if tc.unwanted != "" && strings.Contains(feed, tc.unwanted) {
				t.Errorf("feed renders raw activity target %q as prose", tc.unwanted)
			}

			code, filtered := getBody(t, client, ts.URL+"/feed?kind="+tc.filter)
			if code != http.StatusOK {
				t.Fatalf("filtered feed status = %d", code)
			}
			if !strings.Contains(filtered, "boosted a post") || !strings.Contains(filtered, `data-timeline-boost`) {
				t.Errorf("boosted %s missing from the %s filter", tc.postKind, tc.filter)
			}
			if got := strings.Count(filtered, tc.action); got != 2 {
				t.Errorf("%s filter: action %q appears %d times, want normal and boosted rows", tc.filter, tc.action, got)
			}
			mismatch := "sessions"
			if tc.filter == "sessions" {
				mismatch = "reviews"
			}
			_, other := getBody(t, client, ts.URL+"/feed?kind="+mismatch)
			if strings.Contains(other, "boosted a post") {
				t.Errorf("boosted %s leaked into the %s filter", tc.postKind, mismatch)
			}
		})
	}
}

func TestActivityFeedShowsGameCovers(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "coveralice", "coveralice@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7403, Slug: "cover-game", Title: "Cover Game", Summary: "A cover-game description for the activity feed.", Category: "main_game", ReleaseStatus: "released"})
	list, err := st.CreateList(ctx, store.ListInput{UserID: alice.ID, Title: "Cover list"})
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range []struct {
		kind       string
		listID     *int64
		targetName string
	}{
		{kind: "status", targetName: "playing:1"},
		{kind: "liked"},
		{kind: "rated", targetName: "8"},
		{kind: "list_add", listID: &list.ID},
	} {
		if err := st.AddActivity(ctx, alice.ID, activity.kind, &game.ID, nil, activity.listID, activity.targetName, "public"); err != nil {
			t.Fatal(err)
		}
	}
	client, _ := authedClient(t, ts, st, alice)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	for _, want := range []string{"started playing", "liked", "rated", "added"} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed missing %q", want)
		}
	}
	if got := strings.Count(feed, `data-timeline-cover`); got < 4 {
		t.Errorf("activity covers = %d, want at least 4", got)
	}
	if got := strings.Count(feed, `class="aspect-[3/4] h-auto min-h-full w-[104px]`); got < 4 {
		t.Errorf("activity covers with reserved aspect ratio = %d, want at least 4", got)
	}
	if strings.Contains(feed, "after:mix-blend-darken") || strings.Contains(feed, "after:mix-blend-lighten") {
		t.Error("timeline avatars still emit blend-mode overlays")
	}
	if !strings.Contains(feed, `class="mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-border"`) {
		t.Error("timeline header border does not span the full toolbar row")
	}
	if strings.Contains(feed, `class="flex gap-1 overflow-x-auto border-b border-border" aria-label="Feed scope"`) {
		t.Error("feed scope border is clipped to the tab group instead of spanning the toolbar")
	}
	for _, want := range []string{`/games/cover-game`, "Cover Game", "Cover list", `data-timeline-summary`, "A cover-game description for the activity feed."} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed missing %q", want)
		}
	}
	if got := strings.Count(feed, "A cover-game description for the activity feed."); got < 4 {
		t.Errorf("activity descriptions = %d, want at least 4", got)
	}
}

func TestFeedComposerPlayingTargetsHideShelfPill(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "composeruser", "composeruser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7404, Slug: "composer-game", Title: "Composer Game", Category: "main_game", ReleaseStatus: "released"})
	if err := st.SetShelf(ctx, user.ID, game.ID, "playing"); err != nil {
		t.Fatal(err)
	}
	oldGame := mustSaveGame(t, st, &models.Game{IGDBID: -7405, Slug: "old-composer-game", Title: "Old Composer Game", Category: "main_game", ReleaseStatus: "released"})
	if err := st.SetShelf(ctx, user.ID, oldGame.ID, "played"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: user.ID, GameID: oldGame.ID, Name: "Old run", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, user)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	for _, want := range []string{"Playing now", `data-composer-compose`, `data-composer-actions`, `data-game-title="Composer Game"`, `data-game-slug="composer-game"`, `data-slot="aspect-ratio"`, `h-auto!`, `data-slot="card"`, `class="composer-field-label`, `class="composer-time-unit log-duration-unit `, `class="log-duration-pair `, `focus-visible:ring-0!`, `h-full!`} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed missing %q", want)
		}
	}
	if strings.Count(feed, "focus-visible:ring-0!") < 3 {
		t.Errorf("composer embedded inputs missing focus-ring reset: count=%d", strings.Count(feed, "focus-visible:ring-0!"))
	}
	if got := strings.Count(feed, "composer-time-part "); got != 2 {
		t.Errorf("feed composer split time fields = %d, want 2", got)
	}
	if strings.Contains(feed, "composer-time-part rounded-[6px] border border-border overflow-hidden") {
		t.Error("feed composer should render separate hours/minutes fields")
	}
	if strings.Contains(feed, `<span class="pill">Playing</span>`) {
		t.Error("composer target still renders a redundant Playing pill")
	}
	if strings.Contains(feed, `data-game-slug="old-composer-game"`) {
		t.Error("composer target list includes a recently logged game that is not on the Playing shelf")
	}
	reviewTitle := strings.Index(feed, `name="review_title"`)
	hours := strings.Index(feed, `name="playtime_hours"`)
	spoiler := strings.Index(feed, `name="spoiler"`)
	note := strings.Index(feed, `name="note"`)
	if reviewTitle < 0 || hours < 0 || spoiler < 0 || note < 0 || reviewTitle > hours || hours > spoiler || spoiler > note {
		t.Errorf("composer field order: review title=%d hours=%d spoiler=%d body=%d", reviewTitle, hours, spoiler, note)
	}
}

func TestShelfRemovalDoesNotCreateFeedPost(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "shelfremove", "shelfremove@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7406, Slug: "shelf-remove-game", Title: "Shelf Remove Game", Category: "main_game", ReleaseStatus: "released"})
	client, sess := authedClient(t, ts, st, user)
	redirectless := noRedirectClient(client)

	if code := postStatus(t, redirectless, ts.URL+"/games/"+game.Slug+"/status", url.Values{
		"_csrf":     {sess.CSRF},
		"shelf":     {"playing"},
		"return_to": {"/feed"},
	}); code != http.StatusSeeOther {
		t.Fatalf("add to shelf status = %d", code)
	}
	if code := postStatus(t, redirectless, ts.URL+"/games/"+game.Slug+"/status", url.Values{
		"_csrf":     {sess.CSRF},
		"shelf":     {""},
		"return_to": {"/feed"},
	}); code != http.StatusSeeOther {
		t.Fatalf("remove from shelf status = %d", code)
	}

	var activities, posts int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM activities
		WHERE user_id=? AND type='status' AND game_id=? AND target_name='shelf:0'`, user.ID, game.ID).Scan(&activities); err != nil {
		t.Fatal(err)
	}
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p
		JOIN activities a ON a.id=p.subject_id AND p.subject_type='activity'
		WHERE a.user_id=? AND a.type='status' AND a.game_id=? AND a.target_name='shelf:0'`, user.ID, game.ID).Scan(&posts); err != nil {
		t.Fatal(err)
	}
	if activities != 0 || posts != 0 {
		t.Fatalf("shelf removal created activities=%d posts=%d, want 0", activities, posts)
	}
}

func TestIssue76PostReportAndAdminPreview(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	author, _ := st.CreateUser(ctx, "reportauthor", "reportauthor@example.test", "hash", false)
	reporter, _ := st.CreateUser(ctx, "reportreader", "reportreader@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{IGDBID: -7601, Slug: "report-game", Title: "Report Game", Category: "main_game", ReleaseStatus: "released"})
	log, _ := st.CreateLog(ctx, store.LogInput{UserID: author.ID, GameID: game.ID, Name: "Report me", Status: "completed", Review: "Reported review body"})
	if err := st.Follow(ctx, reporter.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	client, sess := authedClient(t, ts, st, reporter)
	getBody(t, client, ts.URL+"/feed")
	post, err := st.PostForSubject(ctx, "log", log.ID, reporter.ID)
	if err != nil {
		t.Fatal(err)
	}

	code, form := getBody(t, client, ts.URL+"/report?target_type=post&target_id="+itoa(post.ID)+"&return_to=/feed")
	if code != http.StatusOK {
		t.Fatalf("report form = %d", code)
	}
	for _, want := range []string{"Spam or unwanted content", "Harassment or bullying", `name="reason"`, `name="target_type" value="post"`} {
		if !strings.Contains(form, want) {
			short := form
			if len(short) > 800 {
				short = short[:800]
			}
			t.Errorf("report form missing %q; body=%s", want, short)
		}
	}

	if got := postStatus(t, noRedirectClient(client), ts.URL+"/report", url.Values{
		"_csrf": {sess.CSRF}, "target_type": {"post"}, "target_id": {itoa(post.ID)},
		"reason": {"spam"}, "details": {"unsolicited"}, "return_to": {"/feed"},
	}); got != http.StatusSeeOther {
		t.Fatalf("report post = %d", got)
	}
	reports, _ := st.Reports(ctx, "open")
	if len(reports) != 1 || reports[0].TargetType != "post" || reports[0].TargetID != post.ID {
		t.Fatalf("reports = %+v", reports)
	}
	if reports[0].TargetAuthor != "reportauthor" || !strings.Contains(reports[0].ContentPreview, "Reported review body") {
		t.Fatalf("report context missing: %+v", reports[0])
	}

	admin, _ := st.CreateUser(ctx, "reportmod", "reportmod@example.test", "hash", true)
	st.SetApproved(ctx, admin.ID, true)
	adminClient, _ := authedClient(t, ts, st, admin)
	code, page := getBody(t, adminClient, ts.URL+"/admin/reports")
	if code != http.StatusOK {
		t.Fatalf("admin reports = %d", code)
	}
	for _, want := range []string{"Reported review body", "reportauthor", "spam"} {
		if !strings.Contains(page, want) {
			t.Errorf("admin report missing %q", want)
		}
	}

	// A remote report can optionally forward a Flag and never notifies the
	// reported account.
	if got := postStatus(t, noRedirectClient(client), ts.URL+"/report", url.Values{
		"_csrf": {sess.CSRF}, "target_type": {"remote"}, "target_url": {"https://remote.test/notes/9"},
		"reason": {"harassment"}, "details": {"forwarded context"}, "forward": {"1"}, "return_to": {"/feed"},
	}); got != http.StatusSeeOther {
		t.Fatalf("remote report = %d", got)
	}
	payloads := jobPayloads(t, st)
	for _, want := range []string{"Flag", "https://remote.test/inbox", "forwarded context"} {
		if !strings.Contains(payloads, want) {
			t.Errorf("flag job missing %q in %s", want, payloads)
		}
	}
	reports, _ = st.Reports(ctx, "open")
	forwarded := false
	for _, rep := range reports {
		if rep.TargetURL == "https://remote.test/notes/9" && rep.Forwarded {
			forwarded = true
		}
	}
	if !forwarded {
		t.Errorf("forwarded report not marked: %+v", reports)
	}
}

func TestTimelineReviewNamesGameAndUsesDescriptionStyle(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	user, _ := st.CreateUser(ctx, "reviewcarduser", "reviewcarduser@example.test", "hash", false)
	game := mustSaveGame(t, st, &models.Game{
		IGDBID: -7407, Slug: "review-activity-game", Title: "Review Activity Game",
		Summary: "A summary for the review activity game.", Category: "main_game", ReleaseStatus: "released",
	})
	if _, err := st.CreateLog(ctx, store.LogInput{
		UserID: user.ID, GameID: game.ID, Name: "A considered review",
		ReviewTitle: "A considered review", Review: "The review body should preview like a game description.",
		Status: "completed", Rating: 9,
	}); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, user)

	code, feed := getBody(t, client, ts.URL+"/feed")
	if code != http.StatusOK {
		t.Fatalf("feed status = %d", code)
	}
	action := `reviewed <a href="/games/review-activity-game">Review Activity Game</a>`
	if !strings.Contains(feed, action) {
		t.Errorf("feed missing review action %q", action)
	}
	if strings.Contains(feed, "wrote a review") {
		t.Error("feed still uses the generic review action")
	}
	if got := strings.Count(feed, "Review Activity Game"); got != 1 {
		t.Errorf("game title appears %d times in the feed, want 1", got)
	}
	if !strings.Contains(feed, `class="prose review-preview `) {
		t.Error("review preview missing")
	}
	if !strings.Contains(feed, `data-timeline-review-title`) {
		t.Error("review title row missing")
	}
	if !strings.Contains(feed, `data-timeline-review-rating`) {
		t.Error("review rating is not in the title row")
	}
	if !strings.Contains(feed, `aria-label="4.5 out of 5"`) {
		t.Error("review rating misses its star label")
	}

	for _, want := range []string{
		`data-timeline-review-title`,
		`[&_.review-preview:not(.has-spoiler)]:line-clamp-4`,
	} {
		if !strings.Contains(feed, want) {
			t.Errorf("review preview layout missing %q", want)
		}
	}
}
