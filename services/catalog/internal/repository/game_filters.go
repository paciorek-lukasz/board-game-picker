package repository

import "github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"

type GameFilters struct {
	NameContains    string
	Types           []string
	MinPlayers      int32
	MaxPlayers      int32
	PlayingTimeMax  int32
	MinAge          int32
	Mechanics       []string // AND - game must have ALL mechanics
	Categories      []string // OR  - game must have at least ONE category
	MinBayesAverage float64
	MinUsersRated   float64
	SortBy          domain.SortBy
	SortOrder       domain.SortOrder
	Limit           int32
	Offset          int32
	IDs             []int64 // only these games; empty = no filter by id
}
