package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	hangapi "github.com/hang-editor/hang"
)

// Init creates a config in dir: a Cavefile that lists the hang API, and a
// config that changes nothing yet. It refuses to overwrite an existing one.
func Init(dir string) error {
	return initWith(dir, fmt.Sprintf(gitDependency, APIURL, hangapi.Version))
}

// InitLocal creates a config as Init does, whose Cavefile lists the copy
// of the hang API in apiDir that WriteAPI wrote, for where Zirric's tools
// cannot fetch it, as in the browser.
func InitLocal(dir, apiDir string) error {
	return initWith(dir, fmt.Sprintf(localDependency, filepath.ToSlash(apiDir)))
}

// WriteAPI writes hang's own copy of the hang API into dir, as a Zirric
// package that a config can list with InitLocal.
func WriteAPI(dir string) error {
	files := map[string][]byte{
		"Cavefile":               []byte(apiCavefile),
		"hang.zirr":              hangapi.Source,
		"commands/commands.zirr": hangapi.Commands,
	}
	for name, contents := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, contents, 0o644); err != nil {
			return err
		}
	}
	return nil
}

const apiCavefile = `// hang's own copy of the hang API, for Zirric's tools.
mod hang

import cave

@cave.Package()
data Hang {}
`

func initWith(dir, dependency string) error {
	if _, err := os.Stat(filepath.Join(dir, "Cavefile")); err == nil {
		return fmt.Errorf("%s already has a Cavefile", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]string{
		"Cavefile":    fmt.Sprintf(cavefileTemplate, dependency),
		"config.zirr": configTemplate,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// APIURL is the repository Zirric's tools fetch the hang API from:
// hang's own, whose root is the API package.
const APIURL = "https://github.com/hang-editor/hang"

const cavefileTemplate = `// The hang config. hang compiles it with its own copy of the hang API;
// the dependency below is for zirric test, zirric fmt and the language server.
mod user.config

import cave

@cave.Package()
data Config {
%s	hang
}
`

const gitDependency = "\t@cave.Git(%q)\n\t@cave.Version(\"v%s\")\n"

const localDependency = "\t@cave.Git(\"file://%s\")\n"

const configTemplate = `mod user.config

import hang
import hang.commands
import strings

// hang calls configure at startup and on :config-reload. It gets the
// built-in keys, servers and agents, and returns the config to use:
// here, the built-in ones with the changes listed, applied in order.
fn configure(config: hang.Config) -> hang.Config {
	return hang.apply(config, [
		// Built-in language servers run when they are installed; the
		// docs' language servers page lists them by name, and
		// :lsp-info shows those of the current file. hang.Settings
		// changes a server's settings, a hang.server or hang.global
		// (every file) adds one, and hang.Unserve keeps one from
		// running. GitHub Copilot sends your code to GitHub; to keep hang
		// from using it though it is installed, add
		// hang.Unserve("copilot").
		hang.Settings("gopls", ["staticcheck": true]),
		// Colors: a built-in theme ("tokyonight", the default,
		// "tokyonight-day", "ansi") and colors of its roles to change,
		// as ["blue": "#7aa2f7"].
		hang.Theme("tokyonight", [:]),
		// Options take their :set names; the docs' options page lists
		// them all. The two below are hang's defaults, written out to
		// change. Some to try: "line-number": "relative", "cursorline":
		// true, "bufferline": "multiple", "indent-guides.render": true,
		// "whitespace.render": "all", "rulers": [80], and
		// "statusline.right": ["diagnostics", "version-control",
		// "position"].
		hang.Options(["scrolloff": 3, "soft-wrap.enable": true]),
		// Bindings; modes are hang.normal, hang.insert and hang.select.
		// hang.Command binds a key command, hang.execute a : command
		// line and hang.Binding a function. hang.Unbind removes what keys
		// do. Keys bound here replace hang's own: the Keys page of the
		// docs list those, and space, g or z followed by a wait shows
		// them.
		hang.Key(hang.normal, "space n", commands.BufferNext()),
		hang.Key(hang.normal, "space v", commands.Commit("")),
		hang.Binding(hang.normal, "space u", "Uppercase selections", upper),
	])
}

// Turns every selection to upper case.
fn upper(ctx: hang.Context) -> [hang.Effect] {
	return hang.replaceEach(ctx, strings.toUpper)
}
`
