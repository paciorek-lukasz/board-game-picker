package postgres

import (
	"regexp"
	"sort"
	"strconv"
	"testing"
)

var placeholderRe = regexp.MustCompile(`\$(\d+)`)

// queryPlaceholders returns the distinct placeholder numbers ($1, $2, ...)
// used in q, sorted ascending.
func queryPlaceholders(t *testing.T, q string) []int {
	t.Helper()

	seen := make(map[int]struct{})
	for _, match := range placeholderRe.FindAllStringSubmatch(q, -1) {
		n, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("invalid placeholder %q: %v", match[0], err)
		}
		seen[n] = struct{}{}
	}

	numbers := make([]int, 0, len(seen))
	for n := range seen {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)

	return numbers
}

// assertPlaceholdersContiguous fails when placeholders are not exactly
// $1..$want. That catches the classic bug where a condition is added to the
// query but not to args (or vice versa).
func assertPlaceholdersContiguous(t *testing.T, q string, want int) {
	t.Helper()

	got := queryPlaceholders(t, q)
	if len(got) == 0 {
		t.Fatalf("query uses no placeholders:\n%s", q)
	}

	for i, n := range got {
		if n != i+1 {
			t.Fatalf("placeholders are not contiguous, got %v", got)
		}
	}

	if got[len(got)-1] != want {
		t.Fatalf("highest placeholder = %d, want %d", got[len(got)-1], want)
	}
}
