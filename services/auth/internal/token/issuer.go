// Package token creates the access and refresh tokens (ADR 0003).
package token

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

const (
	accessTokenLifetime = 15 * time.Minute
	refreshTokenBytes   = 32
)

// Issuer signs access tokens with the private key. Whoever has the public key can check them.
type Issuer struct {
	privateKey ed25519.PrivateKey
}

func NewIssuer(privateKey ed25519.PrivateKey) *Issuer {
	return &Issuer{privateKey: privateKey}
}

type accessClaims struct {
	Role domain.Role `json:"role"`
	jwt.RegisteredClaims
}

// AccessToken returns a JWT with the claims sub (the user id), role, iat and exp.
func (issuer *Issuer) AccessToken(userID int64, role domain.Role, now time.Time) (accessToken string, expiresAt time.Time, err error) {
	expiresAt = now.Add(accessTokenLifetime)
	claims := accessClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	accessToken, err = jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(issuer.privateKey)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return accessToken, expiresAt, nil
}

// NewRefreshToken returns a random opaque token and the hash under which it is stored.
func NewRefreshToken() (refreshToken string, hash []byte, err error) {
	randomBytes := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	refreshToken = base64.RawURLEncoding.EncodeToString(randomBytes)
	return refreshToken, HashRefreshToken(refreshToken), nil
}

// HashRefreshToken needs no salt and no slow function: the token is 256 random bits, which
// cannot be guessed from its hash.
func HashRefreshToken(refreshToken string) []byte {
	hash := sha256.Sum256([]byte(refreshToken))
	return hash[:]
}
