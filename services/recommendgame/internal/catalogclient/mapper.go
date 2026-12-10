package catalogclient

import (
	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// toProtoRequest turns a query into a GetGamesRequest. A zero value of the query means "no
// condition", so only the fields that are set are sent.
func toProtoRequest(query domain.GameQuery) *pb.GetGamesRequest {
	request := &pb.GetGamesRequest{
		Ids:        query.IDs,
		Types:      query.Types,
		Categories: query.Categories,
		Limit:      query.Limit,
		Offset:     query.Offset,
	}

	if query.MinPlayers > 0 {
		request.MinPlayers = &query.MinPlayers
	}
	if query.MaxPlayers > 0 {
		request.MaxPlayers = &query.MaxPlayers
	}
	if query.PlayingTimeMax > 0 {
		request.PlayingTimeMax = &query.PlayingTimeMax
	}
	if query.MinAge > 0 {
		request.MinAge = &query.MinAge
	}
	if query.MinBayesAverage > 0 {
		request.MinBayesAverage = &query.MinBayesAverage
	}

	if query.Sort == domain.GameSortBestRated {
		request.SortBy = pb.SortBy_SORT_BY_BAYES_AVERAGE
		request.SortOrder = pb.SortOrder_SORT_ORDER_DESC
	}

	return request
}

func toDomainGames(protoGames []*pb.Game) []domain.Game {
	games := make([]domain.Game, 0, len(protoGames))
	for _, protoGame := range protoGames {
		games = append(games, toDomainGame(protoGame))
	}
	return games
}

func toDomainGame(protoGame *pb.Game) domain.Game {
	game := domain.Game{
		ID:            protoGame.GetId(),
		Type:          protoGame.GetType(),
		Name:          protoGame.GetName(),
		Description:   protoGame.GetDescription(),
		YearPublished: protoGame.GetYearPublished(),
		MinPlayers:    protoGame.GetMinPlayers(),
		MaxPlayers:    protoGame.GetMaxPlayers(),
		PlayingTime:   protoGame.GetPlayingTime(),
		MinPlayTime:   protoGame.GetMinPlayTime(),
		MaxPlayTime:   protoGame.GetMaxPlayTime(),
		MinAge:        protoGame.GetMinAge(),
		Mechanics:     protoGame.GetMechanics(),
		Categories:    protoGame.GetCategories(),
		Expansions:    protoGame.GetExpansions(),
	}

	if stats := protoGame.GetStats(); stats != nil {
		game.Stats = domain.GameStats{
			UsersRated:   stats.GetUsersRated(),
			Average:      stats.GetAverage(),
			BayesAverage: stats.GetBayesAverage(),
			StdDev:       stats.GetStdDev(),
			Median:       stats.GetMedian(),
			Owned:        stats.GetOwned(),
		}
	}

	for _, subrank := range protoGame.GetSubranks() {
		game.Subranks = append(game.Subranks, domain.Subrank{Name: subrank.GetName(), Value: subrank.GetValue()})
	}

	return game
}
