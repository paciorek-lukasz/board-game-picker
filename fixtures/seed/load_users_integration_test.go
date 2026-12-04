//go:build integration

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const usersMigrationsDirectory = "../../services/users/migrations"

// One PostgreSQL container is shared by all integration tests in this package
// (testcontainers' reaper removes it when the test process exits).
var (
	sharedOnce sync.Once
	sharedDSN  string
	sharedErr  error
)

// newConnectionToEmptyUsersDatabase returns a connection to a real PostgreSQL with the users
// schema applied from the migration files of the users service, and with no users.
func newConnectionToEmptyUsersDatabase(t *testing.T) *pgx.Conn {
	t.Helper()

	sharedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("users"), tcpostgres.WithUsername("users"), tcpostgres.WithPassword("users"),
			testcontainers.WithWaitStrategy(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute),
			),
		)
		if err != nil {
			sharedErr = err
			return
		}
		if sharedDSN, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
			sharedErr = err
			return
		}

		sharedErr = applyUsersMigrations(ctx)
	})
	if sharedErr != nil {
		t.Fatalf("start test database: %v", sharedErr)
	}

	conn, err := pgx.Connect(context.Background(), sharedDSN)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	if _, err := conn.Exec(context.Background(), `truncate users restart identity cascade`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	return conn
}

func applyUsersMigrations(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, sharedDSN)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	migrationFiles, err := filepath.Glob(filepath.Join(usersMigrationsDirectory, "*.up.sql"))
	if err != nil {
		return err
	}
	sort.Strings(migrationFiles)
	for _, migrationFile := range migrationFiles {
		migrationSQL, err := os.ReadFile(migrationFile)
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, string(migrationSQL)); err != nil {
			return errors.Join(errors.New("apply "+migrationFile), err)
		}
	}
	return nil
}

func at(day int) time.Time { return time.Date(2025, 1, day, 12, 0, 0, 0, time.UTC) }

func sampleUsers() []user {
	return []user{
		{
			ID: 1, Username: "Anna_K", DisplayName: "Anna K.", Bio: "line one\nline two", Country: "Poland", JoinedAt: at(1), IsActive: true,
			Shelf: []shelfItem{
				{GameID: 11, Section: "owned", Rating: ptr(int32(8)), Notes: ptr("great"), AddedAt: at(2)},
				{GameID: 12, Section: "wishlist", AddedAt: at(3)},
			},
		},
		{ID: 2, Username: "bartek", DisplayName: "Bartek", JoinedAt: at(4), IsActive: false, Shelf: []shelfItem{
			{GameID: 11, Section: "wishlist", Rating: ptr(int32(5)), AddedAt: at(5)},
		}},
		{ID: 3, Username: "celina", JoinedAt: at(6), IsActive: true}, // no shelf
	}
}

func countRows(t *testing.T, conn *pgx.Conn, table string) int {
	t.Helper()
	var count int
	if err := conn.QueryRow(context.Background(), `select count(*) from `+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestLoadUsers_StoresUsersAndTheirShelves(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)

	if err := loadUsers(context.Background(), conn, sampleUsers()); err != nil {
		t.Fatalf("loadUsers: %v", err)
	}

	if users, items := countRows(t, conn, "users"), countRows(t, conn, "shelf_items"); users != 3 || items != 3 {
		t.Fatalf("stored %d users and %d shelf items, want 3 and 3", users, items)
	}

	var username, displayName, bio, country string
	var joinedAt time.Time
	var isActive bool
	if err := conn.QueryRow(context.Background(),
		`select username, display_name, bio, country, joined_at, is_active from users where id = 1`).
		Scan(&username, &displayName, &bio, &country, &joinedAt, &isActive); err != nil {
		t.Fatalf("read user 1: %v", err)
	}
	if username != "Anna_K" || displayName != "Anna K." || bio != "line one\nline two" || country != "Poland" ||
		!joinedAt.Equal(at(1)) || !isActive {
		t.Errorf("user 1 = %q %q %q %q %v %v, want the fixture values", username, displayName, bio, country, joinedAt, isActive)
	}

	var section string
	var rating *int32
	var notes *string
	var addedAt time.Time
	if err := conn.QueryRow(context.Background(),
		`select section, rating, notes, added_at from shelf_items where user_id = 1 and game_id = 11`).
		Scan(&section, &rating, &notes, &addedAt); err != nil {
		t.Fatalf("read shelf item: %v", err)
	}
	if section != "owned" || rating == nil || *rating != 8 || notes == nil || *notes != "great" || !addedAt.Equal(at(2)) {
		t.Errorf("shelf item = %q %v %v %v, want owned, 8, great, the fixture time", section, rating, notes, addedAt)
	}

	var archivedFlag bool
	if err := conn.QueryRow(context.Background(), `select is_active from users where id = 2`).Scan(&archivedFlag); err != nil || archivedFlag {
		t.Errorf("user 2 is_active = %v (err %v), want false: archived users are loaded as archived", archivedFlag, err)
	}
}

func TestLoadUsers_RunningTwiceGivesTheSameState(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)
	for run := 0; run < 2; run++ {
		if err := loadUsers(context.Background(), conn, sampleUsers()); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}

	if users, items := countRows(t, conn, "users"), countRows(t, conn, "shelf_items"); users != 3 || items != 3 {
		t.Errorf("after two runs: %d users and %d shelf items, want 3 and 3", users, items)
	}
}

