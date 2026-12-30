package config

import (
	"fmt"
	"strconv"
	"strings"

	"code.knabel.dev/zirric-lang/zirric/pkg/ast"
	rt "code.knabel.dev/zirric-lang/zirric/pkg/runtime"
	"code.knabel.dev/zirric-lang/zirric/pkg/vm"
)

// commandOf reads a value marked with @hang.Command: the command's name,
// and its fields in order as the arguments, "" ones at the end left out.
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
		args = append(args, s)
	}
	for len(args) > 0 && args[len(args)-1] == "" {
		args = args[:len(args)-1]
	}
	return name, args, nil
}

// PluginCommand is a command a config or plugin defines, registered with
// hang.Commands: a type marked with @hang.Command and @hang.RunEffects.
type PluginCommand struct {
	// Name is what : runs it by; Help the first line of the comment above
	// its type; Fields its fields' names, the arguments in order.
	Name, Help string
	Fields     []string
	fills      []Fill
	typ        *rt.DataType
	run        rt.RuntimeValue
}

// Fill is a field of a command that hang fills in when the command runs,
// marked with one of hang's field attributes.
type Fill struct {
	Field int
	// Kind is the attribute: Count, Register, Selection, NextKey or
	// Prompt; Label a Prompt's.
	Kind, Label string
}

// Asks reports whether hang asks for the field: a key or a line.
func (f Fill) Asks() bool { return f.Kind == "NextKey" || f.Kind == "Prompt" }

var fillKinds = []string{"Count", "Register", "Selection", "NextKey", "Prompt"}

// fillsOf lists the fields of dt that hang fills in.
func fillsOf(m *vm.VM, dt *rt.DataType) ([]Fill, error) {
	var out []Fill
	for i := range dt.Fields() {
		attrs := dt.FieldAttributesAt(i)
		if len(attrs) == 0 {
			continue
		}
		for _, k := range fillKinds {
			v, err := attribute(m, attrs, k)
			if err != nil {
				return nil, err
			}
			if v != nil {
				f := Fill{Field: i, Kind: k}
				if k == "Prompt" {
					f.Label = str(v.Lookup("label"))
				}
				out = append(out, f)
				break
			}
		}
	}
	return out, nil
}

// With is the command with args filling its fields in order; a field
// hang fills in that is not given stays empty, for hang to fill.
func (c *PluginCommand) With(args []string) *Plugin {
	values := make([]rt.RuntimeValue, len(c.Fields))
	for i := range values {
		arg := ""
		if i < len(args) {
			arg = args[i]
		}
		values[i] = rt.String(arg)
	}
	for _, f := range c.fills {
		if f.Kind == "Count" { // an Int
			n, _ := strconv.Atoi(argAt(args, f.Field))
			values[f.Field] = rt.Int(n)
		}
	}
	return &Plugin{fn: c.run, Name: c.Name, self: rt.MakeDataValue(c.typ, values), Fills: c.fills}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// Given reports whether p's command value has its field set: not "", and
// not 0 for a count. hang fills in only fields that are not.
func (p *Plugin) Given(field int) bool {
	dv, ok := p.self.(*rt.DataValue)
	if !ok || field >= len(dv.Values) {
		return false
	}
	switch v := dv.Values[field].(type) {
	case rt.String:
		return v != ""
	case rt.Int:
		return v != 0
	}
	return dv.Values[field] != nil
}

// attribute is the payload of the attribute hang.<name> on attrs, or nil.
func attribute(m *vm.VM, attrs map[rt.TypeId]int, name string) (rt.RuntimeValue, error) {
	v, err := m.ResolveModuleMember("hang", name)
	if err != nil {
		return nil, err
	}
	at, ok := v.(*rt.AttributeType)
	if !ok {
		return nil, fmt.Errorf("hang.%s is a %s, not an attribute", name, rt.TypeName(v))
	}
	idx, ok := attrs[at.TypeConstantId()]
	if !ok {
		return nil, nil
	}
	return m.ResolveGlobal(idx)
}

// pluginCommand reads a type given to hang.Commands.
func pluginCommand(m *vm.VM, v rt.RuntimeValue) (*PluginCommand, error) {
	dt, ok := v.(*rt.DataType)
	if !ok {
		return nil, fmt.Errorf("hang.Commands takes types, as hang.Commands([Surround]), not a %s", rt.TypeName(v))
	}
	name := dt.Symbol.Name
	marked, err := attribute(m, dt.TypeAttributes(), "Command")
	if err != nil {
		return nil, err
	}
	if marked == nil {
		return nil, fmt.Errorf("%s is not marked with @hang.Command(name)", name)
	}
	impl, err := attribute(m, dt.TypeAttributes(), "RunEffects")
	if err != nil {
		return nil, err
	}
	if impl == nil {
		return nil, fmt.Errorf("%s has no @hang.RunEffects(run) to carry it out", name)
	}
	c := &PluginCommand{Name: str(marked.Lookup("name")), typ: dt, run: impl.Lookup("run")}
	if c.Name == "" {
		return nil, fmt.Errorf("%s's @hang.Command names no command", name)
	}
	if decl, ok := dt.Symbol.Decl.(*ast.DeclData); ok && decl.Docs != nil {
		c.Help, _, _ = strings.Cut(strings.TrimSpace(decl.Docs.Content), "\n")
	}
	if c.fills, err = fillsOf(m, dt); err != nil {
		return nil, err
	}
	for _, f := range dt.Fields() {
		c.Fields = append(c.Fields, f.Name)
	}
	return c, nil
}

// runEffectsOf is the Plugin carrying out a command value whose type has
// @hang.RunEffects, called with the value; nil for other commands.
func runEffectsOf(m *vm.VM, v rt.RuntimeValue, name string) (*Plugin, error) {
	impl, err := attribute(m, m.AttributesOf(v), "RunEffects")
	if err != nil || impl == nil {
		return nil, err
	}
	p := &Plugin{fn: impl.Lookup("run"), Name: name, self: v}
	if dv, ok := v.(*rt.DataValue); ok {
		if dt, ok := m.ResolveType(dv.TypeId).(*rt.DataType); ok {
			if p.Fills, err = fillsOf(m, dt); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}
