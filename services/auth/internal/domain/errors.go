package domain

import "errors"

// Answers of the users service.
var (
	ErrUsersUnavailable = errors.New("users service is unavailable")
	ErrUsernameTaken    = errors.New("username is taken")
	ErrUserNotFound     = errors.New("user not found")
)

// InvalidInputError is a value the users service refused. The message is meant for the client.
type InvalidInputError struct {
	Message string
}

func (invalidInput *InvalidInputError) Error() string { return invalidInput.Message }
