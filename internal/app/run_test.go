package app

import (
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "alpha\n"})
	m, err := Open([]string{dir + "/a.txt"}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	d := drive(t, m)
	edited := m.b
	d.press(": " + keysOfText(`run printf 'x\033[31mred\033[0m\r\n'; ls; exit 3`) + " enter")
	d.until("the command to end", func() bool { return m.job != nil && m.job.cmd == nil })
	out := m.output
	got := out.ed.Text().String()
	if !strings.HasPrefix(got, "$ printf") || !strings.Contains(got, "\nxred\na.txt\n[exit status 3 after ") {
		t.Errorf("output:\n%q", got)
	}
	if m.b != edited || !m.visible(out) || len(m.windows()) != 2 {
		t.Errorf("the output should show below, focus staying: %d windows", len(m.windows()))
	}
	if f := frame(m); !strings.Contains(f, "[run] printf") || !strings.Contains(f, "[exit status 3") {
		t.Errorf("frame:\n%s", f)
	}
	if !strings.Contains(m.message, "exit status 3") {
		t.Errorf("message %q", m.message)
	}

	// Again with no command: the same buffer and window, fresh output.
	d.press(": r u n enter")
	d.until("the rerun to end", func() bool { return m.job.cmd == nil && strings.Contains(out.ed.Text().String(), "[exit") })
	if n := strings.Count(out.ed.Text().String(), "a.txt"); n != 1 || len(m.windows()) != 2 || m.output != out {
		t.Errorf("rerun: %d windows, output %q", len(m.windows()), out.ed.Text().String())
	}

	// :run-stop stops a command, and what it started.
	d.press(": " + keysOfText("run echo start; sleep 30; echo never") + " enter")
	d.until("the command to start", func() bool { return strings.Contains(out.ed.Text().String(), "start\n") })
	d.press(": " + keysOfText("run-stop") + " enter")
	d.until("the command to stop", func() bool { return m.job.cmd == nil })
	if got := out.ed.Text().String(); !strings.Contains(got, "[stopped after") || strings.Count(got, "never") != 1 {
		t.Errorf("stopped output %q", got)
	}
	// Close stops a running command.
	d.press(": " + keysOfText("run sleep 30") + " enter")
	m.Close()
	d.until("Close to stop it", func() bool { return m.job.cmd == nil })
	if !strings.Contains(out.ed.Text().String(), "[stopped after") {
		t.Errorf("after Close: %q", out.ed.Text().String())
	}
	// Output is never unsaved work.
	if !m.checkUnsaved() {
		t.Errorf("quitting is refused: %q", m.message)
	}
}

// A character the pipe splits between two reads arrives whole.
func TestRunOutputSplitsCharacters(t *testing.T) {
	m := sized(New("", "", Options{}), 80, 24)
	b := m.addBuffer("", "")
	m.output = b
	j := &runJob{command: "x", out: make(chan []byte), done: make(chan error, 1)}
	m.job = j
	ae := []byte("ä€")
	m.runOutput(runOutput{job: j, data: ae[:1]})
	m.runOutput(runOutput{job: j, data: ae[1:3]})
	m.runOutput(runOutput{job: j, data: ae[3:]})
	if got := b.ed.Text().String(); got != "ä€" {
		t.Errorf("got %q", got)
	}
}

func TestRunInput(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.txt": "line one\n"})
	m, err := Open([]string{dir + "/a.txt"}, Options{Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	sized(m, 80, 24)
	d := drive(t, m)
	d.press(": " + keysOfText("run read a; echo got:$a; cat") + " enter")
	out := m.output
	d.press(": " + keysOfText("run-input hello there") + " enter")
	d.until("the answer", func() bool { return strings.Contains(out.ed.Text().String(), "got:hello there\n") })
	// Without text, the selections are sent: x selects the line.
	d.press("x : " + keysOfText("run-input") + " enter")
	d.until("cat to echo it", func() bool { return strings.Count(out.ed.Text().String(), "line one\n") == 2 })
	d.press(": " + keysOfText("run-eof") + " enter")
	d.until("cat to end", func() bool { return m.job.cmd == nil })
	got := out.ed.Text().String()
	if !strings.HasPrefix(got, "$ read a") || !strings.Contains(got, "hello there\ngot:hello there\nline one\nline one\n[done in") {
		t.Errorf("transcript:\n%s", got)
	}
	d.press(": " + keysOfText("run-input more") + " enter")
	if !strings.Contains(m.message, "nothing is running") {
		t.Errorf("input after the end: %q", m.message)
	}
}
