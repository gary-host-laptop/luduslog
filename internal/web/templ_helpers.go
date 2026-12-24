package web

import (
	"html"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"luduslog/components/avatar"
	"luduslog/components/badge"
	"luduslog/components/dialog"
	"luduslog/internal/markdown"
	"luduslog/internal/models"
)

// proseBase holds the inline markdown typography utilities shared by every
// rendered markdown block. The "prose" marker class is kept for tests/hooks.
const proseBase = "[overflow-wrap:anywhere] [&_p:last-child]:mb-0 [&_blockquote]:my-4 [&_blockquote]:border-l-[3px] [&_blockquote]:border-border [&_blockquote]:pl-4 [&_blockquote]:text-muted-foreground [&_ul]:list-disc [&_ul]:pl-[1.4rem] [&_ol]:list-decimal [&_ol]:pl-[1.4rem] [&_img]:rounded-[6px]"

func proseClasses(extra string) string {
	return strings.TrimSpace("prose " + extra + " " + proseBase)
}

const phosphorIconBase = "icon inline-block flex-none align-[-0.1em] text-[1.05em] leading-none"

func phosphorClass(weight, name, extra string) string {
	class := "ph-" + weight + " ph-" + name
	if extra != "" {
		class += " " + extra
	}
	return class + " " + phosphorIconBase
}

const sectionHeadBase = "section-head mb-[1.35rem] flex items-baseline justify-between gap-4 [&_h1]:m-0 [&_h1]:text-[1.35rem] [&_h2]:m-0"

func pageHeaderClass(extra ...string) string {
	if len(extra) == 0 || extra[0] == "" {
		return sectionHeadBase
	}
	return sectionHeadBase + " " + extra[0]
}

const formStackBase = "stack grid gap-[0.9rem]"

func formStackClass(extra ...string) string {
	if len(extra) == 0 || extra[0] == "" {
		return formStackBase
	}
	return formStackBase + " " + extra[0]
}

const formRowBase = "form-row grid grid-cols-2 gap-[0.9rem] max-[640px]:grid-cols-1"

func formRowClass(extra ...string) string {
	if len(extra) == 0 || extra[0] == "" {
		return formRowBase
	}
	return formRowBase + " " + extra[0]
}

const appCardBase = "flex flex-col gap-4 rounded-[10px] border border-border bg-card px-6 py-4 text-sm text-card-foreground shadow-sm [&+&]:mt-4"

func appCardClass(prefix string, suffix ...string) string {
	class := prefix + " " + appCardBase
	if len(suffix) > 0 && suffix[0] != "" {
		class += " " + suffix[0]
	}
	return strings.TrimSpace(class)
}

func dialogCloseAttrs(id string, kv ...string) templ.Attributes {
	a := dialog.CloseFor(id)
	for i := 0; i+1 < len(kv); i += 2 {
		a[kv[i]] = kv[i+1]
	}
	return a
}

func dialogTriggerAttrs(id string) templ.Attributes {
	return dialog.TriggerFor(id)
}

// profileBodyHxAttrs swaps the profile tab body while keeping the URL in sync.
func profileBodyHxAttrs(href string) templ.Attributes {
	return templ.Attributes{
		"hx-get":       href,
		"hx-target":    "#profile-body",
		"hx-select":    "#profile-body",
		"hx-swap":      "outerHTML",
		"hx-push-url":  "true",
		"hx-indicator": "#profile-body",
	}
}

func ptrItoa(v *int64) string {
	if v == nil {
		return ""
	}
	return itoa(*v)
}

func firstListTitle(lists []*models.List) string {
	if len(lists) > 0 && lists[0] != nil {
		return lists[0].Title
	}
	return ""
}

func firstFolderName(folders []models.Folder) string {
	if len(folders) > 0 {
		return folders[0].Name
	}
	return ""
}

func stringOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func pageTheme(u *models.User) string {
	if u == nil {
		return ""
	}
	if u.HighContrast {
		return "contrast"
	}
	switch u.Theme {
	case "dark", "light":
		return u.Theme
	}
	return ""
}

func navClass(on bool) string {
	base := "px-[0.65rem] py-[0.4rem] rounded-md font-[550] text-[0.94rem] inline-flex items-center gap-[0.35rem] hover:no-underline hover:bg-secondary hover:text-foreground "
	if on {
		return base + "text-foreground bg-secondary"
	}
	return base + "text-muted-foreground"
}

func pageTitle(p Page) string {
	if p.Title != "" {
		return p.Title + " · " + p.Instance.Name
	}
	return p.Instance.Name + " — your game diary, federated"
}

