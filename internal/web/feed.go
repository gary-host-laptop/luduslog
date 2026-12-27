package web

import (
	"net/http"
	"time"

	"luduslog/internal/models"
)

// timelineStream is the shared read model for a paginated activity stream. The
// profile overview and the full feed render it through the same partial.
type timelineStream struct {
	Items        []models.TimelineItem
	Next         string
	Kind         string
	BasePath     string
	Scope        string
	ShowCalendar bool
	CalendarView bool
	Calendar     *journalCalendar
	HideHeader   bool
}

func (s *Server) timelineStream(r *http.Request, viewerID int64, owners []int64, basePath string, withCalendar bool, limit int) timelineStream {
	stream := timelineStream{
		Kind:         timelineFilter(r.URL.Query().Get("kind")),
		BasePath:     basePath,
		ShowCalendar: withCalendar,
	}
	if withCalendar && r.URL.Query().Get("view") == "calendar" {
		stream.CalendarView = true
		at := time.Now()
		if month, err := time.Parse("2006-01", r.URL.Query().Get("month")); err == nil {
			at = month
		}
		days, _ := s.st.PlayCalendar(r.Context(), owners[0], 1000)
		stream.Calendar = buildJournalCalendar(days, at)
		return stream
	}
	stream.Items, stream.Next, _ = s.st.Timeline(r.Context(), viewerID, owners, stream.Kind, r.URL.Query().Get("cursor"), limit)
	csrf, _ := r.Context().Value(ctxCSRF).(string)
	path := r.URL.RequestURI()
	scale := 5
	if u := currentUser(r); u != nil && u.StarScale == 10 {
		scale = 10
	}
	for i := range stream.Items {
		stream.Items[i].StarScale = scale
		s.attachPostInteractions(r, &stream.Items[i], viewerID, csrf, path)
	}
	return stream
}

// attachPostInteractions resolves the canonical post for a timeline item and
// loads its interaction counts and inline comments.
func (s *Server) attachPostInteractions(r *http.Request, item *models.TimelineItem, viewerID int64, csrf, path string) {
	if item.Kind == "follow" {
		return
	}
	if item.Post == nil && item.PostSubjectType != "" {
		p, err := s.st.PostForSubject(r.Context(), item.PostSubjectType, item.PostSubjectID, viewerID)
		if err != nil {
			return
		}
		item.Post = p
	}
	if item.Post == nil {
		return
	}
	if item.Post.APID == "" {
		item.Post.APID = s.absolute("/posts/" + itoa(item.Post.ID))
		s.st.SetPostAPID(r.Context(), item.Post.ID, item.Post.APID)
	}
	item.CSRF = csrf
	item.ViewerID = viewerID
	item.CanModerate = false
	item.Path = path
	item.Comments, _ = s.st.CommentsFor(r.Context(), "post", item.Post.ID)
	if viewerID != 0 {
		item.CanReply = s.st.CommentAllowed(r.Context(), viewerID, item.Post.UserID)
	}
}

type feedData struct {
	Page
	Composer feedComposerData
	Stream   timelineStream
	Scope    string
}

func (s *Server) feedPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	scope := r.URL.Query().Get("scope")
	var owners []int64
	switch scope {
	case "local":
		owners = s.st.LocalUserIDs(r.Context())
	case "all":
		// Remote journals, reviews and lists are not ingested yet, so "all"
		// currently matches local content. The tab stays hidden until inbound
		// timeline federation exists.
		owners = s.st.LocalUserIDs(r.Context())
	default:
		scope = "subscribed"
		owners = append([]int64{u.ID}, s.st.FollowingIDs(r.Context(), u.ID)...)
	}
	targets := s.composerTargets(r.Context(), u)
	stream := s.timelineStream(r, u.ID, owners, "/feed", false, 30)
	stream.Scope = scope
	stream.HideHeader = true
	s.render(w, r, "feed", feedData{
		Page:     s.page(r, "Feed"),
		Composer: s.composerData(r, u, targets),
		Stream:   stream,
		Scope:    scope,
	})
}
