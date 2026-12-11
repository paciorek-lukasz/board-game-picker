package rpc

import (
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

func toDomainRandomGameRequest(request *pb.GetRandomGameForTonightRequest) *domain.RandomGameRequest {
	return &domain.RandomGameRequest{
		UserID:         request.GetUserId(),
		PlayersCount:   request.PlayersCount,
		PlayingTimeMax: request.PlayingTimeMax,
	}
}

func toDomainRecommendationRequest(request *pb.GetRecommendationRequest) *domain.RecommendationRequest {
	criteria := request.GetCriteria()
	if criteria == nil {
		criteria = &pb.Criteria{}
	}

	return &domain.RecommendationRequest{
		UserID:          request.GetUserId(),
		PlayersCount:    criteria.PlayersCount,
		PlayingTimeMax:  criteria.PlayingTimeMax,
		MinAge:          criteria.MinAge,
		MinBayesAverage: criteria.MinBayesAverage,
		Mechanics:       criteria.GetMechanics(),
		Categories:      criteria.GetCategories(),
	}
}

func toDomainBasedOnRatingsRequest(request *pb.BasedOnRatingsRequest) *domain.BasedOnRatingsRequest {
	return &domain.BasedOnRatingsRequest{UserID: request.GetUserId(), MinRating: request.MinRating}
}

func toProtoGames(games []domain.Game) []*catalogpb.Game {
	var protoGames []*catalogpb.Game
	for _, game := range games {
		protoGames = append(protoGames, toProtoGame(game))
	}
	return protoGames
}

func toProtoGame(game domain.Game) *catalogpb.Game {
	protoGame := &catalogpb.Game{
		Id:            game.ID,
		Type:          game.Type,
		Name:          game.Name,
		Description:   game.Description,
		YearPublished: unsetWhenUnknown(game.YearPublished),
		MinPlayers:    unsetWhenUnknown(game.MinPlayers),
		MaxPlayers:    unsetWhenUnknown(game.MaxPlayers),
		PlayingTime:   unsetWhenUnknown(game.PlayingTime),
		MinPlayTime:   unsetWhenUnknown(game.MinPlayTime),
		MaxPlayTime:   unsetWhenUnknown(game.MaxPlayTime),
		MinAge:        unsetWhenUnknown(game.MinAge),
		Mechanics:     game.Mechanics,
		Categories:    game.Categories,
		Expansions:    game.Expansions,
		Stats: &catalogpb.Stats{
			UsersRated:   game.Stats.UsersRated,
			Average:      game.Stats.Average,
			BayesAverage: game.Stats.BayesAverage,
			StdDev:       game.Stats.StdDev,
			Median:       game.Stats.Median,
			Owned:        game.Stats.Owned,
		},
	}

	for _, subrank := range game.Subranks {
		protoGame.Subranks = append(protoGame.Subranks, &catalogpb.Subrank{Name: subrank.Name, Value: subrank.Value})
	}

	return protoGame
}

// unsetWhenUnknown leaves an optional field unset for a number the catalog does not know (0).
func unsetWhenUnknown(number int32) *int32 {
	if number == 0 {
		return nil
	}
	return &number
}
