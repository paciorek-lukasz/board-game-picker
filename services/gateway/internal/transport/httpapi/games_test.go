package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

func decodeJSONBody(t *testing.T, response *http.Response, target any) {
	t.Helper()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("decode body: %v", err)
	}
}

func TestGameAttributesAreReadFromTheCatalog(t *testing.T) {
	catalog := &fakeCatalog{OnGetGameAttributes: func() (*catalogpb.GetGameAttributesResponse, error) {
		return &catalogpb.GetGameAttributesResponse{
			Categories: []string{"Economic", "Fantasy"}, Mechanics: []string{"Dice Rolling"},
		}, nil
	}}
	gateway := startGateway(t, httpapi.Options{
		Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
	})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/game-attributes")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var got map[string][]string
	decodeJSONBody(t, response, &got)
	want := map[string][]string{"categories": {"Economic", "Fantasy"}, "mechanics": {"Dice Rolling"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

// problemWithFields is an RFC 9457 answer with the fields it complains about.
type problemWithFields struct {
	Status int    `json:"status"`
	Detail string `json:"detail"`
	Reason string `json:"reason"`
	Errors []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"errors"`
}

func readProblem(t *testing.T, response *http.Response) problemWithFields {
	t.Helper()
	var problem problemWithFields
	decodeJSONBody(t, response, &problem)
	return problem
}

func TestGameIsReadFromTheCatalogByItsID(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(request *catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		year := int32(2016)
		return &catalogpb.GetGameResponse{Game: &catalogpb.Game{
			Id: request.GetId(), Name: "Terraforming Mars", YearPublished: &year,
			Mechanics: []string{"Hand Management"}, Stats: &catalogpb.Stats{UsersRated: 120000, BayesAverage: 8.1},
		}}, nil
	}}
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/167791")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["id"] != float64(167791) || got["name"] != "Terraforming Mars" || got["year_published"] != float64(2016) {
		t.Errorf("body = %v, want id, name and year_published of the game as numbers and text", got)
	}
	stats, _ := got["stats"].(map[string]any)
	if stats["users_rated"] != float64(120000) {
		t.Errorf("stats = %v, want users_rated as a number", stats)
	}
}

func TestGameWithAnInvalidIDIsRejectedWithoutAskingTheCatalog(t *testing.T) {
	for _, invalidID := range []string{"abc", "0", "-3", "1.5", "99999999999999999999"} {
		t.Run(invalidID, func(t *testing.T) {
			catalog := &fakeCatalog{}
			gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

			response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/"+invalidID)

			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
			problem := readProblem(t, response)
			if len(problem.Errors) != 1 || problem.Errors[0].Field != "id" {
				t.Errorf("errors = %+v, want one error about the field id", problem.Errors)
			}
			if catalog.Calls.Load() != 0 {
				t.Error("the catalog was asked about an invalid id")
			}
		})
	}
}

// startGatewayRecordingGetGames serves a gateway whose catalog answers GetGames with the given
// response and keeps the request it got.
func startGatewayRecordingGetGames(t *testing.T, response *catalogpb.GetGamesResponse) (*httptest.Server, *fakeCatalog, func() *catalogpb.GetGamesRequest) {
	t.Helper()
	var received atomic.Pointer[catalogpb.GetGamesRequest]
	catalog := &fakeCatalog{OnGetGames: func(request *catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error) {
		received.Store(request)
		return response, nil
	}}
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})
	return gateway, catalog, received.Load
}

func TestGamesAreFilteredAndSortedByTheQueryOfTheRequest(t *testing.T) {
	gateway, _, receivedRequest := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})
	query := "name_contains=mars&min_players=2&max_players=4&playing_time_max=90&min_age=10" +
		"&mechanics=Hand+Management&mechanics=Dice+Rolling&categories=Economic&min_bayes_average=7.5" +
		"&sort_by=bayes_average&sort_order=desc&limit=20&offset=40"

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?"+query)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &catalogpb.GetGamesRequest{
		NameContains: "mars", MinPlayers: proto.Int32(2), MaxPlayers: proto.Int32(4), PlayingTimeMax: proto.Int32(90),
		MinAge: proto.Int32(10), Mechanics: []string{"Hand Management", "Dice Rolling"}, Categories: []string{"Economic"},
		MinBayesAverage: proto.Float64(7.5), SortBy: catalogpb.SortBy_SORT_BY_BAYES_AVERAGE,
		SortOrder: catalogpb.SortOrder_SORT_ORDER_DESC, Limit: 20, Offset: 40,
	}
	if got := receivedRequest(); !proto.Equal(got, want) {
		t.Errorf("request of the catalog = %v, want %v", got, want)
	}
}

func TestGamesWithoutAQueryAskTheCatalogForItsDefaults(t *testing.T) {
	gateway, _, receivedRequest := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	sendRequest(t, http.MethodGet, gateway.URL+"/v1/games")

	if got := receivedRequest(); !proto.Equal(got, &catalogpb.GetGamesRequest{}) {
		t.Errorf("request of the catalog = %v, want an empty one", got)
	}
}

func TestGamesAnswerWithTheTotalAndTheList(t *testing.T) {
	gateway, _, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{
		Total: 130, Games: []*catalogpb.Game{{Id: 5, Name: "Azul"}, {Id: 9, Name: "Catan"}},
	})

	var got struct {
		Total int64 `json:"total"`
		Games []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"games"`
	}
	decodeJSONBody(t, sendRequest(t, http.MethodGet, gateway.URL+"/v1/games"), &got)

	if got.Total != 130 || len(got.Games) != 2 || got.Games[0].ID != 5 || got.Games[1].Name != "Catan" {
		t.Errorf("body = %+v, want total 130 and the games Azul and Catan", got)
	}
}

func TestNoGamesAreAnsweredWithAnEmptyListAndNotWithNothing(t *testing.T) {
	gateway, _, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	var got map[string]any
	decodeJSONBody(t, sendRequest(t, http.MethodGet, gateway.URL+"/v1/games"), &got)

	if want := (map[string]any{"total": float64(0), "games": []any{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestInvalidQueryIsRejectedWithEveryWrongFieldAndWithoutAskingTheCatalog(t *testing.T) {
	gateway, catalog, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})
	query := "min_players=abc&max_players=1.5&playing_time_max=&min_bayes_average=high&sort_by=color&sort_order=up" +
		"&limit=many&offset=99999999999&min_player=2"

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?"+query)

	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
	var wrongFields []string
	for _, fieldError := range readProblem(t, response).Errors {
		wrongFields = append(wrongFields, fieldError.Field)
	}
	want := []string{"min_players", "max_players", "playing_time_max", "min_bayes_average", "sort_by", "sort_order",
		"limit", "offset", "min_player"}
	if !reflect.DeepEqual(wrongFields, want) {
		t.Errorf("wrong fields = %v, want %v", wrongFields, want)
	}
	if catalog.Calls.Load() != 0 {
		t.Error("the catalog was asked with an invalid query")
	}
}

func TestSimilarGamesAreReadFromRecommendGame(t *testing.T) {
	var askedAboutGame atomic.Int64
	recommendGame := &fakeRecommendGame{OnGetSimilarGames: func(request *recommendpb.SimilarGamesRequest) (*recommendpb.SimilarGamesResponse, error) {
		askedAboutGame.Store(request.GetGameId())
		return &recommendpb.SimilarGamesResponse{Games: []*catalogpb.Game{{Id: 7, Name: "Everdell"}}}, nil
	}}
	gateway := startGateway(t, httpapi.Options{
		RecommendGame: connectToFakeRecommendGame(t, recommendGame, quickUpstreamSettings()),
	})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/167791/similar")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var got struct {
		Games []struct {
			Name string `json:"name"`
		} `json:"games"`
	}
	decodeJSONBody(t, response, &got)
	if len(got.Games) != 1 || got.Games[0].Name != "Everdell" {
		t.Errorf("body = %+v, want the game Everdell", got)
	}
	if askedAboutGame.Load() != 167791 {
		t.Errorf("recommendgame was asked about game %d, want 167791", askedAboutGame.Load())
	}
}

func TestSimilarGamesOfAnInvalidIDAreRejectedWithoutAskingRecommendGame(t *testing.T) {
	recommendGame := &fakeRecommendGame{}
	gateway := startGateway(t, httpapi.Options{
		RecommendGame: connectToFakeRecommendGame(t, recommendGame, quickUpstreamSettings()),
	})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/abc/similar")

	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.StatusCode)
	}
	if recommendGame.Calls.Load() != 0 {
		t.Error("recommendgame was asked about an invalid id")
	}
}

func TestSimilarGamesOfAnUnknownGameAreNotFound(t *testing.T) {
	recommendGame := &fakeRecommendGame{OnGetSimilarGames: func(*recommendpb.SimilarGamesRequest) (*recommendpb.SimilarGamesResponse, error) {
		return nil, status.Error(codes.NotFound, "no such game")
	}}
	gateway := startGateway(t, httpapi.Options{
		RecommendGame: connectToFakeRecommendGame(t, recommendGame, quickUpstreamSettings()),
	})

	if got := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/5/similar").StatusCode; got != http.StatusNotFound {
		t.Errorf("status = %d, want 404", got)
	}
}