func TestLoadUsers_ChangesInTheFixtureReplaceTheStoredData(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)
	if err := loadUsers(context.Background(), conn, sampleUsers()); err != nil {
		t.Fatalf("first load: %v", err)
	}

	changedUsers := sampleUsers()
	changedUsers[0].Bio = "new bio"
	changedUsers[0].Shelf = []shelfItem{{GameID: 99, Section: "wishlist", AddedAt: at(9)}} // 11 and 12 are gone
	changedUsers[1].IsActive = true
	if err := loadUsers(context.Background(), conn, changedUsers); err != nil {
		t.Fatalf("second load: %v", err)
	}

	var bio string
	if err := conn.QueryRow(context.Background(), `select bio from users where id = 1`).Scan(&bio); err != nil || bio != "new bio" {
		t.Errorf("bio = %q (err %v), want the changed value", bio, err)
	}
	rows, err := conn.Query(context.Background(), `select game_id from shelf_items where user_id = 1 order by game_id`)
	if err != nil {
		t.Fatalf("read shelf: %v", err)
	}
	gameIDs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(gameIDs) != 1 || gameIDs[0] != 99 {
		t.Errorf("shelf of user 1 = %v (err %v), want only game 99: the shelf is replaced as a whole", gameIDs, err)
	}
	var restored bool
	if err := conn.QueryRow(context.Background(), `select is_active from users where id = 2`).Scan(&restored); err != nil || !restored {
		t.Errorf("user 2 is_active = %v (err %v), want true after the change", restored, err)
	}
}

func TestLoadUsers_DoesNotTouchUsersThatAreNotInTheFixture(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)
	if _, err := conn.Exec(context.Background(), `
		insert into users (id, username) values (500, 'manual');
		insert into shelf_items (user_id, game_id, section) values (500, 7, 'owned')`); err != nil {
		t.Fatalf("insert a user outside the fixture: %v", err)
	}

	if err := loadUsers(context.Background(), conn, sampleUsers()); err != nil {
		t.Fatalf("loadUsers: %v", err)
	}

	var shelfOfManualUser int
	if err := conn.QueryRow(context.Background(), `select count(*) from shelf_items where user_id = 500`).Scan(&shelfOfManualUser); err != nil || shelfOfManualUser != 1 {
		t.Errorf("shelf of the user outside the fixture has %d items (err %v), want it untouched (1)", shelfOfManualUser, err)
	}
}

func TestLoadUsers_NewUsersGetIDsAboveTheLoadedOnes(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)
	if err := loadUsers(context.Background(), conn, sampleUsers()); err != nil {
		t.Fatalf("loadUsers: %v", err)
	}

	// a user added later through the service must not collide with the loaded ids 1-3
	var newID int64
	if err := conn.QueryRow(context.Background(), `insert into users (username) values ('added.later') returning id`).Scan(&newID); err != nil {
		t.Fatalf("insert a user after the load: %v", err)
	}
	if newID <= 3 {
		t.Errorf("new user id = %d, want above 3 (the sequence has to catch up with the fixture ids)", newID)
	}
}

func TestLoadUsers_AFailureLeavesNothingBehind(t *testing.T) {
	conn := newConnectionToEmptyUsersDatabase(t)
	// "anna" is taken by another id, so the second user of the fixture cannot be stored
	if _, err := conn.Exec(context.Background(), `insert into users (id, username) values (50, 'ANNA')`); err != nil {
		t.Fatalf("insert the conflicting user: %v", err)
	}
	conflictingFixture := []user{
		{ID: 1, Username: "first", JoinedAt: at(1), IsActive: true, Shelf: []shelfItem{{GameID: 1, Section: "owned", AddedAt: at(1)}}},
		{ID: 2, Username: "anna", JoinedAt: at(1), IsActive: true},
	}

	err := loadUsers(context.Background(), conn, conflictingFixture)

	var postgresError *pgconn.PgError
	if err == nil || !errors.As(err, &postgresError) || !strings.Contains(err.Error(), "anna") {
		t.Fatalf("err = %v, want a unique violation that names the username", err)
	}
	if users, items := countRows(t, conn, "users"), countRows(t, conn, "shelf_items"); users != 1 || items != 0 {
		t.Errorf("%d users and %d shelf items after the failed load, want only the pre-existing user and no shelf (nothing is half-loaded)", users, items)
	}
}
