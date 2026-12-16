package httpapi_test

import (
	"net/http"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

func TestRecommendationsAreAskedForTheUserOfTheTokenWithTheCriteriaOfTheQuery(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *recommendpb.GetRecommendationRequest
	recommendGame := &fakeRecommendGame{OnGetRecommendation: func(request *recommendpb.GetRecommendationRequest) (*recommendpb.GetRecommendationResponse, error) {
		received = request
		return &recommendpb.GetRecommendationResponse{Games: []*catalogpb.Game{{Id: 3, Name: "Azul"}}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/recommendations?players_count=3&playing_time_max=60&min_age=10"+
		"&min_bayes_average=7&mechanics=Dice+Rolling&categories=Economic&categories=Fantasy", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &recommendpb.GetRecommendationRequest{UserId: 7, Criteria: &recommendpb.Criteria{
		PlayersCount: proto.Int32(3), PlayingTimeMax: proto.Int32(60), MinAge: proto.Int32(10), MinBayesAverage: proto.Float64(7),
		Mechanics: []string{"Dice Rolling"}, Categories: []string{"Economic", "Fantasy"},
	}}
	if !proto.Equal(received, want) {
		t.Errorf("recommendgame got %v, want %v", received, want)
	}
	var got struct {
		Games []struct {
			Name string `json:"name"`
		} `json:"games"`
	}
	decodeJSONBody(t, response, &got)
	if len(got.Games) != 1 || got.Games[0].Name != "Azul" {
		t.Errorf("body = %+v, want the game Azul", got)
	}
}

func TestNoRecommendationsIsAnEmptyList(t *testing.T) {
	issuer := newTokenIssuer(t)
	recommendGame := &fakeRecommendGame{OnGetRecommendation: func(*recommendpb.GetRecommendationRequest) (*recommendpb.GetRecommendationResponse, error) {
		return &recommendpb.GetRecommendationResponse{}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	var got map[string]any
	decodeJSONBody(t, sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/recommendations", issuer.sign(t, validClaims("7", "user")), ""), &got)

	if games, ok := got["games"].([]any); !ok || len(games) != 0 {
		t.Errorf("body = %v, want an empty list of games", got)
	}
}

func TestRecommendationsBasedOnRatingsUseTheMinimumRatingOfTheQuery(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *recommendpb.BasedOnRatingsRequest
	recommendGame := &fakeRecommendGame{OnGetBasedOnRatings: func(request *recommendpb.BasedOnRatingsRequest) (*recommendpb.BasedOnRatingsResponse, error) {
		received = request
		return &recommendpb.BasedOnRatingsResponse{Games: []*catalogpb.Game{{Id: 4, Name: "Everdell"}}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/recommendations/based-on-ratings?min_rating=8", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if want := (&recommendpb.BasedOnRatingsRequest{UserId: 7, MinRating: proto.Int32(8)}); !proto.Equal(received, want) {
		t.Errorf("recommendgame got %v, want %v", received, want)
	}
}

func TestTooFewRatingsAreExplainedWithTheirReason(t *testing.T) {
	issuer := newTokenIssuer(t)
	notEnoughRatings, err := status.New(codes.FailedPrecondition, "fewer than 3 liked games").WithDetails(&errdetails.ErrorInfo{Reason: "NOT_ENOUGH_RATINGS"})
	if err != nil {
		t.Fatal(err)
	}
	recommendGame := &fakeRecommendGame{OnGetBasedOnRatings: func(*recommendpb.BasedOnRatingsRequest) (*recommendpb.BasedOnRatingsResponse, error) {
		return nil, notEnoughRatings.Err()
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/recommendations/based-on-ratings", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409", response.StatusCode)
	}
	if got := readProblem(t, response).Reason; got != "NOT_ENOUGH_RATINGS" {
		t.Errorf("reason = %q, want NOT_ENOUGH_RATINGS", got)
	}
}

func TestGameForTonightIsDrawnFromTheShelfOfTheUserOfTheToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *recommendpb.GetRandomGameForTonightRequest
	recommendGame := &fakeRecommendGame{OnGetRandomGameForTonight: func(request *recommendpb.GetRandomGameForTonightRequest) (*recommendpb.GetRandomGameForTonightResponse, error) {
		received = request
		return &recommendpb.GetRandomGameForTonightResponse{Game: &catalogpb.Game{Id: 6, Name: "Catan"}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me/tonight?players_count=4&playing_time_max=90", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &recommendpb.GetRandomGameForTonightRequest{UserId: 7, PlayersCount: proto.Int32(4), PlayingTimeMax: proto.Int32(90)}
	if !proto.Equal(received, want) {
		t.Errorf("recommendgame got %v, want %v", received, want)
	}
	var got struct {
		Game struct {
			Name string `json:"name"`
		} `json:"game"`
	}
	decodeJSONBody(t, response, &got)
	if got.Game.Name != "Catan" {
		t.Errorf("body = %+v, want the game Catan", got)
	}
}

func TestRecommendationQueryThatIsNotValidIsRejectedWithoutAskingRecommendGame(t *testing.T) {
	for _, path := range []string{
		"/v1/me/recommendations?players_count=many",
		"/v1/me/recommendations?mechanics=",
		"/v1/me/recommendations?user_id=9",
		"/v1/me/recommendations/based-on-ratings?min_rating=x",
		"/v1/me/recommendations/based-on-ratings?min_rating=8&min_rating=9",
		"/v1/me/tonight?players_count=4&mechanics=Dice",
	} {
		t.Run(path, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			recommendGame := &fakeRecommendGame{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

			response := sendAsUser(t, http.MethodGet, gateway.URL+path, issuer.sign(t, validClaims("7", "user")), "")

			if response.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", response.StatusCode)
			}
			if recommendGame.Calls.Load() != 0 {
				t.Error("recommendgame was asked with an invalid query")
			}
		})
	}
}

func TestRecommendationRoutesNeedAToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	recommendGame := &fakeRecommendGame{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{RecommendGame: recommendGame})

	for _, path := range []string{"/v1/me/recommendations", "/v1/me/recommendations/based-on-ratings", "/v1/me/tonight"} {
		if status := sendAsUser(t, http.MethodGet, gateway.URL+path, "", "").StatusCode; status != http.StatusUnauthorized {
			t.Errorf("GET %s without a token: status = %d, want 401", path, status)
		}
	}
	if recommendGame.Calls.Load() != 0 {
		t.Error("recommendgame was asked on behalf of a caller without a token")
	}
}
