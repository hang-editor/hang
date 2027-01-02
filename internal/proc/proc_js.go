//go:build js

package proc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall/js"
)

// The page hang runs in provides two functions (web/hang-worker.js):
//
//	hangCanRun(name) -> bool
//	hangSpawn(argv, dir, env, {stdout(bytes), stderr(bytes), exit(code)})
//	    -> {write(bytes), closeStdin(), kill()}
//
// hangSpawn throws when it cannot run the program.

// LookPath finds the program name among those the page can run.
func LookPath(name string) (string, error) {
	can := js.Global().Get("hangCanRun")
	if can.Type() == js.TypeFunction && can.Invoke(name).Truthy() {
		return name, nil
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// process is a program the page runs.
type process struct {
	handle js.Value
	pid    int
	funcs  []js.Func
	stdout *queue
	stderr *queue
	done   chan struct{}
	code   int
}

var (
	mu      sync.Mutex
	running = map[*exec.Cmd]*process{}
	// ended keeps a process that exited until it is waited for.
	ended   = map[*exec.Cmd]*process{}
	nextPid = 1000
)

// Start starts cmd. With pipe, it returns pipes to the program's
// standard input and output; cmd.Stdout and cmd.Stderr, when set, get
// what the program writes there otherwise.
func Start(cmd *exec.Cmd, pipe bool) (stdin io.WriteCloser, stdout io.ReadCloser, err error) {
	if cmd.Err != nil && !errors.Is(cmd.Err, exec.ErrNotFound) {
		return nil, nil, cmd.Err
	}
	spawn := js.Global().Get("hangSpawn")
	if spawn.Type() != js.TypeFunction {
		return nil, nil, errors.New("this page runs no programs")
	}
	p := &process{done: make(chan struct{})}
	var out io.ReadCloser
	if pipe {
		r, w := io.Pipe()
		out = r
		p.stdout = newQueue(w)
		p.stdout.pipe = true
	} else if cmd.Stdout != nil {
		p.stdout = newQueue(nopCloser{cmd.Stdout})
	}
	if cmd.Stderr != nil {
		p.stderr = newQueue(nopCloser{cmd.Stderr})
	}
	bytesOf := func(v js.Value) []byte {
		b := make([]byte, v.Get("length").Int())
		js.CopyBytesToGo(b, v)
		return b
	}
	onStdout := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if p.stdout != nil {
			p.stdout.push(bytesOf(args[0]))
		}
		return nil
	})
	onStderr := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if p.stderr != nil {
			p.stderr.push(bytesOf(args[0]))
		}
		return nil
	})
	var exitOnce sync.Once
	onExit := js.FuncOf(func(_ js.Value, args []js.Value) any {
		code := args[0].Int()
		exitOnce.Do(func() { go p.exited(cmd, code) })
		return nil
	})
	p.funcs = []js.Func{onStdout, onStderr, onExit}

	argv := make([]any, len(cmd.Args))
	for i, a := range cmd.Args {
		argv[i] = a
	}
	environ := cmd.Env
	if environ == nil { // as os/exec: hang's own
		environ = os.Environ()
	}
	env := make([]any, len(environ))
	for i, e := range environ {
		env[i] = e
	}
	handlers := js.ValueOf(map[string]any{"stdout": onStdout, "stderr": onStderr, "exit": onExit})
	// Known as running before the page can report it exited, which it
	// may do before hangSpawn returns.
	mu.Lock()
	nextPid++
	p.pid = nextPid
	running[cmd] = p
	mu.Unlock()
	if err := call(func() { p.handle = spawn.Invoke(js.ValueOf(argv), cmd.Dir, js.ValueOf(env), handlers) }); err != nil {
		mu.Lock()
		delete(running, cmd)
		mu.Unlock()
		p.release()
		p.closeOutput()
		return nil, nil, err
	}
	if pipe {
		stdin = &input{p: p}
	}
	return stdin, out, nil
}

