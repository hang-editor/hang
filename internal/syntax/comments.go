package syntax

import "github.com/alecthomas/chroma/v2"

// Comments are a language's comment tokens, from Helix's languages.toml:
// the first line token is the one inserted; each block pair is a start
// and an end token.
type Comments struct {
	Line  []string
	Block [][2]string
}

var (
	cBlock    = [][2]string{{"/*", "*/"}}
	slashes   = Comments{Line: []string{"//"}, Block: cBlock}
	hashes    = Comments{Line: []string{"#"}}
	dashes    = Comments{Line: []string{"--"}}
	semicolon = Comments{Line: []string{";"}}
	markup    = Comments{Block: [][2]string{{"<!--", "-->"}}}
)

// comments maps Chroma lexer names to tokens.
var comments = map[string]Comments{
	"Go": slashes, "C": slashes, "C++": slashes, "C#": slashes, "Java": slashes,
	"JavaScript": slashes, "TypeScript": slashes, "TSX": slashes, "Kotlin": slashes,
	"Scala": slashes, "Dart": slashes, "Groovy": slashes, "PHP": slashes, "Protocol Buffer": slashes,
	"Swift": slashes, "Zig": {Line: []string{"//"}}, "JSON": slashes, "Objective-C": slashes,
	"Rust": {Line: []string{"//", "///", "//!"}, Block: [][2]string{{"/*", "*/"}, {"/**", "*/"}, {"/*!", "*/"}}},
	"CSS":  {Block: cBlock}, "SCSS": slashes, "Sass": slashes, "LESS": slashes,
	"Python": hashes, "Ruby": hashes, "Bash": hashes, "Fish": hashes, "Zsh": hashes,
	"PowerShell": {Line: []string{"#"}, Block: [][2]string{{"<#", "#>"}}}, "Perl": hashes,
	"YAML": hashes, "TOML": hashes, "Makefile": hashes, "Docker": hashes, "Nix": {Line: []string{"#"}, Block: cBlock},
	"R": hashes, "Julia": {Line: []string{"#"}, Block: [][2]string{{"#=", "=#"}}}, "Elixir": hashes,
	"Terraform": {Line: []string{"#", "//"}, Block: cBlock}, "CMake": hashes, "Nim": hashes,
	"Crystal": hashes, "INI": {Line: []string{";", "#"}}, "Diff": hashes, "Caddyfile": hashes,
	"Lua": {Line: []string{"--"}, Block: [][2]string{{"--[[", "]]"}}}, "SQL": {Line: []string{"--"}, Block: cBlock},
	"Haskell": {Line: []string{"--"}, Block: [][2]string{{"{-", "-}"}}}, "Elm": {Line: []string{"--"}, Block: [][2]string{{"{-", "-}"}}},
	"Ada": dashes, "Clojure": semicolon, "Common Lisp": semicolon, "Scheme": semicolon,
	"Emacs Lisp": semicolon, "NASM": semicolon, "Erlang": {Line: []string{"%"}}, "TeX": {Line: []string{"%"}},
	"OCaml": {Block: [][2]string{{"(*", "*)"}}}, "F#": {Line: []string{"//"}, Block: [][2]string{{"(*", "*)"}}},
	"HTML": markup, "XML": markup, "Markdown": markup, "Svelte": markup, "Vue": markup,
	"VimL": {Line: []string{"\""}}, "Fortran": {Line: []string{"!"}}, "Batchfile": {Line: []string{"rem", "::"}},
	"Zirric": {Line: []string{"//", "#"}}, "GraphQL": hashes, "Gleam": {Line: []string{"//"}}, "Odin": slashes, "V": slashes, "Hare": {Line: []string{"//"}},
}

// CommentsFor gives the comment tokens of l's language; the zero value
// when it is unknown or l is nil.
func CommentsFor(l chroma.Lexer) Comments {
	if l == nil {
		return Comments{}
	}
	return comments[l.Config().Name]
}
