package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// game is a row of the catalog "games" table, ready to be inserted.
type game struct {
	ID          int64
	Type        string
	Name        string
	Description string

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

	UsersRated   int64
	Average      float64
	BayesAverage float64
	StdDev       float64
	Median       float64
	Owned        int64

	Subranks string // JSON array
}

type fixtureFile struct {
	Games []fixtureGame `json:"games"`
}

type fixtureGame struct {
	ID            int64    `json:"id"`
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	YearPublished int32    `json:"yearpublished"`
	MinPlayers    int32    `json:"minplayers"`
	MaxPlayers    int32    `json:"maxplayers"`
	PlayingTime   int32    `json:"playingtime"`
	MinPlayTime   int32    `json:"minplaytime"`
	MaxPlayTime   int32    `json:"maxplaytime"`
	MinAge        int32    `json:"minage"`
	Mechanics     []string `json:"mechanics"`
	Categories    []string `json:"categories"`
	Expansions    []string `json:"expansions"`
	Stats         struct {
		UsersRated   int64   `json:"usersrated"`
		Average      float64 `json:"average"`
		BayesAverage float64 `json:"bayesaverage"`
		StdDev       float64 `json:"stddev"`
		Median       float64 `json:"median"`
		Owned        int64   `json:"owned"`
	} `json:"stats"`
	Subranks []subrank `json:"subranks"`
}

type subrank struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

func emptySubranks() []subrank { return []subrank{} }

// nullIfZero maps the fixture's "unknown" (0 or missing) to NULL.
func nullIfZero(v int32) *int32 {
	if v == 0 {
		return nil
	}
	return &v
}

// orEmpty makes sure array columns get '{}' instead of NULL.
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// parseGames reads the games fixture and maps it to rows of the games table.
func parseGames(r io.Reader) ([]game, error) {
	var file fixtureFile
	if err := json.NewDecoder(r).Decode(&file); err != nil {
		return nil, fmt.Errorf("decode fixture: %w", err)
	}
	if len(file.Games) == 0 {
		return nil, errors.New("fixture contains no games")
	}

	games := make([]game, 0, len(file.Games))
	for _, f := range file.Games {
		if f.Subranks == nil {
			f.Subranks = emptySubranks()
		}
		subranks, err := json.Marshal(f.Subranks)
		if err != nil {
			return nil, fmt.Errorf("game %d: encode subranks: %w", f.ID, err)
		}

		games = append(games, game{
			ID:            f.ID,
			Type:          f.Type,
			Name:          f.Name,
			Description:   f.Description,
			YearPublished: nullIfZero(f.YearPublished),
			MinPlayers:    nullIfZero(f.MinPlayers),
			MaxPlayers:    nullIfZero(f.MaxPlayers),
			PlayingTime:   nullIfZero(f.PlayingTime),
			MinPlayTime:   nullIfZero(f.MinPlayTime),
			MaxPlayTime:   nullIfZero(f.MaxPlayTime),
			MinAge:        nullIfZero(f.MinAge),
			Mechanics:     orEmpty(f.Mechanics),
			Categories:    orEmpty(f.Categories),
			Expansions:    orEmpty(f.Expansions),
			UsersRated:    f.Stats.UsersRated,
			Average:       f.Stats.Average,
			BayesAverage:  f.Stats.BayesAverage,
			StdDev:        f.Stats.StdDev,
			Median:        f.Stats.Median,
			Owned:         f.Stats.Owned,
			Subranks:      string(subranks),
		})
	}

	return games, nil
}
