// Package config loads the user's Zirric config and runs its plugins.
//
// The config is one Zirric package in Dir, with a Cavefile and a root module
// declaring `fn configure(config: hang.Config) -> hang.Config`. It is
// compiled against the `hang` API hang embeds (see the zirric folder), so
// loading never needs the network.
//
// The Zirric VM is not safe for concurrent use. After Load, only the Host's
// own goroutine touches it; Call queues work there.
package config

import (
	"context"
	"errors"
	"fmt"
	"github.com/hang-editor/hang/internal/cmdargs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-billy/v5/osfs"

	"code.knabel.dev/zirric-lang/zirric/pkg/orchestra"
	"code.knabel.dev/zirric-lang/zirric/pkg/registry"
	"code.knabel.dev/zirric-lang/zirric/pkg/registry/staticmodule"
	rt "code.knabel.dev/zirric-lang/zirric/pkg/runtime"
	"code.knabel.dev/zirric-lang/zirric/pkg/vm"
	"github.com/hang-editor/hang/internal/agent"
	"github.com/hang-editor/hang/internal/lsp"

	hangapi "github.com/hang-editor/hang"
)

// ErrNoConfig means the config folder has no Cavefile: hang runs with its
// defaults.
var ErrNoConfig = errors.New("no config")

// Dir returns the config folder: $XDG_CONFIG_HOME/hang, or ~/.config/hang.
func Dir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "hang")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "hang")
	}
	return filepath.Join(home, ".config", "hang")
}

// Bind is one entry of the config's bindings, converted to Go.
type Bind struct {
	Mode, Keys, Help string
	// Command names a command, which gets Args; Plugin is a Zirric
	// function. Exactly one is set, unless Unbind removes the keys.
	Command string
	Args    []string
	Plugin  *Plugin
	Unbind  bool
	// Event is set for hang.On, which runs Plugin when it happens.
	Event string
	// Debugger is set for hang.Debugger, which adds a debugger.
	Debugger *Debugger
	// DebugTests is set for hang.DebugTests, how a debugger runs one test.
	DebugTests *DebugTests
	// ClientCommand is set for hang.ClientCommand, a server's command
	// the config carries out.
	ClientCommand *ClientCommand
	// PluginCommand is set for each type hang.Commands adds.
	PluginCommand *PluginCommand
}

// ClientCommand is a command of lenses and code actions that Run carries
// out, called with the command's arguments (Arguments) as its second
// argument.
type ClientCommand struct {
	Command string
	Run     *Plugin
}

// DebugTests are the launch arguments the debugger of that name gets to
// run one test.
type DebugTests struct {
	Debugger string
	Launch   map[string]any
}

// Debugger is a debug adapter the config adds.
type Debugger struct {
	Name, PortArg string
	Command       []string
	Files         []string
	Launch        map[string]any
	BuiltProgram  bool
}

// Events are the events hang.On takes, by the name of their type.
var Events = map[string]string{"Opened": "open", "Saved": "save"}

// Plugin is a Zirric function bound to keys.
type Plugin struct {
	fn   rt.RuntimeValue
	Name string
	// self, when set, is passed after the context: the command value a
	// @hang.RunEffects function carries out.
	self rt.RuntimeValue
	// Fills are self's fields hang fills in.
	Fills []Fill
}

// Config is what `configure` returned.
type Config struct {
	Bindings []Bind
	// Servers are the language servers to use, the defaults as changed by
	// configure.
	Servers []lsp.ServerConfig
	// Theme is the built-in theme to start from ("" for the default) and
	// the colors of its roles to change.
	Theme Theme
	// Options are settings by their :set names, as :set takes them.
	Options map[string]string
	// Agents are the coding agents :agent can start, the defaults as
	// changed by configure.
	Agents []agent.Config
}

// Theme is a config's hang.Theme.
type Theme struct {
	Name   string
	Colors map[string]string
}

// Options adjust Load, for tests.
type Options struct {
	// RegistryFS holds installed Zirric packages; the default is the shared
	// registry `zirric cave install` writes to.
	RegistryFS billy.Filesystem
	// Servers are the built-in language servers, passed to configure.
	Servers []lsp.ServerConfig
	// Agents are the built-in coding agents, passed to configure.
	Agents []agent.Config
}

