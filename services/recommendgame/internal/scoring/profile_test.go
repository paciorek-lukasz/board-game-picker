package scoring

import (
	"cmp"
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// The reference below is the first implementation of this ranking: it compares games through
// maps of features and sorts all of the candidates. It is slow, but easy to check by reading,
// so the profile version has to give the same answer on any data.

type referenceFeature struct {
	isCategory bool
	name       string
}

type referenceSimilarity struct{ common, all int }

func (first referenceSimilarity) compare(second referenceSimilarity) int {
	return cmp.Compare(first.common*second.all, second.common*first.all)
}

func referenceFeaturesOf(game domain.Game) map[referenceFeature]bool {
	features := make(map[referenceFeature]bool)
	for _, mechanic := range game.Mechanics {
		features[referenceFeature{name: mechanic}] = true
	}
	for _, category := range game.Categories {
		features[referenceFeature{isCategory: true, name: category}] = true
	}
	return features
}

func referenceRankByClosest(liked, candidates []domain.Game, limit int) []int64 {
	isLiked := make(map[int64]bool)
	var likedFeatures []map[referenceFeature]bool
	for _, game := range liked {
		isLiked[game.ID] = true
		likedFeatures = append(likedFeatures, referenceFeaturesOf(game))
	}
	type compared struct {
		game       domain.Game
		similarity referenceSimilarity
	}
	var similar []compared
	for _, candidate := range candidates {
		if isLiked[candidate.ID] {
			continue
		}
		features := referenceFeaturesOf(candidate)
		closest := referenceSimilarity{common: 0, all: 1}
		for _, other := range likedFeatures {
			common := 0
			for oneFeature := range features {
				if other[oneFeature] {
					common++
				}
			}
			if common == 0 {
				continue
			}
			if shared := (referenceSimilarity{common: common, all: len(features) + len(other) - common}); shared.compare(closest) > 0 {
				closest = shared
			}
		}
		if closest.common > 0 {
			similar = append(similar, compared{game: candidate, similarity: closest})
		}
	}
	slices.SortFunc(similar, func(first, second compared) int {
		return cmp.Or(
			second.similarity.compare(first.similarity),
			cmp.Compare(second.game.Stats.BayesAverage, first.game.Stats.BayesAverage),
			cmp.Compare(first.game.ID, second.game.ID),
		)
	})
	similar = similar[:min(len(similar), limit)]
	ids := make([]int64, 0, len(similar))
	for _, one := range similar {
		ids = append(ids, one.game.ID)
	}
	return ids
}

// randomGames makes games with a few of many mechanics and categories, so that many pairs
// share something and many tie in similarity and in rating.
func randomGames(random *rand.Rand, firstID int64, count int, mechanicNames, categoryNames int) []domain.Game {
	games := make([]domain.Game, count)
	for position := range games {
		game := domain.Game{
			ID:    firstID + int64(position),
			Stats: domain.GameStats{BayesAverage: float64(random.Intn(6)) + 5}, // few values: ties
		}
		for range random.Intn(5) {
			game.Mechanics = append(game.Mechanics, fmt.Sprintf("mechanic-%d", random.Intn(mechanicNames)))
		}
		for range random.Intn(4) {
			game.Categories = append(game.Categories, fmt.Sprintf("category-%d", random.Intn(categoryNames)))
		}
		games[position] = game
	}
	return games
}

func closestWithoutConditions(liked, candidates []Profile, limit int) []Profile {
	return RankClosest(Query{Liked: liked, Candidates: candidates, Limit: limit})
}

func profileIDs(profiles []Profile) []int64 {
	ids := make([]int64, 0, len(profiles))
	for _, profile := range profiles {
		ids = append(ids, profile.GameID)
	}
	return ids
}

func profilesOf(dictionary *FeatureDictionary, games []domain.Game) []Profile {
	profiles := make([]Profile, 0, len(games))
	for _, game := range games {
		profiles = append(profiles, dictionary.ProfileOf(game))
	}
	return profiles
}

func TestRankClosestMatchesTheReference(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		random := rand.New(rand.NewSource(seed))
		candidates := randomGames(random, 1, 300, 12, 6)
		// liked games are taken from the candidates (they must be left out of the answer) and
		// from outside them
		liked := append(randomGames(random, 1000, 4, 12, 6), candidates[:3]...)

		dictionary := NewFeatureDictionary(candidates)
		got := profileIDs(closestWithoutConditions(profilesOf(dictionary, liked), profilesOf(dictionary, candidates), 10))
		want := referenceRankByClosest(liked, candidates, 10)

		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: got %v, want %v", seed, got, want)
		}
	}
}

// A liked game may have a feature that no candidate has. It still counts in the size of the
// liked game, which lowers its similarity to everything.
func TestRankClosestCountsFeaturesTheDictionaryDoesNotKnow(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		random := rand.New(rand.NewSource(seed))
		candidates := randomGames(random, 1, 200, 8, 4)
		liked := randomGames(random, 1000, 5, 14, 8) // names up to 13 and 7: some are not in the candidates

		dictionary := NewFeatureDictionary(candidates)
		got := profileIDs(closestWithoutConditions(profilesOf(dictionary, liked), profilesOf(dictionary, candidates), 10))
		want := referenceRankByClosest(liked, candidates, 10)

		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: got %v, want %v", seed, got, want)
		}
	}
}

