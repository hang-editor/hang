package editor

import (
	"testing"
	"time"
)

func TestEarlierAndLaterByTime(t *testing.T) {
	e := NewHelix("")
	now := time.Now()
	e.history.Now = func() time.Time { return now }
	// Three edits, made at 1, 5 and 10 minutes.
	texts := []string{e.Text().String()}
	for i, wait := range []time.Duration{time.Minute, 4 * time.Minute, 5 * time.Minute} {
		now = now.Add(wait)
		e.HandleKeys("i " + string(rune('a'+i)) + " esc")
		texts = append(texts, e.Text().String())
	}
	want := func(what, text string) {
		t.Helper()
		if got := e.Text().String(); got != text {
			t.Errorf("%s: %q, want %q", what, got, text)
		}
	}
	e.EarlierBy(4 * time.Minute) // from 10 to 6: the edit at 5 is closest
	want("4 minutes earlier", texts[2])
	e.EarlierBy(time.Hour) // before everything: the original text
	want("an hour earlier", texts[0])
	e.EarlierBy(time.Minute)
	if e.Message != "Already at oldest change" {
		t.Errorf("message %q", e.Message)
	}
	e.LaterBy(2 * time.Minute) // the edit at 1 minute is closest to 2
	want("2 minutes later", texts[1])
	e.LaterBy(time.Hour)
	want("an hour later", texts[3])
	e.Message = ""
	e.LaterBy(time.Minute)
	if e.Message != "Already at newest change" {
		t.Errorf("message %q", e.Message)
	}
}
