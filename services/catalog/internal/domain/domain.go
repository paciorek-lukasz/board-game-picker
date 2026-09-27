package domain

type Game struct {
    ID              int64    `json:"id"`
    Type            string   `json:"type"` // boardgame, boardgameexpansion
    Name            string   `json:"name"`
    Description     string   `json:"description"`
    YearPublished   *int     `json:"yearpublished,omitempty"`
    MinPlayers      *int     `json:"minplayers,omitempty"`
    MaxPlayers      *int     `json:"maxplayers,omitempty"`
    PlayingTime     *int     `json:"playingtime,omitempty"` // minutes
    MinPlayTime     *int     `json:"minplaytime,omitempty"`
    MaxPlayTime     *int     `json:"maxplaytime,omitempty"`
    MinAge          *int     `json:"minage,omitempty"`
    Mechanics       []string `json:"mechanics,omitempty"`
    Categories      []string `json:"categories,omitempty"`
    Expansions      []string `json:"expansions,omitempty"`
    Stats           Stats    `json:"stats,omitempty"`
    Subranks        []Subrank `json:"subranks,omitempty"`
}

type Stats struct {
    UsersRated     int64   `json:"usersrated,omitempty"`
    Average        float64 `json:"average,omitempty"`
    BayesAverage   float64 `json:"bayesaverage,omitempty"`
    StdDev         float64 `json:"stddev,omitempty"`
    Median         float64 `json:"median,omitempty"`
    Owned          int64   `json:"owned,omitempty"`
}

// Subrank is a position in subcategory (fe. strategic, thematic, party)
type Subrank struct {
    Name  string `json:"name"`  // fe. "strategic", "thematic", "family"
    Value int    `json:"value"` // position in ranking (0 = no rating)
}