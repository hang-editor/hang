package editor

// recordInsert keeps the keys . repeats: those of a command typed
// outside insert mode that enters it, and every key until insert mode
// ends. Called before key is handled, its result after.
func (e *Editor) recordInsert(key string, wasInsert bool) func() {
	if e.shared.repeating {
		return func() {}
	}
	if !wasInsert {
		e.cmdKeys = append(e.cmdKeys, key)
	}
	return func() {
		nowInsert := e.Mode().Insert
		switch {
		case wasInsert:
			e.inserting = append(e.inserting, key)
			if !nowInsert {
				e.shared.lastInsert, e.inserting = e.inserting, nil
			}
		case nowInsert:
			e.inserting, e.cmdKeys = e.cmdKeys, nil
		case len(e.PendingKeys()) == 0 && e.awaiting == nil && e.prompt == nil:
			e.cmdKeys = nil // a command that stayed outside insert mode
		}
	}
}

// RepeatLastInsert types the last insert again, the command that entered
// insert mode included, count times.
var RepeatLastInsert = &Action{Name: "repeat-last-insert", Help: "Repeat last insert", Run: func(e *Editor, c Ctx) {
	ks := e.shared.lastInsert
	if len(ks) == 0 {
		e.Fail("Nothing to repeat: insert something first")
		return
	}
	if e.shared.repeating {
		return
	}
	e.shared.repeating = true
	defer func() { e.shared.repeating = false }()
	for i := 0; i < c.Count; i++ {
		for _, k := range ks {
			if f := e.shared.ReplayKey; f != nil {
				f(k)
			} else {
				e.HandleKey(k)
			}
		}
	}
}}
