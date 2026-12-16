package httpapi

import (
	"fmt"
	"math"
	"net/http"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
)

const (
	defaultShelfPageSize = 50
	// maxShelfPageSize keeps an answer small: every item carries the whole game with its description.
	maxShelfPageSize = 100
)

var shelfSectionsByName = map[string]userspb.ShelfSection{
	"owned":    userspb.ShelfSection_SHELF_SECTION_OWNED,
	"wishlist": userspb.ShelfSection_SHELF_SECTION_WISHLIST,
}

func nameOfShelfSection(section userspb.ShelfSection) string {
	for name, known := range shelfSectionsByName {
		if known == section {
			return name
		}
	}
	return ""
}

// shelfHandlers serve the shelf of the user of the access token.
type shelfHandlers struct {
	users   userspb.UsersServiceClient
	catalog catalogpb.CatalogServiceClient
}

// shelfItemAnswer is an item of the shelf as the client sees it. Game is the data of the game; it
// is missing when the catalog no longer knows the game, and in answers to a write, where the
// client has the game already.
type shelfItemAnswer struct {
	GameID  int64           `json:"game_id"`
	Section string          `json:"section"`
	Rating  *int32          `json:"rating,omitempty"`
	Notes   *string         `json:"notes,omitempty"`
	AddedAt string          `json:"added_at"`
	Game    *catalogpb.Game `json:"game,omitempty"`
}

func newShelfItemAnswer(item *userspb.ShelfItem, game *catalogpb.Game) shelfItemAnswer {
	return shelfItemAnswer{
		GameID: item.GetGameId(), Section: nameOfShelfSection(item.GetSection()), Rating: item.Rating,
		Notes: item.Notes, AddedAt: item.GetAddedAt(), Game: game,
	}
}

// listShelf shows one page of the shelf with the data of its games. When the catalog cannot give
// the games, the answer is an error and not a shelf of bare ids.
func (handlers shelfHandlers) listShelf(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	section := enumValue(reader, "section", shelfSectionsByName)
	pageSize := reader.int32OrDefault("limit", defaultShelfPageSize)
	firstItem := reader.int32OrDefault("offset", 0)
	reader.requireRange("limit", pageSize, 1, maxShelfPageSize)
	reader.requireRange("offset", firstItem, 0, math.MaxInt32)
	if rejectedQuery(writer, reader) {
		return
	}

	caller, _ := CallerOf(request.Context())
	shelf, err := handlers.users.GetShelf(request.Context(), &userspb.GetShelfRequest{
		Selector: &userspb.GetShelfRequest_Id{Id: caller.UserID}, Section: section, Limit: pageSize, Offset: firstItem,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}

	gamesByID, err := handlers.lookUpGamesOfItems(request, shelf.GetItems())
	if err != nil {
		writeDependencyProblem(writer, err)
		return
	}
	items := make([]shelfItemAnswer, 0, len(shelf.GetItems()))
	for _, item := range shelf.GetItems() {
		items = append(items, newShelfItemAnswer(item, gamesByID[item.GetGameId()]))
	}
	writeJSON(writer, http.StatusOK, struct {
		Total int64             `json:"total"`
		Items []shelfItemAnswer `json:"items"`
	}{Total: shelf.GetTotal(), Items: items})
}

// lookUpGamesOfItems asks the catalog once for all the games of the items. Games the catalog does
// not know are missing from the result.
func (handlers shelfHandlers) lookUpGamesOfItems(request *http.Request, items []*userspb.ShelfItem) (map[int64]*catalogpb.Game, error) {
	if len(items) == 0 {
		return nil, nil
	}
	gameIDs := make([]int64, 0, len(items))
	for _, item := range items {
		gameIDs = append(gameIDs, item.GetGameId())
	}
	// the page must be as big as the list of ids, or the catalog applies its default size
	page, err := handlers.catalog.GetGames(request.Context(), &catalogpb.GetGamesRequest{Ids: gameIDs, Limit: int32(len(gameIDs))})
	if err != nil {
		return nil, err
	}
	gamesByID := make(map[int64]*catalogpb.Game, len(page.GetGames()))
	for _, game := range page.GetGames() {
		gamesByID[game.GetId()] = game
	}
	return gamesByID, nil
}

// shelfWrite is what a user says about a game on their shelf. A field that is missing keeps what
// is stored; rating 0 and empty notes clear it (the rule of users).
type shelfWrite struct {
	Section *string `json:"section"`
	Rating  *int32  `json:"rating"`
	Notes   *string `json:"notes"`
}

func (handlers shelfHandlers) putGameOnShelf(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	gameID, ok := parseIDFromPath(writer, request, "game_id")
	if !ok {
		return
	}
	var write shelfWrite
	if !decodeJSONBody(writer, request, &write) {
		return
	}
	section, ok := sectionOfWrite(writer, write)
	if !ok {
		return
	}

	caller, _ := CallerOf(request.Context())
	response, err := handlers.users.AddToShelf(request.Context(), &userspb.AddToShelfRequest{
		Selector: &userspb.AddToShelfRequest_Id{Id: caller.UserID}, Section: section,
		Item: &userspb.ShelfItemRequest{GameId: gameID, Rating: write.Rating, Notes: write.Notes},
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, newShelfItemAnswer(response.GetItem(), nil))
}

// sectionOfWrite reads the required section; when it is missing or unknown, it answers 400.
func sectionOfWrite(writer http.ResponseWriter, write shelfWrite) (userspb.ShelfSection, bool) {
	if write.Section == nil {
		writeProblem(writer, invalidFieldsProblem(FieldError{Field: "section", Message: "is required"}))
		return 0, false
	}
	section, known := shelfSectionsByName[*write.Section]
	if !known {
		writeProblem(writer, invalidFieldsProblem(FieldError{
			Field: "section", Message: fmt.Sprintf("must be one of: %s", sortedKeys(shelfSectionsByName)),
		}))
		return 0, false
	}
	return section, true
}

func (handlers shelfHandlers) takeGameOffShelf(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	gameID, ok := parseIDFromPath(writer, request, "game_id")
	if !ok {
		return
	}
	caller, _ := CallerOf(request.Context())
	response, err := handlers.users.RemoveFromShelf(request.Context(), &userspb.RemoveFromShelfRequest{
		Selector: &userspb.RemoveFromShelfRequest_Id{Id: caller.UserID}, GameId: gameID,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	if !response.GetRemoved() {
		writeProblem(writer, newProblem(http.StatusNotFound, "the game is not on the shelf"))
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
