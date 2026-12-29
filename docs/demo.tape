# The demo in README.md and the manual. Record it from the repository's
# root with VHS (https://github.com/charmbracelet/vhs, which needs ttyd
# and ffmpeg):
#
#   vhs docs/demo.tape
#
# hang runs on a copy of docs/demo with an empty config, and with only go
# and gopls on its PATH, so the recording does not depend on the machine.

Output manual/docs/assets/demo.gif

Require go

Set Shell bash
Set FontSize 16
Set Width 1200
Set Height 680
Set Padding 16
Set Theme "TokyoNight"
Set TypingSpeed 80ms

Hide
Type "export DEMO=$(mktemp -d) && go build -o $DEMO/bin/hang ./cmd/hang && for p in go gopls; do command -v $p >/dev/null && ln -s $(command -v $p) $DEMO/bin/; done; cp -R docs/demo $DEMO/greet && cd $DEMO/greet && export PATH=$DEMO/bin:/usr/bin:/bin XDG_CONFIG_HOME=$DEMO/config XDG_STATE_HOME=$DEMO/state HOME=$DEMO/home GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE) PS1='$ ' && clear"
Enter
Sleep 15s
Show

# A folder opens the file picker, with a preview.
Type "hang ."
Sleep 500ms
Enter
Sleep 2s
Type "greet.go"
Sleep 1.5s
Enter
Sleep 3s

# Select first, then act: every "name" becomes a cursor, then "who".
Type "%"
Sleep 800ms
Type "s"
Sleep 400ms
Type "name"
Sleep 800ms
Enter
Sleep 1.5s
Type "c"
Type "who"
Sleep 1s
# The first escape closes the completion menu, the second leaves insert mode.
Escape
Escape
Sleep 1.5s

# x selects lines, X grows the selection upwards.
Type "ge"
Sleep 600ms
Type "x"
Sleep 600ms
Type "X"
Sleep 600ms
Type "X"
Sleep 1.5s
Escape

# Completion from gopls.
Type "o"
Sleep 400ms
Enter
Type "// Wave waves."
Enter
Type "func Wave() string { return fmt.Spr"
Sleep 2.5s
Type "intf"
Sleep 1s
# tab picks the suggestion, enter takes it.
Tab
Sleep 500ms
Enter
Sleep 800ms
# gopls's snippet puts the cursor between the parentheses.
Type `"Wave!"`
Sleep 800ms
Escape
Escape
Type "A"
Type " }"
Sleep 1s
Escape
Sleep 1s

# Run the tests in an output pane.
Type ":w"
Enter
Sleep 1s
Type ":run go test ./..."
Sleep 500ms
Enter
Sleep 5s

# The command palette lists every command with its keys.
Type " ?"
Sleep 1s
Type "split"
Sleep 2.5s
Escape
Sleep 500ms

Type ":qa!"
Sleep 500ms
Enter
Sleep 1s
