package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

const shelfColumns = `s.game_id, s.section, s.rating, s.notes, s.added_at`

type shelfRow struct {
	GameID  int64     `db:"game_id"`
	Section string    `db:"section"`
	Rating  *int32    `db:"rating"`
	Notes   *string   `db:"notes"`
	AddedAt time.Time `db:"added_at"`
}

func (row shelfRow) toDomain() *domain.ShelfItem {
	return &domain.ShelfItem{
		GameID:  row.GameID,
		Section: domain.ShelfSection(row.Section),
		Rating:  row.Rating,
		AddedAt: row.AddedAt,
		Notes:   row.Notes,
	}
}

// One statement checks the user and writes the item, so that archiving the user cannot slip in
// between the check and the write. A rating of 0 and empty notes mean "no value" and are
// stored as NULL. On conflict the fields are merged: a NULL argument keeps the stored value,
// and a change of section sets a new added_at. The result is always exactly one row: the
// shelf columns are NULL when the user is missing or archived.
const addToShelfQuery = `
	with target as (
		select u.id, u.is_active from users u where %s
	), written as (
		insert into shelf_items as s (user_id, game_id, section, rating, notes)
		select target.id, $2, $3, nullif($4::int, 0), nullif($5::text, '')
		from target where target.is_active
		on conflict (user_id, game_id) do update set
			section  = excluded.section,
			rating   = case when $4::int  is null then s.rating else nullif($4::int, 0)  end,
			notes    = case when $5::text is null then s.notes  else nullif($5::text, '') end,
			added_at = case when s.section <> excluded.section then now() else s.added_at end
		returning s.game_id, s.section, s.rating, s.notes, s.added_at
	)
	select
		exists (select 1 from target)                  as user_found,
		coalesce((select is_active from target), false) as user_active,
		written.game_id, written.section, written.rating, written.notes, written.added_at
	from (select 1) as single_row left join written on true`

func (repo *postgresRepository) AddToShelf(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error) {
	refCondition, refValue := userRefCondition(ref)

	var (
		userFound, userActive bool
		writtenRow            struct {
			GameID  *int64
			Section *string
			Rating  *int32
			Notes   *string
			AddedAt *time.Time
		}
	)
	err := repo.pool.QueryRow(ctx, fmt.Sprintf(addToShelfQuery, refCondition),
		refValue, input.GameID, string(section), input.Rating, input.Notes,
	).Scan(&userFound, &userActive, &writtenRow.GameID, &writtenRow.Section, &writtenRow.Rating, &writtenRow.Notes, &writtenRow.AddedAt)
	if err != nil {
		return nil, fmt.Errorf("add game %d to the shelf of user %s: %w", input.GameID, describeUserRef(ref), err)
	}

	switch {
	case !userFound:
		return nil, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	case !userActive:
		return nil, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrUserArchived)
	}

	return shelfRow{
		GameID:  *writtenRow.GameID,
		Section: *writtenRow.Section,
		Rating:  writtenRow.Rating,
		Notes:   writtenRow.Notes,
		AddedAt: *writtenRow.AddedAt,
	}.toDomain(), nil
}

// One statement tells apart "no such user", "archived user", "game was not on the shelf" and
// the actual removal.
const removeFromShelfQuery = `
	with target as (
		select u.id, u.is_active from users u where %s
	), removed as (
		delete from shelf_items s using target
		where s.user_id = target.id and target.is_active and s.game_id = $2
		returning s.game_id
	)
	select
		exists (select 1 from target)                  as user_found,
		coalesce((select is_active from target), false) as user_active,
		exists (select 1 from removed)                 as game_removed`

