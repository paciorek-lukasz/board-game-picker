// Package domain holds the types of the auth service.
package domain

import "time"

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