// Host runs a loaded config's plugins on a goroutine of its own.
type Host struct {
	m     *vm.VM
	calls chan func()
	done  chan struct{}
	// builtins are hang.builtinCommands, by command name.
	builtins map[string]*Plugin
}

// Builtin is the built-in command name hang carries out in Zirric, or
// nil: call it with its arguments as the Snapshot's Answer (Arguments).
func (h *Host) Builtin(name string) *Plugin { return h.builtins[name] }

// builtinCommands reads hang.builtinCommands.
func builtinCommands(m *vm.VM) (map[string]*Plugin, error) {
	v, err := m.ResolveModuleMember("hang", "builtinCommands")
	if err != nil {
		return nil, err
	}
	d, ok := v.(rt.Dict)
	if !ok {
		return nil, fmt.Errorf("hang.builtinCommands is a %s, not a dict", rt.TypeName(v))
	}
	out := map[string]*Plugin{}
	for k, fn := range d {
		name := str(k)
		out[name] = &Plugin{fn: fn, Name: name}
	}
	return out, nil
}

// Load compiles the config in dir, runs `configure` and starts the host.
func Load(dir string, opts Options) (*Host, *Config, error) {
	if _, err := os.Stat(filepath.Join(dir, "Cavefile")); errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrNoConfig
	}
	return loadProject(osfs.New(dir), filepath.Join(dir, "Cavefile"), opts)
}

// LoadDefault loads the config hang uses when there is none: what hang
// starts every config from.
func LoadDefault(opts Options) (*Host, *Config, error) {
	fs := memfs.New()
	for name, contents := range map[string]string{
		"Cavefile":    "mod user.config\n\nimport cave\n\n@cave.Package()\ndata Config {}\n",
		"config.zirr": defaultConfig,
	} {
		f, err := fs.Create(name)
		if err != nil {
			return nil, nil, err
		}
		_, err = f.Write([]byte(contents))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return loadProject(fs, "the default config's Cavefile", opts)
}

// defaultConfig is the config hang uses when there is none.
const defaultConfig = `mod user.config

import hang

fn configure(config: hang.Config) -> hang.Config {
	return config
}
`

func loadProject(project billy.Filesystem, cavefile string, opts Options) (*Host, *Config, error) {
	reg := opts.RegistryFS
	if reg == nil {
		var err error
		if reg, err = orchestra.DefaultRegistryFS(); err != nil {
			return nil, nil, err
		}
	}
	o, err := orchestra.New(orchestra.Config{ProjectFS: project, RegistryFS: reg, PackageName: "user.config"})
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", cavefile, err)
	}
	if err := checkVersion(o); err != nil {
		return nil, nil, err
	}
	modName := o.Cavefile().ModulePath
	if modName == "" {
		modName = "user.config"
	}

	ctx := context.Background()
	// Read-only: dependencies come from the registry as installed; hang
	// never installs or fetches at startup.
	res, err := o.NewResolver(orchestra.ReadOnly())
	if err != nil {
		return nil, nil, err
	}
	api := registry.LogicalURI("hang")
	if _, err := o.ParseModule(ctx, staticmodule.NewModule(api, []registry.Source{staticmodule.NewSource(api.Join("hang.zirr"), hangapi.Source)}), res); err != nil {
		return nil, nil, fmt.Errorf("the built-in hang API does not parse: %w", err)
	}
	cmds := registry.LogicalURI("hang.commands")
	if _, err := o.ParseModule(ctx, staticmodule.NewModule(cmds, []registry.Source{staticmodule.NewSource(cmds.Join("commands.zirr"), hangapi.Commands)}), res); err != nil {
		return nil, nil, fmt.Errorf("the built-in hang.commands does not parse: %w", err)
	}
	mod, err := o.ParseModulePath(ctx, ".", res)
	if err != nil {
		return nil, nil, err
	}
	bytecode, err := o.Compile(mod, res)
	if err != nil {
		return nil, nil, err
	}
	m := vm.New(bytecode)
	if err := m.Run(); err != nil {
		return nil, nil, err
	}
	configure, err := m.ResolveModuleMember(modName, "configure")
	if err != nil || configure == nil {
		return nil, nil, fmt.Errorf("%s declares no fn configure(config: hang.Config) -> hang.Config", modName)
	}
	servers, err := serverValues(m, opts.Servers)
	if err != nil {
		return nil, nil, err
	}
	theme, err := rt.MakeDataValueNamed(m, "hang", "Theme", map[string]rt.RuntimeValue{"name": rt.String(""), "colors": rt.Dict{}})
	if err != nil {
		return nil, nil, err
	}
	agents := rt.Array{}
	for _, a := range opts.Agents {
		v, err := rt.MakeDataValueNamed(m, "hang", "Agent", map[string]rt.RuntimeValue{"name": rt.String(a.Name), "command": stringArray(a.Command)})
		if err != nil {
			return nil, nil, err
		}
		agents = append(agents, v)
	}
	// The config starts with hang.builtins in its bindings.
	builtins, err := m.ResolveModuleMember("hang", "builtins")
	if err != nil {
		return nil, nil, err
	}
	bindings, ok := builtins.(rt.Array)
	if !ok {
		return nil, nil, fmt.Errorf("hang.builtins is a %s, not a list", rt.TypeName(builtins))
	}
	defaults, err := rt.MakeDataValueNamed(m, "hang", "Config", map[string]rt.RuntimeValue{"bindings": append(rt.Array(nil), bindings...), "servers": servers, "theme": theme, "options": rt.Dict{}, "agents": agents})
	if err != nil {
		return nil, nil, err
	}
	result, err := callSafely(m, configure, defaults)
	if err != nil {
		return nil, nil, fmt.Errorf("configure: %w", err)
	}
	cfg, err := convertConfig(m, result, opts.Servers, opts.Agents)
	if err != nil {
		return nil, nil, fmt.Errorf("configure: %w", err)
	}

	commands, err := builtinCommands(m)
	if err != nil {
		return nil, nil, fmt.Errorf("the built-in commands: %w", err)
	}
	h := &Host{m: m, calls: make(chan func(), 1), done: make(chan struct{}), builtins: commands}
	go h.loop()
	return h, cfg, nil
}

