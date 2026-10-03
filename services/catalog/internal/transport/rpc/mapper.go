package rpc

import (
	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

func mapProtoGetGamesRequestToDomain(pbReq *pb.GetGamesRequest) *domain.GetGamesRequest {
	if pbReq == nil {
		return nil
	}

	return &domain.GetGamesRequest{
		NameContains:      pbReq.GetNameContains(),
		Types:             pbReq.GetTypes(),
		MinPlayers:        pbReq.GetMinPlayers(),
		MaxPlayers:        pbReq.GetMaxPlayers(),
		PlayingTimeMax:    pbReq.GetPlayingTimeMax(),
		MinAge:            pbReq.GetMinAge(),
		Mechanics:         pbReq.GetMechanics(),
		Categories:        pbReq.GetCategories(),
		MinBayesAverage:   pbReq.GetMinBayesAverage(),
		MinUsersRated:     pbReq.GetMinUsersRated(),
		ExcludeExpansions: pbReq.GetExcludeExpansions(),
		SortBy:            mapSortBy(pbReq.GetSortBy()),
		SortOrder:         mapSortOrder(pbReq.GetSortOrder()),
		Limit:             pbReq.GetLimit(),
		Offset:            pbReq.GetOffset(),
	}
}

func mapSortBy(sb pb.SortBy) domain.SortBy {
	switch sb {
	case pb.SortBy_SORT_BY_UNSPECIFIED:
		return domain.SortByUnspecified
	case pb.SortBy_SORT_BY_RANK:
		return domain.SortByRank
	case pb.SortBy_SORT_BY_BAYES_AVERAGE:
		return domain.SortByBayesAverage
	case pb.SortBy_SORT_BY_AVERAGE:
		return domain.SortByAverage
	case pb.SortBy_SORT_BY_USERS_RATED:
		return domain.SortByUsersRated
	case pb.SortBy_SORT_BY_YEAR_PUBLISHED:
		return domain.SortByYearPublished
	case pb.SortBy_SORT_BY_NAME:
		return domain.SortByName
	case pb.SortBy_SORT_BY_PLAYING_TIME:
		return domain.SortByPlayingTime
	default:
		return domain.SortByUnspecified
	}
}

func mapSortOrder(so pb.SortOrder) domain.SortOrder {
	switch so {
	case pb.SortOrder_SORT_ORDER_UNSPECIFIED:
		return domain.SortOrderUnspecified
	case pb.SortOrder_SORT_ORDER_ASC:
		return domain.SortOrderAsc
	case pb.SortOrder_SORT_ORDER_DESC:
		return domain.SortOrderDesc
	default:
		return domain.SortOrderUnspecified
	}
}

func mapDomainGetGamesResponseToProto(resp *domain.GetGamesResponse) *pb.GetGamesResponse {
	if resp == nil {
		return nil
	}

	var pbGames []*pb.Game

	for _, game := range resp.Games {
		pbGames = append(pbGames, domainGameToProto(game))
	}

	return &pb.GetGamesResponse{
		Total: resp.Total,
		Games: pbGames,
	}
}

func intToPointerInt32(v int) *int32 {
	if v == 0 {
		return nil
	}

	i32 := int32(v)

	return &i32
}

func domainStatsToProto(s domain.Stats) *pb.Stats {
	return &pb.Stats{
		UsersRated:   s.UsersRated,
		Average:      s.Average,
		BayesAverage: s.BayesAverage,
		StdDev:       s.StdDev,
		Median:       s.Median,
		Owned:        s.Owned,
	}
}

func domainSubranksToProto(s []domain.Subrank) []*pb.Subrank {
	var pbSubranks []*pb.Subrank

	for _, sr := range s {
		pbSubranks = append(pbSubranks, &pb.Subrank{
			Name:  sr.Name,
			Value: int32(sr.Value),
		})
	}

	return pbSubranks
}

func mapProtoGetGameRequestToDomain(pbReq *pb.GetGameRequest) *domain.GetGameRequest {
	if pbReq == nil {
		return nil
	}

	return &domain.GetGameRequest{
		ID: pbReq.GetId(),
	}
}

func mapDomainGetGameResponseToProto(resp *domain.GetGameResponse) *pb.GetGameResponse {
	if resp == nil {
		return nil
	}

	return &pb.GetGameResponse{
		Game: domainGameToProto(resp.Game),
	}
}

func mapProtoAddGameRequestToDomain(pbReq *pb.AddGameRequest) *domain.AddGameRequest {
	if pbReq == nil {
		return nil
	}

	return &domain.AddGameRequest{
		Type:          pbReq.GetType(),
		Name:          pbReq.GetName(),
		Description:   pbReq.GetDescription(),
		YearPublished: pbReq.GetYearPublished(),
		MinPlayers:    pbReq.GetMinPlayers(),
		MaxPlayers:    pbReq.GetMaxPlayers(),
		PlayingTime:   pbReq.GetPlayingTime(),
		MinPlayTime:   pbReq.GetMinPlayTime(),
		MaxPlayTime:   pbReq.GetMaxPlayTime(),
		MinAge:        pbReq.GetMinAge(),
		Mechanics:     pbReq.GetMechanics(),
		Categories:    pbReq.GetCategories(),
		Expansions:    pbReq.GetExpansions(),
	}
}

func mapDomainAddGameResponseToProto(resp *domain.AddGameResponse) *pb.AddGameResponse {
	if resp == nil {
		return nil
	}

	return &pb.AddGameResponse{
		Game: domainGameToProto(resp.Game),
	}
}

func mapProtoDeleteGameRequestToDomain(pbReq *pb.DeleteGameRequest) *domain.DeleteGameRequest {
	if pbReq == nil {
		return nil
	}

	return &domain.DeleteGameRequest{
		ID: pbReq.GetId(),
	}
}

func mapDomainDeleteGameResponseToProto(resp *domain.DeleteGameResponse) *pb.DeleteGameResponse {
	if resp == nil {
		return nil
	}

	return &pb.DeleteGameResponse{
		Deleted: resp.Deleted,
	}
}

func mapProtoUpdateGameRequestToDomain(pbReq *pb.UpdateGameRequest) *domain.UpdateGameRequest {
	if pbReq == nil {
		return nil
	}

	return &domain.UpdateGameRequest{
		ID:            pbReq.GetId(),
		Type:          pbReq.Type,
		Name:          pbReq.Name,
		Description:   pbReq.Description,
		YearPublished: pbReq.YearPublished,
		MinPlayers:    pbReq.MinPlayers,
		MaxPlayers:    pbReq.MaxPlayers,
		PlayingTime:   pbReq.PlayingTime,
		MinPlayTime:   pbReq.MinPlayTime,
		MaxPlayTime:   pbReq.MaxPlayTime,
		MinAge:        pbReq.MinAge,
		Mechanics:     pbReq.GetMechanics(),
		Categories:    pbReq.GetCategories(),
		Expansions:    pbReq.GetExpansions(),
	}
}

func mapDomainUpdateGameResponseToProto(resp *domain.UpdateGameResponse) *pb.UpdateGameResponse {
	if resp == nil {
		return nil
	}

	return &pb.UpdateGameResponse{
		Game: domainGameToProto(resp.Game),
	}
}

func domainGameToProto(game *domain.Game) *pb.Game {
	if game == nil {
		return nil
	}

	return &pb.Game{
		Id:            game.ID,
		Type:          game.Type,
		Name:          game.Name,
		Description:   game.Description,
		YearPublished: intToPointerInt32(game.YearPublished),
		MinPlayers:    intToPointerInt32(game.MinPlayers),
		MaxPlayers:    intToPointerInt32(game.MaxPlayers),
		PlayingTime:   intToPointerInt32(game.PlayingTime),
		MinPlayTime:   intToPointerInt32(game.MinPlayTime),
		MaxPlayTime:   intToPointerInt32(game.MaxPlayTime),
		MinAge:        intToPointerInt32(game.MinAge),
		Mechanics:     game.Mechanics,
		Categories:    game.Categories,
		Expansions:    game.Expansions,
		Stats:         domainStatsToProto(game.Stats),
		Subranks:      domainSubranksToProto(game.Subranks),
	}
}
