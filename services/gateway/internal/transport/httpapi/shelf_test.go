package httpapi_test

import (
	"net/http"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
)

func TestShelfShowsEachItemWithTheDataOfItsGame(t *testing.T) {
	issuer := newTokenIssuer(t)
	var shelfRequest *userspb.GetShelfRequest
	var catalogRequest *catalogpb.GetGamesRequest
	users := &fakeUsers{OnGetShelf: func(request *userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
		shelfRequest = request
		return &userspb.GetShelfResponse{Total: 12, Items: []*userspb.ShelfItem{
			{GameId: 5, Section: userspb.ShelfSection_SHELF_SECTION_OWNED, Rating: proto.Int32(9), Notes: proto.String("great"), AddedAt: "2026-02-01T10:00:00Z"},
			{GameId: 8, Section: userspb.ShelfSection_SHELF_SECTION_WISHLIST, AddedAt: "2026-01-01T10:00:00Z"},
			{GameId: 9, Section: userspb.ShelfSection_SHELF_SECTION_OWNED, AddedAt: "2025-12-01T10:00:00Z"},
		}}, nil
	}}
	catalog := &fakeCatalog{OnGetGames: func(request *catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error) {
		catalogRequest = request
		// the catalog skips ids it does not know: game 9 is gone
		return &catalogpb.GetGamesResponse{Total: 2, Games: []*catalogpb.Game{{Id: 8, Name: "Catan"}, {Id: 5, Name: "Azul"}}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: catalog})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf?section=owned&limit=3&offset=6", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	wantShelfRequest := &userspb.GetShelfRequest{
		Selector: &userspb.GetShelfRequest_Id{Id: 7}, Section: userspb.ShelfSection_SHELF_SECTION_OWNED, Limit: 3, Offset: 6,
	}
	if !proto.Equal(shelfRequest, wantShelfRequest) {
		t.Errorf("users got %v, want %v", shelfRequest, wantShelfRequest)
	}
	wantCatalogRequest := &catalogpb.GetGamesRequest{Ids: []int64{5, 8, 9}, Limit: 3}
	if !proto.Equal(catalogRequest, wantCatalogRequest) {
		t.Errorf("catalog got %v, want %v (one request for all the games, a page as big as the ids)", catalogRequest, wantCatalogRequest)
	}

	var got struct {
		Total int64 `json:"total"`
		Items []struct {
			GameID  int64          `json:"game_id"`
			Section string         `json:"section"`
			Rating  *int32         `json:"rating"`
			Notes   *string        `json:"notes"`
			AddedAt string         `json:"added_at"`
			Game    map[string]any `json:"game"`
		} `json:"items"`
	}
	decodeJSONBody(t, response, &got)
	if got.Total != 12 || len(got.Items) != 3 {
		t.Fatalf("body = %+v, want the total 12 and 3 items", got)
	}
	first, second, third := got.Items[0], got.Items[1], got.Items[2]
	if first.GameID != 5 || first.Section != "owned" || *first.Rating != 9 || *first.Notes != "great" ||
		first.AddedAt != "2026-02-01T10:00:00Z" || first.Game["name"] != "Azul" {
		t.Errorf("first item = %+v, want game 5 in owned with its rating, notes and Azul", first)
	}
	if second.Section != "wishlist" || second.Rating != nil || second.Notes != nil || second.Game["name"] != "Catan" {
		t.Errorf("second item = %+v, want a wishlist item without rating and notes, with Catan", second)
	}
	if third.GameID != 9 || third.Game != nil {
		t.Errorf("third item = %+v, want the item kept without a game", third)
	}
}

