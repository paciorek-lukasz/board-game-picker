package main

import (
	"slices"
	"strings"
)

// dictionary holds the values the catalog allows for the categories and mechanics of a game.
type dictionary struct {
	Categories []string
	Mechanics  []string
}

// collectDictionary lists the values the games use, each once, in alphabetical order.
func collectDictionary(games []fixtureGame) dictionary {
	categories, mechanics := make(map[string]bool), make(map[string]bool)
	for _, game := range games {
		for _, category := range game.Categories {
			categories[category] = true
		}
		for _, mechanic := range game.Mechanics {
			mechanics[mechanic] = true
		}
	}
	return dictionary{Categories: sortedKeys(categories), Mechanics: sortedKeys(mechanics)}
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// insertStatements writes the SQL that fills the dictionary tables of the catalog.
func (values dictionary) insertStatements() string {
	var statements []string
	if len(values.Categories) > 0 {
		statements = append(statements, insertStatement("game_categories", values.Categories))
	}
	if len(values.Mechanics) > 0 {
		statements = append(statements, insertStatement("game_mechanics", values.Mechanics))
	}
	return strings.Join(statements, "\n")
}

func insertStatement(table string, names []string) string {
	rows := make([]string, 0, len(names))
	for _, name := range names {
		rows = append(rows, "    ('"+strings.ReplaceAll(name, "'", "''")+"')")
	}
	return "insert into " + table + " (name) values\n" + strings.Join(rows, ",\n") + ";\n"
}