// checkVersion refuses a config whose Cavefile asks for another major
// version of the hang API than this hang implements.
func checkVersion(o *orchestra.Orchestra) error {
	for _, dep := range o.Cavefile().Dependencies {
		if dep.Name != "hang" {
			continue
		}
		for _, p := range dep.Predicates {
			want, ok := major(p.Version.String())
			have, _ := major(hangapi.Version)
			if ok && want != have {
				return fmt.Errorf("the Cavefile asks for hang API %s, but this hang implements v%s: use @cave.Version(\"v%s\")",
					p.Version, hangapi.Version, hangapi.Version)
			}
		}
	}
	return nil
}

func major(v string) (int, bool) {
	v = strings.TrimPrefix(v, "v")
	n, err := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	return n, err == nil
}

func (h *Host) loop() {
	for {
		select {
		case f := <-h.calls:
			f()
		case <-h.done:
			return
		}
	}
}

// Close stops the host once its current call returns. A call stuck in an
// endless loop keeps its goroutine: Zirric cannot cancel a call yet.
func (h *Host) Close() {
	if h != nil {
		close(h.done)
	}
}

func callSafely(m rt.VMCaller, fn rt.RuntimeValue, args ...rt.RuntimeValue) (result rt.RuntimeValue, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("plugin crashed: %v", r)
		}
	}()
	return m.CallFunction(fn, args...)
}

