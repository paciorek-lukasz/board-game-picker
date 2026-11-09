package postgres

import (
	"strings"
	"testing"
)

func TestDeleteGameQuery(t *testing.T) {
	if !strings.HasPrefix(deleteGameQuery, "delete from games") {
		t.Fatalf("unexpected delete query: %s", deleteGameQuery)
	}
	if !strings.Contains(deleteGameQuery, "where id = $1") {
		t.Fatalf("delete query must filter by id: %s", deleteGameQuery)
	}

	assertPlaceholdersContiguous(t, deleteGameQuery, 1)
}
