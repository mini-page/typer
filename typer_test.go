package main

import (
	"testing"
	"time"
)

func TestThemesAndQuotesAvailable(t *testing.T) {
	if len(Themes) == 0 {
		t.Fatal("expected at least one theme")
	}
	if len(quotes) == 0 {
		t.Fatal("expected built-in quotes to be non-empty")
	}
}

func TestHistoryAddSession(t *testing.T) {
	h := &History{Sessions: []Session{}}
	h.Sessions = append(h.Sessions, Session{
		WPM:        72.5,
		RawWPM:     76.0,
		Accuracy:   96.5,
		Errors:     3,
		Characters: 150,
		Duration:   30,
		Date:       time.Now(),
		Content:    "Quotes",
		Difficulty: "Normal",
	})
	if len(h.Sessions) != 1 || h.Sessions[0].WPM != 72.5 {
		t.Fatalf("unexpected session state: %+v", h.Sessions)
	}
}
