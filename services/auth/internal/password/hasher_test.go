package password

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
)

func TestHasher_VerifiesOnlyThePasswordThatWasHashed(t *testing.T) {
	ctx := context.Background()
	hasher := NewHasher(limiter.New(1))

	firstHash, err := hasher.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	secondHash, err := hasher.Hash(ctx, "correct horse")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	// the format and the parameters decided in ADR 0003
	if !strings.HasPrefix(firstHash, "$argon2id$v=19$m=12288,t=3,p=1$") {
		t.Errorf("hash = %q, want an argon2id hash with m=12288,t=3,p=1", firstHash)
	}
	if firstHash == secondHash {
		t.Error("two hashes of one password are equal, want a random salt")
	}
	for password, wantMatch := range map[string]bool{"correct horse": true, "Correct horse": false, "": false} {
		matches, err := hasher.Verify(ctx, password, firstHash)
		if err != nil || matches != wantMatch {
			t.Errorf("Verify(%q) = (%v, %v), want (%v, nil)", password, matches, err, wantMatch)
		}
	}
}

func TestHasher_RefusesAStoredValueThatIsNotAHash(t *testing.T) {
	hasher := NewHasher(limiter.New(1))

	for _, storedValue := range []string{"", "plain text", "$argon2id$v=19$m=12288,t=3,p=1$c2FsdA", "$argon2id$v=19$m=12288,t=0,p=1$c2FsdA$a2V5"} {
		if _, err := hasher.Verify(context.Background(), "correct horse", storedValue); err == nil {
			t.Errorf("Verify against %q: no error", storedValue)
		}
	}
}

func TestHasher_GivesUpWhenNoPlaceGetsFreeInTime(t *testing.T) {
	places := limiter.New(1)
	release, ok := places.TryAcquire()
	if !ok {
		t.Fatal("no place in an unused limiter")
	}
	defer release()
	hasher := NewHasher(places)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	if _, err := hasher.Hash(ctx, "correct horse"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Hash: got %v, want DeadlineExceeded", err)
	}
}
