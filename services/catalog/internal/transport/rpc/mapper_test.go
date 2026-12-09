package rpc

import (
	"reflect"
	"testing"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
)

func TestMapProtoGetGamesRequestToDomain_Ids(t *testing.T) {
	tests := []struct {
		name string
		ids  []int64
		want []int64
	}{
		{name: "no ids", ids: nil, want: nil},
		{name: "one id", ids: []int64{7}, want: []int64{7}},
		{name: "many ids keep their order", ids: []int64{30, 5, 12}, want: []int64{30, 5, 12}},
		{name: "repeated ids are passed on unchanged", ids: []int64{5, 5, 5}, want: []int64{5, 5, 5}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapProtoGetGamesRequestToDomain(&pb.GetGamesRequest{Ids: tt.ids})

			if !reflect.DeepEqual(got.IDs, tt.want) {
				t.Fatalf("IDs = %v, want %v", got.IDs, tt.want)
			}
		})
	}
}
