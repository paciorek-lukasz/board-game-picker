package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
)

// rankedGame is a row of the ranking dump of BoardGameGeek (boardgames_ranks.csv).
type rankedGame struct {
	BGGID         int64
	Name          string
	YearPublished int // 0 when the dump has none
	Rank          int // 0 for a game that is not ranked
	BayesAverage  float64
	Average       float64
	UsersRated    int64
	IsExpansion   bool
	Subranks      []subrank // the rankings in a category, only those the game has
}

type subrank struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

// subrankColumns are the columns of the dump that hold a ranking in a category, in the order the
// fixture lists them.
var subrankColumns = []string{
	"abstracts_rank", "cgs_rank", "childrensgames_rank", "familygames_rank",
	"partygames_rank", "strategygames_rank", "thematic_rank", "wargames_rank",
}

// readRanking reads the ranking dump. It finds the columns by their names, so their order does not matter.
func readRanking(source io.Reader) ([]rankedGame, error) {
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read the header of the ranking: %w", err)
	}
	columns, err := columnIndexes(header, append([]string{
		"id", "name", "yearpublished", "rank", "bayesaverage", "average", "usersrated", "is_expansion",
	}, subrankColumns...))
	if err != nil {
		return nil, fmt.Errorf("the ranking: %w", err)
	}

	var games []rankedGame
	for line := 2; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return games, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read line %d of the ranking: %w", line, err)
		}
		game, err := rankedGameOf(record, columns)
		if err != nil {
			return nil, fmt.Errorf("line %d of the ranking: %w", line, err)
		}
		games = append(games, game)
	}
}

func rankedGameOf(record []string, columns map[string]int) (rankedGame, error) {
	reader := &recordReader{record: record, columns: columns}
	game := rankedGame{
		BGGID: reader.requiredID(), Name: reader.text("name"), YearPublished: int(reader.whole("yearpublished")), Rank: int(reader.whole("rank")),
		BayesAverage: reader.decimal("bayesaverage"), Average: reader.decimal("average"), UsersRated: reader.whole("usersrated"),
		IsExpansion: reader.text("is_expansion") == "1",
	}
	for _, column := range subrankColumns {
		if value := int(reader.whole(column)); value > 0 {
			game.Subranks = append(game.Subranks, subrank{Name: column, Value: value})
		}
	}
	return game, reader.problems
}

// columnIndexes finds the wanted columns in the header; it names the ones that are missing.
func columnIndexes(header, wanted []string) (map[string]int, error) {
	found := make(map[string]int, len(header))
	for index, name := range header {
		found[name] = index
	}
	var missing []string
	for _, name := range wanted {
		if _, ok := found[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("columns missing: %v", missing)
	}
	return found, nil
}
