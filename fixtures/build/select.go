package main

import (
	"cmp"
	"fmt"
	"slices"
)

// selectedGame is a game of the catalog: its place in the ranking and its attributes.
type selectedGame struct {
	rankedGame
	Details gameDetails
}

// selectGames takes the best ranked games that have attributes. The rules are those of the
// earlier fixture: base games only (no expansions), ranked, and one game for a name, the better
// ranked one. A name is taken by its first game even when that one has no attributes: the next
// one is another game and must not take its place.
func selectGames(ranking []rankedGame, details map[int64]gameDetails, count int) ([]selectedGame, error) {
	byRank := slices.Clone(ranking)
	slices.SortFunc(byRank, func(left, right rankedGame) int {
		return cmp.Or(cmp.Compare(left.Rank, right.Rank), cmp.Compare(left.BGGID, right.BGGID))
	})

	seenNames := make(map[string]bool)
	var selected []selectedGame
	for _, game := range byRank {
		if game.IsExpansion || game.Rank <= 0 || seenNames[game.Name] {
			continue
		}
		seenNames[game.Name] = true

		attributes, known := details[game.BGGID]
		if !known {
			continue
		}
		selected = append(selected, selectedGame{rankedGame: game, Details: attributes})
		if len(selected) == count {
			return selected, nil
		}
	}
	return nil, fmt.Errorf("only %d games have attributes, want %d", len(selected), count)
}
