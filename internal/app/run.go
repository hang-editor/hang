package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hang-editor/hang/internal/text"
)

// runJob is a shell command :run started; its output streams into the
// output buffer, which a window below shows.
type runJob struct {
	command string
	dir     string    // where it runs; "" for the workspace
	env     []string  // added to hang's environment
	cmd     *exec.Cmd // nil once its end is handled
	out     chan []byte
	done    chan error
	start   time.Time
	stopped bool
	// stdin queues what :run-input sends; closing it ends the input.
	stdin   chan string
	stdinOK bool   // stdin is open
	typed   string // what was typed in the output pane since the last line
	marked  bool   // the output's last line has input, after inputMark
	pending []byte // the start of a character the next chunk ends
}

// runOutput is a chunk of a job's output, or, with done, its end.
type runOutput struct {
	job  *runJob
	data []byte
	done bool
	err  error
}

// ansiEscape matches the terminal escapes programs print for colors and
// cursor movement, which an output buffer shows as plain text.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)|\x1b[@-Z\\\\-_]")

// runShell is :run: it runs command (the last one if empty) with sh in
// the workspace, replacing the output buffer's text, and shows the buffer
// in a window below the focused one unless one shows it already.
func (m *Model) runShell(command string) tea.Cmd {
	if command == "" {
		if m.job == nil {
			m.fail(":run needs a shell command")
			return nil
		}
		return m.runIn(m.job.command, m.job.dir, m.job.env)
	}
	return m.runIn(command, "", nil)
}

// runIn runs command in dir ("" for the workspace) with env added to
// hang's environment, as :run does.
func (m *Model) runIn(command, dir string, env []string) tea.Cmd {
	m.stopJob(false)
	b := m.output
	if b == nil || m.bufferIndex(b) < 0 {
		b = m.addBuffer("", "")
		b.ed.ReadOnly = true // insert mode types into the command instead
		m.output = b
	}
	b.run = command
	m.setOutput(b, "$ "+command+"\n", true)
	if m.win.b != b {
		b.panelFrom = m.win
	}
	if !m.visible(b) {
		// The output's pane takes the focus, as every new pane does,
		// unless keys are being typed into another.
		focused := m.win
		m.split(false)
		m.showOnly(b)
		if focused.b.ed.Mode().Insert {
			m.focus(focused)
		}
	}

	argv := runArgv(command)
	if len(argv) == 0 {
		m.fail(":run needs a command")
		return nil
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = m.opts.Root
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	newProcessGroup(cmd)
	// A process that left the group and keeps the output open must not
	// keep the job running once the command itself has ended.
	cmd.WaitDelay = 2 * time.Second
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	job := &runJob{command: command, dir: dir, env: env, cmd: cmd, out: make(chan []byte, 16), done: make(chan error, 1), start: time.Now(),
		stdin: make(chan string, 64), stdinOK: true}
	in, wait, err := startRun(cmd)
	if err != nil {
		m.setOutput(b, "$ "+command+"\n"+err.Error()+"\n", true)
		m.fail(err.Error())
		return nil
	}
	m.job = job
	// Input is written apart from the editor, so a command that does not
	// read cannot block it; after a failed write the rest is dropped.
	go func() {
		defer in.Close()
		for s := range job.stdin {
			if _, err := io.WriteString(in, s); err != nil {
				for range job.stdin {
				}
				return
			}
		}
	}()
	go func() {
		job.done <- wait()
		w.Close()
	}()
	go func() {
		defer close(job.out)
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				job.out <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()
	m.message = "Running " + command
	return job.next()
}

// next waits for the job's next output, taking what else has arrived too.
func (j *runJob) next() tea.Cmd {
	return func() tea.Msg {
		data, ok := <-j.out
		if !ok {
			return runOutput{job: j, done: true, err: <-j.done}
		}
		for len(data) < 256*1024 {
			select {
			case more, ok := <-j.out:
				if !ok {
					return runOutput{job: j, data: data}
				}
				data = append(data, more...)
				continue
			default:
			}
			break
		}
		return runOutput{job: j, data: data}
	}
}

// runOutput appends a chunk to the output buffer, or tells how the job
// ended. Output of a job a later :run replaced is dropped.
func (m *Model) runOutput(msg runOutput) tea.Cmd {
	j := msg.job
	b := m.output
	if j != m.job || b == nil || m.bufferIndex(b) < 0 {
		return nil
	}
	if !msg.done {
		data := append(j.pending, msg.data...)
		cut := len(data)
		for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
			if utf8.RuneStart(data[i]) {
				if !utf8.FullRune(data[i:]) {
					cut = i
				}
				break
			}
		}
		j.pending = append([]byte(nil), data[cut:]...)
		if out := cleanOutput(data[:cut]); out != "" {
			m.appendOutput(b, out)
			j.marked = false // typing on is marked again
		}
		return j.next()
	}
	took := time.Since(j.start).Round(100 * time.Millisecond)
	var status string
	switch {
	case j.stopped:
		status = "stopped after " + took.String()
	case msg.err == nil:
		status = "done in " + took.String()
	default:
		code := -1
		var exit interface{ ExitCode() int } // os/exec's, or internal/proc's in the browser
		if errors.As(msg.err, &exit) {
			code = exit.ExitCode()
		}
		status = fmt.Sprintf("exit status %d after %s", code, took)
	}
	tail := ""
	if t := b.ed.Text(); t.Len() > 0 && !strings.HasSuffix(t.String(), "\n") {
		tail = "\n"
	}
	m.appendOutput(b, tail+"["+status+"]\n")
	m.job.cmd = nil
	m.endInput(j)
	if msg.err != nil && !j.stopped {
		m.fail(j.command + ": " + status)
	} else {
		m.message = j.command + ": " + status
	}
	return nil
}

// cleanOutput drops terminal escapes and carriage returns.
func cleanOutput(data []byte) string {
	data = ansiEscape.ReplaceAll(data, nil)
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// setOutput replaces the output buffer's text, with the cursor at its end.
func (m *Model) setOutput(b *buffer, s string, cursorEnd bool) {
	b.ed.Commit()
	writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: 0, To: b.ed.Text().Len(), Text: s}}) })
	b.ed.Commit()
	b.saved = b.ed.Revision()
	if cursorEnd {
		end := b.ed.Text().Len()
		_ = b.ed.SelectRanges([]text.Range{{Anchor: end, Head: end}})
	}
	m.scrollOutput(b)
}

