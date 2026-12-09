package main

import (
	"strings"
	"testing"
)

func TestNewLogger_RejectsAnUnknownLevel(t *testing.T) {
	if _, err := newLogger("verbose"); err == nil || !strings.Contains(err.Error(), "RECOMMEND_LOG_LEVEL") {
		t.Errorf("err = %v, want an error that names RECOMMEND_LOG_LEVEL", err)
	}

	for _, level := range []string{"debug", "info", "warn", "error"} {
		if _, err := newLogger(level); err != nil {
			t.Errorf("newLogger(%q): %v", level, err)
		}
	}
}
