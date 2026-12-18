package main

import (
	"errors"
	"fmt"
	"strconv"
)

// recordReader reads the columns of one record of a csv file by their names. What it cannot read it
// remembers in problems (all of them, so that a bad line is reported once, in full); a column that is
// empty is 0 or "", which is how both files say "unknown".
type recordReader struct {
	record   []string
	columns  map[string]int
	problems error
}

func (reader *recordReader) text(name string) string {
	if index := reader.columns[name]; index < len(reader.record) {
		return reader.record[index]
	}
	return ""
}

func (reader *recordReader) whole(name string) int64 {
	text := reader.text(name)
	if text == "" {
		return 0
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		reader.problems = errors.Join(reader.problems, fmt.Errorf("column %s: %q is not a whole number", name, text))
	}
	return value
}

func (reader *recordReader) decimal(name string) float64 {
	text := reader.text(name)
	if text == "" {
		return 0
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		reader.problems = errors.Join(reader.problems, fmt.Errorf("column %s: %q is not a number", name, text))
	}
	return value
}

// requiredID reads the id of a game: a record without one cannot be matched to anything.
func (reader *recordReader) requiredID() int64 {
	if reader.text("id") == "" {
		reader.problems = errors.Join(reader.problems, errors.New("column id is empty"))
	}
	return reader.whole("id")
}
