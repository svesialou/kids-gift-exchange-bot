package bot

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestParseDayMonth(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"15.12", "2026-12-15", true},
		{"5.1", "2027-01-05", true},
		{"05/01", "2027-01-05", true},
		{"01.12", "2026-12-01", true},
		{"32.12", "", false},
		{"завтра", "", false},
	}
	for _, tt := range tests {
		got, ok := parseDayMonth(tt.in, now)
		if ok != tt.ok || (ok && got.Format("2006-01-02") != tt.want) {
			t.Errorf("%q: want %s/%v, got %s/%v", tt.in, tt.want, tt.ok, got.Format("2006-01-02"), ok)
		}
	}
}

func TestFeedbackHelpers(t *testing.T) {
	if got := feedbackPhotoFileID([]tgbotapi.PhotoSize{{FileID: "small"}, {FileID: "large"}}); got != "large" {
		t.Errorf("photo file id: want large, got %q", got)
	}
	if got := feedbackPhotoFileID(nil); got != "" {
		t.Errorf("photo file id empty: want %q, got %q", "", got)
	}

	header := "💌 Заголовок"
	// header (10 runes) + "\n\n" (2) must fit the 1024-rune caption limit together with the caption.
	fill := strings.Repeat("ж", 1024-len([]rune(header))-2)
	tests := []struct {
		caption string
		want    string
	}{
		{"", header},
		{"   ", header},
		{fill, header + "\n\n" + fill},
		{fill + "ж", header},
	}
	for _, tt := range tests {
		if got := combineCaption(header, tt.caption); got != tt.want {
			t.Errorf("combineCaption(%q): want %q, got %q", tt.caption, tt.want, got)
		}
	}

	texts := []struct {
		in   string
		want bool
	}{
		{strings.Repeat("а", 2000), false},
		{strings.Repeat("а", 2001), true},
	}
	for _, tt := range texts {
		if got := feedbackTextTooLong(tt.in); got != tt.want {
			t.Errorf("feedbackTextTooLong(%d runes): want %v, got %v", utf8.RuneCountInString(tt.in), tt.want, got)
		}
	}
}
