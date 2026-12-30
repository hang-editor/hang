//go:build unix

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReloadStopsSpawnedPrograms(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	m := withPlugins(t, configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.bindAll(config, [
		hang.Binding(hang.normal, "space l", "Long", fn(ctx) {
			[hang.Spawn(["sh", "-c", "sleep 30 & echo $! > %s; wait"], "", fn(later, out) { [hang.Notify("ended")] })]
		}),
	])
}
`, pidFile)), "x")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("space l")
	var pid int
	for start := time.Now(); pid == 0; time.Sleep(20 * time.Millisecond) {
		data, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		if time.Since(start) > 5*time.Second {
			t.Fatal("the program did not start")
		}
	}
	d.press(": " + keysOfText("config-reload") + " enter")
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the spawned program still runs after :config-reload")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if m.message == "ended" {
		t.Error("the old config's done function ran")
	}
}
