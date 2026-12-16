package httpapi_test

import (
	"log/slog"
	"net/http"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// adminToken is the access token of the admin with id 1; userToken is the one of the user 7.
func adminToken(t *testing.T, issuer tokenIssuer) string {
	return issuer.sign(t, validClaims("1", "admin"))
}
func userToken(t *testing.T, issuer tokenIssuer) string {
	return issuer.sign(t, validClaims("7", "user"))
}

func TestAdminRoutesAreOnlyForAdmins(t *testing.T) {
	issuer := newTokenIssuer(t)
	users, auth := &fakeUsers{}, &fakeAuth{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Auth: auth})
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/v1/admin/users", ""},
		{http.MethodPut, "/v1/admin/users/9/role", `{"role":"admin"}`},
		{http.MethodPatch, "/v1/admin/users/9", `{"is_active":false}`},
	}

	for _, route := range routes {
		if statusOfUser := sendAsUser(t, route.method, gateway.URL+route.path, userToken(t, issuer), route.body).StatusCode; statusOfUser != http.StatusForbidden {
			t.Errorf("%s %s as a user: status = %d, want 403", route.method, route.path, statusOfUser)
		}
		if statusWithoutToken := sendAsUser(t, route.method, gateway.URL+route.path, "", route.body).StatusCode; statusWithoutToken != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: status = %d, want 401", route.method, route.path, statusWithoutToken)
		}
	}
	if users.Calls.Load() != 0 || auth.Calls.Load() != 0 {
		t.Error("a service was asked on behalf of a caller who is not an admin")
	}
}

