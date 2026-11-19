package postgres

import (
	"errors"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

func TestUpdateGameQuery(t *testing.T) {
	if !strings.Contains(updateGameQuery, "update games as g set") {
		t.Fatalf("update query must alias the table as g:\n%s", updateGameQuery)
	}
	if !strings.Contains(updateGameQuery, "where g.id = $1") {
		t.Fatalf("update query must filter by id:\n%s", updateGameQuery)
	}
	if !strings.HasSuffix(updateGameQuery, getGameColumns) {
		t.Fatalf("update query must return getGameColumns:\n%s", updateGameQuery)
	}

	assertPlaceholdersContiguous(t, updateGameQuery, 21)
}

func TestOrEmptySubranks(t *testing.T) {
	t.Run("nil becomes empty slice", func(t *testing.T) {
		got := orEmptySubranks(nil)

		if got == nil {
			t.Fatal("orEmptySubranks(nil) returned nil, want non-nil slice")
		}
		if len(got) != 0 {
			t.Fatalf("orEmptySubranks(nil) = %#v, want empty", got)
		}
	})

	t.Run("values are preserved", func(t *testing.T) {
		in := []domain.Subrank{{Name: "strategygames_rank", Value: 3}}

		got := orEmptySubranks(in)
		if len(got) != 1 || got[0] != in[0] {
			t.Fatalf("orEmptySubranks() = %#v, want %#v", got, in)
		}
	})
}

func TestWrapUpdateGameError(t *testing.T) {
	t.Run("generic error keeps the chain", func(t *testing.T) {
		base := errors.New("connection reset")

		err := wrapUpdateGameError(base, 7)
		if !errors.Is(err, base) {
			t.Fatalf("wrapUpdateGameError() = %v, want it to wrap %v", err, base)
		}
		if !strings.Contains(err.Error(), "update game 7") {
			t.Fatalf("error = %q, want it to mention the game id", err)
		}
	})

	t.Run("unique violation mentions the conflict", func(t *testing.T) {
		base := &pgconn.PgError{Code: "23505", Message: "duplicate key value"}

		err := wrapUpdateGameError(base, 7)
		if !strings.Contains(err.Error(), "name already exists") {
			t.Fatalf("error = %q, want duplicate-name hint", err)
		}

		if !errors.Is(err, repository.ErrAlreadyExists) {
			t.Fatalf("error = %v, want it to match repository.ErrAlreadyExists", err)
		}

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("error = %v, want it to wrap the PgError", err)
		}
	})
}