func TestEmptyShelfIsAnEmptyListAndTheCatalogIsNotAsked(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{OnGetShelf: func(*userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
		return &userspb.GetShelfResponse{}, nil
	}}
	catalog := &fakeCatalog{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: catalog})

	var got map[string]any
	decodeJSONBody(t, sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf", issuer.sign(t, validClaims("7", "user")), ""), &got)

	if want := (map[string]any{"total": float64(0), "items": []any{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if catalog.Calls.Load() != 0 {
		t.Error("the catalog was asked about an empty shelf")
	}
}

func TestShelfUsesAPageOfFiftyUnlessToldOtherwise(t *testing.T) {
	issuer := newTokenIssuer(t)
	var shelfRequest *userspb.GetShelfRequest
	users := &fakeUsers{OnGetShelf: func(request *userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
		shelfRequest = request
		return &userspb.GetShelfResponse{}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: &fakeCatalog{}})

	sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf", issuer.sign(t, validClaims("7", "user")), "")

	if shelfRequest.GetLimit() != 50 || shelfRequest.GetSection() != userspb.ShelfSection_SHELF_SECTION_UNSPECIFIED {
		t.Errorf("users got %v, want a page of 50 of the whole shelf", shelfRequest)
	}
}

func TestShelfQueryThatIsNotValidIsRejectedWithoutAskingAnyone(t *testing.T) {
	for _, query := range []string{"section=borrowed", "limit=0", "limit=101", "limit=x", "offset=-1", "color=red"} {
		t.Run(query, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: &fakeCatalog{}})

			response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf?"+query, issuer.sign(t, validClaims("7", "user")), "")

			if response.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", response.StatusCode)
			}
			if users.Calls.Load() != 0 {
				t.Error("users was asked with an invalid query")
			}
		})
	}
}

func TestShelfIsNotShownWithoutTheGamesWhenTheCatalogIsDown(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{OnGetShelf: func(*userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
		return &userspb.GetShelfResponse{Total: 1, Items: []*userspb.ShelfItem{{GameId: 5, Section: userspb.ShelfSection_SHELF_SECTION_OWNED}}}, nil
	}}
	catalog := &fakeCatalog{OnGetGames: func(*catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: catalog})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", response.StatusCode)
	}
}