func (repo *postgresRepository) RemoveFromShelf(ctx context.Context, ref domain.UserRef, gameID int64) (bool, error) {
	refCondition, refValue := userRefCondition(ref)

	var userFound, userActive, gameRemoved bool
	if err := repo.pool.QueryRow(ctx, fmt.Sprintf(removeFromShelfQuery, refCondition), refValue, gameID).
		Scan(&userFound, &userActive, &gameRemoved); err != nil {
		return false, fmt.Errorf("remove game %d from the shelf of user %s: %w", gameID, describeUserRef(ref), err)
	}

	switch {
	case !userFound:
		return false, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	case !userActive:
		return false, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrUserArchived)
	}

	return gameRemoved, nil
}

func (repo *postgresRepository) GetShelf(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error) {
	refCondition, refValue := userRefCondition(ref)

	snapshotTx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, fmt.Errorf("begin read transaction: %w", err)
	}
	defer func() { _ = snapshotTx.Rollback(context.WithoutCancel(ctx)) }()

	var userFound bool
	if err := snapshotTx.QueryRow(ctx, `select exists (select 1 from users u where `+refCondition+`)`, refValue).Scan(&userFound); err != nil {
		return nil, 0, fmt.Errorf("find user %s: %w", describeUserRef(ref), err)
	}
	if !userFound {
		return nil, 0, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	}

	return readShelfPage(ctx, snapshotTx, ref, filters)
}

// GetUserWithShelf reads the user, a page of the shelf and the shelf total in one read-only
// REPEATABLE READ transaction, so that all three come from the same snapshot.
func (repo *postgresRepository) GetUserWithShelf(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) (*domain.User, []*domain.ShelfItem, int64, error) {
	snapshotTx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, 0, fmt.Errorf("begin read transaction: %w", err)
	}
	defer func() { _ = snapshotTx.Rollback(context.WithoutCancel(ctx)) }()

	user, err := readUser(ctx, snapshotTx, ref)
	if err != nil {
		return nil, nil, 0, err
	}

	items, shelfTotal, err := readShelfPage(ctx, snapshotTx, ref, filters)
	if err != nil {
		return nil, nil, 0, err
	}

	return user, items, shelfTotal, nil
}

// readShelfPage reads a page of the shelf and the number of items matching the section filter.
// Pass a transaction (not the pool) to get a page and a total from the same snapshot.
func readShelfPage(ctx context.Context, tx pgx.Tx, ref domain.UserRef, filters *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error) {
	refCondition, refValue := userRefCondition(ref)

	// $1 is the user, $2 the section (NULL = both sections)
	var sectionFilter *string
	var requestedPageSize, requestedOffset int32
	if filters != nil {
		if filters.Section != "" {
			sectionText := string(filters.Section)
			sectionFilter = &sectionText
		}
		requestedPageSize, requestedOffset = filters.Limit, filters.Offset
	}
	const shelfFromAndWhereTemplate = ` from shelf_items s join users u on u.id = s.user_id where %s and ($2::text is null or s.section = $2)`
	shelfFrom := fmt.Sprintf(shelfFromAndWhereTemplate, refCondition)

	rows, err := tx.Query(ctx,
		`select `+shelfColumns+shelfFrom+` order by s.added_at desc, s.game_id limit $3 offset $4`,
		refValue, sectionFilter, pageSizeWithDefaultAndMax(requestedPageSize), nonNegativeOffset(requestedOffset))
	if err != nil {
		return nil, 0, fmt.Errorf("query the shelf of user %s: %w", describeUserRef(ref), err)
	}

	shelfRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[shelfRow])
	if err != nil {
		return nil, 0, fmt.Errorf("scan the shelf of user %s: %w", describeUserRef(ref), err)
	}

	var total int64
	if err := tx.QueryRow(ctx, `select count(*)`+shelfFrom, refValue, sectionFilter).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count the shelf of user %s: %w", describeUserRef(ref), err)
	}

	items := make([]*domain.ShelfItem, 0, len(shelfRows))
	for _, storedRow := range shelfRows {
		items = append(items, storedRow.toDomain())
	}

	return items, total, nil
}
