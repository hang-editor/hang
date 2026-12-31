//go:build js

// This file stands in for fzf's src/util/util_unix.go when hang is built
// for the browser: web/build.sh copies fzf, keeps util_unix.go out of
// js builds and adds this file. fzf's matching only needs the package to
// compile, and the original starts processes in ways js/wasm lacks.

package util

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

type Executor struct {
	shell   string
	args    []string
	quote   string
	escaper *strings.Replacer
}

func NewExecutor(withShell string) *Executor {
	return &Executor{"sh", []string{"-c"}, "'", strings.NewReplacer("'", "'\\''")}
}

func (x *Executor) ExecCommand(command string, setpgid bool) *exec.Cmd {
	return exec.Command(x.shell, append(x.args, command)...)
}

func (x *Executor) QuoteEntry(entry string) string {
	return x.quote + x.escaper.Replace(entry) + x.quote
}

func (x *Executor) Become(stdin *os.File, environ []string, command string) {}

func KillCommand(cmd *exec.Cmd) error {
	return errors.New("no processes in the browser")
}

func IsWindows() bool { return false }

func SetNonblock(file *os.File, nonblock bool) {}

func Read(fd int, b []byte) (int, error) { return syscall.Read(fd, b) }

func SetStdin(file *os.File) {}