// appendOutput adds s to the end of the output buffer. A cursor at the end
// stays there, so the windows showing it follow the output.
func (m *Model) appendOutput(b *buffer, s string) {
	if s == "" {
		return
	}
	end := b.ed.Text().Len()
	follow := b.ed.Selection().PrimaryRange().To() >= end-1
	writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: end, To: end, Text: s}}) })
	b.ed.Commit()
	b.saved = b.ed.Revision()
	if follow {
		end = b.ed.Text().Len()
		_ = b.ed.SelectRanges([]text.Range{{Anchor: end, Head: end}})
	}
	m.scrollOutput(b)
}

// scrollOutput scrolls the windows showing the output buffer to its
// cursor.
func (m *Model) scrollOutput(b *buffer) {
	focused := m.win
	for _, w := range m.windows() {
		if w.b == b && w != focused {
			m.focus(w)
			m.scroll()
		}
	}
	m.focus(focused)
}

// visible tells whether a window shows b.
func (m *Model) visible(b *buffer) bool {
	for _, w := range m.windows() {
		if w.b == b {
			return true
		}
	}
	return false
}

// stopJob stops the running job, if any; report says so in the status
// line.
func (m *Model) stopJob(report bool) {
	j := m.job
	if j == nil || j.cmd == nil { // cmd is cleared when it ends
		if report {
			m.fail("nothing is running")
		}
		return
	}
	j.stopped = true
	killProcessGroup(j.cmd)
	if report {
		m.message = "Stopping " + j.command
	}
}

// Close stops what the model started that would outlive it: the command
// :run is running.
func (m *Model) Close() {
	_ = m.savePositions() // nothing to tell anyone about at exit
	_ = m.saveSession()
	m.stopJob(false)
	for _, run := range m.shells {
		run.stopped = true
		run.cancel()
	}
	m.stopAgent(false)
	m.stopPluginWork()
	m.closeDebug()
	m.closeMCP()
	for _, b := range m.bufs {
		if b.term != nil {
			b.term.stop()
		}
	}
}

// runInput is :run-input: it sends text and a line break to the running
// command, or without text the selections, each ending with a line break.
// What is sent shows in the output, as a terminal echoes it.
func (m *Model) runInput(arg string) {
	j := m.job
	if j == nil || j.cmd == nil {
		m.fail("nothing is running")
		return
	}
	if !j.stdinOK {
		m.fail("the input of " + j.command + " is closed")
		return
	}
	var s string
	if arg != "" {
		s = arg + "\n"
	} else {
		for _, f := range m.b.ed.Selection().Fragments(m.b.ed.Text()) {
			if !strings.HasSuffix(f, "\n") {
				f += "\n"
			}
			s += f
		}
	}
	if m.sendInput(j, s) {
		m.echoInput(j, s)
	}
}

