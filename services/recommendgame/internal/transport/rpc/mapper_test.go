package rpc

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

func TestToDomainRandomGameRequest(t *testing.T) {
	tests := []struct {
		name    string
		request *pb.GetRandomGameForTonightRequest
		want    *domain.RandomGameRequest
	}{
		{
			name:    "conditions not set stay nil",
			request: &pb.GetRandomGameForTonightRequest{UserId: 3},
			want:    &domain.RandomGameRequest{UserID: 3},
		},
		{
			name: "conditions set",
			request: &pb.GetRandomGameForTonightRequest{
				UserId: 3, PlayersCount: proto.Int32(4), PlayingTimeMax: proto.Int32(60),
			},
			want: &domain.RandomGameRequest{UserID: 3, PlayersCount: proto.Int32(4), PlayingTimeMax: proto.Int32(60)},
		},
		{
			name:    "an explicit zero is kept, so that validation can reject it",
			request: &pb.GetRandomGameForTonightRequest{UserId: 3, PlayersCount: proto.Int32(0)},
			want:    &domain.RandomGameRequest{UserID: 3, PlayersCount: proto.Int32(0)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toDomainRandomGameRequest(tt.request); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestToProtoGame(t *testing.T) {
	tests := []struct {
		name string
		game domain.Game
		want *catalogpb.Game
	}{
		{
			name: "every field",
			game: domain.Game{
				ID: 7, Type: "boardgame", Name: "Brass", Description: "d", YearPublished: 2018, MinPlayers: 2, MaxPlayers: 4,
				PlayingTime: 60, MinPlayTime: 45, MaxPlayTime: 75, MinAge: 14, Mechanics: []string{"Auction"},
				Categories: []string{"Economic"}, Expansions: []string{"Extra"},
				Stats:    domain.GameStats{UsersRated: 100, Average: 8, BayesAverage: 7.9, StdDev: 1.2, Median: 8, Owned: 50},
				Subranks: []domain.Subrank{{Name: "strategic", Value: 3}},
			},
			want: &catalogpb.Game{
				Id: 7, Type: "boardgame", Name: "Brass", Description: "d", YearPublished: proto.Int32(2018),
				MinPlayers: proto.Int32(2), MaxPlayers: proto.Int32(4), PlayingTime: proto.Int32(60),
				MinPlayTime: proto.Int32(45), MaxPlayTime: proto.Int32(75), MinAge: proto.Int32(14),
				Mechanics: []string{"Auction"}, Categories: []string{"Economic"}, Expansions: []string{"Extra"},
				Stats:    &catalogpb.Stats{UsersRated: 100, Average: 8, BayesAverage: 7.9, StdDev: 1.2, Median: 8, Owned: 50},
				Subranks: []*catalogpb.Subrank{{Name: "strategic", Value: 3}},
			},
		},
		{
			name: "unknown numbers are left unset",
			game: domain.Game{ID: 8, Name: "Mystery"},
			want: &catalogpb.Game{Id: 8, Name: "Mystery", Stats: &catalogpb.Stats{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toProtoGame(tt.game); !proto.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestToDomainRecommendationRequest(t *testing.T) {
	tests := []struct {
		name    string
		request *pb.GetRecommendationRequest
		want    *domain.RecommendationRequest
	}{
		{
			name:    "no criteria",
			request: &pb.GetRecommendationRequest{UserId: 3},
			want:    &domain.RecommendationRequest{UserID: 3},
		},
		{
			name: "every criterion",
			request: &pb.GetRecommendationRequest{UserId: 3, Criteria: &pb.Criteria{
				PlayersCount: proto.Int32(4), PlayingTimeMax: proto.Int32(60), MinAge: proto.Int32(10),
				MinBayesAverage: proto.Float64(0), Mechanics: []string{"Cooperative"}, Categories: []string{"Party"},
			}},
			want: &domain.RecommendationRequest{
				UserID: 3, PlayersCount: proto.Int32(4), PlayingTimeMax: proto.Int32(60), MinAge: proto.Int32(10),
				MinBayesAverage: proto.Float64(0), Mechanics: []string{"Cooperative"}, Categories: []string{"Party"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toDomainRecommendationRequest(tt.request); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
