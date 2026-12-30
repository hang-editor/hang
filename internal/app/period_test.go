package app

import (
	"testing"
	"time"
)

func TestParsePeriod(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"90s": 90 * time.Second, "5m": 5 * time.Minute, "1h30m": 90 * time.Minute, "1h 30m": 90 * time.Minute,
		"2d": 48 * time.Hour, "1d12h": 36 * time.Hour,
	} {
		if got, err := parsePeriod(in); err != nil || got != want {
			t.Errorf("%q: %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"x", "5", "d", "3dx"} {
		if _, err := parsePeriod(in); err == nil {
			t.Errorf("%q parsed", in)
		}
	}
}

func TestEarlierCommand(t *testing.T) {
	m, err := Open(nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 40, 8)
	d := drive(t, m)
	d.press("i a esc i b esc")
	cmdline(m, "earlier 1")
	if got := m.b.ed.Text().String(); got != "a\n" && got != "a" {
		t.Errorf("one step back: %q", got)
	}
	cmdline(m, "later 1h")
	if got := m.b.ed.Text().String(); got != "ab\n" && got != "ab" {
		t.Errorf("an hour later: %q", got)
	}
	cmdline(m, "earlier 1h")
	if got := m.b.ed.Text().String(); got != "\n" && got != "" {
		t.Errorf("an hour back: %q", got)
	}
	cmdline(m, "earlier soon")
	if !m.isError || m.message != ":earlier takes a number of steps or a time period, as 5m or 1h30m" {
		t.Errorf("message %q", m.message)
	}
}
