package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

// gamesHandlers serve the public part of the API: browsing the games.
type gamesHandlers struct {
	catalog       catalogpb.CatalogServiceClient
	recommendGame recommendpb.RecommendGameServiceClient
}

func (handlers gamesHandlers) listGameAttributes(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	attributes, err := handlers.catalog.GetGameAttributes(request.Context(), &catalogpb.GetGameAttributesRequest{})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Categories []string `json:"categories"`
		Mechanics  []string `json:"mechanics"`
	}{Categories: nonNil(attributes.GetCategories()), Mechanics: nonNil(attributes.GetMechanics())})
}

var sortFieldsByName = map[string]catalogpb.SortBy{
	"rank":           catalogpb.SortBy_SORT_BY_RANK,
	"bayes_average":  catalogpb.SortBy_SORT_BY_BAYES_AVERAGE,
	"average":        catalogpb.SortBy_SORT_BY_AVERAGE,
	"users_rated":    catalogpb.SortBy_SORT_BY_USERS_RATED,
	"year_published": catalogpb.SortBy_SORT_BY_YEAR_PUBLISHED,
	"name":           catalogpb.SortBy_SORT_BY_NAME,
	"playing_time":   catalogpb.SortBy_SORT_BY_PLAYING_TIME,
}

var sortOrdersByName = map[string]catalogpb.SortOrder{
	"asc":  catalogpb.SortOrder_SORT_ORDER_ASC,
	"desc": catalogpb.SortOrder_SORT_ORDER_DESC,
}

// listGames answers with a page of games. The catalog judges the ranges and the names of the
// mechanics and categories; here only the shape of the parameters is checked.
func (handlers gamesHandlers) listGames(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	catalogRequest := &catalogpb.GetGamesRequest{
		NameContains:    reader.text("name_contains"),
		MinPlayers:      reader.optionalInt32("min_players"),
		MaxPlayers:      reader.optionalInt32("max_players"),
		PlayingTimeMax:  reader.optionalInt32("playing_time_max"),
		MinAge:          reader.optionalInt32("min_age"),
		Mechanics:       reader.texts("mechanics"),
		Categories:      reader.texts("categories"),
		MinBayesAverage: reader.optionalFloat64("min_bayes_average"),
		SortBy:          enumValue(reader, "sort_by", sortFieldsByName),
		SortOrder:       enumValue(reader, "sort_order", sortOrdersByName),
		Limit:           reader.int32OrZero("limit"),
		Offset:          reader.int32OrZero("offset"),
	}
	if rejectedQuery(writer, reader) {
		return
	}

	page, err := handlers.catalog.GetGames(request.Context(), catalogRequest)
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Total int64             `json:"total"`
		Games []*catalogpb.Game `json:"games"`
	}{Total: page.GetTotal(), Games: nonNil(page.GetGames())})
}

func (handlers gamesHandlers) getGame(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	gameID, ok := parseIDFromPath(writer, request, "id")
	if !ok {
		return
	}
	response, err := handlers.catalog.GetGame(request.Context(), &catalogpb.GetGameRequest{Id: gameID})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, response.GetGame())
}

func (handlers gamesHandlers) listSimilarGames(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	gameID, ok := parseIDFromPath(writer, request, "id")
	if !ok {
		return
	}
	similar, err := handlers.recommendGame.GetSimilarGames(request.Context(), &recommendpb.SimilarGamesRequest{GameId: gameID})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, gamesAnswer{Games: nonNil(similar.GetGames())})
}

// parseIDFromPath reads an id (of a game, of a user) from the path wildcard of the given name; when
// it is not a positive number, it answers 400 itself, naming the wildcard.
func parseIDFromPath(writer http.ResponseWriter, request *http.Request, wildcardName string) (pathID int64, ok bool) {
	text := request.PathValue(wildcardName)
	pathID, err := strconv.ParseInt(text, 10, 64)
	// "+5" and "007" would name game 5 as well, and so two addresses for one thing
	if err != nil || pathID < 1 || strconv.FormatInt(pathID, 10) != text {
		writeProblem(writer, invalidFieldsProblem(FieldError{Field: wildcardName, Message: "must be a whole number greater than 0"}))
		return 0, false
	}
	return pathID, true
}

// rejectParameters answers 400 when a request that takes no parameters has any, and tells whether
// it did.
func rejectParameters(writer http.ResponseWriter, request *http.Request) (rejected bool) {
	fieldErrors := newQueryReader(request).collectProblems()
	if len(fieldErrors) == 0 {
		return false
	}
	writeProblem(writer, invalidFieldsProblem(fieldErrors...))
	return true
}

type gamesAnswer struct {
	Games []*catalogpb.Game `json:"games"`
}

// nonNil makes an empty list an empty JSON array and not null.
func nonNil[Element any](list []Element) []Element {
	if list == nil {
		return []Element{}
	}
	return list
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	// the status is already sent, so a failure to write (the client left) cannot be answered
	_ = json.NewEncoder(writer).Encode(body)
}
