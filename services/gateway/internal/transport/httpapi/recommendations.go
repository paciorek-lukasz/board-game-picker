package httpapi

import (
	"net/http"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

// recommendationHandlers answer the questions recommendgame can answer, always for the user of
// the access token.
type recommendationHandlers struct {
	recommendGame recommendpb.RecommendGameServiceClient
}

func (handlers recommendationHandlers) recommendNewGames(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	criteria := &recommendpb.Criteria{
		PlayersCount:    reader.optionalInt32("players_count"),
		PlayingTimeMax:  reader.optionalInt32("playing_time_max"),
		MinAge:          reader.optionalInt32("min_age"),
		MinBayesAverage: reader.optionalFloat64("min_bayes_average"),
		Mechanics:       reader.texts("mechanics"),
		Categories:      reader.texts("categories"),
	}
	if rejectedQuery(writer, reader) {
		return
	}

	caller, _ := CallerOf(request.Context())
	response, err := handlers.recommendGame.GetRecommendation(request.Context(),
		&recommendpb.GetRecommendationRequest{UserId: caller.UserID, Criteria: criteria})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, gamesAnswer{Games: nonNil(response.GetGames())})
}

func (handlers recommendationHandlers) recommendGamesLikeTheLikedOnes(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	minRating := reader.optionalInt32("min_rating")
	if rejectedQuery(writer, reader) {
		return
	}

	caller, _ := CallerOf(request.Context())
	response, err := handlers.recommendGame.GetBasedOnRatings(request.Context(),
		&recommendpb.BasedOnRatingsRequest{UserId: caller.UserID, MinRating: minRating})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, gamesAnswer{Games: nonNil(response.GetGames())})
}

func (handlers recommendationHandlers) drawGameForTonight(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	playersCount := reader.optionalInt32("players_count")
	playingTimeMax := reader.optionalInt32("playing_time_max")
	if rejectedQuery(writer, reader) {
		return
	}

	caller, _ := CallerOf(request.Context())
	response, err := handlers.recommendGame.GetRandomGameForTonight(request.Context(),
		&recommendpb.GetRandomGameForTonightRequest{UserId: caller.UserID, PlayersCount: playersCount, PlayingTimeMax: playingTimeMax})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Game *catalogpb.Game `json:"game"`
	}{Game: response.GetGame()})
}
