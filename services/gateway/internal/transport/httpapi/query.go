package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

// queryReader reads the parameters of a query and collects what is wrong with them, so that a
// client learns about all its mistakes at once. Parameters that nobody reads are a mistake too:
// a misspelled one would otherwise be ignored without a word.
type queryReader struct {
	values      url.Values
	readNames   []string
	fieldErrors []FieldError
}

// newQueryReader reads the query of a request. A query that cannot be parsed (a bad %-escape, a
// semicolon) is a mistake of the client; net/http would drop its broken pairs without a word.
func newQueryReader(request *http.Request) *queryReader {
	reader := &queryReader{}
	values, err := url.ParseQuery(request.URL.RawQuery)
	if err != nil {
		reader.rejectField("query", "is not a valid query string")
		return reader
	}
	reader.values = values
	return reader
}

func (reader *queryReader) rejectField(name, message string) {
	reader.fieldErrors = append(reader.fieldErrors, FieldError{Field: name, Message: message})
}

// valueOf returns the only value of a parameter, or false when the parameter is absent or has
// no usable value (then it has been rejected).
func (reader *queryReader) valueOf(name string) (value string, present bool) {
	reader.readNames = append(reader.readNames, name)
	given := reader.values[name]
	switch len(given) {
	case 0:
		return "", false
	case 1:
		return given[0], true
	default:
		reader.rejectField(name, "must be given once")
		return "", false
	}
}

// text returns the parameter as given, "" when it is absent.
func (reader *queryReader) text(name string) string {
	value, _ := reader.valueOf(name)
	return value
}

// texts returns every value of a parameter that may be repeated; none may be empty.
func (reader *queryReader) texts(name string) []string {
	reader.readNames = append(reader.readNames, name)
	given := reader.values[name]
	if slices.Contains(given, "") {
		reader.rejectField(name, "values must not be empty")
		return nil
	}
	return given
}

// textsMayBeEmpty returns every value of a parameter that may be repeated; an empty one is a value
// like any other, for filters where "" means "none" (users has it so for countries).
func (reader *queryReader) textsMayBeEmpty(name string) []string {
	reader.readNames = append(reader.readNames, name)
	return reader.values[name]
}

// optionalInt32 returns nil when the parameter is absent.
func (reader *queryReader) optionalInt32(name string) *int32 {
	text, present := reader.valueOf(name)
	if !present {
		return nil
	}
	number, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		reader.rejectNumber(name, err)
		return nil
	}
	value := int32(number)
	return &value
}

// int32OrZero returns 0 when the parameter is absent: the service then applies its default.
func (reader *queryReader) int32OrZero(name string) int32 {
	if value := reader.optionalInt32(name); value != nil {
		return *value
	}
	return 0
}

// optionalBool returns nil when the parameter is absent; only true and false are accepted.
func (reader *queryReader) optionalBool(name string) *bool {
	text, present := reader.valueOf(name)
	if !present {
		return nil
	}
	// only these two words: strconv.ParseBool would take "1" and "t" too
	if text != "true" && text != "false" {
		reader.rejectField(name, "must be true or false")
		return nil
	}
	value := text == "true"
	return &value
}

// int32OrDefault returns the fallback when the parameter is absent.
func (reader *queryReader) int32OrDefault(name string, fallback int32) int32 {
	if value := reader.optionalInt32(name); value != nil {
		return *value
	}
	return fallback
}

// optionalFloat64 returns nil when the parameter is absent.
func (reader *queryReader) optionalFloat64(name string) *float64 {
	text, present := reader.valueOf(name)
	if !present {
		return nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		reader.rejectNumber(name, err)
		return nil
	}
	return &number
}

func (reader *queryReader) rejectNumber(name string, parseErr error) {
	if errors.Is(parseErr, strconv.ErrRange) {
		reader.rejectField(name, "the number is too big or too small")
		return
	}
	reader.rejectField(name, "must be a number")
}

// requireRange rejects a parameter whose value is outside min..max.
func (reader *queryReader) requireRange(name string, value, min, max int32) {
	if value < min || value > max {
		reader.rejectField(name, fmt.Sprintf("must be between %d and %d", min, max))
	}
}

// enumValue returns the value that belongs to the text of the parameter, or the zero value when
// the parameter is absent.
func enumValue[Value any](reader *queryReader, name string, allowed map[string]Value) Value {
	var chosen Value
	text, present := reader.valueOf(name)
	if !present {
		return chosen
	}
	chosen, found := allowed[text]
	if !found {
		reader.rejectField(name, fmt.Sprintf("must be one of: %s", sortedKeys(allowed)))
	}
	return chosen
}

func sortedKeys[Value any](allowed map[string]Value) string {
	names := make([]string, 0, len(allowed))
	for name := range allowed {
		names = append(names, name)
	}
	slices.Sort(names)
	return fmt.Sprint(names)
}

// collectProblems returns what is wrong with the query, the unknown parameters included, or nil
// when nothing is.
func (reader *queryReader) collectProblems() []FieldError {
	var unknownNames []string
	for name := range reader.values {
		if !slices.Contains(reader.readNames, name) {
			unknownNames = append(unknownNames, name)
		}
	}
	slices.Sort(unknownNames)
	for _, name := range unknownNames {
		reader.rejectField(name, "unknown parameter")
	}
	return reader.fieldErrors
}

// rejectedQuery answers 400 when the query has anything wrong, and tells whether it did.
func rejectedQuery(writer http.ResponseWriter, reader *queryReader) bool {
	fieldErrors := reader.collectProblems()
	if len(fieldErrors) == 0 {
		return false
	}
	writeProblem(writer, invalidFieldsProblem(fieldErrors...))
	return true
}
