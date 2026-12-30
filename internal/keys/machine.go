package keys

// Outcome says what a key press resolved to.
type Outcome int

const (
	// Pending means more keys are needed: a submap opened, or a count or
	// register prefix was typed.
	Pending Outcome = iota
	// Run means a command was found.
	Run
	// Unbound means the key is bound nowhere. In insert mode the caller
	// usually types it.
	Unbound
	// Cancelled means "esc" closed an open submap or dropped a prefix.
	Cancelled
)

// Result is what Feed resolved.
type Result struct {
	Outcome Outcome
	Command Command
	// Count is the count typed before the command, or 0 for none.
	Count int
	// Register is the register chosen with the register prefix, or "".
	Register string
	// Keys are the keys that led here, prefixes included.
	Keys []string
}

// Options are the per-mode rules for prefixes.
type Options struct {
	// Counts lets digits before a command form a count, or after a
	// submap's key when the submap does not bind them (g 3 g).
	Counts bool
	// RegisterKey, when set, makes that key followed by any other key
	// choose a register, as `"` does in Helix and Vim.
	RegisterKey string
}

// Machine remembers a partly typed key sequence.
type Machine struct {
	submap        *Keymap
	count         int
	register      string
	awaitRegister bool
	keys          []string
}

// Pending returns the open submap, or nil.
func (m *Machine) Pending() *Keymap { return m.submap }

// Keys returns the keys typed so far in the current sequence.
func (m *Machine) Keys() []string { return m.keys }

// Reset forgets any partly typed sequence.
func (m *Machine) Reset() { *m = Machine{} }

// Feed resolves one key against root.
func (m *Machine) Feed(root *Keymap, key string, opts Options) Result {
	m.keys = append(m.keys, key)

	if m.awaitRegister {
		m.awaitRegister = false
		m.register = KeyText(key)
		return m.pending()
	}

	if m.submap == nil {
		switch {
		case opts.RegisterKey != "" && key == opts.RegisterKey:
			m.awaitRegister = true
			return m.pending()
		case opts.Counts && isDigit(key) && (key != "0" || m.count > 0):
			m.count = m.count*10 + int(key[0]-'0')
			return m.pending()
		}
	}

	from := root
	if m.submap != nil {
		from = m.submap
	}
	b, ok := from.Lookup(key)
	if !ok && m.submap != nil && opts.Counts && isDigit(key) && (key != "0" || m.count > 0) {
		m.count = m.count*10 + int(key[0]-'0')
		return m.pending()
	}
	switch {
	case !ok && m.submap != nil:
		keys := m.keys
		m.Reset()
		if key == "esc" {
			return Result{Outcome: Cancelled, Keys: keys}
		}
		return Result{Outcome: Unbound, Keys: keys}
	case !ok:
		res := Result{Outcome: Unbound, Count: m.count, Register: m.register, Keys: m.keys}
		if key == "esc" && (m.count > 0 || m.register != "") {
			res = Result{Outcome: Cancelled, Keys: m.keys}
		}
		m.Reset()
		return res
	case b.Submap != nil:
		m.submap = b.Submap
		return m.pending()
	}

	res := Result{Outcome: Run, Command: b.Command, Count: m.count, Register: m.register, Keys: m.keys}
	if m.submap != nil && m.submap.Sticky {
		// Stay in the submap, but start a fresh count and register.
		sub := m.submap
		m.Reset()
		m.submap = sub
		return res
	}
	m.Reset()
	return res
}

func (m *Machine) pending() Result {
	return Result{Outcome: Pending, Count: m.count, Register: m.register, Keys: m.keys}
}

func isDigit(key string) bool { return len(key) == 1 && key[0] >= '0' && key[0] <= '9' }

// KeyText returns the text a key types: the character for a printable
// key, " " for "space", "\t" for "tab", "\n" for "enter", and "" otherwise.
func KeyText(key string) string {
	switch key {
	case "space":
		return " "
	case "tab":
		return "\t"
	case "enter":
		return "\n"
	}
	if n := len([]rune(key)); n == 1 {
		return key
	}
	return ""
}
