package web

import "strings"

// Every dropdown menu popup shares one shadcn-templ surface: the component's
// default panel (bg-popover, rounded-lg, p-1, shadow-md, ring-1) with the
// compact item rhythm first used by the timeline filter menu. Labeled pickers
// rely on the dropdown menu's built-in anchor width, so their popup tracks the
// trigger width; only icon-only action menus pass an explicit width.
const (
	menuItemClasses     = "flex w-full items-center gap-2 rounded-[6px] px-2 py-[0.32rem] text-[0.82rem] font-medium text-card-foreground"
	menuFallbackClasses = "flex flex-col rounded-lg bg-popover p-1 text-popover-foreground shadow-md ring-1 ring-foreground/10"
)

func menuItemClass(extra string) string {
	return strings.TrimSpace(extra + " " + menuItemClasses)
}

func menuFallbackClass(extra string) string {
	return strings.TrimSpace(extra + " " + menuFallbackClasses)
}
