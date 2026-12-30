// Package hangapi embeds the hang Zirric module, the API configs and plugins
// import. hang compiles configs against this copy, whatever version of the
// API a config's Cavefile installs for its own tooling.
package hangapi

import (
	_ "embed"
	"strings"
)

//go:embed hang.zirr
var Source []byte

// Commands is the module hang.commands, commands/commands.zirr: every
// built-in command as a type, written by tools/docgen.
//
//go:embed commands/commands.zirr
var Commands []byte

// Version is the API version, as `const version` in hang.zirr declares it.
var Version = func() string {
	for _, line := range strings.Split(string(Source), "\n") {
		if v, ok := strings.CutPrefix(line, "const version = "); ok {
			return strings.Trim(v, "\" \t\r")
		}
	}
	panic("hang.zirr declares no version")
}()
