// Package domain holds the types of the auth service.
package domain

import "time"

// The length of a password, counted in characters (ADR 0003).
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Credentials are what a user signs in with. The profile lives in the users service.
type Credentials struct {
	UserID       int64 // id of the user in the users service
	Username     string
	PasswordHash string
	Role         Role
}

// NewRefreshToken is a refresh token to be stored. Only its hash is kept.
type NewRefreshToken struct {
	Hash      []byte
	ExpiresAt time.Time
}

// NewSession is a sign-in: the session and its first refresh token.
type NewSession struct {
	UserID           int64
	SessionExpiresAt time.Time // the hard end of the session, refreshing does not move it
	Token            NewRefreshToken
}

// Account is what the auth service needs to know about a user of the users service.
type Account struct {
	UserID   int64
	Username string
	IsActive bool // false = archived
}

// Tokens is what a signed-in user holds.
type Tokens struct {
	AccessToken          string
	AccessTokenExpiresAt time.Time
	RefreshToken         string
}

// SignedIn is the result of Register and Login.
type SignedIn struct {
	UserID int64
	Tokens Tokens
}
