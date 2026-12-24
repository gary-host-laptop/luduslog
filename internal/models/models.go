// Package models holds the plain structs shared by the store and the web layer.
package models

import (
	"strings"
	"time"
)

type User struct {
	ID                  int64
	Username            string
	DisplayName         string
	Email               string
	EmailVerified       bool
	Approved            bool
	PasswordHash        string
	Bio                 string
	Avatar              string
	Header              string
	Role                string // user | mod | admin
	CreatedAt           time.Time
	DeactivatedAt       *time.Time
	PrivateProfile      bool
	ManuallyApproves    bool
	HideSocialGraph     bool
	AdultOptIn          bool
	StarScale           int
	YearlyGoal          int
	CoverMode           string // any | mine | none
	TimeDisplay         string // always | played | click
	InfiniteScroll      bool
	Theme               string // system | dark | light
	HighContrast        bool
	Timezone            string
	FadePlayed          bool
	JournalView         string // calendar | activity | list
	DefaultPlayedStatus string // played | completed | playing | backlog | wishlist | abandoned | retired | shelved | replayed
	CommentPrivacy      string // everyone | friends | none
	NotePrivacy         string // everyone | friends | none
	CatalogEditor       bool
	FeaturedBadge       string
	OverviewWidget1     string
	OverviewWidget2     string
	FeaturedReviewID    *int64
	FeaturedListID      *int64
	RemoteActor         string
}

func (u *User) DisplayNameOrUsername() string {
	if u == nil {
		return ""
	}
	if n := strings.TrimSpace(u.DisplayName); n != "" {
		return n
	}
	return u.Username
}

func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }

func (u *User) CanModerate() bool { return u != nil && (u.Role == "mod" || u.Role == "admin") }

func (u *User) CanEditCatalog() bool {
	return u != nil && (u.CatalogEditor || u.CanModerate())
}

func (u *User) RoleLabel() string {
	if u == nil {
		return ""
	}
	switch u.Role {
	case "admin":
		return "admin"
	case "mod":
		return "moderator"
	default:
		return "user"
	}
}

type SocialLink struct {
	Site string
	URL  string
}

type Game struct {
	ID            int64
	IGDBID        int64
	Slug          string
	Title         string
	SortTitle     string
	Summary       string
	CoverURL      string
	BannerURL     string
	ReleaseDate   string
	ReleaseYear   int
	ReleaseStatus string
	Category      string // main_game, dlc_addon, expansion, ...
	ParentID      *int64
	ParentIGDBID  int64 // IGDB id of the parent game, used while importing editions
	EditionName   string
	Franchise     string
	Adult         bool
	Restricted    bool
	AvgRating     float64
	RatingCount   int
	Weighted      float64
	Popularity    int
	Plays         int
	Completions   int
	Backlogs      int
	Wishlists     int
	Playing       int
	Likes         int
	ListsCount    int
	Reviews       int
	TimeToBeat    *TimeToBeat
	UpdatedAt     time.Time
	SyncedAt      *time.Time
	Platforms     []Platform
	Tags          []string
	Genres        []string
	Modes         []string
	Companies     []CompanyRole
	Screenshots   []string
	Videos        []string
	AltNames      []string
	ReleaseDates  []ReleaseDate
	Contents      []Game // bundle contents
	Bundles       []Game
	Editions      []Game
	Parents       []*Game // ancestor chain, original first
	Related       []Game
	Updates       []Game
	Remakes       []Game
	Ports         []Game
	Series        []Game
}

// TimeToBeat holds IGDB's average completion times in seconds.
type TimeToBeat struct {
	Hastily    int
	Normally   int
	Completely int
}

func (t *TimeToBeat) HasData() bool {
	return t != nil && (t.Hastily > 0 || t.Normally > 0 || t.Completely > 0)
}

type CompanyRole struct {
	Name    string
	Role    string // developer | publisher | porting | supporting
	Country int    // ISO 3166-1 numeric code, 0 when unknown
}

type Platform struct {
	ID         int64
	IGDBID     int64
	Name       string
	Abbrev     string
	Generation int
	Family     string
}

type ReleaseDate struct {
	PlatformID int64
	Platform   string
	Region     string
	Date       string
	Human      string
	Status     string
}

type Log struct {
	ID            int64
	UserID        int64
	GameID        int64
	Game          *Game
	User          *User
	Name          string
	ReviewTitle   string  // independent of the log name
	Rating        float64 // 0 means unrated; stored in half stars
	Review        string
	ReviewHTML    string
	Spoiler       bool
	Status        string
	Replay        bool
	Mastered      bool
	Difficulty    string
	PlatformID    *int64
	PlatformName  string
	PlayedOnID    *int64
	PlayedOnName  string
	Ownership     string
	Medium        string
	Storefront    string
	EditionGameID *int64
	EditionName   string
	StartedAt     string
	FinishedAt    string
	TimeToFinish  float64
	TimeToExtras  float64
	TimeToMaster  float64
	Playtime      float64
	SyncSessions  bool
	PrimaryRating bool
	Language      string
	Draft         bool
	AutoCreated   bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Likes         int
	Liked         bool
	CommentCount  int
	UserRating    float64 // current user's rating of the game
}

type Session struct {
	ID          int64
	LogID       int64
	Note        string
	NoteHTML    string
	NotePrivacy string
	Playtime    float64
	StartedOn   string
	EndedOn     string
	Days        []string // YYYY-MM-DD
	Tags        []string
	CreatedAt   time.Time
}