func TestUsersAreListedWithTheFiltersOfTheQuery(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *userspb.GetUsersRequest
	users := &fakeUsers{OnGetUsers: func(request *userspb.GetUsersRequest) (*userspb.GetUsersResponse, error) {
		received = request
		archived := userNamed(9, "alice")
		archived.IsActive = false
		return &userspb.GetUsersResponse{Total: 31, Users: []*userspb.User{userNamed(4, "bob"), archived}}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users?username_contains=a&country=Poland&country=Germany"+
		"&is_active=false&sort_by=joined_at&sort_order=desc&limit=2&offset=4", adminToken(t, issuer), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	want := &userspb.GetUsersRequest{
		UsernameContains: "a", Countries: []string{"Poland", "Germany"}, IsActive: proto.Bool(false),
		SortBy: userspb.UserSortBy_USER_SORT_BY_JOINED_AT, SortOrder: userspb.UserSortOrder_USER_SORT_ORDER_DESC, Limit: 2, Offset: 4,
	}
	if !proto.Equal(received, want) {
		t.Errorf("users got %v, want %v", received, want)
	}
	var got struct {
		Total int64            `json:"total"`
		Users []map[string]any `json:"users"`
	}
	decodeJSONBody(t, response, &got)
	if got.Total != 31 || len(got.Users) != 2 {
		t.Fatalf("body = %+v, want the total 31 and 2 users", got)
	}
	wantKeys := []string{"country", "display_name", "id", "is_active", "joined_at", "username"}
	if !reflect.DeepEqual(jsonKeys(got.Users[0]), wantKeys) {
		t.Errorf("fields = %v, want %v (no bio, no role)", jsonKeys(got.Users[0]), wantKeys)
	}
	if got.Users[1]["id"] != float64(9) || got.Users[1]["is_active"] != false {
		t.Errorf("second user = %v, want the archived user 9", got.Users[1])
	}
}

func TestUsersListUsesAPageOfFiftyAndAnEmptyListIsNotNothing(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *userspb.GetUsersRequest
	users := &fakeUsers{OnGetUsers: func(request *userspb.GetUsersRequest) (*userspb.GetUsersResponse, error) {
		received = request
		return &userspb.GetUsersResponse{}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	var got map[string]any
	decodeJSONBody(t, sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users", adminToken(t, issuer), ""), &got)

	if received.GetLimit() != 50 || received.IsActive != nil {
		t.Errorf("users got %v, want a page of 50 of all the accounts", received)
	}
	if want := (map[string]any{"total": float64(0), "users": []any{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestUsersListQueryThatIsNotValidIsRejectedWithoutAskingUsers(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "is_active=maybe", "sort_by=color", "sort_order=up", "role=admin"} {
		t.Run(query, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users?"+query, adminToken(t, issuer), "")

			if response.StatusCode != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", response.StatusCode)
			}
			if users.Calls.Load() != 0 {
				t.Error("users was asked with an invalid query")
			}
		})
	}
}

func TestRoleOfAUserIsChanged(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *authpb.SetRoleRequest
	auth := &fakeAuth{OnSetRole: func(request *authpb.SetRoleRequest) (*authpb.SetRoleResponse, error) {
		received = request
		return &authpb.SetRoleResponse{}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Auth: auth})

	response := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/admin/users/9/role", adminToken(t, issuer), `{"role":"admin"}`)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if want := (&authpb.SetRoleRequest{UserId: 9, Role: authpb.Role_ROLE_ADMIN}); !proto.Equal(received, want) {
		t.Errorf("auth got %v, want %v", received, want)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if want := (map[string]any{"user_id": float64(9), "role": "admin"}); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestRoleChangeThatIsNotValidIsRejectedWithoutAskingAuth(t *testing.T) {
	testCases := []struct {
		name      string
		path      string
		body      string
		wantField string
	}{
		{"no role", "/v1/admin/users/9/role", `{}`, "role"},
		{"unknown role", "/v1/admin/users/9/role", `{"role":"superuser"}`, "role"},
		{"unspecified role", "/v1/admin/users/9/role", `{"role":"unspecified"}`, "role"},
		{"unknown field", "/v1/admin/users/9/role", `{"role":"user","user_id":3}`, "user_id"},
		{"bad id", "/v1/admin/users/abc/role", `{"role":"user"}`, "id"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			auth := &fakeAuth{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Auth: auth})

			response := sendAsUser(t, http.MethodPut, gateway.URL+testCase.path, adminToken(t, issuer), testCase.body)

			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
			problem := readProblem(t, response)
			if len(problem.Errors) != 1 || problem.Errors[0].Field != testCase.wantField {
				t.Errorf("errors = %+v, want one error about %s", problem.Errors, testCase.wantField)
			}
			if auth.Calls.Load() != 0 {
				t.Error("auth was asked with a role change that is not valid")
			}
		})
	}
}

func TestRoleOfAnUnknownAccountIsNotFound(t *testing.T) {
	issuer := newTokenIssuer(t)
	auth := &fakeAuth{OnSetRole: func(*authpb.SetRoleRequest) (*authpb.SetRoleResponse, error) {
		return nil, status.Error(codes.NotFound, "no account with this user_id")
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Auth: auth})

	response := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/admin/users/99/role", adminToken(t, issuer), `{"role":"user"}`)

	if response.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.StatusCode)
	}
}

func TestAccountIsArchivedAndRestored(t *testing.T) {
	for _, isActive := range []bool{false, true} {
		name := "restored"
		if !isActive {
			name = "archived"
		}
		t.Run(name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			var received *userspb.UpdateUserRequest
			users := &fakeUsers{OnUpdateUser: func(request *userspb.UpdateUserRequest) (*userspb.UpdateUserResponse, error) {
				received = request
				user := userNamed(9, "alice")
				user.IsActive = request.GetIsActive()
				return &userspb.UpdateUserResponse{User: user}, nil
			}}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			body := `{"is_active":false}`
			if isActive {
				body = `{"is_active":true}`
			}
			response := sendAsUser(t, http.MethodPatch, gateway.URL+"/v1/admin/users/9", adminToken(t, issuer), body)

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", response.StatusCode)
			}
			want := &userspb.UpdateUserRequest{Selector: &userspb.UpdateUserRequest_Id{Id: 9}, IsActive: proto.Bool(isActive)}
			if !proto.Equal(received, want) {
				t.Errorf("users got %v, want only the change of is_active %v", received, want)
			}
			var got map[string]any
			decodeJSONBody(t, response, &got)
			if got["id"] != float64(9) || got["is_active"] != isActive {
				t.Errorf("body = %v, want the account with is_active %v", got, isActive)
			}
		})
	}
}

func TestArchivingThatIsNotValidIsRejectedWithoutAskingUsers(t *testing.T) {
	testCases := []struct {
		name      string
		body      string
		wantField string
	}{
		{"nothing said", `{}`, "is_active"},
		{"other fields", `{"is_active":false,"bio":"x"}`, "bio"},
		{"not a boolean", `{"is_active":"no"}`, "is_active"},
		{"null", `{"is_active":null}`, "is_active"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			issuer := newTokenIssuer(t)
			users := &fakeUsers{}
			gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

			response := sendAsUser(t, http.MethodPatch, gateway.URL+"/v1/admin/users/9", adminToken(t, issuer), testCase.body)

			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
			problem := readProblem(t, response)
			if len(problem.Errors) != 1 || problem.Errors[0].Field != testCase.wantField {
				t.Errorf("errors = %+v, want one error about %s", problem.Errors, testCase.wantField)
			}
			if users.Calls.Load() != 0 {
				t.Error("users was asked with a change that is not valid")
			}
		})
	}
}

