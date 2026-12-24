package web

import (
	"context"
	"strings"
	"testing"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

func TestReviewSummaryCardLayout(t *testing.T) {
	ts, st := testServer(t)
	ctx := context.Background()
	alice, _ := st.CreateUser(ctx, "reviewcard", "reviewcard@example.test", "hash", false)
	game, err := st.SaveGame(ctx, &models.Game{IGDBID: -9921, Slug: "summary-game", Title: "Summary Game", ReleaseStatus: "released"})
	if err != nil {
		t.Fatal(err)
	}
	log, err := st.CreateLog(ctx, store.LogInput{
		UserID: alice.ID, GameID: game.ID, Name: "Run", ReviewTitle: "Outside Heading",
		Review: "Outside body paragraph.", Rating: 8, Playtime: 12.5, Status: "completed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateComment(ctx, &alice.ID, "log", log.ID, nil, "Comment below the box", "", "", ""); err != nil {
		t.Fatal(err)
	}
	client, _ := authedClient(t, ts, st, alice)
	_, body := getBody(t, client, ts.URL+"/users/reviewcard/reviews/"+itoa(log.ID))

	summaryAt := strings.Index(body, `review-summary-card`)
	likeAt := strings.Index(body, `class="review-like `)
	contentAt := strings.Index(body, `class="review-content`)
	titleAt := strings.Index(body[contentAt:], "Outside Heading")
	if titleAt >= 0 {
		titleAt += contentAt
	}
	bodyAt := strings.Index(body[contentAt:], "Outside body paragraph.")
	if bodyAt >= 0 {
		bodyAt += contentAt
	}
	ownerAt := strings.Index(body, `class="log-actions `)
	if summaryAt < 0 {
		t.Fatal("review summary card missing")
	}
	if contentAt < 0 || titleAt < 0 || bodyAt < 0 || !(summaryAt < likeAt && likeAt < contentAt && contentAt < titleAt && titleAt < bodyAt) {
		t.Fatalf("unexpected review layout order: summary=%d like=%d content=%d title=%d body=%d", summaryAt, likeAt, contentAt, titleAt, bodyAt)
	}
	if ownerAt < contentAt {
		t.Error("owner actions are not outside the summary card")
	}
	for _, want := range []string{"review-author byline-author", ">Summary Game<", "12.5h played", "4/5", ">completed<", "review-heading", ">Edit</a>", "review-comments mt-[2rem] border-t border-border pt-[1rem]", `review-layout grid grid-cols-[240px_minmax(0,1fr)]`, `block w-full`, `text-[1.1rem] font-bold`, `review-heading mb-[0.35rem]`, `class="m-0 min-w-0 text-[1.5rem]`, `section-head flex items-center justify-between`, `placeholder="Add a comment"`, `form="comment-form"`, `id="comment-form"`, `href="/logs/` + itoa(log.ID) + `/edit?tab=review"`} {
		if !strings.Contains(body, want) {
			t.Errorf("review page missing %q", want)
		}
	}
	if strings.Contains(body, "Be kind. Markdown works.") || strings.Contains(body, "More from ") || strings.Contains(body, "review-more") {
		t.Error("review page still renders the old comment placeholder or More from section")
	}
	if strings.Contains(body, ">Sessions<") || strings.Contains(body, ">Delete<") {
		t.Error("review page still renders Sessions or Delete actions")
	}
	editAt := strings.Index(body, ">Edit</a>")
	headingAt := strings.Index(body, `class="review-heading`)
	if headingAt < 0 || editAt < headingAt || editAt > bodyAt {
		t.Errorf("Edit is not aligned with the review heading: heading=%d edit=%d body=%d", headingAt, editAt, bodyAt)
	}
	cardTitleAt := strings.Index(body[summaryAt:contentAt], ">Summary Game<")
	coverAt := strings.Index(body[summaryAt:contentAt], "aspect-[3/4] w-full")
	if strings.Contains(body[summaryAt:contentAt], "w-[150px]") {
		t.Error("review cover still has the old fixed width")
	}
	hoursAt := strings.Index(body[summaryAt:contentAt], "12.5h played")
	if cardTitleAt < 0 || coverAt < 0 || hoursAt < 0 || !(cardTitleAt < coverAt && coverAt < hoursAt) {
		t.Errorf("review summary card order is not title, cover, hours: title=%d cover=%d hours=%d", cardTitleAt, coverAt, hoursAt)
	}
	postAt := strings.Index(body, ">Post comment</button>")
	if postAt < 0 || postAt > strings.Index(body, "Add a comment") {
		t.Error("Post comment is not in the Comments header row before the comment box")
	}
	boxAt := strings.Index(body, "Add a comment")
	h2At := strings.Index(body, ">Comments<")
	cardAt := -1
	if h2At >= 0 {
		cardAt = strings.LastIndex(body[:h2At], `data-slot="card"`)
	}
	formAt := strings.Index(body, `id="comment-form"`)
	if h2At < 0 || cardAt < 0 || formAt < 0 || !(cardAt < h2At && h2At < postAt && postAt < formAt) {
		t.Errorf("Comments header or Post comment is outside the comment card/form: card=%d h2=%d post=%d form=%d", cardAt, h2At, postAt, formAt)
	}
	commentAt := strings.Index(body, "Comment below the box")
	dividerAt := strings.Index(body, "review-comments mt-[2rem] border-t border-border")
	if strings.Contains(body, `[&_h2]:m-0"><h2>Comments</h2><span`) {
		t.Error("review page still renders a comment count beside the Comments header")
	}
	if boxAt < 0 || commentAt < 0 || dividerAt < 0 || !(bodyAt < dividerAt && dividerAt < boxAt && boxAt < commentAt) {
		t.Errorf("comments are not ordered after the divider and box: body=%d divider=%d box=%d comment=%d", bodyAt, dividerAt, boxAt, commentAt)
	}
	if strings.Contains(body[summaryAt:contentAt], "Outside Heading") || strings.Contains(body[summaryAt:contentAt], "Outside body paragraph.") {
		t.Error("review title or body is still inside the summary card")
	}
	if strings.Contains(body[summaryAt:contentAt], "review-author") || strings.Contains(body[summaryAt:contentAt], "reviewcard") {
		t.Error("reviewer byline is still inside the summary card")
	}
	bylineAt := strings.Index(body[contentAt:], `class="review-byline `)
	if bylineAt >= 0 {
		bylineAt += contentAt
	}
	if bylineAt < 0 || !(titleAt < bylineAt && bylineAt < bodyAt) {
		t.Errorf("reviewer byline is not directly below the review title: title=%d byline=%d body=%d", titleAt, bylineAt, bodyAt)
	}

	noHours, err := st.CreateLog(ctx, store.LogInput{
		UserID: alice.ID, GameID: game.ID, Name: "Short run", ReviewTitle: "No Hours",
		Review: "No playtime logged.", Status: "completed",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, noHoursBody := getBody(t, client, ts.URL+"/users/reviewcard/reviews/"+itoa(noHours.ID))
	if strings.Contains(noHoursBody, " played</span>") {
		t.Error("empty playtime still rendered in the review summary card")
	}
	if !strings.Contains(noHoursBody, "No Hours") {
		t.Error("review title missing on no-hours review")
	}
}
