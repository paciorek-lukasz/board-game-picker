package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const upsertUserQuery = `
	insert into users (id, username, display_name, bio, country, joined_at, is_active)
	values ($1, $2, $3, $4, $5, $6, $7)
	on conflict (id) do update set
		username = excluded.username,
		display_name = excluded.display_name,
		bio = excluded.bio,
		country = excluded.country,
		joined_at = excluded.joined_at,
		is_active = excluded.is_active`

const deleteShelvesQuery = `delete from shelf_items where user_id = any($1)`

const insertShelfItemQuery = `
	insert into shelf_items (user_id, game_id, section, rating, notes, added_at)
	values ($1, $2, $3, $4, $5, $6)`

// Ids come from the fixture, so the identity sequence has to catch up,
// otherwise the first AddUser would try to reuse id 1.
const syncUsersSequenceQuery = `select setval(pg_get_serial_sequence('users', 'id'), (select max(id) from users))`

// loadUsers stores the users and their shelves in one transaction (all or nothing).
//
// Users are upserted by id. The shelf of every user of the fixture is replaced as a whole, so
// that after the load the database matches the fixture exactly; users that are not in the
// fixture, and their shelves, are not touched.
func loadUsers(ctx context.Context, conn *pgx.Conn, users []user) error {
	transaction, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer transaction.Rollback(context.Background()) //nolint:errcheck // no-op after commit

	userIDs := make([]int64, 0, len(users))
	batch := &pgx.Batch{}
	for _, loadedUser := range users {
		userIDs = append(userIDs, loadedUser.ID)
		batch.Queue(upsertUserQuery,
			loadedUser.ID, loadedUser.Username, loadedUser.DisplayName, loadedUser.Bio, loadedUser.Country,
			loadedUser.JoinedAt, loadedUser.IsActive)
	}
	if err := runBatch(ctx, transaction, batch, func(position int, err error) error {
		return upsertUserError(users[position], err)
	}); err != nil {
		return err
	}

	if _, err := transaction.Exec(ctx, deleteShelvesQuery, userIDs); err != nil {
		return fmt.Errorf("delete old shelves: %w", err)
	}

	shelfBatch := &pgx.Batch{}
	var shelfOwners []user // the user of each queued item, for error messages
	for _, loadedUser := range users {
		for _, item := range loadedUser.Shelf {
			shelfBatch.Queue(insertShelfItemQuery, loadedUser.ID, item.GameID, item.Section, item.Rating, item.Notes, item.AddedAt)
			shelfOwners = append(shelfOwners, loadedUser)
		}
	}
	if err := runBatch(ctx, transaction, shelfBatch, func(position int, err error) error {
		return fmt.Errorf("insert shelf item of user %d %q: %w", shelfOwners[position].ID, shelfOwners[position].Username, err)
	}); err != nil {
		return err
	}

	if _, err := transaction.Exec(ctx, syncUsersSequenceQuery); err != nil {
		return fmt.Errorf("sync id sequence: %w", err)
	}

	if err := transaction.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

// runBatch sends the batch and stops at the first failed statement; describeFailure turns
// the failure of the statement at the given position into the returned error.
func runBatch(ctx context.Context, transaction pgx.Tx, batch *pgx.Batch, describeFailure func(position int, err error) error) error {
	if batch.Len() == 0 {
		return nil
	}

	results := transaction.SendBatch(ctx, batch)
	for position := 0; position < batch.Len(); position++ {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return describeFailure(position, err)
		}
	}
	if err := results.Close(); err != nil {
		return fmt.Errorf("close batch: %w", err)
	}
	return nil
}

func upsertUserError(failedUser user, err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" {
		return fmt.Errorf("user %d %q conflicts with an existing user (usernames are unique, "+
			"case-insensitively; is the same name stored under a different id?): %w", failedUser.ID, failedUser.Username, err)
	}

	return fmt.Errorf("upsert user %d %q: %w", failedUser.ID, failedUser.Username, err)
}
