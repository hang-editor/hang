package shell

import (
	"runtime"
	"slices"
	"testing"
)

func TestShellChoice(t *testing.T) {
	t.Setenv("SHELL", "/my/shell")
	if got := Interactive(); got != "/my/shell" {
		t.Errorf("Interactive with SHELL set: %q", got)
	}
	want := []string{"sh", "-c", "echo hi"}
	if runtime.GOOS == "windows" {
		want = []string{"cmd", "/C", "echo hi"}
	}
	if got := Command("echo hi"); !slices.Equal(got, want) {
		t.Errorf("Command: %q", got)
	}
}