func TestGameIsPutOnTheShelfOfTheUserOfTheToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *userspb.AddToShelfRequest
	users := &fakeUsers{OnAddToShelf: func(request *userspb.AddToShelfRequest) (*userspb.AddToShelfResponse, error) {
		received = request
		return &userspb.AddToShelfResponse{Item: &userspb.ShelfItem{
			GameId: 5, Section: userspb.ShelfSection_SHELF_SECTION_WISHLIST, Rating: proto.Int32(8), AddedAt: "2026-03-04T05:06:07Z",
		}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/me/shelf/5", issuer.sign(t, validClaims("7", "user")),
		`{"section":"wishlist","rating":8}`)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &userspb.AddToShelfRequest{
		Selector: &userspb.AddToShelfRequest_Id{Id: 7}, Section: userspb.ShelfSection_SHELF_SECTION_WISHLIST,
		Item: &userspb.ShelfItemRequest{GameId: 5, Rating: proto.Int32(8)},
	}
	if !proto.Equal(received, want) {
		t.Errorf("users got %v, want %v (no notes: they stay as they are)", received, want)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["game_id"] != float64(5) || got["section"] != "wishlist" || got["rating"] != float64(8) || got["added_at"] != "2026-03-04T05:06:07Z" {
		t.Errorf("body = %v, want the item", got)
	}
	if _, hasGame := got["game"]; hasGame {
		t.Error("the answer has the data of the game, which the client has already")
	}
}

func TestShelfWriteThatIsNotValidIsRejectedWithoutAskingUsers(t *testing.T) {
	testCases := []struct {
		name      string
		path      string
		body      string
		wantField string
	}{
		{"no section", "/v1/me/shelf/5", `{"rating":8}`, "section"},
		{"unknown section", "/v1/me/shelf/5", `{"section":"borrowed"}`, "section"},
		{"rating of the wrong type", "/v1/me/shelf/5", `{"section":"owned","rating":"high"}`, "rating"},
		{"unknown field", "/v1/me/shelf/5", `{"section":"owned","game_id":6}`, "game_id"},
		{"bad game id", "/v1/me/shelf/abc", `{"section":"owned"}`, "game_id"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			response := sendAsUser(t, http.MethodPut, gateway.URL+testCase.path, issuer.sign(t, validClaims("7", "user")), testCase.body)

			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
			problem := readProblem(t, response)
			if len(problem.Errors) != 1 || problem.Errors[0].Field != testCase.wantField {
				t.Errorf("errors = %+v, want one error about %s", problem.Errors, testCase.wantField)
			}
			if users.Calls.Load() != 0 {
				t.Error("users was asked with a write that is not valid")
			}
		})
	}
}

func TestRefusalOfUsersToPutAGameOnTheShelfIsPassedOn(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{OnAddToShelf: func(*userspb.AddToShelfRequest) (*userspb.AddToShelfResponse, error) {
		return nil, status.Error(codes.FailedPrecondition, "the user is archived")
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/me/shelf/5", issuer.sign(t, validClaims("7", "user")), `{"section":"owned"}`)

	if response.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409", response.StatusCode)
	}
}

func TestGameIsTakenOffTheShelf(t *testing.T) {
	testCases := []struct {
		name       string
		removed    bool
		wantStatus int
	}{
		{"the game was on the shelf", true, http.StatusNoContent},
		{"the game was not on the shelf", false, http.StatusNotFound},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			var received *userspb.RemoveFromShelfRequest
			users := &fakeUsers{OnRemoveFromShelf: func(request *userspb.RemoveFromShelfRequest) (*userspb.RemoveFromShelfResponse, error) {
				received = request
				return &userspb.RemoveFromShelfResponse{Removed: testCase.removed}, nil
			}}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			response := sendAsUser(t, http.MethodDelete, gateway.URL+"/v1/me/shelf/5", issuer.sign(t, validClaims("7", "user")), "")

			if response.StatusCode != testCase.wantStatus {
				t.Errorf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			want := &userspb.RemoveFromShelfRequest{Selector: &userspb.RemoveFromShelfRequest_Id{Id: 7}, GameId: 5}
			if !proto.Equal(received, want) {
				t.Errorf("users got %v, want %v", received, want)
			}
		})
	}
}

func TestShelfRoutesNeedAToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: &fakeCatalog{}})

	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/me/shelf", ""},
		{http.MethodPut, "/v1/me/shelf/5", `{"section":"owned"}`},
		{http.MethodDelete, "/v1/me/shelf/5", ""},
	} {
		if status := sendAsUser(t, route.method, gateway.URL+route.path, "", route.body).StatusCode; status != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: status = %d, want 401", route.method, route.path, status)
		}
	}
	if users.Calls.Load() != 0 {
		t.Error("users was asked on behalf of a caller without a token")
	}
}

func TestMistakeOfTheCatalogWhileReadingTheShelfIsNotBlamedOnTheClient(t *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.NotFound, codes.FailedPrecondition} {
		t.Run(code.String(), func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{OnGetShelf: func(*userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
				return &userspb.GetShelfResponse{Total: 1, Items: []*userspb.ShelfItem{{GameId: 5, Section: userspb.ShelfSection_SHELF_SECTION_OWNED}}}, nil
			}}
			catalog := &fakeCatalog{OnGetGames: func(*catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error) {
				return nil, status.Error(code, "ids: too many values")
			}}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: catalog})

			response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/shelf", issuer.sign(t, validClaims("7", "user")), "")

			if response.StatusCode != http.StatusBadGateway {
				t.Errorf("status = %d, want 502 (the client asked for nothing wrong)", response.StatusCode)
			}
			if detail := readProblem(t, response).Detail; detail != "" {
				t.Errorf("detail = %q, want none", detail)
			}
		})
	}
}
