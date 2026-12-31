package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/editorconfig"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/text"
)

// readFile returns the contents of path as text and the encoding they
// were in (charset, or detected when that is ""), or "" if it does not
// exist yet: opening a new file is allowed, it is created on the first
// save.
func readFile(path, charset string) (string, string, bool, error) {
	// A pipe would wait for a writer, a device such as /dev/zero never
	// end: hang edits files.
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() && !info.IsDir() {
		return "", "", false, fmt.Errorf("%s is not a file but a pipe or device; hang edits files", displayPath(path))
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		_, enc := decode(nil, charset)
		return "", enc, false, nil
	}
	if errors.Is(err, fs.ErrPermission) {
		return "", "", false, fmt.Errorf("hang may not read %s; its permissions keep it out", displayPath(path))
	}
	if err != nil {
		return "", "", false, fmt.Errorf("cannot read %s: %w", displayPath(path), unwrapPath(err))
	}
	contents, enc := decode(data, charset)
	return contents, enc, true, nil
}

// unwrapPath is err without the path an os error repeats.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// writeFile saves contents safely: it writes a temporary file next to path
// and renames it over path, so a crash never leaves half a file. An
// existing file keeps its permissions; a symlink is followed and its target
// replaced. A file hang may not write is refused unless force is set, as
// the rename would replace it regardless. A file with other names (a hard
// link), or in a folder hang may not write in, is written in place: a new
// file would leave the other names with the old text, or cannot be made.
func writeFile(path, contents string, force bool) (werr error) {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return fmt.Errorf("%s is a folder; :w <path> writes to another name", filepath.Base(path))
		}
		if !info.Mode().IsRegular() {
			// Opening a pipe to write waits for a reader; replacing it
			// would break whoever uses it.
			return fmt.Errorf("%s is not a file but a pipe or device; :w <path> writes to another name", displayPath(path))
		}
		mode = info.Mode().Perm()
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err == nil {
			f.Close()
			if linkCount(info) > 1 {
				return writeInPlace(path, contents)
			}
		} else if errors.Is(err, fs.ErrPermission) && !force {
			return fmt.Errorf("%s is read-only; :w! writes it anyway", filepath.Base(path))
		}
		writable := err == nil
		defer func() {
			// The folder takes no new file, but the file may be written.
			if errors.Is(werr, errFolderReadOnly) && writable {
				werr = writeInPlace(path, contents)
			}
		}()
	}
	if dir := filepath.Dir(path); dir != "" {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the folder %s does not exist; :w! creates it", dir)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".hang-*")
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w %s", errFolderReadOnly, filepath.Dir(path))
	}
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

// errFolderReadOnly is a folder that takes no new files.
var errFolderReadOnly = errors.New("hang may not write in the folder")

// writeInPlace overwrites the file itself, keeping it: its other names,
// its owner and its permissions.
func writeInPlace(path, contents string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(contents); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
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

// lineEnding is the line break end_of_line asks for in the buffer, or ""
// (detect it). A "cr" file holds line feeds in its buffer (fromCR).
func lineEnding(p editorconfig.Properties) string {
	switch p["end_of_line"] {
	case "lf", "cr":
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

// fromCR turns the lone carriage returns of a file with classic Mac line
// breaks into line feeds, which the buffer's lines break at, and reports
// whether it did. A file has them when end_of_line says "cr", or, with
// no end_of_line, when it has carriage returns and no line feed at all.
func fromCR(s, eol string) (string, bool) {
	switch {
	case eol == "cr":
	case eol == "" && strings.Contains(s, "\r") && !strings.Contains(s, "\n"):
	default:
		return s, false
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), true
}

// toCR turns the buffer's line feeds back into the file's carriage
// returns.
func toCR(s string) string { return strings.ReplaceAll(s, "\n", "\r") }

// fileFormat is how a buffer's text is held in its file: the encoding
// and whether lines break with lone carriage returns. git's copies of the
// file are in it too.
type fileFormat struct {
	encoding string
	cr       bool
}

func (b *buffer) format() fileFormat { return fileFormat{b.encoding, b.cr} }

// text turns a copy of the file, as git holds it, into buffer text.
func (f fileFormat) text(raw string) string {
	s, _ := decode([]byte(raw), f.encoding)
	if f.cr {
		s, _ = fromCR(s, "cr")
	}
	return s
}

// file turns buffer text into the file's bytes.
func (f fileFormat) file(s string) (string, error) {
	if f.cr {
		s = toCR(s)
	}
	data, err := encode(s, f.encoding)
	return string(data), err
}

// textOf is path's text and format: an open buffer's, unsaved changes
// included, else the file's, read as opening it would. A missing file is
// an error wrapping fs.ErrNotExist, with UTF-8 and line feeds as its
// format.
func (m *Model) textOf(path string) (string, fileFormat, error) {
	if b := m.bufferOf(path); b != nil {
		return b.ed.Text().String(), b.format(), nil
	}
	return m.fileText(path)
}

// fileText is the text of the file at path, read as opening it would,
// and its format, whether or not a buffer holds it.
func (m *Model) fileText(path string) (string, fileFormat, error) {
	ec := m.editorConfig(path)
	contents, enc, exists, err := readFile(path, ec["charset"])
	if err != nil {
		return "", fileFormat{}, err
	}
	if !exists {
		return "", fileFormat{encoding: enc}, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
	contents, cr := fromCR(contents, ec["end_of_line"])
	return contents, fileFormat{enc, cr}, nil
}
