package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
	"code.knabel.dev/zirric-lang/hang/internal/editorconfig"
	"code.knabel.dev/zirric-lang/hang/internal/syntax"
	"code.knabel.dev/zirric-lang/hang/internal/text"
)

// readFile returns the contents of path as text and the encoding they
// were in (charset, or detected when that is ""), or "" if it does not
// exist yet: opening a new file is allowed, it is created on the first
// save.
func readFile(path, charset string) (string, string, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		_, enc := decode(nil, charset)
		return "", enc, false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	contents, enc := decode(data, charset)
	return contents, enc, true, nil
}

// writeFile saves contents safely: it writes a temporary file next to path
// and renames it over path, so a crash never leaves half a file. An
// existing file keeps its permissions; a symlink is followed and its target
// replaced.
func writeFile(path, contents string) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".hang-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.WriteString(contents); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// editorConfig returns the .editorconfig properties of path; problems
// reading them are shown and leave the defaults.
func (m *Model) editorConfig(path string) editorconfig.Properties {
	if path == "" {
		return nil
	}
	p, err := editorconfig.For(path)
	if err != nil {
		m.fail(".editorconfig: " + err.Error())
		return nil
	}
	return p
}

// configure applies the buffer's .editorconfig properties that the editor
// keeps: the indent unit, the tab width and the line break.
func configure(b *buffer) {
	b.ed.SetIndent(b.config.IndentUnit(b.ed.Indent()))
	n, _ := b.config.Int("tab_width")
	b.ed.SetTabWidth(n)
	b.ed.SetLineEnding(lineEnding(b.config))
	c := syntax.CommentsFor(b.lexer)
	tokens := editor.CommentTokens{Line: c.Line}
	for _, p := range c.Block {
		tokens.Block = append(tokens.Block, editor.BlockComment{Start: p[0], End: p[1]})
	}
	b.ed.SetCommentTokens(tokens)
}

// lineEnding is the line break end_of_line asks for, or "" (detect it).
// "cr" alone is not supported.
func lineEnding(p editorconfig.Properties) string {
	switch p["end_of_line"] {
	case "lf":
		return "\n"
	case "crlf":
		return "\r\n"
	}
	return ""
}

// fixWhitespace applies trim_trailing_whitespace and insert_final_newline
// to the buffer before it is saved, as one undoable change, so the buffer
// and the file agree.
func (m *Model) fixWhitespace(b *buffer) {
	trim, _ := b.config.Bool("trim_trailing_whitespace")
	final, _ := b.config.Bool("insert_final_newline")
	nl := lineEnding(b.config)
	if !trim && !final && nl == "" {
		return
	}
	t := b.ed.Text()
	s := t.String()
	var edits []text.Edit
	if trim || nl != "" {
		pos := 0
		for _, line := range strings.SplitAfter(s, "\n") {
			body := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			kept := strings.TrimRight(body, " \t")
			if trim && len(kept) < len(body) {
				edits = append(edits, text.Edit{From: pos + len(kept), To: pos + len(body)})
			}
			// end_of_line: every line break becomes the one asked for.
			if brk := line[len(body):]; nl != "" && brk != "" && brk != nl {
				edits = append(edits, text.Edit{From: pos + len(body), To: pos + len(line), Text: nl})
			}
			pos += len(line)
		}
	}
	if final && s != "" && !strings.HasSuffix(s, "\n") {
		if len(edits) > 0 && edits[len(edits)-1].To == len(s) {
			edits[len(edits)-1].Text = b.ed.LineEnding()
		} else {
			edits = append(edits, text.Edit{From: len(s), To: len(s), Text: b.ed.LineEnding()})
		}
	}
	if len(edits) == 0 {
		return
	}
	if err := b.ed.ApplyEdits(edits); err != nil {
		m.fail(err.Error())
		return
	}
	b.ed.Commit()
}
