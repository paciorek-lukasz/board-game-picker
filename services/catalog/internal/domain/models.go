package domain

type Game struct {
	ID            int64     `json:"id"`
	Type          string    `json:"type"` // boardgame, boardgameexpansion
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	YearPublished int       `json:"yearpublished,omitempty"`
	MinPlayers    int       `json:"minplayers,omitempty"`
	MaxPlayers    int       `json:"maxplayers,omitempty"`
	PlayingTime   int       `json:"playingtime,omitempty"` // minutes
	MinPlayTime   int       `json:"minplaytime,omitempty"`
	MaxPlayTime   int       `json:"maxplaytime,omitempty"`
	MinAge        int       `json:"minage,omitempty"`
	Mechanics     []string  `json:"mechanics,omitempty"`
	Categories    []string  `json:"categories,omitempty"`
	Expansions    []string  `json:"expansions,omitempty"`
	Stats         Stats     `json:"stats,omitempty"`
	Subranks      []Subrank `json:"subranks,omitempty"`
}

type Stats struct {
	UsersRated   int64   `json:"usersrated,omitempty"`
	Average      float64 `json:"average,omitempty"`
	BayesAverage float64 `json:"bayesaverage,omitempty"`
	StdDev       float64 `json:"stddev,omitempty"`
	Median       float64 `json:"median,omitempty"`
	Owned        int64   `json:"owned,omitempty"`
}

// Subrank is a position in subcategory (fe. strategic, thematic, party)
type Subrank struct {
	Name  string `json:"name"`  // fe. "strategic", "thematic", "family"
	Value int    `json:"value"` // position in ranking (0 = no rating)
}

type SortBy int32

const (
	SortByUnspecified   SortBy = 0
	SortByRank          SortBy = 1
	SortByBayesAverage  SortBy = 2
	SortByAverage       SortBy = 3
	SortByUsersRated    SortBy = 4
	SortByYearPublished SortBy = 5
	SortByName          SortBy = 6
	SortByPlayingTime   SortBy = 7
)

func (s SortBy) String() string {
	switch s {
	case SortByRank:
		return "SORT_BY_RANK"
	case SortByBayesAverage:
		return "SORT_BY_BAYES_AVERAGE"
	case SortByAverage:
		return "SORT_BY_AVERAGE"
	case SortByUsersRated:
		return "SORT_BY_USERS_RATED"
	case SortByYearPublished:
		return "SORT_BY_YEAR_PUBLISHED"
	case SortByName:
		return "SORT_BY_NAME"
	case SortByPlayingTime:
		return "SORT_BY_PLAYING_TIME"
	default:
		return "SORT_BY_UNSPECIFIED"
	}
}

type SortOrder int32

const (
	SortOrderUnspecified SortOrder = 0
	SortOrderAsc         SortOrder = 1
	SortOrderDesc        SortOrder = 2
)

func (s SortOrder) String() string {
	switch s {
	case SortOrderAsc:
		return "SORT_ORDER_ASC"
	case SortOrderDesc:
		return "SORT_ORDER_DESC"
	default:
		return "SORT_ORDER_UNSPECIFIED"
	}
}

type GetGamesRequest struct {
	// case-insensitive title fragment
	NameContains string
	// boardgame, boardgameexpansion
	Types []string
	// game supports at least this many players
	MinPlayers int32
	// game supports at most this many players
	MaxPlayers int32
	// game must fit within X minutes
	PlayingTimeMax int32
	// minimum player age
	MinAge int32
	// AND — game must have all listed mechanics
	Mechanics []string
	// OR — game must have at least one
	Categories      []string
	MinBayesAverage float64
	MinUsersRated   float64 // patrz uwaga 1
	// skip games that expand these IDs
	SortBy    SortBy
	SortOrder SortOrder
	// 0 = default page size (50), at most 500
	Limit  int32
	Offset int32
	// only games with these ids; empty = no filter by id
	IDs []int64
}

type GetGamesResponse struct {
	// total matching games before limit/offset, for "has more" checks
	Total int64
	Games []*Game
}

// GameAttributes are the values a game may have, each list sorted by name.
type GameAttributes struct {
	Categories []string
	Mechanics  []string
}

type GameID int64

func (id GameID) Valid() bool { return id > 0 }

type GetGameResponse struct {
	Game *Game
}

type AddGameRequest struct {
	Type        string
	Name        string
	Description string

	YearPublished int32
	MinPlayers    int32
	MaxPlayers    int32
	PlayingTime   int32
	MinPlayTime   int32
	MaxPlayTime   int32
	MinAge        int32

	Mechanics  []string
	Categories []string
	Expansions []string
}

type AddGameResponse struct {
	// game with the assigned id
	Game *Game
}

type DeleteGameResponse struct {
	Deleted bool
}

type UpdateGameRequest struct {
	ID int64

	Type        *string
	Name        *string
	Description *string

	YearPublished *int32
	MinPlayers    *int32
	MaxPlayers    *int32
	PlayingTime   *int32
	MinPlayTime   *int32
	MaxPlayTime   *int32
	MinAge        *int32

	Mechanics  []string
	Categories []string
	Expansions []string
}

type UpdateGameResponse struct {
	Game *Game
}