type LibraryEntry struct {
	ID         int64
	UserID     int64
	GameID     int64
	Game       *Game
	PlatformID *int64
	Platform   string
	Ownership  string
	Medium     string
	Storefront string
	Edition    string
	CreatedAt  time.Time
}

type Status struct {
	UserID     int64
	GameID     int64
	Shelf      string // '' | playing | played | backlog | wishlist
	Played     int    // times played, independent of shelf
	Playing    bool   // derived from Shelf
	Backlog    bool   // derived from Shelf
	Wishlist   bool   // derived from Shelf
	Liked      bool
	PlayedAt   time.Time
	PlayingAt  time.Time
	BacklogAt  time.Time
	WishlistAt time.Time
	ShelfAt    time.Time
	UpdatedAt  time.Time
}

type List struct {
	ID          int64
	UserID      int64
	User        *User
	Slug        string
	Title       string
	Description string
	DescHTML    string
	Tags        []string
	Privacy     string
	Ranked      bool
	Progress    bool
	DefaultSort string
	SortDir     string
	FadePlayed  bool
	DisplayMode string
	Immersive   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Likes       int
	Liked       bool
	Comments    int
	EntryCount  int
	APID        string
	Entries     []ListEntry
	CoverGames  []Game
	Folders     []string
}

type ListEntry struct {
	ListID        int64
	GameID        int64
	Game          *Game
	Position      int
	Note          string
	AddedAt       time.Time
	OwnerRating   float64
	OwnerPlaytime float64
}

type Folder struct {
	ID     int64
	UserID int64
	Name   string
	Sort   string
	Pos    int
	Count  int
}

type Comment struct {
	ID           int64
	UserID       *int64
	User         *User
	RemoteActor  string
	RemoteName   string
	RemoteAvatar string
	APID         string
	InReplyTo    string
	Body         string
	BodyHTML     string
	Deleted      bool
	CreatedAt    time.Time
	ReplyCount   int
	Replies      []*Comment
	ParentID     *int64
	SubjectType  string
	SubjectID    int64
	Remote       bool
}

type Notification struct {
	ID          int64
	UserID      int64
	Type        string
	ActorID     *int64
	Actor       *User
	RemoteActor string
	ObjectType  string
	ObjectID    int64
	Text        string
	URL         string
	ReadAt      *time.Time
	CreatedAt   time.Time
	GroupKey    string
}

type Activity struct {
	ID         int64
	UserID     int64
	User       *User
	Type       string
	GameID     *int64
	Game       *Game
	LogID      *int64
	ListID     *int64
	TargetName string
	Visibility string
	CreatedAt  time.Time
}

// TimelineItem is one card in the unified activity stream. Content comes from
// logs and play sessions; social rows come from activities.
type TimelineItem struct {
	Key          string
	Kind         string // review | log | session | shelf | like | rating | list | follow | boost
	At           time.Time
	User         *User
	UserID       int64
	Game         *Game
	GameID       *int64
	Log          *Log
	Session      *Session
	List         *List
	ListID       *int64
	TargetName   string
	TargetUser   *User
	TargetUserID *int64
	Visibility   string

	Post            *Post
	PostID          *int64
	PostSubjectType string
	PostSubjectID   int64
	Comments        []*Comment
	CSRF            string
	ViewerID        int64
	CanModerate     bool
	CanReply        bool
	Path            string
	StarScale       int
}

// Post is the canonical, interactable feed object. SubjectType/SubjectID
// point at the underlying log, session or activity row.
type Post struct {
	ID          int64
	UserID      int64
	User        *User
	Kind        string
	SubjectType string
	SubjectID   int64
	Visibility  string
	Body        string
	URL         string
	APID        string
	CreatedAt   time.Time
	Deleted     bool
	Likes       int
	Boosts      int
	Comments    int
	Liked       bool
	Boosted     bool
	Log         *Log
	Session     *Session
	Game        *Game
	List        *List
	RemoteActor string
}

type RemoteNote struct {
	ID          int64
	APID        string
	ActorURI    string
	ActorName   string
	ActorAvatar string
	ContentHTML string
	GameIGDBID  int64
	GameTitle   string
	GameURL     string
	Rating      float64
	InReplyTo   string
	PublishedAt time.Time
	URL         string
}

type Badge struct {
	Key      string
	Title    string
	Desc     string
	EarnedAt *time.Time
}

type Report struct {
	ID             int64
	ReporterID     *int64
	TargetType     string
	TargetID       int64
	TargetURL      string
	Reason         string
	Details        string
	Status         string
	CreatedAt      time.Time
	Reporter       string
	RemoteReporter string
	SourceInstance string
	Forwarded      bool
	TargetAuthor   string
	TargetInstance string
	ContentPreview string
}

type News struct {
	ID        int64
	Title     string
	Body      string
	BodyHTML  string
	CreatedAt time.Time
}

type ModAction struct {
	ID          int64
	ModeratorID *int64
	Moderator   string
	TargetUser  *int64
	TargetName  string
	Action      string
	Reason      string
	ReportID    *int64
	CreatedAt   time.Time
}

type Job struct {
	ID       int64
	Kind     string
	Payload  string
	RunAt    time.Time
	Attempts int
	LastErr  string
}