func TestAdminMayNotChangeOrArchiveTheirOwnAccount(t *testing.T) {
	issuer := newTokenIssuer(t)
	users, auth := &fakeUsers{}, &fakeAuth{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Auth: auth})
	attempts := []struct{ method, path, body string }{
		{http.MethodPut, "/v1/admin/users/1/role", `{"role":"user"}`},
		{http.MethodPatch, "/v1/admin/users/1", `{"is_active":false}`},
	}

	for _, attempt := range attempts {
		response := sendAsUser(t, attempt.method, gateway.URL+attempt.path, adminToken(t, issuer), attempt.body)

		if response.StatusCode != http.StatusConflict {
			t.Errorf("%s %s: status = %d, want 409", attempt.method, attempt.path, response.StatusCode)
		}
		if got := readProblem(t, response).Reason; got != "CANNOT_CHANGE_OWN_ACCOUNT" {
			t.Errorf("%s %s: reason = %q, want CANNOT_CHANGE_OWN_ACCOUNT", attempt.method, attempt.path, got)
		}
	}
	if users.Calls.Load() != 0 || auth.Calls.Load() != 0 {
		t.Error("a service was asked to change the account of the admin who asked")
	}
}

func TestRequestLogNamesTheSignedInUserAndOnlyThem(t *testing.T) {
	issuer := newTokenIssuer(t)
	logs := &logRecorder{}
	users := &fakeUsers{OnGetUsers: func(*userspb.GetUsersRequest) (*userspb.GetUsersResponse, error) {
		return &userspb.GetUsersResponse{}, nil
	}}
	options := httpapi.Options{
		Logger: logs.logger(slog.LevelInfo), AccessTokenPublicKey: issuer.PublicKey,
		Users: connectToFakeUsers(t, users, quickUpstreamSettings()),
	}
	gateway := startGateway(t, options)

	sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users", adminToken(t, issuer), "")
	sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users", "", "")

	entries := logs.entries(t)
	if len(entries) != 2 {
		t.Fatalf("log lines = %d, want 2: %v", len(entries), entries)
	}
	if entries[0]["user_id"] != float64(1) || entries[0]["role"] != "admin" {
		t.Errorf("log of the signed-in request = %v, want user_id 1 and role admin", entries[0])
	}
	if _, found := entries[1]["user_id"]; found {
		t.Errorf("log of the request without a token = %v, want no user_id", entries[1])
	}
}

func TestRefusalOfAUserOnAnAdminRouteIsLoggedWithWhoWasRefused(t *testing.T) {
	issuer := newTokenIssuer(t)
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{
		Logger: logs.logger(slog.LevelInfo), AccessTokenPublicKey: issuer.PublicKey,
		Users: connectToFakeUsers(t, &fakeUsers{}, quickUpstreamSettings()),
	})

	sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users", userToken(t, issuer), "")

	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["status"] != float64(403) || entries[0]["user_id"] != float64(7) || entries[0]["role"] != "user" {
		t.Errorf("log = %v, want one line of status 403 that names user 7 with the role user", entries)
	}
}

func TestUsersWithoutACountryCanBeListed(t *testing.T) {
	issuer := newTokenIssuer(t)
	var received *userspb.GetUsersRequest
	users := &fakeUsers{OnGetUsers: func(request *userspb.GetUsersRequest) (*userspb.GetUsersResponse, error) {
		received = request
		return &userspb.GetUsersResponse{}, nil
	}}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users})

	response := sendAsUser(t, http.MethodGet, gateway.URL+"/v1/admin/users?country=Poland&country=", adminToken(t, issuer), "")

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if want := []string{"Poland", ""}; !reflect.DeepEqual(received.GetCountries(), want) {
		t.Errorf("countries = %q, want %q (an empty one means no country, as users has it)", received.GetCountries(), want)
	}
}

func TestAdminRouteWithAnIdThatIsNotWrittenPlainlyIsRejected(t *testing.T) {
	issuer := newTokenIssuer(t)
	users, auth := &fakeUsers{}, &fakeAuth{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Users: users, Auth: auth})

	for _, path := range []string{"/v1/admin/users/+9", "/v1/admin/users/009", "/v1/admin/users/0", "/v1/admin/users/99999999999999999999"} {
		if got := sendAsUser(t, http.MethodPatch, gateway.URL+path, adminToken(t, issuer), `{"is_active":false}`).StatusCode; got != http.StatusBadRequest {
			t.Errorf("PATCH %s: status = %d, want 400", path, got)
		}
	}
	if got := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/admin/users/+9/role", adminToken(t, issuer), `{"role":"user"}`).StatusCode; got != http.StatusBadRequest {
		t.Errorf("PUT role of +9: status = %d, want 400", got)
	}
	if users.Calls.Load() != 0 || auth.Calls.Load() != 0 {
		t.Error("a service was asked about an id that is not written plainly")
	}
}

func TestRoleOfTheWrongTypeIsRejected(t *testing.T) {
	issuer := newTokenIssuer(t)
	auth := &fakeAuth{}
	gateway := startGatewayWithServices(t, issuer, fakeServices{Auth: auth})

	response := sendAsUser(t, http.MethodPut, gateway.URL+"/v1/admin/users/9/role", adminToken(t, issuer), `{"role":5}`)

	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.StatusCode)
	}
	if auth.Calls.Load() != 0 {
		t.Error("auth was asked with a role of the wrong type")
	}
}
