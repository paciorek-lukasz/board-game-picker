package usersclient

import (
	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

func toProtoSection(section domain.ShelfSection) pb.ShelfSection {
	switch section {
	case domain.ShelfSectionOwned:
		return pb.ShelfSection_SHELF_SECTION_OWNED
	case domain.ShelfSectionWishlist:
		return pb.ShelfSection_SHELF_SECTION_WISHLIST
	default:
		return pb.ShelfSection_SHELF_SECTION_UNSPECIFIED
	}
}

func toDomainSection(section pb.ShelfSection) domain.ShelfSection {
	switch section {
	case pb.ShelfSection_SHELF_SECTION_OWNED:
		return domain.ShelfSectionOwned
	case pb.ShelfSection_SHELF_SECTION_WISHLIST:
		return domain.ShelfSectionWishlist
	default:
		return domain.ShelfSectionAll
	}
}

func toDomainItems(protoItems []*pb.ShelfItem) []domain.ShelfItem {
	items := make([]domain.ShelfItem, 0, len(protoItems))
	for _, protoItem := range protoItems {
		items = append(items, domain.ShelfItem{
			GameID:  protoItem.GetGameId(),
			Section: toDomainSection(protoItem.GetSection()),
			Rating:  protoItem.GetRating(), // 0 when the user did not rate the game
		})
	}
	return items
}
