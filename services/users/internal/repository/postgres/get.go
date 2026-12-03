package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// rowsQuerier is satisfied by both the pool and a transaction, so that the same read code
// can run on its own or inside a consistent snapshot.
type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (repo *postgresRepository) GetUser(ctx context.Context, ref domain.UserRef) (*domain.User, error) {
	return readUser(ctx, repo.pool, ref)
}

func readUser(ctx context.Context, querier rowsQuerier, ref domain.UserRef) (*domain.User, error) {
	refCondition, refValue := userRefCondition(ref)

	rows, err := querier.Query(ctx, `select `+userColumns+` from users u where `+refCondition, refValue)
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}

	foundRow, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[userRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("scan user %s: %w", describeUserRef(ref), err)
	}

	return foundRow.toDomain(), nil
}

// describeUserRef is used in error messages (which stay in the server log).
func describeUserRef(ref domain.UserRef) string {
	if ref.ID != 0 {
		return fmt.Sprintf("id=%d", ref.ID)
	}
	return fmt.Sprintf("username=%q", ref.Username)
}

// userRefCondition returns the WHERE condition that selects the referenced user and its
// argument, which the caller binds as $1.
func userRefCondition(ref domain.UserRef) (string, any) {
	if ref.ID != 0 {
		return `u.id = $1`, ref.ID
	}
	return `lower(u.username) = lower($1)`, ref.Username
}

func (repo *postgresRepository) GetUsers(ctx context.Context, filters *repository.UserFilters) ([]*domain.User, int64, error) {
	// One read-only REPEATABLE READ transaction: the page and the total are
	// computed from the same snapshot, even if users change in between.
	snapshotTx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, fmt.Errorf("begin read transaction: %w", err)
	}
	// read-only transaction: nothing is lost if the rollback fails; WithoutCancel releases
	// the connection even when the request was canceled
	defer func() { _ = snapshotTx.Rollback(context.WithoutCancel(ctx)) }()

	whereClause, filterArgs := buildUsersWhereClause(filters)

	var requestedUsersPageSize, requestedUsersOffset int32
	if filters != nil {
		requestedUsersPageSize, requestedUsersOffset = filters.Limit, filters.Offset
	}

	pagingClause := fmt.Sprintf(` limit $%d offset $%d`, len(filterArgs)+1, len(filterArgs)+2)
	pageQueryArgs := append(append([]any{}, filterArgs...), pageSizeWithDefaultAndMax(requestedUsersPageSize), nonNegativeOffset(requestedUsersOffset))

	rows, err := snapshotTx.Query(ctx, `select `+userColumns+` from users u`+whereClause+` order by `+buildUsersOrderByClause(filters)+pagingClause, pageQueryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query users: %w", err)
	}

	userRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[userRow])
	if err != nil {
		return nil, 0, fmt.Errorf("scan users: %w", err)
	}

	var total int64
	if err := snapshotTx.QueryRow(ctx, `select count(*) from users u`+whereClause, filterArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	users := make([]*domain.User, 0, len(userRows))
	for _, storedRow := range userRows {
		users = append(users, storedRow.toDomain())
	}

	return users, total, nil
}

// buildUsersWhereClause builds the WHERE clause (with a leading space, or empty) and its arguments
// from the filters; unset filters add nothing.
func buildUsersWhereClause(filters *repository.UserFilters) (string, []any) {
	if filters == nil {
		return "", nil
	}

	var (
		sqlConditions []string
		queryArgs     []any
	)
	addCondition := func(conditionTemplate string, argument any) {
		queryArgs = append(queryArgs, argument)
		sqlConditions = append(sqlConditions, fmt.Sprintf(conditionTemplate, len(queryArgs)))
	}

	if filters.UsernameContains != "" {
		addCondition(`u.username ilike $%d`, "%"+escapeLikePattern(filters.UsernameContains)+"%")
	}
	if len(filters.Countries) > 0 {
		addCondition(`lower(u.country) = any (select lower(c) from unnest($%d::text[]) as c)`, filters.Countries)
	}
	if filters.IsActive != nil {
		addCondition(`u.is_active = $%d`, *filters.IsActive)
	}

	if len(sqlConditions) == 0 {
		return "", nil
	}
	return " where " + strings.Join(sqlConditions, " and "), queryArgs
}

// escapeLikePattern makes %, _ and \ in a user-supplied fragment match literally in LIKE/ILIKE.
func escapeLikePattern(fragment string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(fragment)
}

// buildUsersOrderByClause returns the ORDER BY expression. The sort keys are fixed strings chosen
// by the enum, never taken from the request. Ties are always broken by id.
func buildUsersOrderByClause(filters *repository.UserFilters) string {
	if filters == nil {
		return "u.id asc"
	}

	sortDirection := "asc"
	if filters.SortOrder == domain.SortOrderDesc {
		sortDirection = "desc"
	}

	switch filters.SortBy {
	case domain.UserSortByUsername:
		return "lower(u.username) " + sortDirection + ", u.id " + sortDirection
	case domain.UserSortByJoinedAt:
		return "u.joined_at " + sortDirection + ", u.id " + sortDirection
	default:
		return "u.id " + sortDirection
	}
}

const (
	defaultPageSize = 50
	maxPageSize     = 500
)

// pageSizeWithDefaultAndMax turns the requested page size into the one that is used:
// 0 or less means the default, anything above the maximum is cut down to it.
func pageSizeWithDefaultAndMax(requestedPageSize int32) int32 {
	if requestedPageSize <= 0 {
		return defaultPageSize
	}
	return min(requestedPageSize, maxPageSize)
}

func nonNegativeOffset(requestedOffset int32) int32 {
	return max(requestedOffset, 0)
}