func convertConfig(m *vm.VM, v rt.RuntimeValue, defaults []lsp.ServerConfig, defaultAgents []agent.Config) (*Config, error) {
	if rt.TypeName(v) != "Config" {
		return nil, fmt.Errorf("returned %s, not a hang.Config", rt.TypeName(v))
	}
	list, ok := v.Lookup("bindings").(rt.Array)
	if !ok {
		return nil, fmt.Errorf("bindings is not a list")
	}
	cfg := &Config{}
	for i, b := range list {
		if rt.TypeName(b) == "On" {
			kind := rt.TypeName(b.Lookup("event"))
			event, ok := Events[kind]
			if !ok {
				return nil, fmt.Errorf("bindings[%d]: On needs a hang.Event (hang.Opened() or hang.Saved()), not a %s", i, kind)
			}
			cfg.Bindings = append(cfg.Bindings, Bind{Event: event, Plugin: &Plugin{fn: b.Lookup("run"), Name: "on " + event}})
			continue
		}
		if rt.TypeName(b) == "Debugger" {
			d, err := convertDebugger(b)
			if err != nil {
				return nil, fmt.Errorf("bindings[%d]: debugger %q: %w", i, str(b.Lookup("name")), err)
			}
			cfg.Bindings = append(cfg.Bindings, Bind{Debugger: d})
			continue
		}
		if rt.TypeName(b) == "Commands" {
			types, ok := b.Lookup("types").(rt.Array)
			if !ok {
				return nil, fmt.Errorf("bindings[%d]: Commands takes a list of types", i)
			}
			for _, t := range types {
				pc, err := pluginCommand(m, t)
				if err != nil {
					return nil, fmt.Errorf("bindings[%d]: %w", i, err)
				}
				cfg.Bindings = append(cfg.Bindings, Bind{PluginCommand: pc})
			}
			continue
		}
		if rt.TypeName(b) == "ClientCommand" {
			c := &ClientCommand{Command: str(b.Lookup("command"))}
			if c.Command == "" {
				return nil, fmt.Errorf("bindings[%d]: ClientCommand needs a command's name", i)
			}
			c.Run = &Plugin{fn: b.Lookup("run"), Name: c.Command}
			cfg.Bindings = append(cfg.Bindings, Bind{ClientCommand: c})
			continue
		}
		if rt.TypeName(b) == "DebugTests" {
			name := str(b.Lookup("debugger"))
			launch, err := fromZirric(b.Lookup("launch"))
			m, _ := launch.(map[string]any)
			switch {
			case name == "":
				return nil, fmt.Errorf("bindings[%d]: DebugTests needs a debugger's name", i)
			case err != nil:
				return nil, fmt.Errorf("bindings[%d]: DebugTests %q: launch: %w", i, name, err)
			case m == nil:
				return nil, fmt.Errorf("bindings[%d]: DebugTests %q: launch must be a dict", i, name)
			}
			cfg.Bindings = append(cfg.Bindings, Bind{DebugTests: &DebugTests{name, m}})
			continue
		}
		bind := Bind{Mode: str(b.Lookup("mode")), Keys: str(b.Lookup("keys"))}
		switch rt.TypeName(b) {
		case "Binding":
			bind.Help = str(b.Lookup("help"))
			bind.Plugin = &Plugin{fn: b.Lookup("run"), Name: bind.Keys}
		case "Key":
			cmd := b.Lookup("command")
			name, args, err := commandOf(m, cmd)
			if err != nil {
				return nil, fmt.Errorf("bindings[%d] (%q): %w", i, bind.Keys, err)
			}
			p, err := runEffectsOf(m, cmd, name)
			if err != nil {
				return nil, fmt.Errorf("bindings[%d] (%q): %w", i, bind.Keys, err)
			}
			if p != nil { // a command of the config's own
				bind.Plugin, bind.Help = p, ":"+cmdargs.Line(name, args, false)
				break
			}
			bind.Command, bind.Args = name, args
		case "Unbind":
			bind.Unbind = true
		default:
			return nil, fmt.Errorf("bindings[%d] is a %s, not a hang.Bind", i, rt.TypeName(b))
		}
		cfg.Bindings = append(cfg.Bindings, bind)
	}
	servers, err := convertServers(v.Lookup("servers"), defaults)
	if err != nil {
		return nil, err
	}
	cfg.Servers = servers
	if cfg.Agents, err = convertAgents(v.Lookup("agents"), defaultAgents); err != nil {
		return nil, err
	}
	theme := v.Lookup("theme")
	if rt.TypeName(theme) != "Theme" {
		return nil, fmt.Errorf("theme is a %s, not a hang.Theme", rt.TypeName(theme))
	}
	opts, ok := v.Lookup("options").(rt.Dict)
	if !ok {
		return nil, fmt.Errorf("options must be a dict")
	}
	for k, o := range opts {
		ks, ok := k.(rt.String)
		if !ok {
			return nil, fmt.Errorf("option names must be strings")
		}
		var val string
		switch o := o.(type) {
		case rt.String:
			val = string(o)
		case rt.Bool:
			val = strconv.FormatBool(bool(o))
		case rt.Int:
			val = strconv.FormatInt(int64(o), 10)
		case rt.Array: // Ints, as rulers: [80, 120]; or Strings, as statusline.left
			parts := make([]string, len(o))
			for i, e := range o {
				switch e := e.(type) {
				case rt.Int:
					parts[i] = strconv.FormatInt(int64(e), 10)
				case rt.String:
					parts[i] = string(e)
				default:
					return nil, fmt.Errorf("option %s lists a %s, not an Int or a String", ks, rt.TypeName(e))
				}
				if i > 0 && rt.TypeName(o[i]) != rt.TypeName(o[0]) {
					return nil, fmt.Errorf("option %s mixes %s and %s; list only Ints or only Strings", ks, rt.TypeName(o[0]), rt.TypeName(o[i]))
				}
			}
			val = strings.Join(parts, ",")
		default:
			return nil, fmt.Errorf("option %s is a %s, not a Bool, Int, String or list", ks, rt.TypeName(o))
		}
		if cfg.Options == nil {
			cfg.Options = map[string]string{}
		}
		cfg.Options[string(ks)] = val
	}
	cfg.Theme.Name = str(theme.Lookup("name"))
	colors, ok := theme.Lookup("colors").(rt.Dict)
	if !ok {
		return nil, fmt.Errorf("theme colors must be a dict")
	}
	for k, c := range colors {
		ks, ok1 := k.(rt.String)
		cs, ok2 := c.(rt.String)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("theme colors must map strings to strings")
		}
		if cfg.Theme.Colors == nil {
			cfg.Theme.Colors = map[string]string{}
		}
		cfg.Theme.Colors[string(ks)] = string(cs)
	}
	return cfg, nil
}

