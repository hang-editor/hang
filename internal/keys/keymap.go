// Package keys resolves key presses to commands: keymaps with nested
// submaps, counts, register prefixes and pending sequences. It knows
// nothing about what a command does.
//
// Keys are written with Bubble Tea's key names: "a", "A", "ctrl+w", "alt+;",
// "space", "esc". A sequence separates keys with spaces: "space g s".
package keys

import (
	"fmt"
	"strings"
)

// Command is whatever the caller binds: hang binds motions and actions.
type Command any

// Binding is what a key leads to: a command or a submap, never both.
type Binding struct {
	Command Command
	Submap  *Keymap
}

// Keymap maps keys to bindings. A keymap with a parent falls back to the
// parent for keys it does not bind itself.
type Keymap struct {
	// Name is shown in the popup listing a submap's keys.
	Name string
	// Sticky keeps the submap open after a command, until a key it does
	// not bind or "esc".
	Sticky bool
	// Parent is consulted for keys this keymap does not bind.
	Parent *Keymap

	bindings map[string]Binding
	order    []string
}

// New returns an empty keymap.
func New(name string) *Keymap {
	return &Keymap{Name: name, bindings: map[string]Binding{}}
}

// Sequence splits a written key sequence into its keys.
func Sequence(seq string) []string { return strings.Fields(seq) }

// Lookup returns the binding for key, looking into parents too.
func (k *Keymap) Lookup(key string) (Binding, bool) {
	for m := k; m != nil; m = m.Parent {
		if b, ok := m.bindings[key]; ok {
			return b, true
		}
	}
	return Binding{}, false
}

// Entry is one key of a keymap, in the order it was bound.
type Entry struct {
	Key     string
	Binding Binding
}

// Entries lists the keys this keymap binds itself, in binding order.
func (k *Keymap) Entries() []Entry {
	out := make([]Entry, 0, len(k.order))
	for _, key := range k.order {
		out = append(out, Entry{key, k.bindings[key]})
	}
	return out
}

func (k *Keymap) set(key string, b Binding) {
	if _, ok := k.bindings[key]; !ok {
		k.order = append(k.order, key)
	}
	k.bindings[key] = b
}

// Bind binds a key sequence to a command, creating submaps on the way.
// Binding over an existing submap or through an existing command is an
// error, because it would silently hide other bindings: use Rebind.
func (k *Keymap) Bind(seq string, cmd Command) error {
	return k.bind(seq, Binding{Command: cmd}, false)
}

// BindSubmap binds a key sequence to a submap, merging into an existing one.
func (k *Keymap) BindSubmap(seq string, sub *Keymap) error {
	return k.bind(seq, Binding{Submap: sub}, false)
}

// Rebind binds like Bind, replacing whatever is in the way.
func (k *Keymap) Rebind(seq string, cmd Command) error {
	return k.bind(seq, Binding{Command: cmd}, true)
}

// MustBind is Bind for fixed keymaps, where a conflict is a bug.
func (k *Keymap) MustBind(seq string, cmd Command) {
	if err := k.Bind(seq, cmd); err != nil {
		panic(err)
	}
}

func (k *Keymap) bind(seq string, b Binding, replace bool) error {
	path := Sequence(seq)
	if len(path) == 0 {
		return fmt.Errorf("empty key sequence")
	}
	m := k
	for i, key := range path[:len(path)-1] {
		existing, ok := m.bindings[key]
		switch {
		case ok && existing.Submap != nil:
			m = existing.Submap
		case ok && !replace:
			return fmt.Errorf("%q: %q is already bound to a command", seq, strings.Join(path[:i+1], " "))
		default:
			sub := New(strings.Join(path[:i+1], " "))
			m.set(key, Binding{Submap: sub})
			m = sub
		}
	}
	last := path[len(path)-1]
	existing, ok := m.bindings[last]
	switch {
	case !ok || replace:
		m.set(last, b)
	case existing.Submap != nil && b.Submap != nil:
		for _, e := range b.Submap.Entries() {
			if err := existing.Submap.bind(e.Key, e.Binding, false); err != nil {
				return fmt.Errorf("%q: %w", seq, err)
			}
		}
	case existing.Submap != nil:
		return fmt.Errorf("%q is a submap; binding a command there would hide its keys", seq)
	default:
		return fmt.Errorf("%q is already bound", seq)
	}
	return nil
}

// Unbind removes what a key sequence is bound to in this keymap. Removing a
// key that is not bound is not an error.
func (k *Keymap) Unbind(seq string) error {
	path := Sequence(seq)
	if len(path) == 0 {
		return fmt.Errorf("empty key sequence")
	}
	m := k
	for _, key := range path[:len(path)-1] {
		b, ok := m.bindings[key]
		if !ok || b.Submap == nil {
			return nil
		}
		m = b.Submap
	}
	last := path[len(path)-1]
	if _, ok := m.bindings[last]; !ok {
		return nil
	}
	delete(m.bindings, last)
	for i, key := range m.order {
		if key == last {
			m.order = append(m.order[:i:i], m.order[i+1:]...)
			break
		}
	}
	return nil
}
