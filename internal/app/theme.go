package app

import (
	"fmt"
	"image/color"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hang-editor/hang/internal/config"
	"github.com/hang-editor/hang/internal/editor"
	"github.com/hang-editor/hang/internal/syntax"
	"github.com/hang-editor/hang/internal/ui/picker"
)

// Theme is the palette every style is made from: hex colors or ANSI
// numbers. An empty color leaves the terminal's own.
type Theme struct {
	Fg, FgDim, Muted, Subtle       string // text, punctuation, comments and gutters, inactive status
	Surface, StatusBg              string // menus and inactive status lines, the active status line
	Selection, MenuSelected        string
	Cursor, Secondary, OnAccent    string // primary and other cursors, text on them and on mode labels
	Blue, Cyan, Teal, Sky          string
	Green, Orange, Yellow, Red     string
	Magenta, Pink, Info, HintColor string
	// CursorLine, IndentGuide and Whitespace paint the cursorline,
	// indent-guides and whitespace options; empty takes StatusBg and
	// Selection.
	CursorLine, IndentGuide, Whitespace string
}

// or is c, or else when c is empty.
func or(c, otherwise string) string {
	if c == "" {
		return otherwise
	}
	return c
}

// themes are the built-in themes; DefaultTheme is used without a choice.
var themes = map[string]Theme{
	"tokyonight": {
		Fg: "#c0caf5", FgDim: "#a9b1d6", Muted: "#565f89", Subtle: "#737aa2",
		Surface: "#1f2335", StatusBg: "#292e42", Selection: "#3b4261", MenuSelected: "#364a82",
		Cursor: "#a0a8cd", Secondary: "#6b7089", OnAccent: "#1a1b26",
		Blue: "#7aa2f7", Cyan: "#7dcfff", Teal: "#2ac3de", Sky: "#89ddff",
		Green: "#9ece6a", Orange: "#ff9e64", Yellow: "#e0af68", Red: "#f7768e",
		Magenta: "#bb9af7", Pink: "#ff007c", Info: "#0db9d7", HintColor: "#1abc9c",
	},
	"tokyonight-day": {
		Fg: "#3760bf", FgDim: "#6172b0", Muted: "#848cb5", Subtle: "#6172b0",
		Surface: "#d0d5e3", StatusBg: "#c4c8da", Selection: "#b6bfe2", MenuSelected: "#99a7df",
		Cursor: "#3760bf", Secondary: "#848cb5", OnAccent: "#e1e2e7",
		Blue: "#2e7de9", Cyan: "#007197", Teal: "#188092", Sky: "#006a83",
		Green: "#587539", Orange: "#b15c00", Yellow: "#8c6c3e", Red: "#f52a65",
		Magenta: "#9854f1", Pink: "#d20065", Info: "#07879d", HintColor: "#118c74",
	},
	// ansi follows the terminal's own 16 colors, light or dark.
	"ansi": {
		Muted: "8", Subtle: "8", Surface: "0", StatusBg: "8", Selection: "8", MenuSelected: "4",
		Cursor: "7", Secondary: "8", OnAccent: "0",
		Blue: "4", Cyan: "6", Teal: "6", Sky: "14",
		Green: "2", Orange: "3", Yellow: "3", Red: "1",
		Magenta: "5", Pink: "13", Info: "6", HintColor: "2",
	},
}

// DefaultTheme is the theme hang starts with.
const DefaultTheme = "tokyonight"

