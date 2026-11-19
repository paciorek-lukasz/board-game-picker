package postgres

import (
	"errors"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestInsertGameQuery(t *testing.T) {
	if !strings.Contains(insertGameQuery, "insert into games as g") {
		t.Fatalf("insert query must alias the table as g:\n%s", insertGameQuery)
	}
	if !strings.HasSuffix(insertGameQuery, getGameColumns) {
		t.Fatalf("insert query must return getGameColumns:\n%s", insertGameQuery)
	}

	// $4..$10 are the nullable numeric columns and must be stored as NULL
	// rather than 0 when the request leaves them at their zero value.
	for _, placeholder := range []string{
		"nullif($4::int, 0)",
		"nullif($5::int, 0)",
		"nullif($6::int, 0)",
		"nullif($7::int, 0)",
		"nullif($8::int, 0)",
		"nullif($9::int, 0)",
		"nullif($10::int, 0)",
	} {
		if !strings.Contains(insertGameQuery, placeholder) {
			t.Fatalf("insert query is missing %q:\n%s", placeholder, insertGameQuery)
		}
	}

	assertPlaceholdersContiguous(t, insertGameQuery, 13)
}

func TestOrEmptyStrings(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{name: "nil becomes empty slice", in: nil, want: []string{}},
		{name: "empty stays empty", in: []string{}, want: []string{}},
		{name: "values are preserved", in: []string{"Dice", "Cards"}, want: []string{"Dice", "Cards"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := orEmptyStrings(tt.in)

			if got == nil {
				t.Fatal("orEmptyStrings() returned nil, want non-nil slice")
			}
			if len(got) != len(tt.want) {
				t.Fatalf("orEmptyStrings() = %#v, want %#v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("orEmptyStrings() = %#v, want %#v", got, tt.want)
				}
			}
		})
	}
}

func TestWrapInsertGameError(t *testing.T) {
	t.Run("generic error keeps the chain", func(t *testing.T) {
		base := errors.New("connection reset")

		err := wrapInsertGameError(base, "Catan")
		if err == nil {
			t.Fatal("wrapInsertGameError() returned nil")
		}
		if !errors.Is(err, base) {
			t.Fatalf("wrapInsertGameError() = %v, want it to wrap %v", err, base)
		}
		if !strings.Contains(err.Error(), `insert game "Catan"`) {
			t.Fatalf("error = %q, want it to mention the game name", err)
		}
	})

	t.Run("unique violation mentions the conflict", func(t *testing.T) {
		base := &pgconn.PgError{Code: "23505", Message: "duplicate key value"}

		err := wrapInsertGameError(base, "Catan")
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
