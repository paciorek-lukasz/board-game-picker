package httpapi

import (
	"errors"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
)

// refreshTokenCookie holds the refresh token: JavaScript cannot read it (HttpOnly), a browser
// sends it only to the endpoints of auth (Path) and only from this site (SameSite=Strict).
const (
	refreshTokenCookieName = "refresh_token"
	refreshTokenCookiePath = "/v1/auth"
	refreshTokenLifetime   = 7 * 24 * time.Hour // as long as auth keeps the token valid (ADR 0003)
)

// authHandlers sign users up and in. The access token goes to the client in the answer, the
// refresh token only in the cookie.
type authHandlers struct {
	auth         authpb.AuthServiceClient
	secureCookie bool
}

type credentialsBody struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

// refreshedAnswer is what the client gets after Refresh: the user is known already.
type refreshedAnswer struct {
	AccessToken          string `json:"access_token"`
	AccessTokenExpiresAt string `json:"access_token_expires_at"`
}

// signedInAnswer is what the client gets after Register and Login.
type signedInAnswer struct {
	UserID int64 `json:"user_id"`
	refreshedAnswer
}

func (handlers authHandlers) register(writer http.ResponseWriter, request *http.Request) {
	var body credentialsBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	response, err := handlers.auth.Register(request.Context(), &authpb.RegisterRequest{
		Username: body.Username, Password: body.Password, DisplayName: body.DisplayName,
	})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	handlers.writeSignedIn(writer, http.StatusCreated, response.GetUserId(), response.GetTokens())
}

func (handlers authHandlers) login(writer http.ResponseWriter, request *http.Request) {
	var body credentialsBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	response, err := handlers.auth.Login(request.Context(), &authpb.LoginRequest{Username: body.Username, Password: body.Password})
	if err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	handlers.writeSignedIn(writer, http.StatusOK, response.GetUserId(), response.GetTokens())
}

// refresh exchanges the refresh token of the cookie for a new pair. A token that auth refuses
// (used, expired, session over) is of no use any more, so the cookie is deleted and the client
// has to sign in again; for any other failure the token was not used and stays.
func (handlers authHandlers) refresh(writer http.ResponseWriter, request *http.Request) {
	refreshToken, found := readRefreshTokenCookie(request)
	if !found {
		writeProblem(writer, newProblem(http.StatusUnauthorized, "there is no refresh token, sign in again"))
		return
	}
	response, err := handlers.auth.Refresh(request.Context(), &authpb.RefreshRequest{RefreshToken: refreshToken})
	if err != nil {
		if status.Code(err) == codes.Unauthenticated {
			http.SetCookie(writer, handlers.deletedRefreshTokenCookie())
		}
		writeUpstreamProblem(writer, err)
		return
	}
	if !tokensAreComplete(writer, response.GetTokens()) {
		return
	}
	http.SetCookie(writer, handlers.newRefreshTokenCookie(response.GetTokens().GetRefreshToken()))
	writeJSON(writer, http.StatusOK, newRefreshedAnswer(response.GetTokens()))
}

// logout ends the session of the cookie. The cookie is deleted whatever auth answers: whoever
// leaves does not want the browser to keep the token, and a session that auth could not end
// dies with its token.
func (handlers authHandlers) logout(writer http.ResponseWriter, request *http.Request) {
	http.SetCookie(writer, handlers.deletedRefreshTokenCookie())
	refreshToken, found := readRefreshTokenCookie(request)
	if !found {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := handlers.auth.Logout(request.Context(), &authpb.LogoutRequest{RefreshToken: refreshToken}); err != nil {
		writeUpstreamProblem(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func readRefreshTokenCookie(request *http.Request) (value string, found bool) {
	cookie, err := request.Cookie(refreshTokenCookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func (handlers authHandlers) deletedRefreshTokenCookie() *http.Cookie {
	return handlers.refreshTokenCookie("", -1)
}

func (handlers authHandlers) writeSignedIn(writer http.ResponseWriter, status int, userID int64, tokens *authpb.TokenPair) {
	if !tokensAreComplete(writer, tokens) {
		return
	}
	http.SetCookie(writer, handlers.newRefreshTokenCookie(tokens.GetRefreshToken()))
	writeJSON(writer, status, signedInAnswer{UserID: userID, refreshedAnswer: newRefreshedAnswer(tokens)})
}

func newRefreshedAnswer(tokens *authpb.TokenPair) refreshedAnswer {
	return refreshedAnswer{AccessToken: tokens.GetAccessToken(), AccessTokenExpiresAt: tokens.GetAccessTokenExpiresAt()}
}

// tokensAreComplete guards against a reply of auth that carries no tokens, which would otherwise
// give the client an empty access token and a cookie that deletes nothing and keeps nothing. When
// they are not complete, it answers 502 itself.
func tokensAreComplete(writer http.ResponseWriter, tokens *authpb.TokenPair) bool {
	if tokens.GetAccessToken() != "" && tokens.GetRefreshToken() != "" {
		return true
	}
	markFailureCause(writer, errors.New("auth answered without tokens"))
	writeProblem(writer, newProblem(http.StatusBadGateway, ""))
	return false
}

func (handlers authHandlers) newRefreshTokenCookie(value string) *http.Cookie {
	return handlers.refreshTokenCookie(value, int(refreshTokenLifetime.Seconds()))
}

func (handlers authHandlers) refreshTokenCookie(value string, maxAgeSeconds int) *http.Cookie {
	return &http.Cookie{
		Name: refreshTokenCookieName, Value: value, Path: refreshTokenCookiePath, MaxAge: maxAgeSeconds,
		HttpOnly: true, Secure: handlers.secureCookie, SameSite: http.SameSiteStrictMode,
	}
}
