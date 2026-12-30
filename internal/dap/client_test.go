package dap_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"code.knabel.dev/zirric-lang/hang/internal/dap"
	"code.knabel.dev/zirric-lang/hang/internal/dap/daptest"
)

func TestMain(m *testing.M) {
	daptest.Main()
	os.Exit(m.Run())
}

// next waits for the next event with that name, skipping others.
func next(t *testing.T, c *dap.Client, name string) dap.Event {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e, ok := <-c.Events():
			if !ok {
				t.Fatalf("the adapter exited before %s", name)
			}
			if e.Name == name {
				return e
			}
		case <-timeout:
			t.Fatalf("no %s event", name)
		}
	}
}

func TestSession(t *testing.T) { session(t, daptest.Config()) }

func TestSessionOverTCP(t *testing.T) { session(t, daptest.TCPConfig()) }

func TestAdapterThatFailsToStart(t *testing.T) {
	_, err := dap.Start(dap.Config{Name: "broken", Command: []string{"sh", "-c", "echo no such module >&2; exit 1"}, PortArg: "{}"})
	if err == nil || !strings.Contains(err.Error(), "no such module") {
		t.Errorf("error %v, want the adapter's own words", err)
	}
}

func session(t *testing.T, cfg dap.Config) {
	program := filepath.Join(t.TempDir(), "prog.txt")
	if err := os.WriteFile(program, []byte("a\nb\nc\nd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := dap.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if !c.Capabilities.SupportsConfigurationDoneRequest {
		t.Error("capabilities not kept")
	}
	next(t, c, "initialized")
	if err := c.Launch(ctx, map[string]any{"program": program})(); err != nil {
		t.Fatal(err)
	}
	bps, err := c.SetBreakpoints(ctx, program, []dap.SourceBreakpoint{{Line: 3}})
	if err != nil || len(bps) != 1 || !bps[0].Verified || bps[0].Line != 3 {
		t.Fatalf("breakpoints %v, %v", bps, err)
	}
	if err := c.ConfigurationDone(ctx); err != nil {
		t.Fatal(err)
	}
	next(t, c, "stopped")
	frames, err := c.StackTrace(ctx, 1)
	if err != nil || len(frames) != 2 || frames[0].Line != 3 || frames[0].Source.Path != program {
		t.Fatalf("frames %v, %v", frames, err)
	}
	scopes, err := c.Scopes(ctx, frames[0].ID)
	if err != nil || len(scopes) != 1 {
		t.Fatalf("scopes %v, %v", scopes, err)
	}
	vars, err := c.Variables(ctx, scopes[0].VariablesReference)
	if err != nil || len(vars) != 2 || vars[0].Value != "3" {
		t.Fatalf("variables %v, %v", vars, err)
	}
	if err := c.Next(ctx, 1); err != nil {
		t.Fatal(err)
	}
	next(t, c, "stopped")
	if frames, _ := c.StackTrace(ctx, 1); len(frames) != 2 || frames[0].Line != 4 {
		t.Errorf("after next: %v", frames)
	}
	if got, err := c.Evaluate(ctx, "x+1", 1); err != nil || got != "evaluated x+1" {
		t.Errorf("evaluate %q, %v", got, err)
	}
	if err := c.Request(ctx, "nonsense", nil, nil); err == nil {
		t.Error("a failed request is no error")
	}
	if err := c.Continue(ctx, 1); err != nil {
		t.Fatal(err)
	}
	next(t, c, "terminated")
	if err := c.Disconnect(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the adapter did not exit after disconnect")
	}
	if err := c.Next(ctx, 1); err == nil {
		t.Error("a request to an exited adapter is no error")
	}
}

func TestStartDebugging(t *testing.T)        { childSession(t, daptest.Config()) }
func TestStartDebuggingOverTCP(t *testing.T) { childSession(t, daptest.TCPConfig()) }

// output waits for an output event containing want.
func output(t *testing.T, c *dap.Client, want string) {
	t.Helper()
	for {
		var o dap.OutputEvent
		_ = json.Unmarshal(next(t, c, "output").Body, &o)
		if strings.Contains(o.Output, want) {
			return
		}
	}
}

// childSession runs a program whose adapter asks for a child session, as
// js-debug does, and debugs the child.
func childSession(t *testing.T, cfg dap.Config) {
	program := filepath.Join(t.TempDir(), "prog.txt")
	if err := os.WriteFile(program, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	asked := make(chan dap.StartDebuggingArgs, 1)
	cfg.StartDebugging = func(a dap.StartDebuggingArgs) error { asked <- a; return nil }
	c, err := dap.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	next(t, c, "initialized")
	if err := c.Launch(ctx, map[string]any{"program": program, "child": true, "stopOnEntry": true})(); err != nil {
		t.Fatal(err)
	}
	var a dap.StartDebuggingArgs
	select {
	case a = <-asked:
	case <-ctx.Done():
		t.Fatal("no startDebugging")
	}
	if a.Request != "launch" || a.Configuration["childOf"] != "fake" || a.Configuration["program"] != program {
		t.Fatalf("asked %+v", a)
	}
	output(t, c, "startDebugging: ok")

	// The child: a session of its own with the configuration given.
	child, err := c.Child(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	next(t, child, "initialized")
	if err := child.Launch(ctx, a.Configuration)(); err != nil {
		t.Fatal(err)
	}
	if _, err := child.SetBreakpoints(ctx, program, []dap.SourceBreakpoint{{Line: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := child.ConfigurationDone(ctx); err != nil {
		t.Fatal(err)
	}
	next(t, child, "stopped")
	child.Close()
	// Closing the child leaves the parent's adapter running.
	select {
	case <-c.Done():
		t.Fatal("the parent ended with its child")
	case <-time.After(100 * time.Millisecond):
	}
	if _, err := c.Threads(ctx); err != nil {
		t.Errorf("the parent after its child: %v", err)
	}
}

// An adapter's startDebugging that hang refuses is answered with why.
func TestStartDebuggingRefused(t *testing.T) {
	program := filepath.Join(t.TempDir(), "prog.txt")
	if err := os.WriteFile(program, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg := daptest.Config()
	cfg.StartDebugging = func(dap.StartDebuggingArgs) error { return errors.New("one session at a time") }
	c, err := dap.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	next(t, c, "initialized")
	if err := c.Launch(ctx, map[string]any{"program": program, "child": true, "stopOnEntry": true})(); err != nil {
		t.Fatal(err)
	}
	output(t, c, "startDebugging failed: one session at a time")
}