// ThemeNames lists the built-in themes, sorted.
func ThemeNames() []string {
	names := make([]string, 0, len(themes))
	for n := range themes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func col(c string) color.Color {
	if c == "" {
		return lipgloss.NoColor{}
	}
	return lipgloss.Color(c)
}

func fg(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(col(c)) }

func on(bg, fgc string) lipgloss.Style {
	return lipgloss.NewStyle().Background(col(bg)).Foreground(col(fgc))
}

func init() { applyTheme(themes[DefaultTheme]) }

// applyTheme makes every style from t. Styles are shared by all windows,
// so a theme is the program's.
func applyTheme(t Theme) {
	popup := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(col(t.Muted)).Padding(0, 1)

	stylePlain = lipgloss.NewStyle()
	styleSelection = lipgloss.NewStyle().Background(col(t.Selection))
	styleCursor = on(t.Cursor, t.OnAccent)
	styleSecondary = on(t.Secondary, t.OnAccent)
	styleGutter = fg(t.Muted)
	styleAdded, styleModified, styleDeleted = fg(t.Green), fg(t.Yellow), fg(t.Red)
	styleGutterCurrent = fg(t.Fg)
	styleStatus = on(t.StatusBg, t.Fg)
	styleStatusInactive = on(t.Surface, t.Subtle)
	styleBorder = fg(t.Selection)
	styleIndentGuide = fg(or(t.IndentGuide, t.Selection))
	styleWhitespace = fg(or(t.Whitespace, t.Selection))
	styleHint = fg(t.Muted).Italic(true)
	rulerColor = col(t.Surface)
	cursorLineColor = col(or(t.CursorLine, t.StatusBg))
	styleJumpLabel = fg(t.Pink).Bold(true)
	styleStartMark, styleStartKey = fg(t.Teal), fg(t.Blue)
	styleInlineValue = fg(t.Cyan).Italic(true)
	styleError = fg(t.Red)
	stylePopup = popup
	stylePopupTitle = lipgloss.NewStyle().Bold(true)
	stylePopupKey = fg(t.Blue)
	modeStyles = map[string]lipgloss.Style{
		"normal": on(t.Blue, t.OnAccent).Bold(true),
		"insert": on(t.Green, t.OnAccent).Bold(true),
		"select": on(t.Orange, t.OnAccent).Bold(true),
	}

	styleMenu = on(t.Surface, t.Fg)
	styleMenuSelected = on(t.MenuSelected, t.Fg)
	styleMenuKind = fg(t.Blue)
	styleMenuDeprecated = lipgloss.NewStyle().Strikethrough(true)
	styleHover = popup
	styleHoverCode = fg(t.Cyan)
	styleMdHeading = fg(t.Blue).Bold(true)
	styleMdBold = lipgloss.NewStyle().Bold(true)
	styleMdItalic = lipgloss.NewStyle().Italic(true)
	styleMdCode = fg(t.Yellow)
	styleMdLink = fg(t.Cyan).Underline(true)
	styleMdQuote = fg(t.Muted)
	styleSigParam = fg(t.Yellow).Underline(true).Bold(true)

	syntaxColors = map[syntax.Class]string{
		syntax.Keyword: t.Magenta, syntax.Type: t.Teal, syntax.Function: t.Blue,
		syntax.Variable: t.Fg, syntax.Constant: t.Orange, syntax.String: t.Green,
		syntax.Escape: t.Sky, syntax.Number: t.Orange, syntax.Comment: t.Muted,
		syntax.Operator: t.Sky, syntax.Punctuation: t.FgDim, syntax.Attribute: t.Yellow,
		syntax.Namespace: t.Cyan, syntax.Tag: t.Red, syntax.Invalid: t.Red,
	}
	severityColors = map[editor.Severity]string{
		editor.SeverityError: t.Red, editor.SeverityWarning: t.Yellow,
		editor.SeverityInfo: t.Info, editor.SeverityHint: t.HintColor,
	}
	cellStyles = makeCellStyles()
	picker.SetColors(col(t.Muted), col(t.Selection), col(t.Orange))
}

// roles maps the role names configs use to a theme's colors.
func (t *Theme) roles() map[string]*string {
	return map[string]*string{
		"fg": &t.Fg, "fgDim": &t.FgDim, "muted": &t.Muted, "subtle": &t.Subtle,
		"surface": &t.Surface, "statusBg": &t.StatusBg, "selection": &t.Selection, "menuSelected": &t.MenuSelected,
		"cursor": &t.Cursor, "secondary": &t.Secondary, "onAccent": &t.OnAccent,
		"blue": &t.Blue, "cyan": &t.Cyan, "teal": &t.Teal, "sky": &t.Sky,
		"green": &t.Green, "orange": &t.Orange, "yellow": &t.Yellow, "red": &t.Red,
		"magenta": &t.Magenta, "pink": &t.Pink, "info": &t.Info, "hint": &t.HintColor,
		"cursorLine": &t.CursorLine, "indentGuide": &t.IndentGuide, "whitespace": &t.Whitespace,
	}
}

// configTheme applies a config's theme: a built-in one, changed by its
// colors. Changed colors make a theme named "config", which :theme can
// return to.
func (m *Model) configTheme(ct config.Theme) error {
	name := ct.Name
	if name == "" && len(ct.Colors) == 0 {
		return nil // the config says nothing about colors
	}
	if name == "" {
		name = DefaultTheme
	}
	t, ok := themes[name]
	if !ok {
		if s := didYouMean(name, ThemeNames()); s != "" {
			return fmt.Errorf("unknown theme %q%s", name, s)
		}
		return fmt.Errorf("unknown theme %q (%s)", name, strings.Join(ThemeNames(), ", "))
	}
	if len(ct.Colors) > 0 {
		roles := t.roles()
		var bad []string
		for role, c := range ct.Colors {
			p, ok := roles[role]
			if !ok {
				known := make([]string, 0, len(roles))
				for r := range roles {
					known = append(known, r)
				}
				sort.Strings(known) // a tie picks the same name each time
				bad = append(bad, role+didYouMean(role, known))
				continue
			}
			*p = c
		}
		if len(bad) > 0 {
			sort.Strings(bad)
			return fmt.Errorf("theme: unknown color roles %s", strings.Join(bad, ", "))
		}
		name = "config"
		themes[name] = t
	}
	m.setTheme(name)
	return nil
}

// setTheme switches to a built-in theme by name.
func (m *Model) setTheme(name string) bool {
	t, ok := themes[name]
	if !ok {
		return false
	}
	applyTheme(t)
	m.theme = name
	return true
}