func str(v rt.RuntimeValue) string {
	if s, ok := v.(rt.String); ok {
		return string(s)
	}
	return ""
}

func convertDebugger(b rt.RuntimeValue) (*Debugger, error) {
	d := &Debugger{Name: str(b.Lookup("name")), PortArg: str(b.Lookup("portArg"))}
	if d.Name == "" {
		return nil, fmt.Errorf("it needs a name")
	}
	var err error
	if d.Command, err = stringList(b.Lookup("command")); err != nil {
		return nil, fmt.Errorf("command: %w", err)
	}
	if len(d.Command) == 0 {
		return nil, fmt.Errorf("command is empty")
	}
	if d.Files, err = stringList(b.Lookup("files")); err != nil {
		return nil, fmt.Errorf("files: %w", err)
	}
	launch, err := fromZirric(b.Lookup("launch"))
	if err != nil {
		return nil, fmt.Errorf("launch: %w", err)
	}
	if d.Launch, _ = launch.(map[string]any); d.Launch == nil {
		return nil, fmt.Errorf("launch must be a dict")
	}
	if d.PortArg != "" && !strings.Contains(d.PortArg, "{}") {
		return nil, fmt.Errorf("portArg %q has no {} for the port", d.PortArg)
	}
	built, _ := b.Lookup("builtProgram").(rt.Bool)
	d.BuiltProgram = bool(built)
	return d, nil
}

// convertAgents reads the agents configure returned. Env is kept from the
// built-in agent of the same name.
func convertAgents(v rt.RuntimeValue, defaults []agent.Config) ([]agent.Config, error) {
	list, ok := v.(rt.Array)
	if !ok {
		return nil, fmt.Errorf("agents is not a list")
	}
	var out []agent.Config
	for i, a := range list {
		if rt.TypeName(a) != "Agent" {
			return nil, fmt.Errorf("agents[%d] is a %s, not a hang.Agent", i, rt.TypeName(a))
		}
		cfg := agent.Config{Name: str(a.Lookup("name"))}
		command, err := stringList(a.Lookup("command"))
		if err != nil || len(command) == 0 || cfg.Name == "" {
			return nil, fmt.Errorf("agents[%d] (%s): an agent needs a name and a command, a non-empty list of strings", i, cfg.Name)
		}
		cfg.Command = command
		for _, d := range defaults {
			if d.Name == cfg.Name {
				cfg.Env = d.Env
			}
		}
		out = append(out, cfg)
	}
	return out, nil
}
