package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

// GetGameAttributes reads the dictionaries of categories and mechanics. The names are sorted
// byte by byte ("C" collation), so the order does not depend on the locale of the database.
func (r *postgresRepository) GetGameAttributes(ctx context.Context) (*domain.GameAttributes, error) {
	categories, err := r.names(ctx, `select name from game_categories order by name collate "C"`)
	if err != nil {
		return nil, fmt.Errorf("read categories: %w", err)
	}

	mechanics, err := r.names(ctx, `select name from game_mechanics order by name collate "C"`)
	if err != nil {
		return nil, fmt.Errorf("read mechanics: %w", err)
	}

	return &domain.GameAttributes{Categories: categories, Mechanics: mechanics}, nil
}

func (r *postgresRepository) names(ctx context.Context, query string) ([]string, error) {
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
