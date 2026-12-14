package seed

import (
	"context"
	"strings"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

// only id and username matter to auth; the rest of the users fixture is ignored
const fixture = `{"users": [
	{"id": 1, "username": "nobody.doe981", "display_name": "Nobody", "shelf": []},
	{"id": 16, "username": "demo.collector", "is_active": true}
]}`

const (
	demoPassword  = "demo-password-for-tests"
	adminPassword = "admin-password-for-tests"
)

type fakeRepository struct {
	repository.Repository // the methods the seed does not use

	credentials map[int64]domain.Credentials
}

func (fake *fakeRepository) SaveCredentials(_ context.Context, credentials *domain.Credentials) error {
	fake.credentials[credentials.UserID] = *credentials
	return nil
}

func (fake *fakeRepository) GetCredentialsByUserID(_ context.Context, userID int64) (*domain.Credentials, error) {
	if stored, found := fake.credentials[userID]; found {
		return &stored, nil
	}
	return nil, repository.ErrNotFound
}

type fakeUsers struct {
	usernames map[int64]string
}

func (fake *fakeUsers) AddUser(ctx context.Context, username, _ string) (*domain.Account, error) {
	if _, err := fake.GetUserByUsername(ctx, username); err == nil {
		return nil, domain.ErrUsernameTaken
	}
	userID := int64(100)
	fake.usernames[userID] = username
	return &domain.Account{UserID: userID, Username: username, IsActive: true}, nil
}

func (fake *fakeUsers) GetUser(_ context.Context, userID int64) (*domain.Account, error) {
	if username, found := fake.usernames[userID]; found {
		return &domain.Account{UserID: userID, Username: username, IsActive: true}, nil
	}
	return nil, domain.ErrUserNotFound
}

func (fake *fakeUsers) GetUserByUsername(_ context.Context, username string) (*domain.Account, error) {
	for userID, stored := range fake.usernames {
		if strings.EqualFold(stored, username) {
			return &domain.Account{UserID: userID, Username: stored, IsActive: true}, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

var hasher = password.NewHasher(limiter.New(1))

func newSeededWorld() (*fakeRepository, *fakeUsers) {
	return &fakeRepository{credentials: map[int64]domain.Credentials{}},
		&fakeUsers{usernames: map[int64]string{1: "nobody.doe981", 16: "demo.collector"}}
}

func runSeed(store *fakeRepository, users *fakeUsers) error {
	_, err := Run(context.Background(), strings.NewReader(fixture), Passwords{Demo: demoPassword, Admin: adminPassword}, store, users, hasher)
	return err
}

func wantPassword(t *testing.T, stored domain.Credentials, secret string) {
	t.Helper()
	if matches, err := hasher.Verify(context.Background(), secret, stored.PasswordHash); err != nil || !matches {
		t.Errorf("%s does not have the expected password (%v)", stored.Username, err)
	}
}

func TestRun_GivesEveryUserOfTheFileTheDemoPasswordAndCreatesTheAdmin(t *testing.T) {
	store, users := newSeededWorld()

	for attempt := range 2 { // the seed can be repeated
		if err := runSeed(store, users); err != nil {
			t.Fatalf("run %d: %v", attempt+1, err)
		}
	}

	if len(store.credentials) != 3 {
		t.Fatalf("%d credentials, want 3", len(store.credentials))
	}
	for _, userID := range []int64{1, 16} {
		stored := store.credentials[userID]
		if stored.Username != users.usernames[userID] || stored.Role != domain.RoleUser {
			t.Errorf("user %d: %+v", userID, stored)
		}
		wantPassword(t, stored, demoPassword)
	}
	admin := store.credentials[100]
	if admin.Username != "admin" || admin.Role != domain.RoleAdmin {
		t.Errorf("admin: %+v", admin)
	}
	wantPassword(t, admin, adminPassword)
}

func TestRun_WritesNothingWhenTheUsersServiceDoesNotMatchTheFile(t *testing.T) {
	tests := map[string]map[int64]string{
		"users not loaded":               {},
		"another user under the id":      {1: "nobody.doe981", 16: "somebody.else"},
		"the last user of the file gone": {1: "nobody.doe981"},
	}
	for name, usernames := range tests {
		t.Run(name, func(t *testing.T) {
			store, users := newSeededWorld()
			users.usernames = usernames

			err := runSeed(store, users)

			if err == nil || !strings.Contains(err.Error(), "load the users first") {
				t.Errorf("err = %v, want one that says what to do", err)
			}
			if len(store.credentials) != 0 || len(users.usernames) != len(usernames) {
				t.Error("something was written")
			}
		})
	}
}

// Registration is open, so somebody may have taken the name before the first seed. Making that
// account the admin would hand the role to whoever is signed in to it.
func TestRun_DoesNotPromoteAnAccountSomebodyElseRegistered(t *testing.T) {
	store, users := newSeededWorld()
	users.usernames[50] = "Admin"
	store.credentials[50] = domain.Credentials{UserID: 50, Username: "Admin", PasswordHash: "theirs", Role: domain.RoleUser}

	err := runSeed(store, users)

	if err == nil || !strings.Contains(err.Error(), "admin") {
		t.Errorf("err = %v", err)
	}
	if len(store.credentials) != 1 || store.credentials[50].Role != domain.RoleUser {
		t.Errorf("credentials changed: %+v", store.credentials)
	}
}

func TestRun_NamesThePasswordOfAWrongLength(t *testing.T) {
	tests := map[string]Passwords{
		"AUTH_SEED_DEMO_PASSWORD":  {Demo: "short", Admin: adminPassword},
		"AUTH_SEED_ADMIN_PASSWORD": {Demo: demoPassword, Admin: strings.Repeat("a", 129)},
	}
	for variable, passwords := range tests {
		store, users := newSeededWorld()

		_, err := Run(context.Background(), strings.NewReader(fixture), passwords, store, users, hasher)

		if err == nil || !strings.Contains(err.Error(), variable) || len(store.credentials) != 0 {
			t.Errorf("%s: err = %v, %d credentials", variable, err, len(store.credentials))
		}
	}
}

func TestRun_RefusesAFileWithoutUsableUsers(t *testing.T) {
	for name, content := range map[string]string{"not JSON": "users", "no users": `{"users": []}`, "no id": `{"users": [{"username": "anna"}]}`} {
		store, users := newSeededWorld()

		_, err := Run(context.Background(), strings.NewReader(content), Passwords{Demo: demoPassword, Admin: adminPassword}, store, users, hasher)

		if err == nil || len(store.credentials) != 0 {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
