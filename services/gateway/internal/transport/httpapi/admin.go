package httpapi

import (
	"math"
	"net/http"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
)

const (
	defaultUsersPageSize = 50
	maxUsersPageSize     = 100
)

// reasonOwnAccount is why an admin is refused a change of their own account.
const reasonOwnAccount = "CANNOT_CHANGE_OWN_ACCOUNT"

var userSortFieldsByName = map[string]userspb.UserSortBy{
	"username":  userspb.UserSortBy_USER_SORT_BY_USERNAME,
	"joined_at": userspb.UserSortBy_USER_SORT_BY_JOINED_AT,
}

var userSortOrdersByName = map[string]userspb.UserSortOrder{
	"asc":  userspb.UserSortOrder_USER_SORT_ORDER_ASC,
	"desc": userspb.UserSortOrder_USER_SORT_ORDER_DESC,
}

var rolesByName = map[string]authpb.Role{
	string(RoleUser):  authpb.Role_ROLE_USER,
	string(RoleAdmin): authpb.Role_ROLE_ADMIN,
}

// adminHandlers are the routes only an admin may use. Who may use them is decided by the guard
// they are registered with, neither users nor auth is asked about it.
type adminHandlers struct {
	users userspb.UsersServiceClient
	auth  authpb.AuthServiceClient
}

// accountAnswer is an account as an admin sees it in a list. The role is not there: only auth
// knows it, and auth cannot list accounts.
type accountAnswer struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Country     string `json:"country"`
	JoinedAt    string `json:"joined_at"`
	IsActive    bool   `json:"is_active"`
}

type accountsPageAnswer struct {
	Total int64           `json:"total"`
	Users []accountAnswer `json:"users"`
}

type roleAnswer struct {
	UserID int64  `json:"user_id"`
	Role   string `json:"role"`
}

func newAccountAnswer(user *userspb.User) accountAnswer {
	return accountAnswer{
		ID: user.GetId(), Username: user.GetUsername(), DisplayName: user.GetDisplayName(),
		Country: user.GetCountry(), JoinedAt: user.GetJoinedAt(), IsActive: user.GetIsActive(),
	}
}

func (handlers adminHandlers) listUsers(writer http.ResponseWriter, request *http.Request) {
	reader := newQueryReader(request)
	usernameContains := reader.text("username_contains")
	countries := reader.textsMayBeEmpty("country")
	isActive := reader.optionalBool("is_active")
	sortBy := enumValue(reader, "sort_by", userSortFieldsByName)
	sortOrder := enumValue(reader, "sort_order", userSortOrdersByName)
	pageSize := reader.int32OrDefault("limit", defaultUsersPageSize)
	firstUser := reader.int32OrDefault("offset", 0)
	reader.requireRange("limit", pageSize, 1, maxUsersPageSize)
	reader.requireRange("offset", firstUser, 0, math.MaxInt32)
	if rejectedQuery(writer, reader) {
		return
	}

	page, err := handlers.users.GetUsers(request.Context(), &userspb.GetUsersRequest{
		UsernameContains: usernameContains, Countries: countries, IsActive: isActive,
		SortBy: sortBy, SortOrder: sortOrder, Limit: pageSize, Offset: firstUser,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	accounts := make([]accountAnswer, 0, len(page.GetUsers()))
	for _, user := range page.GetUsers() {
		accounts = append(accounts, newAccountAnswer(user))
	}
	writeJSON(writer, http.StatusOK, accountsPageAnswer{Total: page.GetTotal(), Users: accounts})
}

type roleChange struct {
	Role *string `json:"role"`
}

// changeRole gives an account a role. It takes effect in the access tokens issued from now on
// (ADR 0003).
func (handlers adminHandlers) changeRole(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	accountID, ok := parseIDFromPath(writer, request, "id")
	if !ok || refuseOwnAccount(writer, request, accountID) {
		return
	}
	var change roleChange
	if !decodeJSONBody(writer, request, &change) {
		return
	}
	if change.Role == nil {
		writeProblem(writer, invalidFieldsProblem(FieldError{Field: "role", Message: "is required"}))
		return
	}
	role, known := rolesByName[*change.Role]
	if !known {
		writeProblem(writer, invalidFieldsProblem(FieldError{Field: "role", Message: "must be one of: " + sortedKeys(rolesByName)}))
		return
	}

	if _, err := handlers.auth.SetRole(request.Context(), &authpb.SetRoleRequest{UserId: accountID, Role: role}); err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, roleAnswer{UserID: accountID, Role: *change.Role})
}

type accountStateChange struct {
	IsActive *bool `json:"is_active"`
}

// changeAccountState archives an account or restores it. The shelf is kept either way.
func (handlers adminHandlers) changeAccountState(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	accountID, ok := parseIDFromPath(writer, request, "id")
	if !ok || refuseOwnAccount(writer, request, accountID) {
		return
	}
	var change accountStateChange
	if !decodeJSONBody(writer, request, &change) {
		return
	}
	if change.IsActive == nil {
		writeProblem(writer, invalidFieldsProblem(FieldError{Field: "is_active", Message: "is required: true or false"}))
		return
	}

	response, err := handlers.users.UpdateUser(request.Context(), &userspb.UpdateUserRequest{
		Selector: &userspb.UpdateUserRequest_Id{Id: accountID}, IsActive: change.IsActive,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, newAccountAnswer(response.GetUser()))
}

// refuseOwnAccount answers 409 when an admin tries to change their own account, and tells whether
// it did. An admin who demotes or archives themselves may leave nobody who can undo it: the first
// admin is made only from the host (ADR 0003).
func refuseOwnAccount(writer http.ResponseWriter, request *http.Request, accountID int64) bool {
	caller, _ := CallerOf(request.Context())
	if caller.UserID != accountID {
		return false
	}
	problem := newProblem(http.StatusConflict, "an admin cannot change their own role or archive their own account")
	problem.Reason = reasonOwnAccount
	writeProblem(writer, problem)
	return true
}