func TestRankClosestKeepsAtMostLimitGames(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	candidates := randomGames(random, 1, 100, 3, 2)
	liked := []domain.Game{{ID: 5000, Mechanics: []string{"mechanic-0"}, Categories: []string{"category-0"}}}
	dictionary := NewFeatureDictionary(candidates)

	for _, limit := range []int{0, 1, 3, 10, 500} {
		got := closestWithoutConditions(profilesOf(dictionary, liked), profilesOf(dictionary, candidates), limit)
		want := referenceRankByClosest(liked, candidates, limit)
		if !slices.Equal(profileIDs(got), want) {
			t.Errorf("limit %d: got %v, want %v", limit, profileIDs(got), want)
		}
	}
}

func TestRankClosestLeavesOutGamesWithNothingInCommon(t *testing.T) {
	liked := []domain.Game{{ID: 1, Mechanics: []string{"dice"}}}
	candidates := []domain.Game{{ID: 2, Mechanics: []string{"cards"}}}
	dictionary := NewFeatureDictionary(candidates)

	got := closestWithoutConditions(profilesOf(dictionary, liked), profilesOf(dictionary, candidates), 10)

	if len(got) != 0 {
		t.Errorf("got %v, want no games", profileIDs(got))
	}
}

// A mechanic and a category of the same name are two different features.
func TestRankClosestKeepsAMechanicAndACategoryApart(t *testing.T) {
	liked := []domain.Game{{ID: 1, Mechanics: []string{"war"}}}
	candidates := []domain.Game{{ID: 2, Categories: []string{"war"}}}
	dictionary := NewFeatureDictionary(append(candidates, liked...))

	got := closestWithoutConditions(profilesOf(dictionary, liked), profilesOf(dictionary, candidates), 10)

	if len(got) != 0 {
		t.Errorf("got %v, want no games", profileIDs(got))
	}
}

// 9000 candidates and 22 liked games: the worst case seen in the sample data (user 13).
func BenchmarkRankClosest(b *testing.B) {
	random := rand.New(rand.NewSource(1))
	candidates := randomGames(random, 1, 9000, 180, 80)
	liked := randomGames(random, 100000, 22, 180, 80)
	dictionary := NewFeatureDictionary(candidates)
	candidateProfiles := profilesOf(dictionary, candidates)
	likedProfiles := profilesOf(dictionary, liked)

	b.ReportAllocs()
	for b.Loop() {
		closestWithoutConditions(likedProfiles, candidateProfiles, 10)
	}
}

// referenceInCategories is the old way: the catalog filtered the candidates to the games that
// share a category with one of the liked games, and the games on the shelf were removed before
// ranking.
func referenceInCategories(liked, candidates []domain.Game, excluded map[int64]bool, limit int) []int64 {
	likedCategories := map[string]bool{}
	for _, game := range liked {
		for _, category := range game.Categories {
			likedCategories[category] = true
		}
	}
	var kept []domain.Game
	for _, candidate := range candidates {
		if excluded[candidate.ID] {
			continue
		}
		if slices.ContainsFunc(candidate.Categories, func(category string) bool { return likedCategories[category] }) {
			kept = append(kept, candidate)
		}
	}
	return referenceRankByClosest(liked, kept, limit)
}

func TestRankClosestKeepsToGamesSharingACategoryAndLeavesOutExcludedGames(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		random := rand.New(rand.NewSource(seed))
		candidates := randomGames(random, 1, 300, 12, 10)
		liked := randomGames(random, 1000, 4, 12, 10)
		excluded := map[int64]bool{}
		for range 30 {
			excluded[int64(1+random.Intn(300))] = true
		}

		dictionary := NewFeatureDictionary(candidates)
		likedProfiles := profilesOf(dictionary, liked)
		got := profileIDs(RankClosest(Query{
			Liked:        likedProfiles,
			Candidates:   dictionary.ProfilesOf(candidates),
			Limit:        10,
			CategoryMask: dictionary.CategoryMaskOf(likedProfiles),
			Excluded:     excluded,
		}))
		want := referenceInCategories(liked, candidates, excluded, 10)

		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: got %v, want %v", seed, got, want)
		}
	}
}

func TestProfilesOfGivesTheSameProfilesAsProfileOf(t *testing.T) {
	random := rand.New(rand.NewSource(3))
	games := randomGames(random, 1, 50, 70, 70) // more than 64 features: several words
	dictionary := NewFeatureDictionary(games)

	got := dictionary.ProfilesOf(games)

	for position, game := range games {
		if want := dictionary.ProfileOf(game); !slices.Equal(got[position].bits, want.bits) || got[position].size != want.size ||
			got[position].GameID != want.GameID || got[position].BayesAverage != want.BayesAverage {
			t.Fatalf("game %d: got %+v, want %+v", game.ID, got[position], want)
		}
	}
}
