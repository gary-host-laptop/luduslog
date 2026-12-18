package web

import (
	"strconv"

	"luduslog/internal/models"
	"luduslog/internal/store"
)

type messageData struct {
	Page
	Message string
}

type errorData struct {
	Page
	Code int
}

type adultGateData struct {
	Page
	Game *models.Game
}

type followsData struct {
	Page
	Profile   *models.User
	Users     []*models.User
	Title     string
	Followers bool
	PageNum   int
	Pages     int
}

type yearData struct {
	Page
	Profile *models.User
	Year    int
	Recap   map[string]any
	Logs    []*models.Log
}

func hoursAny(v any) string {
	f, _ := v.(float64)
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', 1, 64) + "h"
}

func statNum(stats map[string]int, key string) string { return itoa(int64(stats[key])) }

type gameRelatedData struct {
	Page
	Game    *models.Game
	Heading string
	Games   []models.Game
}

type statsData struct {
	Page
	Profile *models.User
	Stats   *store.UserStats
	Badges  []models.Badge
	IsMe    bool
}