// exited ends p once the program's output is through.
func (p *process) exited(cmd *exec.Cmd, code int) {
	p.closeOutput()
	p.code = code
	p.release()
	mu.Lock()
	delete(running, cmd)
	ended[cmd] = p
	mu.Unlock()
	close(p.done)
}

// closeOutput ends the program's output. What goes to cmd.Stdout and
// cmd.Stderr is all written first, so Wait returns with it there, as
// os/exec's does; a pipe is not waited for, since its reader may have
// stopped reading.
func (p *process) closeOutput() {
	for _, q := range []*queue{p.stdout, p.stderr} {
		if q == nil {
			continue
		}
		q.close()
		if !q.pipe {
			<-q.drained
		}
	}
}

func (p *process) release() {
	for _, f := range p.funcs {
		f.Release()
	}
	p.funcs = nil
}

func lookup(cmd *exec.Cmd) *process {
	mu.Lock()
	defer mu.Unlock()
	return running[cmd]
}

// Wait waits for cmd to exit.
func Wait(cmd *exec.Cmd) error {
	mu.Lock()
	p := running[cmd]
	if p == nil {
		p = ended[cmd]
		delete(ended, cmd)
	}
	mu.Unlock()
	if p == nil {
		return errors.New("proc: not started")
	}
	<-p.done
	if p.code != 0 {
		return &ExitError{Code: p.code}
	}
	return nil
}

// ExitError is a program's exit with a code other than 0.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// ExitCode is the code the program exited with, as os/exec's ExitError has it.
func (e *ExitError) ExitCode() int { return e.Code }

// Kill kills cmd, if it runs.
func Kill(cmd *exec.Cmd) error {
	if p := lookup(cmd); p != nil {
		return call(func() { p.handle.Call("kill") })
	}
	return nil
}

// Pid is a number the page's program goes by, or 0 when it does not run.
func Pid(cmd *exec.Cmd) int {
	if p := lookup(cmd); p != nil {
		return p.pid
	}
	return 0
}

// call runs f, turning a JavaScript exception into an error.
func call(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if jsErr, ok := r.(js.Error); ok {
				err = errors.New(jsErr.Get("message").String())
				return
			}
			err = fmt.Errorf("%v", r)
		}
	}()
	f()
	return nil
}

// input is the program's standard input.
type input struct {
	p      *process
	closed bool
}

func (in *input) Write(b []byte) (int, error) {
	if in.closed {
		return 0, io.ErrClosedPipe
	}
	select {
	case <-in.p.done:
		return 0, io.ErrClosedPipe
	default:
	}
	arr := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(arr, b)
	if err := call(func() { in.p.handle.Call("write", arr) }); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (in *input) Close() error {
	if in.closed {
		return nil
	}
	in.closed = true
	return call(func() { in.p.handle.Call("closeStdin") })
}

// queue writes what arrives from JavaScript to w in order, without
// making JavaScript wait.
type queue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	chunks [][]byte
	closed bool
	w      io.WriteCloser
	// drained is closed once everything pushed before close is written.
	drained chan struct{}
	// pipe is whether w is the pipe Start returned.
	pipe bool
}

func newQueue(w io.WriteCloser) *queue {
	q := &queue{w: w, drained: make(chan struct{})}
	q.cond = sync.NewCond(&q.mu)
	go q.run()
	return q
}

func (q *queue) push(b []byte) {
	q.mu.Lock()
	q.chunks = append(q.chunks, b)
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *queue) run() {
	for {
		q.mu.Lock()
		for len(q.chunks) == 0 && !q.closed {
			q.cond.Wait()
		}
		if len(q.chunks) == 0 {
			q.mu.Unlock()
			q.w.Close()
			close(q.drained)
			return
		}
		b := q.chunks[0]
		q.chunks = q.chunks[1:]
		q.mu.Unlock()
		if _, err := q.w.Write(b); err != nil {
			q.mu.Lock()
			q.chunks = nil
			q.mu.Unlock()
		}
	}
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
