package scoring

import (
	"reflect"
	"slices"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// rankGames compares whole games through their profiles, as the service does.
func rankGames(liked, candidates []domain.Game, limit int) []int64 {
	dictionary := NewFeatureDictionary(slices.Concat(liked, candidates))
	return profileIDs(RankClosest(Query{
		Liked:      dictionary.ProfilesOf(liked),
		Candidates: dictionary.ProfilesOf(candidates),
		Limit:      limit,
	}))
}

func TestRankClosest_OrdersByTheShareOfCommonFeatures(t *testing.T) {
	// the base game has the features A, B and C
	base := ratedGame(1, 7, []string{"A", "B"}, []string{"C"})
	x := ratedGame(2, 6, []string{"A", "B"}, []string{"C"})                // 3 of 3
	y := ratedGame(3, 6, []string{"A", "B"}, nil)                          // 2 of 3
	z := ratedGame(4, 9, []string{"A", "B", "D", "E"}, []string{"F"})      // 2 of 6
	unrelated := ratedGame(5, 9, []string{"D"}, []string{"F"})             // nothing in common
	sameNames := ratedGame(6, 9, []string{"C"}, []string{"A", "B"})        // names match, kinds do not
	betterY := ratedGame(7, 8, []string{"A", "B"}, nil)                    // as similar as y, rated better
	sameAsY := ratedGame(8, 6, []string{"A", "B"}, nil)                    // as similar and rated as y
	halfOfTwice := ratedGame(9, 5, []string{"A", "B", "D"}, []string{"C"}) // 3 of 4

	tests := []struct {
		name       string
		candidates []domain.Game
		limit      int
		want       []int64
	}{
		{name: "the larger the common share, the more similar", candidates: []domain.Game{z, y, x}, limit: 10, want: []int64{2, 3, 4}},
		{name: "shares are compared, not counts", candidates: []domain.Game{y, halfOfTwice}, limit: 10, want: []int64{9, 3}},
		{name: "equally similar by rating, then id", candidates: []domain.Game{sameAsY, y, betterY}, limit: 10, want: []int64{7, 3, 8}},
		{name: "the base game is not similar to itself", candidates: []domain.Game{base, x}, limit: 10, want: []int64{2}},
		{name: "games with nothing in common are left out", candidates: []domain.Game{unrelated, sameNames, y}, limit: 10, want: []int64{3}},
		{name: "cut to the limit", candidates: []domain.Game{z, y, x}, limit: 2, want: []int64{2, 3}},
		{name: "no candidates", candidates: nil, limit: 10, want: []int64{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(tt.candidates)

			got := rankGames([]domain.Game{base}, tt.candidates, tt.limit)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(tt.candidates, before) {
				t.Errorf("the input was changed: %v", idsOf(tt.candidates))
			}
		})
	}
}

func TestRankClosest_TheClosestLikedGameCounts(t *testing.T) {
	economic := ratedGame(1, 7, []string{"A", "B"}, []string{"C"})
	party := ratedGame(2, 7, []string{"X"}, []string{"Y"})

	nearlyEconomic := ratedGame(3, 6, []string{"A", "B"}, nil)              // 2 of 3 with economic
	exactlyParty := ratedGame(4, 5, []string{"X"}, []string{"Y"})           // 2 of 2 with party
	aBitOfBoth := ratedGame(5, 9, []string{"A", "X"}, []string{"C", "Y"})   // 2 of 5, 2 of 5
	unrelated := ratedGame(6, 9, []string{"D"}, []string{"F"})              // nothing in common
	betterNearlyParty := ratedGame(7, 8, []string{"X", "D"}, []string{"Y"}) // 2 of 3 with party

	got := rankGames([]domain.Game{economic, party},
		[]domain.Game{unrelated, aBitOfBoth, nearlyEconomic, economic, exactlyParty, party, betterNearlyParty}, 10)

	// the closest liked game counts, not the sum; liked games and unrelated ones are left out
	if want := []int64{4, 7, 3, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	if got := rankGames([]domain.Game{economic, party}, []domain.Game{nearlyEconomic, exactlyParty}, 1); !reflect.DeepEqual(got, []int64{4}) {
		t.Errorf("limit 1: ids = %v, want [4]", got)
	}
	if got := rankGames(nil, []domain.Game{nearlyEconomic}, 10); len(got) != 0 {
		t.Errorf("nothing liked: ids = %v, want none", got)
	}
}
