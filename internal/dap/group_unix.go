//go:build !windows && !js

package dap

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// ownGroup runs cmd in a process group of its own.
func ownGroup(cmd *exec.Cmd) {
	// A session of its own, which is a group of its own without hang's
	// terminal: in a background group of that terminal, the kernel stops
	// a program that touches it (SIGTTOU, SIGTTIN), and it waits forever.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// killGroup kills cmd and every program it started, those that left its
// process group included (lldb-dap starts debugserver in a session of
// its own).
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	others := descendants(cmd.Process.Pid)
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	killAll(others)
}

// killAll kills the processes pids.
func killAll(pids []int) {
	for _, p := range pids {
		_ = syscall.Kill(p, syscall.SIGKILL)
	}
}

// descendants lists the processes of the group led by pid and the
// processes they started, wherever those went; nil when ps fails.
func descendants(pid int) []int {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,pgid=").Output()
	if err != nil {
		return nil
	}
	type proc struct{ pid, ppid, pgid int }
	var procs []proc
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		var p proc
		var errs [3]error
		p.pid, errs[0] = strconv.Atoi(f[0])
		p.ppid, errs[1] = strconv.Atoi(f[1])
		p.pgid, errs[2] = strconv.Atoi(f[2])
		if errs[0] == nil && errs[1] == nil && errs[2] == nil {
			procs = append(procs, p)
		}
	}
	// Only the group's processes seed it: a process id reused since the
	// adapter exited leads no group of ours.
	in := map[int]bool{}
	for _, p := range procs {
		if p.pgid == pid {
			in[p.pid] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for _, p := range procs {
			if !in[p.pid] && in[p.ppid] {
				in[p.pid], grew = true, true
			}
		}
	}
	var pids []int
	for p := range in {
		if p != pid {
			pids = append(pids, p)
		}
	}
	return pids
}
