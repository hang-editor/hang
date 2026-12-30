package config

import (
	"fmt"
	"strings"

	rt "code.knabel.dev/zirric-lang/zirric/pkg/runtime"
	"code.knabel.dev/zirric-lang/zirric/pkg/vm"
)

// commandOf reads a value marked with @hang.Command: the command's name,
// and its fields in order as the arguments, "" ones left out.
func commandOf(m *vm.VM, v rt.RuntimeValue) (string, []string, error) {
	attr, err := m.ResolveModuleMember("hang", "Command")
	if err != nil {
		return "", nil, err
	}
	at, ok := attr.(*rt.AttributeType)
	if !ok {
		return "", nil, fmt.Errorf("hang.Command is a %s, not an attribute", rt.TypeName(attr))
	}
	idx, ok := m.AttributesOf(v)[at.TypeConstantId()]
	if !ok {
		return "", nil, fmt.Errorf("a %s is not a command: mark its type with @hang.Command(name)", rt.TypeName(v))
	}
	marked, err := m.ResolveGlobal(idx)
	if err != nil {
		return "", nil, err
	}
	name := str(marked.Lookup("name"))
	if name == "" {
		return "", nil, fmt.Errorf("%s's @hang.Command names no command", rt.TypeName(v))
	}
	dv, ok := v.(*rt.DataValue)
	if !ok {
		return name, nil, nil
	}
	var args []string
	for i, f := range dv.Values {
		var s string
		switch f := f.(type) {
		case rt.String:
			s = string(f)
		default:
			t, ok := rt.TrivialString(f)
			if !ok {
				return "", nil, fmt.Errorf("%s: field %d is a %s, not a String", rt.TypeName(v), i+1, rt.TypeName(f))
			}
			s = t
		}
		if s != "" {
			args = append(args, s)
		}
	}
	return name, args, nil
}

// CommandLine is a command and its arguments as typed after `:`.
func CommandLine(name string, args []string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}
