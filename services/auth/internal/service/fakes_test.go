package service

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/usersclient"
)

var _ Users = (*usersclient.Client)(nil)

var testTime = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// fakeRepository keeps credentials in memory and records what happens to sessions. The rules
// of rotation are tested on PostgreSQL, so here a rotation only answers with rotateError.
type fakeRepository struct {
	repository.Repository // the methods the service does not use

	credentials     map[int64]domain.Credentials
	createdSessions []domain.NewSession
	tokenOwner      int64 // owner of the token the test presents; 0 = no such token
	rotateError     error
	rotatedHashes   [][]byte
	deletedHashes   [][]byte
}

func (fake *fakeRepository) CreateCredentials(_ context.Context, credentials *domain.Credentials) error {
	for _, stored := range fake.credentials {
		if stored.UserID == credentials.UserID || strings.EqualFold(stored.Username, credentials.Username) {
			return repository.ErrAlreadyExists
		}
	}
	fake.credentials[credentials.UserID] = *credentials
	return nil
}

func (fake *fakeRepository) GetCredentialsByUsername(_ context.Context, username string) (*domain.Credentials, error) {
	for _, stored := range fake.credentials {
		if strings.EqualFold(stored.Username, username) {
			return &stored, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (fake *fakeRepository) GetCredentialsByUserID(_ context.Context, userID int64) (*domain.Credentials, error) {
	if stored, found := fake.credentials[userID]; found {
		return &stored, nil
	}
	return nil, repository.ErrNotFound
}

func (fake *fakeRepository) SetRole(_ context.Context, userID int64, role domain.Role) error {
	stored, found := fake.credentials[userID]
	if !found {
		return repository.ErrNotFound
	}
	stored.Role = role
	fake.credentials[userID] = stored
	return nil
}

func (fake *fakeRepository) CreateSession(_ context.Context, newSession *domain.NewSession) error {
	fake.createdSessions = append(fake.createdSessions, *newSession)
	return nil
}

func (fake *fakeRepository) FindRefreshToken(context.Context, []byte) (int64, error) {
	if fake.tokenOwner == 0 {
		return 0, repository.ErrNotFound
	}
	return fake.tokenOwner, nil
}

func (fake *fakeRepository) RotateRefreshToken(_ context.Context, usedHash []byte, _ *domain.NewRefreshToken, _ time.Time) error {
	fake.rotatedHashes = append(fake.rotatedHashes, bytes.Clone(usedHash))
	return fake.rotateError
}

func (fake *fakeRepository) DeleteSession(_ context.Context, tokenHash []byte) error {
	fake.deletedHashes = append(fake.deletedHashes, bytes.Clone(tokenHash))
	return nil
}

// fakeUsers stands for the users service.
type fakeUsers struct {
	accounts    map[int64]domain.Account
	unavailable bool
	addError    error
	addedCount  int
}

func (fake *fakeUsers) AddUser(_ context.Context, username, _ string) (*domain.Account, error) {
	if fake.unavailable {
		return nil, domain.ErrUsersUnavailable
	}
	if fake.addError != nil {
		return nil, fake.addError
	}
	for _, account := range fake.accounts {
		if strings.EqualFold(account.Username, username) {
			return nil, domain.ErrUsernameTaken
		}
	}
	fake.addedCount++
	added := domain.Account{UserID: int64(100 + fake.addedCount), Username: username, IsActive: true}
	fake.accounts[added.UserID] = added
	return &added, nil
}

func (fake *fakeUsers) GetUser(_ context.Context, userID int64) (*domain.Account, error) {
	if fake.unavailable {
		return nil, domain.ErrUsersUnavailable
	}
	if account, found := fake.accounts[userID]; found {
		return &account, nil
	}
	return nil, domain.ErrUserNotFound
}

func (fake *fakeUsers) GetUserByUsername(_ context.Context, username string) (*domain.Account, error) {
	if fake.unavailable {
		return nil, domain.ErrUsersUnavailable
	}
	for _, account := range fake.accounts {
		if strings.EqualFold(account.Username, username) {
			return &account, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

type testService struct {
	*Service
	repository *fakeRepository
	users      *fakeUsers
	publicKey  ed25519.PublicKey
	logs       *bytes.Buffer
}

func newTestService(t *testing.T) testService {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	fakeStore := &fakeRepository{credentials: map[int64]domain.Credentials{}}
	users := &fakeUsers{accounts: map[int64]domain.Account{}}
	logs := &bytes.Buffer{}

	authService, err := New(fakeStore, users, password.NewHasher(limiter.New(1)), token.NewIssuer(privateKey),
		func() time.Time { return testTime }, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return testService{Service: authService, repository: fakeStore, users: users, publicKey: publicKey, logs: logs}
}

func wantCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Errorf("got %v, want code %v", err, code)
	}
}
