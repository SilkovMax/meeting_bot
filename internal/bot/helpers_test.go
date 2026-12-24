package bot

import (
	"errors"
	"strings"
	"testing"

	"meeting-bot/internal/service"
)

func TestParseID(t *testing.T) {
	id, err := parseID("  789 ")
	if err != nil || id != 789 {
		t.Errorf("parseID failed: %v, %d", err, id)
	}

	_, err = parseID("abc")
	if err == nil {
		t.Error("expected error for non-numeric ID")
	}
}

func TestTruncate(t *testing.T) {
	// Короткая строка
	if truncate("hello") != "hello" {
		t.Error("short string should not be truncated")
	}

	// Длинная строка с кириллицей (проверка []rune)
	longStr := strings.Repeat("а", 4005)
	res := truncate(longStr)
	if len([]rune(res)) != 4003 { // 4000 + "..."
		t.Errorf("expected 4003 runes, got %d", len([]rune(res)))
	}
	if !strings.HasSuffix(res, "...") {
		t.Error("truncated string should end with '...'")
	}
}

func TestErrText(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{service.ErrMeetingNotFound, "meeting not found"},
		{service.ErrQueueFull, "queue is full, try again later"},
		{errors.New("some random error"), "error: some random error"},
	}

	for _, tt := range tests {
		if got := errText(tt.err); got != tt.want {
			t.Errorf("errText(%v) = %q; want %q", tt.err, got, tt.want)
		}
	}
}
