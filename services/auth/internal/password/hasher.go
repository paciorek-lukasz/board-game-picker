// Package password hashes and verifies passwords with argon2id. Every computation takes
// memory, so a limiter bounds how many run at the same time and the others wait.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
)

// The parameters of new hashes (ADR 0003). A stored hash carries its own parameters, so they
// can be changed without breaking the passwords set before.
const (
	memoryKiB   = 12 * 1024
	passes      = 3
	parallelism = 1
	saltLength  = 16
	keyLength   = 32
)

type Hasher struct {
	places *limiter.Limiter
}

// NewHasher creates a hasher that computes as many hashes at once as the limiter has places.
func NewHasher(places *limiter.Limiter) *Hasher {
	return &Hasher{places: places}
}

// Hash returns the hash in the PHC string format, with a new random salt. The error is the one
// of the context when it ends before a place gets free.
func (hasher *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	release, err := hasher.places.Acquire(ctx)
	if err != nil {
		return "", fmt.Errorf("wait to hash a password: %w", err)
	}
	defer release()

	key := argon2.IDKey([]byte(password), salt, passes, memoryKiB, parallelism, keyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memoryKiB, passes, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify tells whether the password matches the hash. An error means that there is no answer:
// the stored value is not a hash, or the context ended before a place got free.
func (hasher *Hasher) Verify(ctx context.Context, password string, encodedHash string) (bool, error) {
	stored, err := parseHash(encodedHash)
	if err != nil {
		return false, err
	}

	release, err := hasher.places.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("wait to verify a password: %w", err)
	}
	defer release()

	key := argon2.IDKey([]byte(password), stored.salt, stored.passes, stored.memoryKiB, stored.parallelism, uint32(len(stored.key)))
	return subtle.ConstantTimeCompare(key, stored.key) == 1, nil
}

type parsedHash struct {
	memoryKiB   uint32
	passes      uint32
	parallelism uint8
	salt        []byte
	key         []byte
}

func parseHash(encodedHash string) (parsedHash, error) {
	var parsed parsedHash
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return parsed, fmt.Errorf("stored value is not an argon2id hash")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &parsed.memoryKiB, &parsed.passes, &parsed.parallelism); err != nil {
		return parsed, fmt.Errorf("parameters of the stored hash: %w", err)
	}
	var err error
	if parsed.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		return parsed, fmt.Errorf("salt of the stored hash: %w", err)
	}
	if parsed.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil {
		return parsed, fmt.Errorf("key of the stored hash: %w", err)
	}
	// argon2 panics on these, so a damaged value is rejected first
	if parsed.passes < 1 || parsed.parallelism < 1 || len(parsed.salt) == 0 || len(parsed.key) == 0 {
		return parsed, fmt.Errorf("parameters of the stored hash are out of range")
	}
	return parsed, nil
}
