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
	var pbGames []*pb.Game

	for _, game := range resp.Games {
		g := &pb.Game{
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

		pbGames = append(pbGames, g)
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
