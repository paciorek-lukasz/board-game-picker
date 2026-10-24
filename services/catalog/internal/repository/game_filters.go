package repository

type GameFilters struct {
	NameContains      string
	Types             []string
	MinPlayers        int32
	MaxPlayers        int32
	PlayingTimeMax    int32
	MinAge            int32
	Mechanics         []string // AND - game must have ALL mechanics
	Categories        []string // OR  - game must have at least ONE category
	MinBayesAverage   float64
	MinUsersRated     float64
	ExcludeExpansions []int64
	SortBy            int32
	SortOrder         int32
	Limit             int32
	Offset            int32
}
