package service

import (
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// validateLookupUsername rejects what cannot be looked up in the database. The rules for new
// usernames belong to the users service.
func validateLookupUsername(username string) error {
	switch {
	case username == "":
		return status.Error(codes.InvalidArgument, "username is required")
	case strings.ContainsRune(username, 0):
		return status.Error(codes.InvalidArgument, "username must not contain a NUL byte")
	}
	return nil
}