// inputMark starts each line of input echoed into the output, telling it
// from what the command prints.
const inputMark = "› "

// echoInput shows input in the output pane, each of its lines after
// inputMark.
func (m *Model) echoInput(j *runJob, s string) {
	var out strings.Builder
	for _, line := range strings.SplitAfter(s, "\n") {
		if line == "" {
			continue
		}
		if !j.marked {
			out.WriteString(inputMark)
			j.marked = true
		}
		out.WriteString(line)
		if strings.HasSuffix(line, "\n") {
			j.marked = false
		}
	}
	m.appendOutput(m.output, out.String())
}

// sendInput queues s for the command's input; false when it is not
// reading what it got before.
func (m *Model) sendInput(j *runJob, s string) bool {
	select {
	case j.stdin <- s:
		return true
	default:
		m.fail(j.command + " is not reading its input")
		return false
	}
}

// writable runs f with the buffer's read-only flag lifted.
func writable(b *buffer, f func()) {
	ro := b.ed.ReadOnly
	b.ed.ReadOnly = false
	defer func() { b.ed.ReadOnly = ro }()
	f()
}

// inputKey types a key of insert mode in the output pane into the
// running command, as a terminal would: characters are echoed and kept
// until enter sends the line, backspace takes back the last one, ctrl+d
// sends what was typed and closes the input. esc leaves insert mode;
// other keys do nothing. false when the editor should have the key.
func (m *Model) inputKey(k string) bool {
	if k == "esc" {
		return false
	}
	j := m.job
	if j == nil || j.cmd == nil || !j.stdinOK {
		m.fail("nothing running reads input; esc leaves insert mode")
		return true
	}
	switch k {
	case "enter":
		if m.sendInput(j, j.typed+"\n") {
			j.typed = ""
			m.echoInput(j, "\n")
		}
	case "backspace":
		if j.typed == "" {
			return true
		}
		_, n := utf8.DecodeLastRuneInString(j.typed)
		j.typed = j.typed[:len(j.typed)-n]
		b := m.output
		if end := b.ed.Text().Len(); end >= n {
			writable(b, func() { _ = b.ed.ApplyEdits([]text.Edit{{From: end - n, To: end}}) })
			b.ed.Commit()
			b.saved = b.ed.Revision()
			m.toEnd(b)
		}
	case "ctrl+d":
		if j.typed != "" && !m.sendInput(j, j.typed) {
			return true
		}
		j.typed = ""
		m.endInput(j)
		m.message = "Closed the input of " + j.command
	default:
		s := k
		switch {
		case k == "space":
			s = " "
		case k == "tab":
			s = "\t"
		case utf8.RuneCountInString(k) != 1:
			return true // moving, deleting and the like: not in a line of input
		}
		m.typeInput(s)
	}
	return true
}

// typeInput echoes text typed or pasted into the output pane and keeps
// it for the line being typed; whole lines in it are sent.
func (m *Model) typeInput(s string) {
	j := m.job
	if j == nil || j.cmd == nil || !j.stdinOK {
		m.fail("nothing running reads input")
		return
	}
	m.toEnd(m.output)
	m.echoInput(j, s)
	j.typed += s
	if i := strings.LastIndex(j.typed, "\n"); i >= 0 {
		if m.sendInput(j, j.typed[:i+1]) {
			j.typed = j.typed[i+1:]
		}
	}
}

// toEnd puts the cursor at the end of b.
func (m *Model) toEnd(b *buffer) {
	end := b.ed.Text().Len()
	_ = b.ed.SelectRanges([]text.Range{{Anchor: end, Head: end}})
	m.scrollOutput(b)
}

// runEOF is :run-eof: it closes the running command's input, as ctrl+d in
// a terminal.
func (m *Model) runEOF() {
	j := m.job
	if j == nil || j.cmd == nil || !j.stdinOK {
		m.fail("no running command takes input")
		return
	}
	m.endInput(j)
	m.message = "Closed the input of " + j.command
}

func (m *Model) endInput(j *runJob) {
	if j.stdinOK {
		j.stdinOK = false
		close(j.stdin)
	}
}
