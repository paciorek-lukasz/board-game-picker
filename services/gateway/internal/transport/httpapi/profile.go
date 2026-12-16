package httpapi

import (
	"net/http"

	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
)

// profileHandlers serve the profiles of the users. The user of a request to /v1/me is always the
// one of the access token: nothing in the request can name another.
type profileHandlers struct {
	users userspb.UsersServiceClient
}

// ownProfileAnswer is what a user sees of their own account.
type ownProfileAnswer struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Bio         string `json:"bio"`
	Country     string `json:"country"`
	JoinedAt    string `json:"joined_at"`
	IsActive    bool   `json:"is_active"`
	Role        Role   `json:"role"`
}

func newOwnProfileAnswer(user *userspb.User, role Role) ownProfileAnswer {
	return ownProfileAnswer{
		ID: user.GetId(), Username: user.GetUsername(), DisplayName: user.GetDisplayName(), Bio: user.GetBio(),
		Country: user.GetCountry(), JoinedAt: user.GetJoinedAt(), IsActive: user.GetIsActive(), Role: role,
	}
}

// publicProfileAnswer is what other users see: no id, no role, no state of the account.
type publicProfileAnswer struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Bio         string `json:"bio"`
	Country     string `json:"country"`
	JoinedAt    string `json:"joined_at"`
}

func newPublicProfileAnswer(user *userspb.User) publicProfileAnswer {
	return publicProfileAnswer{
		Username: user.GetUsername(), DisplayName: user.GetDisplayName(), Bio: user.GetBio(),
		Country: user.GetCountry(), JoinedAt: user.GetJoinedAt(),
	}
}

func (handlers profileHandlers) getOwnProfile(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	caller, _ := CallerOf(request.Context())
	response, err := handlers.users.GetUser(request.Context(), &userspb.GetUserRequest{
		Selector: &userspb.GetUserRequest_Id{Id: caller.UserID},
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, newOwnProfileAnswer(response.GetUser(), caller.Role))
}

// ownProfileChange is what a user may change about themselves. Whatever is not here (the
// username, the role, archiving the account) is refused as an unknown field.
type ownProfileChange struct {
	DisplayName *string `json:"display_name"`
	Bio         *string `json:"bio"`
	Country     *string `json:"country"`
}

func (handlers profileHandlers) changeOwnProfile(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	var change ownProfileChange
	if !decodeJSONBody(writer, request, &change) {
		return
	}
	if change.DisplayName == nil && change.Bio == nil && change.Country == nil {
		writeProblem(writer, newProblem(http.StatusBadRequest, "there is nothing to change: give display_name, bio or country"))
		return
	}
	caller, _ := CallerOf(request.Context())
	response, err := handlers.users.UpdateUser(request.Context(), &userspb.UpdateUserRequest{
		Selector:    &userspb.UpdateUserRequest_Id{Id: caller.UserID},
		DisplayName: change.DisplayName, Bio: change.Bio, Country: change.Country,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, newOwnProfileAnswer(response.GetUser(), caller.Role))
}

// getPublicProfile shows another user's profile. An archived account is not found, as if it did
// not exist.
func (handlers profileHandlers) getPublicProfile(writer http.ResponseWriter, request *http.Request) {
	if rejectParameters(writer, request) {
		return
	}
	response, err := handlers.users.GetUser(request.Context(), &userspb.GetUserRequest{
		Selector: &userspb.GetUserRequest_Username{Username: request.PathValue("username")},
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	user := response.GetUser()
	if !user.GetIsActive() {
		writeProblem(writer, newProblem(http.StatusNotFound, "user not found"))
		return
	}
	writeJSON(writer, http.StatusOK, newPublicProfileAnswer(user))
}
