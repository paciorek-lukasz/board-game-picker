package postgres

import (
	"context"
	"fmt"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

const deleteGameQuery = `delete from games where id = $1`

func (r *postgresRepository) DeleteGame(ctx context.Context, id domain.GameID) error {
	tag, err := r.pool.Exec(ctx, deleteGameQuery, int64(id))
	if err != nil {
		return fmt.Errorf("delete game %d: %w", id, err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("game %d: %w", id, repository.ErrNotFound)
	}

	return nil
}
