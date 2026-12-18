// Command build makes the sample data of the catalog from real data of BoardGameGeek.
//
//	build games   -ranking boardgames_ranks.csv -details details.csv -count 2000 -out games_fixture.json -dictionary-out dictionary.sql
//	build shelves -ranking boardgames_ranks.csv -details details.csv -count 2000 -previous-games old_games_fixture.json -users users_fixture.json -out users_fixture.json
//
// The two input files are not in the repository, see README.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const dataSource = "BoardGameGeek ranking dump boardgames_ranks.csv (ids, ranks, ratings) and the attributes of the TidyTuesday " +
	"dataset 2022-01-25, details.csv (players, times, age, categories, mechanics, expansions, owned); descriptions are generated " +
	"from the attributes; the standard deviation and the median of the ratings are not in the sources and are 0"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func run(arguments []string, output io.Writer) error {
	if len(arguments) == 0 {
		return errors.New("a command is needed: games or shelves")
	}
	switch arguments[0] {
	case "games":
		return runGames(arguments[1:], output)
	case "shelves":
		return runShelves(arguments[1:], output)
	default:
		return fmt.Errorf("unknown command %q: want games or shelves", arguments[0])
	}
}

// inputFiles are the flags both commands share: where the real data is and how many games to take.
type inputFiles struct {
	ranking, details string
	count            int
}

func (files *inputFiles) addFlags(flags *flag.FlagSet) {
	flags.StringVar(&files.ranking, "ranking", "", "boardgames_ranks.csv, the ranking dump of BoardGameGeek")
	flags.StringVar(&files.details, "details", "", "details.csv, the attributes of the games")
	flags.IntVar(&files.count, "count", 2000, "how many games to take")
}

// selectedGames reads both files and takes the best ranked games that have attributes.
func (files inputFiles) selectedGames() ([]rankedGame, []selectedGame, error) {
	if files.ranking == "" || files.details == "" {
		return nil, nil, errors.New("-ranking and -details are needed")
	}
	ranking, err := readFile(files.ranking, readRanking)
	if err != nil {
		return nil, nil, err
	}
	details, err := readFile(files.details, readDetails)
	if err != nil {
		return nil, nil, err
	}
	selected, err := selectGames(ranking, details, files.count)
	return ranking, selected, err
}

func readFile[Result any](path string, read func(io.Reader) (Result, error)) (Result, error) {
	var zero Result
	file, err := os.Open(path)
	if err != nil {
		return zero, err
	}
	defer file.Close()
	result, err := read(file)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", path, err)
	}
	return result, nil
}

func runGames(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("games", flag.ContinueOnError)
	var files inputFiles
	files.addFlags(flags)
	destination := flags.String("out", "", "the games fixture to write")
	dictionaryDestination := flags.String("dictionary-out", "", "the SQL that fills the dictionaries of the catalog (optional)")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *destination == "" {
		return errors.New("-out is needed")
	}

	_, selected, err := files.selectedGames()
	if err != nil {
		return err
	}
	games := buildGames(selected)
	file := gamesFile{Metadata: fixtureMetadata{Total: len(games), Source: dataSource}, Games: games}
	if err := writeFile(*destination, func(writer io.Writer) error { return writeIndentedJSON(writer, file) }); err != nil {
		return err
	}

	values := collectDictionary(games)
	fmt.Fprintf(output, "%d games, %d categories, %d mechanics\n", len(games), len(values.Categories), len(values.Mechanics))
	if *dictionaryDestination != "" {
		return writeFile(*dictionaryDestination, func(writer io.Writer) error {
			_, err := io.WriteString(writer, values.insertStatements())
			return err
		})
	}
	return nil
}

func runShelves(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("shelves", flag.ContinueOnError)
	var files inputFiles
	files.addFlags(flags)
	previousGames := flags.String("previous-games", "", "the games fixture the shelves were made for")
	usersPath := flags.String("users", "", "the users fixture to read")
	destination := flags.String("out", "", "the users fixture to write")
	seed := flags.Uint64("seed", 1, "the seed of the random choice of replacements")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *previousGames == "" || *usersPath == "" || *destination == "" {
		return errors.New("-previous-games, -users and -out are needed")
	}

	ranking, selected, err := files.selectedGames()
	if err != nil {
		return err
	}
	bggToNew := make(map[int64]int64, len(selected))
	for position, game := range selected {
		bggToNew[game.BGGID] = int64(position + 1)
	}
	previous, err := readFile(*previousGames, readPreviousGames)
	if err != nil {
		return err
	}
	previousToBGG, err := mapPreviousIDs(previous, ranking)
	if err != nil {
		return err
	}
	users, err := readFile(*usersPath, readUsers)
	if err != nil {
		return err
	}

	remapped, summaries, err := remapShelves(users, previousToBGG, bggToNew, *seed)
	if err != nil {
		return err
	}
	for _, summary := range summaries {
		fmt.Fprintf(output, "%-22s kept %3d, replaced %3d\n", summary.Username, summary.Kept, summary.Replaced)
	}
	return writeFile(*destination, func(writer io.Writer) error { return writeUsers(writer, remapped) })
}

// readPreviousGames reads the earlier games fixture; only what finds the game at BoardGameGeek is needed.
func readPreviousGames(source io.Reader) ([]previousGame, error) {
	var file struct {
		Games []struct {
			ID            int64  `json:"id"`
			Name          string `json:"name"`
			YearPublished int    `json:"yearpublished"`
			Stats         struct {
				UsersRated int64 `json:"usersrated"`
			} `json:"stats"`
		} `json:"games"`
	}
	if err := json.NewDecoder(source).Decode(&file); err != nil {
		return nil, fmt.Errorf("read the earlier games fixture: %w", err)
	}
	games := make([]previousGame, 0, len(file.Games))
	for _, game := range file.Games {
		games = append(games, previousGame{ID: game.ID, Name: game.Name, YearPublished: game.YearPublished, UsersRated: game.Stats.UsersRated})
	}
	return games, nil
}

// writeFile writes through a buffer in memory, so that a failure leaves the old file as it was.
func writeFile(path string, write func(io.Writer) error) error {
	var content strings.Builder
	if err := write(&content); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content.String()), 0o644)
}
