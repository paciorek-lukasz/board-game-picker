package main

import (
	"fmt"
	"strings"
)

// gamesFile is the games fixture, as `make seed` loads it.
type gamesFile struct {
	Metadata fixtureMetadata `json:"metadata"`
	Games    []fixtureGame   `json:"games"`
}

type fixtureMetadata struct {
	Total  int    `json:"total"`
	Source string `json:"source"`
}

type fixtureGame struct {
	ID            int64        `json:"id"`
	Type          string       `json:"type"`
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	YearPublished int          `json:"yearpublished"`
	MinPlayers    int          `json:"minplayers"`
	MaxPlayers    int          `json:"maxplayers"`
	PlayingTime   int          `json:"playingtime"`
	MinPlayTime   int          `json:"minplaytime"`
	MaxPlayTime   int          `json:"maxplaytime"`
	MinAge        int          `json:"minage"`
	Mechanics     []string     `json:"mechanics"`
	Categories    []string     `json:"categories"`
	Expansions    []string     `json:"expansions"`
	Stats         fixtureStats `json:"stats"`
	Subranks      []subrank    `json:"subranks"`
}

// fixtureStats: the sources have no standard deviation and no median of the ratings, so they are 0
// (unknown), not invented.
type fixtureStats struct {
	UsersRated   int64   `json:"usersrated"`
	Average      float64 `json:"average"`
	BayesAverage float64 `json:"bayesaverage"`
	StdDev       float64 `json:"stddev"`
	Median       float64 `json:"median"`
	Owned        int64   `json:"owned"`
}

// buildGames makes the games of the fixture. Their ids are their places in the ranking, from 1,
// the games being given in the order of the ranking. What BoardGameGeek does not know is 0 in
// the numbers (which the seed stores as no value) and an empty list in the lists.
func buildGames(selected []selectedGame) []fixtureGame {
	games := make([]fixtureGame, 0, len(selected))
	for position, game := range selected {
		games = append(games, fixtureGame{
			ID: int64(position + 1), Type: "boardgame", Name: game.Name, Description: describeGame(game),
			YearPublished: game.YearPublished,
			MinPlayers:    game.Details.MinPlayers, MaxPlayers: game.Details.MaxPlayers,
			PlayingTime: game.Details.PlayingTime, MinPlayTime: game.Details.MinPlayTime, MaxPlayTime: game.Details.MaxPlayTime,
			MinAge:    game.Details.MinAge,
			Mechanics: nonNil(game.Details.Mechanics), Categories: nonNil(game.Details.Categories),
			Expansions: nonNil(withoutRepeats(game.Details.Expansions)),
			Stats: fixtureStats{
				UsersRated: game.UsersRated, Average: game.Average, BayesAverage: game.BayesAverage, Owned: game.Details.Owned,
			},
			Subranks: nonNil(game.Subranks),
		})
	}
	return games
}

// nonNil makes a list that is empty an empty JSON array and not null.
func nonNil[Element any](list []Element) []Element {
	if list == nil {
		return []Element{}
	}
	return list
}

// withoutRepeats keeps the first of each value, in the order of the list. The dataset repeats the
// name of an expansion now and then.
func withoutRepeats(values []string) []string {
	seen := make(map[string]bool, len(values))
	var distinct []string
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			distinct = append(distinct, value)
		}
	}
	return distinct
}

// maxDescribedFeatures is how many mechanics (or categories) the description names.
const maxDescribedFeatures = 3

// describeGame writes the description of a game from what is known about it. It says nothing that
// is not known: a part of the text is left out when its data is missing. The mechanics are named
// (the categories when there are none) after "featuring", which fits any of their names; "a" or
// "an" before the name of a mechanic would not.
func describeGame(game selectedGame) string {
	features := game.Details.Mechanics
	if len(features) == 0 {
		features = game.Details.Categories
	}
	features = features[:min(len(features), maxDescribedFeatures)]

	var description strings.Builder
	description.WriteString(game.Name + " is a board game")
	if game.YearPublished != 0 {
		fmt.Fprintf(&description, " from %d", game.YearPublished)
	}
	if len(features) > 0 {
		description.WriteString(" featuring " + joinWithAnd(features))
	}
	description.WriteString(".")

	players, playingTime := describePlayers(game.Details), describePlayingTime(game.Details)
	switch {
	case players != "" && playingTime != "":
		fmt.Fprintf(&description, " Ideal for %s, playing time approx. %s.", players, playingTime)
	case players != "":
		fmt.Fprintf(&description, " Ideal for %s.", players)
	case playingTime != "":
		fmt.Fprintf(&description, " Playing time approx. %s.", playingTime)
	}
	return description.String()
}

// joinWithAnd writes a list the English way: "a", "a and b", "a, b and c", in lower case.
func joinWithAnd(values []string) string {
	lower := make([]string, len(values))
	for index, value := range values {
		lower[index] = strings.ToLower(value)
	}
	if len(lower) == 1 {
		return lower[0]
	}
	return strings.Join(lower[:len(lower)-1], ", ") + " and " + lower[len(lower)-1]
}

func describePlayers(details gameDetails) string {
	switch {
	case details.MinPlayers <= 0 || details.MaxPlayers <= 0:
		return ""
	case details.MinPlayers == 1 && details.MaxPlayers == 1:
		return "1 player"
	case details.MinPlayers == details.MaxPlayers:
		return fmt.Sprintf("%d players", details.MinPlayers)
	default:
		return fmt.Sprintf("%d-%d players", details.MinPlayers, details.MaxPlayers)
	}
}

func describePlayingTime(details gameDetails) string {
	switch {
	case details.MinPlayTime > 0 && details.MaxPlayTime > 0 && details.MinPlayTime != details.MaxPlayTime:
		return fmt.Sprintf("%d-%d minutes", details.MinPlayTime, details.MaxPlayTime)
	case details.PlayingTime > 0:
		return fmt.Sprintf("%d minutes", details.PlayingTime)
	default:
		return ""
	}
}
