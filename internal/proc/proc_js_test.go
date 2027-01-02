//go:build js

package proc

import (
	"bytes"
	"io"
	"os/exec"
	"slices"
	"strings"
	"syscall/js"
	"testing"
	"time"
)

// The programs the fake page runs, as web/hang-worker.js would:
//
//	echo      writes back what it reads, and exits when its input closes
//	chatty    writes 200 numbered lines to stdout, oops to stderr, exits 3
//	quick     exits 0 while hangSpawn still runs, before Start returns
//	sleep     runs until it is killed, then exits 137
//	env       writes its environment, a variable a line
//
// Anything else makes hangSpawn throw.
func TestMain(m *testing.M) {
	js.Global().Set("hangCanRun", js.FuncOf(func(_ js.Value, args []js.Value) any {
		switch args[0].String() {
		case "echo", "chatty", "quick", "sleep", "env":
			return true
		}
		return false
	}))
	spawn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		argv, handlers := args[0], args[3]
		send := func(stream, text string) {
			arr := js.Global().Get("Uint8Array").New(len(text))
			js.CopyBytesToJS(arr, []byte(text))
			handlers.Call(stream, arr)
		}
		exit := func(code int) { handlers.Call("exit", code) }
		later := func(f func()) { go func() { time.Sleep(time.Millisecond); f() }() }
		handle := map[string]any{}
		nop := js.FuncOf(func(js.Value, []js.Value) any { return nil })
		handle["write"], handle["closeStdin"], handle["kill"] = nop, nop, nop
		switch name := argv.Index(0).String(); name {
		case "echo":
			handle["write"] = js.FuncOf(func(_ js.Value, a []js.Value) any {
				b := make([]byte, a[0].Length())
				js.CopyBytesToGo(b, a[0])
				later(func() { send("stdout", string(b)) })
				return nil
			})
			handle["closeStdin"] = js.FuncOf(func(js.Value, []js.Value) any { later(func() { exit(0) }); return nil })
		case "chatty":
			later(func() {
				for i := range 200 {
					send("stdout", strings.Repeat("x", i%7)+"\n")
				}
				send("stderr", "oops")
				exit(3)
			})
		case "quick":
			exit(0)
		case "env":
			env := args[2]
			later(func() {
				for i := range env.Length() {
					send("stdout", env.Index(i).String()+"\n")
				}
				exit(0)
			})
		case "sleep":
			handle["kill"] = js.FuncOf(func(js.Value, []js.Value) any { later(func() { exit(137) }); return nil })
		}
		return js.ValueOf(handle)
	})
	// Thrown in JavaScript, as the page throws, not panicked in Go.
	js.Global().Set("hangSpawn", js.Global().Get("Function").New("spawn", "can", `
		return (argv, dir, env, handlers) => {
			if (!can(argv[0])) throw new Error("no program " + argv[0]);
			return spawn(argv, dir, env, handlers);
		};`).Invoke(spawn, js.Global().Get("hangCanRun")))
	m.Run()
}

func TestLookPathAsksThePage(t *testing.T) {
	if p, err := LookPath("echo"); err != nil || p != "echo" {
		t.Errorf("echo: %q, %v", p, err)
	}
	if _, err := LookPath("gopls"); err == nil {
		t.Error("gopls: expected the page not to run it")
	}
}

func TestAProgramTalksOverItsPipes(t *testing.T) {
	cmd := exec.Command("echo")
	stdin, stdout, err := Start(cmd, true)
	if err != nil {
		t.Fatal(err)
	}
	if Pid(cmd) == 0 {
		t.Error("expected a pid while it runs")
	}
	if _, err := io.WriteString(stdin, "hello\n"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	if _, err := io.ReadFull(stdout, buf); err != nil || string(buf) != "hello\n" {
		t.Fatalf("read %q, %v", buf, err)
	}
	stdin.Close()
	if err := Wait(cmd); err != nil {
		t.Errorf("wait: %v", err)
	}
	if rest, _ := io.ReadAll(stdout); len(rest) != 0 {
		t.Errorf("expected stdout to end, got %q", rest)
	}
	if Pid(cmd) != 0 {
		t.Error("expected no pid once it exited")
	}
}

// What the program wrote has all arrived, in order, when Wait returns.
func TestWaitReturnsOnceTheOutputIsThrough(t *testing.T) {
	var out, errOut bytes.Buffer
	cmd := exec.Command("chatty")
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if _, _, err := Start(cmd, false); err != nil {
		t.Fatal(err)
	}
	err := Wait(cmd)
	if err == nil || err.Error() != "exit status 3" {
		t.Errorf("wait: %v, want exit status 3", err)
	}
	var want strings.Builder
	for i := range 200 {
		want.WriteString(strings.Repeat("x", i%7) + "\n")
	}
	if out.String() != want.String() {
		t.Errorf("stdout has %d bytes, want %d in order", out.Len(), want.Len())
	}
	if errOut.String() != "oops" {
		t.Errorf("stderr %q", errOut.String())
	}
}

func TestAProgramThatExitsAtOnceEnds(t *testing.T) {
	cmd := exec.Command("quick")
	if _, _, err := Start(cmd, true); err != nil {
		t.Fatal(err)
	}
	if err := Wait(cmd); err != nil {
		t.Errorf("wait: %v", err)
	}
	if Pid(cmd) != 0 {
		t.Error("expected it not to be left running")
	}
}

func TestKillEndsAProgram(t *testing.T) {
	cmd := exec.Command("sleep")
	if _, _, err := Start(cmd, true); err != nil {
		t.Fatal(err)
	}
	if err := Kill(cmd); err != nil {
		t.Fatal(err)
	}
	if err := Wait(cmd); err == nil || err.Error() != "exit status 137" {
		t.Errorf("wait: %v, want exit status 137", err)
	}
	if err := Kill(cmd); err != nil {
		t.Errorf("killing it again: %v", err)
	}
}

func TestAProgramThePageCannotRunFailsToStart(t *testing.T) {
	cmd := exec.Command("gopls")
	if _, _, err := Start(cmd, true); err == nil || !strings.Contains(err.Error(), "no program gopls") {
		t.Errorf("start: %v", err)
	}
	if err := Wait(cmd); err == nil {
		t.Error("expected waiting for it to fail")
	}
}

// Without an environment of its own, a program gets hang's, as with os/exec.
func TestAProgramGetsHangsEnvironment(t *testing.T) {
	t.Setenv("HANG_PROC_TEST", "inherited")
	for _, c := range []struct {
		env  []string
		want string
	}{{nil, "HANG_PROC_TEST=inherited"}, {[]string{"ONLY=this"}, "ONLY=this"}} {
		var out bytes.Buffer
		cmd := exec.Command("env")
		cmd.Env, cmd.Stdout = c.env, &out
		if _, _, err := Start(cmd, false); err != nil {
			t.Fatal(err)
		}
		if err := Wait(cmd); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if !slices.Contains(lines, c.want) || (c.env != nil && len(lines) != 1) {
			t.Errorf("env %v: got %q, want %s", c.env, out.String(), c.want)
		}
	}
}
