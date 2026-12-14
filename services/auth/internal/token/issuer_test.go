package token

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

var issueTime = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// readAsTheGatewayWill checks the token with the public key only, at the given time.
func readAsTheGatewayWill(t *testing.T, publicKey ed25519.PublicKey, accessToken string, at time.Time) (jwt.MapClaims, error) {
	t.Helper()
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(accessToken, claims,
		func(*jwt.Token) (any, error) { return publicKey, nil },
		jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(func() time.Time { return at }))
	return claims, err
}

func TestIssuer_AccessTokenNamesTheUserAndTheRoleFor15Minutes(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	accessToken, expiresAt, err := NewIssuer(privateKey).AccessToken(7, domain.RoleAdmin, issueTime)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	if want := issueTime.Add(15 * time.Minute); !expiresAt.Equal(want) {
		t.Errorf("expires at %v, want %v", expiresAt, want)
	}
	claims, err := readAsTheGatewayWill(t, publicKey, accessToken, issueTime.Add(14*time.Minute))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if claims["sub"] != "7" || claims["role"] != "admin" {
		t.Errorf("claims = %v, want sub 7 and role admin", claims)
	}
	if _, err := readAsTheGatewayWill(t, publicKey, accessToken, issueTime.Add(16*time.Minute)); err == nil {
		t.Error("the token is accepted after 16 minutes")
	}
}

func TestRefreshTokens_AreRandomAndStoredAsAHash(t *testing.T) {
	first, firstHash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	second, secondHash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}

	if len(first) < 43 || first == second { // 32 random bytes in base64
		t.Errorf("tokens %q and %q: want two different tokens of at least 43 characters", first, second)
	}
	if bytes.Equal(firstHash, secondHash) || bytes.Contains(firstHash, []byte(first)) {
		t.Error("the stored value must be a hash of the token")
	}
	if !bytes.Equal(HashRefreshToken(first), firstHash) {
		t.Error("the hash of a presented token does not match the stored one")
	}
}
