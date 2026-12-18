package web

import "github.com/a-h/templ"

func init() {
	pageRenderers["login"] = func(d any) templ.Component { return LoginPage(d.(authPage)) }
	pageRenderers["register"] = func(d any) templ.Component { return RegisterPage(d.(authPage)) }
	pageRenderers["forgot"] = func(d any) templ.Component { return ForgotPage(d.(authPage)) }
	pageRenderers["reset"] = func(d any) templ.Component { return ResetPage(d.(authPage)) }
	pageRenderers["message"] = func(d any) templ.Component { return MessagePage(d.(messageData)) }
	pageRenderers["error"] = func(d any) templ.Component { return ErrorPage(d.(errorData)) }
	pageRenderers["adult_gate"] = func(d any) templ.Component { return AdultGatePage(d.(adultGateData)) }
	pageRenderers["about"] = func(d any) templ.Component {
		switch v := d.(type) {
		case Page:
			return AboutPage(v)
		case struct{ Page }:
			return AboutPage(v.Page)
		}
		return AboutPage(Page{})
	}
	pageRenderers["follows"] = func(d any) templ.Component { return FollowsPage(d.(followsData)) }
	pageRenderers["admin"] = func(d any) templ.Component { return AdminPage(d.(adminData)) }
	pageRenderers["admin_users"] = func(d any) templ.Component { return AdminUsersPage(d.(adminData)) }
	pageRenderers["admin_reports"] = func(d any) templ.Component { return AdminReportsPage(d.(adminData)) }
	pageRenderers["admin_modlog"] = func(d any) templ.Component { return AdminModlogPage(d.(adminData)) }
	pageRenderers["admin_jobs"] = func(d any) templ.Component { return AdminJobsPage(d.(adminData)) }
	pageRenderers["admin_news"] = func(d any) templ.Component { return AdminNewsPage(d.(adminData)) }
	pageRenderers["admin_settings"] = func(d any) templ.Component { return AdminSettingsPage(d.(adminSettingsData)) }
	pageRenderers["admin_federation"] = func(d any) templ.Component { return AdminFederationPage(d.(adminData)) }
	pageRenderers["notifications"] = func(d any) templ.Component { return NotificationsPage(d.(notificationsData)) }
	pageRenderers["report"] = func(d any) templ.Component { return ReportPage(d.(reportData)) }
	pageRenderers["year"] = func(d any) templ.Component { return YearPage(d.(yearData)) }
	pageRenderers["feed"] = func(d any) templ.Component { return FeedPage(d.(feedData)) }
	pageRenderers["reviews"] = func(d any) templ.Component { return ReviewsPage(d.(reviewsData)) }
	pageRenderers["lists_discover"] = func(d any) templ.Component { return ListsDiscoverPage(d.(listsData)) }
	pageRenderers["game_related"] = func(d any) templ.Component { return GameRelatedPage(d.(gameRelatedData)) }
	pageRenderers["library"] = func(d any) templ.Component { return LibraryPage(d.(libraryData)) }
	pageRenderers["post"] = func(d any) templ.Component { return PostPage(d.(postPageData)) }
	pageRenderers["review"] = func(d any) templ.Component { return ReviewPage(d.(reviewData)) }
	pageRenderers["sessions"] = func(d any) templ.Component { return SessionsPage(d.(sessionsData)) }
	pageRenderers["search"] = func(d any) templ.Component { return SearchPage(d.(searchData)) }
	pageRenderers["stats"] = func(d any) templ.Component { return StatsPage(d.(statsData)) }
	pageRenderers["list_form"] = func(d any) templ.Component { return ListFormPage(d.(listFormData)) }
	pageRenderers["game_edit"] = func(d any) templ.Component { return GameEditPage(d.(catalogFormData)) }
	pageRenderers["user_game_logs"] = func(d any) templ.Component { return UserGameLogsPage(d.(userGameLogData)) }
	pageRenderers["list"] = func(d any) templ.Component { return ListPage(d.(listData)) }
	pageRenderers["profile"] = func(d any) templ.Component { return ProfilePage(d.(profileData)) }
	pageRenderers["settings"] = func(d any) templ.Component { return SettingsPage(d.(settingsData)) }
	pageRenderers["game"] = func(d any) templ.Component { return GamePage(d.(gameData)) }
	pageRenderers["log_form"] = func(d any) templ.Component { return LogFormPage(d.(logFormData)) }
	pageRenderers["home"] = func(d any) templ.Component { return HomePage(d.(homeData)) }
	pageRenderers["games"] = func(d any) templ.Component { return GamesPage(d.(gamesData)) }
	fragmentRenderers["game"] = map[string]func(any) templ.Component{
		"game_like_fragment": func(d any) templ.Component { return GameLikeFragment(gameLikeFromMap(d.(map[string]any))) },
		"quick_rate":         func(d any) templ.Component { return QuickRateFromMapTempl(d.(map[string]any)) },
		"shelf_status":       func(d any) templ.Component { return ShelfStatusFragment(shelfStatusFromMap(d.(map[string]any))) },
	}
	fragmentRenderers["games"] = map[string]func(any) templ.Component{
		"games_layout": func(d any) templ.Component { return GamesLayoutFragment(d.(gamesData)) },
	}
	fragmentRenderers["profile"] = map[string]func(any) templ.Component{
		"follow_action_fragment": func(d any) templ.Component { return FollowActionFragment(followActionFromMap(d.(map[string]any))) },
	}
	fragmentRenderers["partials"] = map[string]func(any) templ.Component{
		"feed_composer_targets": func(d any) templ.Component { return feedComposerTargetsFragment(d.(feedComposerData).Targets) },
		"like_button": func(d any) templ.Component {
			m, _ := d.(map[string]any)
			action, _ := m["Action"].(string)
			csrf, _ := m["CSRF"].(string)
			on, _ := m["On"].(bool)
			count := anyInt(m["Count"])
			return likeButton(action, csrf, on, count)
		},
		"list_game_search_results": func(d any) templ.Component {
			m, _ := d.(map[string]any)
			q, _ := m["Q"].(string)
			results, _ := m["Results"].([]listGameOption)
			return listGameOptionResults(q, results)
		},
	}
}