func TestQueryThatCannotBeReadIsRejected(t *testing.T) {
	gateway, catalog, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?min_players=%zz")

	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.StatusCode)
	}
	if catalog.Calls.Load() != 0 {
		t.Error("the catalog was asked with a query that cannot be read")
	}
}

func TestParameterGivenTwiceIsRejectedWhenItTakesOneValue(t *testing.T) {
	gateway, catalog, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?min_players=1&min_players=2&sort_by=rank&sort_by=name")

	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
	var wrongFields []string
	for _, fieldError := range readProblem(t, response).Errors {
		wrongFields = append(wrongFields, fieldError.Field)
	}
	if want := []string{"min_players", "sort_by"}; !reflect.DeepEqual(wrongFields, want) {
		t.Errorf("wrong fields = %v, want %v", wrongFields, want)
	}
	if catalog.Calls.Load() != 0 {
		t.Error("the catalog was asked with a repeated parameter")
	}
}

func TestNumberOutOfRangeIsNotCalledAMalformedNumber(t *testing.T) {
	gateway, _, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	problem := readProblem(t, sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?limit=99999999999"))

	if len(problem.Errors) != 1 || !strings.Contains(problem.Errors[0].Message, "too big") {
		t.Errorf("errors = %+v, want one that says the number is too big", problem.Errors)
	}
}

func TestEmptyValueOfAListParameterIsRejected(t *testing.T) {
	gateway, catalog, _ := startGatewayRecordingGetGames(t, &catalogpb.GetGamesResponse{})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games?mechanics=&categories=Economic")

	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.StatusCode)
	}
	if catalog.Calls.Load() != 0 {
		t.Error("the catalog was asked with an empty mechanic")
	}
}

func TestEveryGamesEndpointRejectsAParameterItDoesNotKnow(t *testing.T) {
	catalog := &fakeCatalog{}
	recommendGame := &fakeRecommendGame{}
	gateway := startGateway(t, httpapi.Options{
		Catalog:       connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
		RecommendGame: connectToFakeRecommendGame(t, recommendGame, quickUpstreamSettings()),
	})

	for _, path := range []string{"/v1/games/1?foo=1", "/v1/games/1/similar?foo=1", "/v1/game-attributes?foo=1"} {
		response := sendRequest(t, http.MethodGet, gateway.URL+path)

		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s: status = %d, want 400", path, response.StatusCode)
		}
	}
	if catalog.Calls.Load() != 0 || recommendGame.Calls.Load() != 0 {
		t.Error("a service was asked with an unknown parameter")
	}
}

func decodeJSONBytes(t *testing.T, body []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
}

func logValueAsText(value any) string { return fmt.Sprint(value) }
