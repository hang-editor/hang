//go:build !windows && !js

package dap

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// TestHelperSetsid is not a test: run with HANG_DAP_SETSID set, it starts
// a program in a session of its own, as lldb-dap starts debugserver,
// prints its process id and waits.
func TestHelperSetsid(t *testing.T) {
	if os.Getenv("HANG_DAP_SETSID") == "" {
		t.Skip("a helper")
	}
	child := exec.Command("sleep", "60")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := child.Start(); err != nil {
		fmt.Println("error", err)
		os.Exit(1)
	}
	fmt.Println(child.Process.Pid)
	time.Sleep(60 * time.Second)
}

func TestKillGroupTakesEscapedChildren(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSetsid$")
	cmd.Env = append(os.Environ(), "HANG_DAP_SETSID=1")
	ownGroup(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewScanner(out)
	if !r.Scan() {
		t.Fatal("the helper said nothing")
	}
	pid, err := strconv.Atoi(r.Text())
	if err != nil {
		t.Fatalf("the helper said %q", r.Text())
	}
	defer syscall.Kill(pid, syscall.SIGKILL) // should the test fail
	killGroup(cmd)
	_ = cmd.Wait()
	for deadline := time.Now().Add(3 * time.Second); ; {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the program in its own session (%d) outlived the adapter", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
