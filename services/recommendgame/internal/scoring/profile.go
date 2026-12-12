package scoring

import (
	"cmp"
	"math/bits"
	"slices"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// feature is a mechanic or a category of a game. The kind keeps a mechanic and a category of
// the same name apart.
type feature struct {
	isCategory bool
	name       string
}

// FeatureDictionary gives every mechanic and category a bit number. Games described with the
// same dictionary can be compared with a few bit operations instead of lookups in maps. It is
// not changed after it is built, so goroutines may share it.
type FeatureDictionary struct {
	bitOf        map[feature]int
	categoryMask []uint64 // the bits that are categories
}

// NewFeatureDictionary knows the features of the given games.
func NewFeatureDictionary(games []domain.Game) *FeatureDictionary {
	dictionary := &FeatureDictionary{bitOf: make(map[feature]int)}
	for _, game := range games {
		for _, mechanic := range game.Mechanics {
			dictionary.add(feature{name: mechanic})
		}
		for _, category := range game.Categories {
			dictionary.add(feature{isCategory: true, name: category})
		}
	}
	dictionary.categoryMask = make([]uint64, dictionary.wordCount())
	for oneFeature, bit := range dictionary.bitOf {
		if oneFeature.isCategory {
			dictionary.categoryMask[bit/64] |= 1 << (bit % 64)
		}
	}
	return dictionary
}

// wordCount is the number of 64-bit words a profile needs.
func (dictionary *FeatureDictionary) wordCount() int { return (len(dictionary.bitOf) + 63) / 64 }

func (dictionary *FeatureDictionary) add(oneFeature feature) {
	if _, known := dictionary.bitOf[oneFeature]; !known {
		dictionary.bitOf[oneFeature] = len(dictionary.bitOf)
	}
}

// Profile is all that is needed to compare a game with another: its id and rating (to order
// equally similar games) and its features as bits.
type Profile struct {
	GameID       int64
	BayesAverage float64

	// size is the number of features of the game, also those the dictionary does not know. A
	// feature that no candidate has still makes a liked game less similar to the others.
	size int
	bits []uint64
}

// ProfileOf describes a game with the bits of the dictionary. A feature the dictionary does
// not know has no bit and is only counted.
func (dictionary *FeatureDictionary) ProfileOf(game domain.Game) Profile {
	return dictionary.profileOn(game, make([]uint64, dictionary.wordCount()))
}

// ProfilesOf describes the games like ProfileOf, with all the bits in one block of memory.
func (dictionary *FeatureDictionary) ProfilesOf(games []domain.Game) []Profile {
	words := dictionary.wordCount()
	block := make([]uint64, len(games)*words)
	profiles := make([]Profile, 0, len(games))
	for position, game := range games {
		profiles = append(profiles, dictionary.profileOn(game, block[position*words:(position+1)*words:(position+1)*words]))
	}
	return profiles
}

// profileOn sets the bits of the game in the given empty words.
func (dictionary *FeatureDictionary) profileOn(game domain.Game, words []uint64) Profile {
	profile := Profile{GameID: game.ID, BayesAverage: game.Stats.BayesAverage, bits: words}
	seen := make(map[feature]bool, len(game.Mechanics)+len(game.Categories))
	count := func(oneFeature feature) {
		if seen[oneFeature] {
			return
		}
		seen[oneFeature] = true
		profile.size++
		if bit, known := dictionary.bitOf[oneFeature]; known {
			profile.bits[bit/64] |= 1 << (bit % 64)
		}
	}
	for _, mechanic := range game.Mechanics {
		count(feature{name: mechanic})
	}
	for _, category := range game.Categories {
		count(feature{isCategory: true, name: category})
	}
	return profile
}

// CategoryMaskOf is the set of categories the profiles have, to give to Query.CategoryMask.
func (dictionary *FeatureDictionary) CategoryMaskOf(profiles []Profile) []uint64 {
	mask := make([]uint64, dictionary.wordCount())
	for _, profile := range profiles {
		for word := range mask {
			mask[word] |= profile.bits[word] & dictionary.categoryMask[word]
		}
	}
	return mask
}

// similarity is the Jaccard index of two games, kept as a fraction to compare without rounding.
type similarity struct {
	common int // features both games have
	all    int // features either game has
}

// compare is positive when first is the greater share.
func (first similarity) compare(second similarity) int {
	return cmp.Compare(first.common*second.all, second.common*first.all)
}

type comparedProfile struct {
	profile    Profile
	similarity similarity
}

// better is negative when first goes before second: the greater similarity, then the greater
// bayes average, then the smaller id.
func better(first, second comparedProfile) int {
	return cmp.Or(
		second.similarity.compare(first.similarity),
		cmp.Compare(second.profile.BayesAverage, first.profile.BayesAverage),
		cmp.Compare(first.profile.GameID, second.profile.GameID),
	)
}

// Query says what RankClosest compares. All profiles must come from the same dictionary.
type Query struct {
	Liked      []Profile
	Candidates []Profile
	Limit      int
	// CategoryMask, when set, keeps to the candidates that have at least one of its categories
	// (see FeatureDictionary.CategoryMaskOf). Nil means no condition; an empty set allows nothing.
	CategoryMask []uint64
	// Excluded are games that are never in the answer, besides the liked ones.
	Excluded map[int64]bool
}

// RankClosest returns at most Limit candidates like any of the liked games, most similar
// first: by the share of features a game has in common with the closest liked game (Jaccard
// index), then by bayes average, then by id. Candidates with nothing in common with all of
// them, and the liked games themselves, are left out.
//
// Only the best Limit candidates are kept while the candidates are read, so the memory it
// needs does not depend on their number.
func RankClosest(query Query) []Profile {
	if query.Limit <= 0 {
		return nil
	}
	isLiked := make(map[int64]bool, len(query.Liked))
	for _, profile := range query.Liked {
		isLiked[profile.GameID] = true
	}

	best := make([]comparedProfile, 0, query.Limit+1) // sorted, the best first
	for _, candidate := range query.Candidates {
		if isLiked[candidate.GameID] || query.Excluded[candidate.GameID] {
			continue
		}
		if query.CategoryMask != nil && !sharesBit(candidate.bits, query.CategoryMask) {
			continue
		}
		closest := closestSimilarity(candidate, query.Liked)
		if closest.common == 0 {
			continue
		}
		compared := comparedProfile{profile: candidate, similarity: closest}
		position, _ := slices.BinarySearchFunc(best, compared, better)
		if position >= query.Limit {
			continue
		}
		best = slices.Insert(best, position, compared)
		if len(best) > query.Limit {
			best = best[:query.Limit]
		}
	}

	ranked := make([]Profile, 0, len(best))
	for _, compared := range best {
		ranked = append(ranked, compared.profile)
	}
	return ranked
}

func sharesBit(first, second []uint64) bool {
	for word := range min(len(first), len(second)) {
		if first[word]&second[word] != 0 {
			return true
		}
	}
	return false
}

func closestSimilarity(candidate Profile, liked []Profile) similarity {
	closest := similarity{common: 0, all: 1}
	for _, other := range liked {
		common := 0
		for word := range candidate.bits {
			common += bits.OnesCount64(candidate.bits[word] & other.bits[word])
		}
		if common == 0 {
			continue
		}
		if shared := (similarity{common: common, all: candidate.size + other.size - common}); shared.compare(closest) > 0 {
			closest = shared
		}
	}
	return closest
}
