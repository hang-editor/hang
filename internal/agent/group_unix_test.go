//go:build !windows

package agent

// import (
// 	"os/exec"
// 	"syscall"
// 	"testing"
// )

// // The agent leads a session of its own, without hang's terminal: in a
// // background group of that terminal, the kernel stops it when what it
// // runs touches the terminal, and it waits forever.
// func TestAgentLeadsItsOwnSession(t *testing.T) {
// 	cmd := exec.Command("sleep", "30")
// 	newProcessGroup(cmd)
// 	if err := cmd.Start(); err != nil {
// 		t.Fatal(err)
// 	}
// 	defer func() {
// 		killProcessGroup(cmd)
// 		_ = cmd.Wait()
// 	}()
// 	sid, err := syscall.Getsid(cmd.Process.Pid)
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if sid != cmd.Process.Pid {
// 		t.Errorf("the agent is in session %d, not its own (%d)", sid, cmd.Process.Pid)
// 	}
// }
