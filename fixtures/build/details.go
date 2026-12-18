package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// gameDetails are the attributes of a game from the public dataset (details.csv). A number that
// BoardGameGeek does not know is 0.
type gameDetails struct {
	MinPlayers, MaxPlayers                int
	PlayingTime, MinPlayTime, MaxPlayTime int
	MinAge                                int
	Categories, Mechanics, Expansions     []string
	Owned                                 int64
}

// readDetails reads the dataset into a map by the id of the game at BoardGameGeek.
func readDetails(source io.Reader) (map[int64]gameDetails, error) {
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true // descriptions hold quotes of their own
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read the header of the details: %w", err)
	}
	columns, err := columnIndexes(header, []string{
		"id", "minplayers", "maxplayers", "playingtime", "minplaytime", "maxplaytime", "minage",
		"boardgamecategory", "boardgamemechanic", "boardgameexpansion", "owned",
	})
	if err != nil {
		return nil, fmt.Errorf("the details: %w", err)
	}

	details := make(map[int64]gameDetails)
	for line := 2; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return details, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read line %d of the details: %w", line, err)
		}
		id, game, err := gameDetailsOf(record, columns)
		if err != nil {
			return nil, fmt.Errorf("line %d of the details: %w", line, err)
		}
		details[id] = game
	}
}

func gameDetailsOf(record []string, columns map[string]int) (int64, gameDetails, error) {
	reader := &recordReader{record: record, columns: columns}
	list := func(name string) []string {
		values, err := parseTextList(reader.text(name))
		if err != nil {
			reader.problems = errors.Join(reader.problems, fmt.Errorf("column %s: %w", name, err))
		}
		return values
	}

	game := gameDetails{
		MinPlayers: int(reader.whole("minplayers")), MaxPlayers: int(reader.whole("maxplayers")),
		PlayingTime: int(reader.whole("playingtime")), MinPlayTime: int(reader.whole("minplaytime")), MaxPlayTime: int(reader.whole("maxplaytime")),
		MinAge:     int(reader.whole("minage")),
		Categories: list("boardgamecategory"), Mechanics: list("boardgamemechanic"), Expansions: list("boardgameexpansion"),
		Owned: reader.whole("owned"),
	}
	return reader.requiredID(), game, reader.problems
}

// parseTextList reads a list of texts written the way Python prints it: ['A', "B's", 'C'].
// Empty text, [] and NA (how the dataset says "nothing") are an empty list.
func parseTextList(text string) ([]string, error) {
	text = strings.TrimSpace(text)
	if text == "" || text == "[]" || text == "NA" {
		return nil, nil
	}
	if !strings.HasPrefix(text, "[") || !strings.HasSuffix(text, "]") {
		return nil, fmt.Errorf("%q is not a list", text)
	}

	var values []string
	rest := strings.TrimSpace(text[1 : len(text)-1])
	for rest != "" {
		quote := rest[0]
		if quote != '\'' && quote != '"' {
			return nil, fmt.Errorf("%q: a value must be quoted", text)
		}
		value, remainder, err := readQuoted(rest, quote)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", text, err)
		}
		values = append(values, value)

		rest = strings.TrimSpace(remainder)
		switch {
		case rest == "":
		case rest[0] == ',':
			rest = strings.TrimSpace(rest[1:])
			if rest == "" {
				return nil, fmt.Errorf("%q: a value is missing after the last comma", text)
			}
		default:
			return nil, fmt.Errorf("%q: values must be separated by commas", text)
		}
	}
	return values, nil
}

// readQuoted reads the quoted text at the start of source and returns it with what follows it.
func readQuoted(source string, quote byte) (value, remainder string, err error) {
	var builder strings.Builder
	for index := 1; index < len(source); index++ {
		switch character := source[index]; {
		case character == '\\' && index+1 < len(source):
			index++
			builder.WriteByte(source[index])
		case character == quote:
			return builder.String(), source[index+1:], nil
		default:
			builder.WriteByte(character)
		}
	}
	return "", "", errors.New("a quoted value is not closed")
}
