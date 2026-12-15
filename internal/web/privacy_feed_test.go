package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestFeedScopesRespectFollowsAndPrivateProfiles(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	carol, _ := st.CreateUser(ctx, "carol", "carol@example.test", "hash", false)

	game := mustSaveGame(t, st, &models.Game{IGDBID: -6901, Slug: "scope-game", Title: "Scope Game", ReleaseStatus: "released"})
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: bob.ID, GameID: game.ID, Review: "Bob scope review", Rating: 8, Status: "played"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLog(ctx, store.LogInput{UserID: carol.ID, GameID: game.ID, Review: "Carol scope review", Rating: 7, Status: "played"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, alice)

	_, feed := getBody(t, client, ts.URL+"/feed")
	if !strings.Contains(feed, "Bob scope review") {
		t.Fatal("subscribed feed missing followed user's review")
	}
	if strings.Contains(feed, "Carol scope review") {
		t.Fatal("subscribed feed included an unfollowed user's review")
	}
	if !strings.Contains(feed, "Local") {
		t.Fatal("feed tabs missing Local")
	}

	_, local := getBody(t, client, ts.URL+"/feed?scope=local")
	if !strings.Contains(local, "Bob scope review") || !strings.Contains(local, "Carol scope review") {
		t.Fatal("local feed did not include local public reviews")
	}

	// A private profile stays out of Local until the viewer is an approved follower.
	if err := st.UpdateProfile(ctx, carol.ID, store.ProfileUpdate{PrivateProfile: true}); err != nil {
		t.Fatal(err)
	}
	_, local = getBody(t, client, ts.URL+"/feed?scope=local")
	if strings.Contains(local, "Carol scope review") {
		t.Fatal("local feed leaked a private profile to a stranger")
	}

	if err := st.Follow(ctx, alice.ID, carol.ID); err != nil {
		t.Fatal(err)
	}
	_, local = getBody(t, client, ts.URL+"/feed?scope=local")
	if strings.Contains(local, "Carol scope review") {
		t.Fatal("local feed leaked a private profile to a pending follow")
	}
	if err := st.ApproveFollow(ctx, alice.ID, carol.ID); err != nil {
		t.Fatal(err)
	}
	_, local = getBody(t, client, ts.URL+"/feed?scope=local")
	if !strings.Contains(local, "Carol scope review") {
		t.Fatal("approved follower cannot see a private profile in Local")
	}
}

func TestApplyActivityAudience(t *testing.T) {
	activity := map[string]any{
		"to": []string{"https://www.w3.org/ns/activitystreams#Public"},
		"cc": []string{"https://example.test/users/alice/followers"},
		"object": map[string]any{
			"to": []string{"https://www.w3.org/ns/activitystreams#Public"},
			"cc": []string{"https://example.test/users/alice/followers"},
		},
	}
	applyActivityAudience(activity, "followers", "https://example.test/users/alice/followers")
	if got := activity["to"].([]string)[0]; !strings.HasSuffix(got, "/followers") {
		t.Fatalf("activity to = %v", activity["to"])
	}
	if len(activity["cc"].([]string)) != 0 {
		t.Fatalf("activity cc = %v", activity["cc"])
	}
	obj := activity["object"].(map[string]any)
	if got := obj["to"].([]string)[0]; !strings.HasSuffix(got, "/followers") {
		t.Fatalf("object to = %v", obj["to"])
	}

	public := map[string]any{
		"to":     []string{"https://www.w3.org/ns/activitystreams#Public"},
		"object": map[string]any{"to": []string{"https://www.w3.org/ns/activitystreams#Public"}},
	}
	applyActivityAudience(public, "public", "https://example.test/users/alice/followers")
	if got := public["to"].([]string)[0]; got != "https://www.w3.org/ns/activitystreams#Public" {
		t.Fatalf("public activity was narrowed: %v", public["to"])
	}
}

func TestPrivateProfileForcesManualApproval(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "alice", "alice@example.test", "hash", false)
	bob, _ := st.CreateUser(ctx, "bob", "bob@example.test", "hash", false)
	client, sess := authedClient(t, ts, st, bob)

	noRedirect := noRedirectClient(client)
	values := map[string][]string{
		"_csrf":           {sess.CSRF},
		"private_profile": {"1"},
	}
	if got := postStatus(t, noRedirect, ts.URL+"/settings/privacy", values); got != 303 {
		t.Fatalf("privacy save = %d", got)
	}
	updated, err := st.UserByID(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.PrivateProfile || !updated.ManuallyApproves || !updated.HideSocialGraph {
		t.Fatalf("private profile did not force approval + hidden graph: %+v", updated)
	}

	if err := st.Follow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	ok, approved := st.IsFollowing(ctx, alice.ID, bob.ID)
	if !ok || approved {
		t.Fatalf("follow of private profile was auto-approved (ok=%v approved=%v)", ok, approved)
	}

	// Stats are visible to approved followers, not pending ones.
	for _, path := range []string{"/users/bob/stats", "/users/bob/year/2026"} {
		if code, _ := getBody(t, http.DefaultClient, ts.URL+path); code != 404 {
			t.Fatalf("%s for pending follower = %d, want 404", path, code)
		}
	}
	if err := st.ApproveFollow(ctx, alice.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	aliceClient, _ := authedClient(t, ts, st, alice)
	for _, path := range []string{"/users/bob/stats", "/users/bob/year/2026"} {
		if code, _ := getBody(t, aliceClient, ts.URL+path); code != 200 {
			t.Fatalf("%s for approved follower = %d, want 200", path, code)
		}
	}
}
