// Package domain holds the types recommendgame works on. They mirror what the catalog and
// users services return, so that the rest of the service does not depend on generated
// protobuf code.
package domain

// Game is a game of the catalog. A number that the catalog does not know is 0.
type Game struct {
	ID            int64
	Type          string // boardgame, boardgameexpansion
	Name          string
	Description   string
	YearPublished int32
	MinPlayers    int32
	MaxPlayers    int32
	PlayingTime   int32 // minutes
	MinPlayTime   int32
	MaxPlayTime   int32
	MinAge        int32
	Mechanics     []string
	Categories    []string
	Expansions    []string
	Stats         GameStats
	Subranks      []Subrank
}

// GameStats are the ratings of a game.
type GameStats struct {
	UsersRated   int64
	Average      float64
	BayesAverage float64
	StdDev       float64
	Median       float64
	Owned        int64
}

// Subrank is a position of a game in a sub-ranking (for example "strategic").
type Subrank struct {
	Name  string
	Value int32 // 0 = no rating
}

// GameType is the type of a game that is playable on its own.
const GameTypeBoardGame = "boardgame"

// GameSort says how the catalog orders the games it returns.
type GameSort int

const (
	GameSortDefault   GameSort = iota // by id
	GameSortBestRated                 // by bayes average, best first
)

// GameQuery selects games of the catalog. A zero value of a field means "no condition".
type GameQuery struct {
	IDs             []int64 // only these games (at most 500)
	Types           []string
	MinPlayers      int32    // the game supports at least this many players
	MaxPlayers      int32    // the game supports at most this many players
	PlayingTimeMax  int32    // the game fits within this many minutes
	MinAge          int32    // the game is for players of this age or younger
	MinBayesAverage float64  // no worse than this
	Categories      []string // at least one of them
	Sort            GameSort
	Limit           int32 // the page size, at most 500
	Offset          int32 // games to skip
}

// ShelfSection says where a game is on a user's shelf.
type ShelfSection string

const (
	ShelfSectionAll      ShelfSection = "" // the whole shelf
	ShelfSectionOwned    ShelfSection = "owned"
	ShelfSectionWishlist ShelfSection = "wishlist"
)

// ShelfItem is a game on a user's shelf.
type ShelfItem struct {
	GameID  int64
	Section ShelfSection
	Rating  int32 // 1-10, 0 = the user did not rate the game
}

// RandomGameRequest asks for one of the user's owned games for tonight. A nil condition does
// not restrict the choice.
type RandomGameRequest struct {
	UserID         int64
	PlayersCount   *int32
	PlayingTimeMax *int32 // minutes
}

// RecommendationRequest asks for games the user does not have yet. The nil conditions do not
// restrict; Mechanics and Categories are preferences that order the games.
type RecommendationRequest struct {
	UserID          int64
	PlayersCount    *int32
	PlayingTimeMax  *int32 // minutes
	MinAge          *int32 // age of the youngest player
	MinBayesAverage *float64
	Mechanics       []string
	Categories      []string
}

// BasedOnRatingsRequest asks for games like the ones the user rated high.
type BasedOnRatingsRequest struct {
	UserID    int64
	MinRating *int32 // the lowest rating of a liked game, 1-10; nil = the default
}

// GameAttributes are the categories and mechanics a game may have.
type GameAttributes struct {
	Categories []string
	Mechanics  []string
}
