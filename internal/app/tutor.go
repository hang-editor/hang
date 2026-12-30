package app

import _ "embed"

//go:embed tutor.txt
var tutorText string

// tutor is :tutor: a fresh copy of the tutor in a buffer of its own,
// editable and never saved, so its exercises can be done in place.
func (m *Model) tutor() {
	b := m.addBuffer("", tutorText)
	b.title = "[tutor]"
	m.show(b)
}

// Tutor shows the tutor, for hang --tutor.
func (m *Model) Tutor() { m.tutor() }