func pageDesc(p Page) string {
	if p.Desc != "" {
		return p.Desc
	}
	return "Track the games you play, rate and review them, build lists, and share your backlog across the fediverse."
}

func hasPrefixStr(s, prefix string) bool { return strings.HasPrefix(s, prefix) }

// mdRaw renders markdown as trusted HTML inside a templ page.
func mdRaw(s string) templ.Component { return templ.Raw(markdown.Render(s)) }

// plainText converts markdown to plain text.
func plainText(s string) string { return markdown.PlainText(s, 0) }

func avatarSize(size string) avatar.Size {
	switch size {
	case "lg", "md":
		return avatar.SizeLg
	case "xs", "sm", "":
		return avatar.SizeSm
	default:
		return avatar.SizeDefault
	}
}

func avatarSizeClass(size string) string {
	switch size {
	case "xs":
		return "size-6!"
	case "sm":
		return "size-[26px]!"
	case "md":
		return "size-[44px]!"
	case "lg":
		return "size-[110px]! border-[3px] border-card"
	default:
		return "size-8!"
	}
}

func badgeVariant(tone string) badge.Variant {
	switch tone {
	case "danger", "destructive":
		return badge.VariantDestructive
	case "primary":
		return badge.VariantDefault
	case "warning":
		return badge.VariantOutline
	default:
		return badge.VariantSecondary
	}
}

var siteBaseURL string

func handleOf(u *models.User) string {
	if u == nil {
		return ""
	}
	host := strings.TrimPrefix(strings.TrimPrefix(siteBaseURL, "https://"), "http://")
	host = strings.TrimRight(host, "/")
	return u.Username + "@" + host
}

func queryEscape(s string) string { return url.QueryEscape(s) }

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func hoursFmt(h float64) string {
	if h == 0 {
		return "—"
	}
	if h < 1 {
		return strconv.Itoa(int(math.Round(h*60))) + "m"
	}
	return strconv.FormatFloat(h, 'f', 1, 64) + "h"
}

func displayNameOf(u *models.User) string {
	if u == nil {
		return "?"
	}
	return u.DisplayNameOrUsername()
}

var kindTones = map[string]string{
	"review":  "primary",
	"log":     "success",
	"session": "info",
	"shelf":   "secondary",
	"like":    "danger",
	"rating":  "warning",
	"list":    "secondary",
	"boost":   "default",
	"follow":  "default",
}

var kindBadgeLabels = map[string]string{
	"review":  "Review",
	"log":     "Log",
	"session": "Session",
	"shelf":   "Shelf",
	"like":    "Like",
	"rating":  "Rating",
	"list":    "List",
	"boost":   "Boost",
	"follow":  "Follow",
}

func coverOf(g models.Game) string { return coverURL(&g) }

func derefInt(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func joinStrings(list []string, sep string) string { return strings.Join(list, sep) }

func pct(n, total int) int {
	if total == 0 {
		return 0
	}
	return int(math.Round(float64(n) * 100 / float64(total)))
}

func pctFloat(n, total float64) int {
	if total <= 0 {
		return 0
	}
	return int(math.Round(n * 100 / total))
}

func truncateText(s string, n int) string { return truncate(s, n) }

// escapedText escapes text the way html/template does, without turning "+" into
// an entity, so tag previews like "+2" stay readable in the markup.
func escapedText(s string) templ.Component {
	// html/template escaped "+" as &#43; in text nodes; keep that output.
	esc := strings.ReplaceAll(html.EscapeString(s), "+", "&#43;")
	return templ.Raw(esc)
}

func firstSessionsOf(list []models.Session, n int) []models.Session {
	if n > len(list) {
		n = len(list)
	}
	return list[:n]
}

func firstStr(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func playedStatuses() []string {
	return []string{"played", "completed", "abandoned", "retired", "shelved", "replayed"}
}

func logFilterStatuses() []string {
	return []string{"played", "completed", "playing", "backlog", "wishlist", "abandoned", "retired", "shelved", "replayed"}
}

func durationHours(h float64) int {
	total := int(math.Round(h * 60))
	if total < 0 {
		total = 0
	}
	return total / 60
}

func durationMinutes(h float64) int {
	total := int(math.Round(h * 60))
	if total < 0 {
		total = 0
	}
	return total % 60
}

func ariaBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (s *Server) handleFor(u *models.User) string {
	return handleOf(u)
}

func flashClass(kind string) string {
	switch kind {
	case "error":
		return "border-destructive/50! text-destructive! *:text-destructive!"
	case "success":
		return "border-primary/50 text-primary"
	case "warn":
		return "border-chart-3/50! text-chart-3!"
	}
	return ""
}
