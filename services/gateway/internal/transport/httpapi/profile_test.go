package httpapi_test

import (
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// sendAsUser sends a request with the access token of a user; an empty body sends none.
func sendAsUser(t *testing.T, method, url, accessToken, body string) *http.Response {
	t.Helper()
	var requestBody io.Reader
	if body != "" {
		requestBody = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, requestBody)
	if err != nil {
		t.Fatal(err)
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func userNamed(id int64, username string) *userspb.User {
	return &userspb.User{
		Id: id, Username: username, DisplayName: "Display " + username, Bio: "", Country: "Poland",
		JoinedAt: "2026-01-02T03:04:05Z", IsActive: true,
	}
}

func jsonKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestOwnProfileIsReadForTheUserOfTheToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	var askedAbout int64
	users := &fakeUsers{OnGetUser: func(request *userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		askedAbout = request.GetId()
		return &userspb.GetUserResponse{User: userNamed(7, "demo.casual")}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me", issuer.sign(t, validClaims("7", "admin")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if askedAbout != 7 {
		t.Errorf("users was asked about user %d, want 7 (the user of the token)", askedAbout)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	wantKeys := []string{"bio", "country", "display_name", "id", "is_active", "joined_at", "role", "username"}
	if !reflect.DeepEqual(jsonKeys(got), wantKeys) {
		t.Errorf("fields = %v, want %v (an empty bio is still there)", jsonKeys(got), wantKeys)
	}
	if got["id"] != float64(7) || got["username"] != "demo.casual" || got["role"] != "admin" || got["is_active"] != true {
		t.Errorf("body = %v, want user 7 with the role of the token", got)
	}
}

func TestOwnProfileOfAnArchivedAccountIsStillShown(t *testing.T) {
	issuer := newTokenIssuer(t)
	archived := userNamed(7, "demo.casual")
	archived.IsActive = false
	users := &fakeUsers{OnGetUser: func(*userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		return &userspb.GetUserResponse{User: archived}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	var got map[string]any
	decodeJSONBody(t, sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me", issuer.sign(t, validClaims("7", "user")), ""), &got)

	if got["is_active"] != false {
		t.Errorf("is_active = %v, want false", got["is_active"])
	}
}

func TestRoutesOfASignedInUserNeedAToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/v1/me", ""},
		{http.MethodPatch, "/v1/me", `{"bio":"x"}`},
		{http.MethodGet, "/v1/users/alice", ""},
	}

	for _, route := range routes {
		response := sendAsUser(t, route.method, gateway.URL+route.path, "", route.body)

		if response.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: status = %d, want 401", route.method, route.path, response.StatusCode)
		}
	}
	if users.Calls.Load() != 0 {
		t.Error("users was asked on behalf of a caller without a token")
	}
}

func TestOwnProfileIsChangedOnlyWhereTheRequestSaysSo(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *userspb.UpdateUserRequest
	users := &fakeUsers{OnUpdateUser: func(request *userspb.UpdateUserRequest) (*userspb.UpdateUserResponse, error) {
		received = request
		updated := userNamed(7, "demo.casual")
		updated.Country = "Germany"
		return &userspb.UpdateUserResponse{User: updated}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodPatch, gateway.URL+"/v1/me", issuer.sign(t, validClaims("7", "user")),
		`{"bio":"","country":"Germany"}`)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &userspb.UpdateUserRequest{
		Selector: &userspb.UpdateUserRequest_Id{Id: 7}, Bio: proto.String(""), Country: proto.String("Germany"),
	}
	if !proto.Equal(received, want) {
		t.Errorf("users got %v, want %v (an empty text clears, a missing field stays)", received, want)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["country"] != "Germany" || got["id"] != float64(7) {
		t.Errorf("body = %v, want the updated profile", got)
	}
}

func TestOwnProfileChangeThatIsNotAllowedIsRejectedWithoutAskingUsers(t *testing.T) {
	testCases := []struct {
		name      string
		body      string
		wantField string
	}{
		{"nothing to change", `{}`, ""},
		{"archiving oneself", `{"is_active":false}`, "is_active"},
		{"changing the username", `{"username":"someone.else"}`, "username"},
		{"changing the role", `{"role":"admin"}`, "role"},
		{"text of the wrong type", `{"bio":5}`, "bio"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			response := sendAsUser(t, http.MethodPatch, gateway.URL+"/v1/me", issuer.sign(t, validClaims("7", "user")), testCase.body)

			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
			if testCase.wantField != "" {
				problem := readProblem(t, response)
				if len(problem.Errors) != 1 || problem.Errors[0].Field != testCase.wantField {
					t.Errorf("errors = %+v, want one error about %s", problem.Errors, testCase.wantField)
				}
			}
			if users.Calls.Load() != 0 {
				t.Error("users was asked with a change that is not allowed")
			}
		})
	}
}

func TestPublicProfileShowsOnlyWhatOthersMaySee(t *testing.T) {
	issuer := newTokenIssuer(t)
	var askedAbout string
	users := &fakeUsers{OnGetUser: func(request *userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		askedAbout = request.GetUsername()
		return &userspb.GetUserResponse{User: userNamed(9, "alice")}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/users/alice", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if askedAbout != "alice" {
		t.Errorf("users was asked about %q, want alice", askedAbout)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	wantKeys := []string{"bio", "country", "display_name", "joined_at", "username"}
	if !reflect.DeepEqual(jsonKeys(got), wantKeys) {
		t.Errorf("fields = %v, want %v", jsonKeys(got), wantKeys)
	}
}

func TestPublicProfileOfAnArchivedAccountIsNotFound(t *testing.T) {
	issuer := newTokenIssuer(t)
	archived := userNamed(9, "alice")
	archived.IsActive = false
	users := &fakeUsers{OnGetUser: func(*userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		return &userspb.GetUserResponse{User: archived}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/users/alice", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.StatusCode)
	}
}

func TestPublicProfileOfAnUnknownUserIsNotFound(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{OnGetUser: func(*userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		return nil, status.Error(codes.NotFound, "user not found")
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/users/nobody", issuer.sign(t, validClaims("7", "user")), "")

	if response.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.StatusCode)
	}
}

func TestNoAnswerMayBeStoredByACache(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{OnGetUser: func(*userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
		return &userspb.GetUserResponse{User: userNamed(7, "demo.casual")}, nil
	}}
	fake := &fakeAuth{OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
		return &authpb.LoginResponse{UserId: 7, Tokens: tokensOfTheFakeAuth()}, nil
	}}
	gateway := startGateway(t, httpapi.Options{
		AccessTokenPublicKey: issuer.PublicKey, SecureCookie: true,
		Users: connectToFakeUsers(t, users, quickUpstreamSettings()),
		Auth:  connectToFakeAuth(t, fake, quickUpstreamSettings()),
	})
	token := issuer.sign(t, validClaims("7", "user"))

	answers := map[string]*http.Response{
		"own profile":  sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me", token, ""),
		"login":        postJSON(t, gateway.URL+"/v1/auth/login", `{"username":"a","password":"b"}`),
		"unauthorized": sendAsUser(t, http.MethodGet, gateway.URL+"/v1/me", "", ""),
		"not found":    sendAsUser(t, http.MethodGet, gateway.URL+"/v1/nothing", token, ""),
	}

	for name, response := range answers {
		if got := response.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", name, got)
		}
	}
}

func TestTextThatIsNotValidUTF8IsRejectedAndNotRepairedInSilence(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodPatch, gateway.URL+"/v1/me", issuer.sign(t, validClaims("7", "user")), "{\"bio\":\"bad \xff byte\"}")

	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.StatusCode)
	}
	if users.Calls.Load() != 0 {
		t.Error("users was asked with text that is not valid UTF-8")
	}
}

func TestGameIDThatIsNotWrittenPlainlyIsRejected(t *testing.T) {
	issuer := newTokenIssuer(t)
	users := &fakeUsers{}
	catalog := &fakeCatalog{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Catalog: catalog})
	token := issuer.sign(t, validClaims("7", "user"))

	for _, path := range []string{"/v1/me/shelf/+5", "/v1/me/shelf/0005", "/v1/games/+5", "/v1/games/007"} {
		method := http.MethodDelete
		if strings.HasPrefix(path, "/v1/games") {
			method = http.MethodGet
		}
		if status := sendAsUser(t, method, gateway.URL+path, token, "").StatusCode; status != http.StatusBadRequest {
			t.Errorf("%s %s: status = %d, want 400", method, path, status)
		}
	}
	if users.Calls.Load() != 0 || catalog.Calls.Load() != 0 {
		t.Error("a service was asked about an id that is not written plainly")
	}
}
