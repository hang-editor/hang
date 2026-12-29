package app

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"code.knabel.dev/zirric-lang/hang/internal/editor"
)

// commandClipboard uses the platform's clipboard tools, as Helix does.
type commandClipboard struct {
	copy, paste, copyPrimary, pastePrimary []string
}

// systemClipboard finds the clipboard tools of this system. Without any,
// + and * behave like ordinary registers. Tests replace it, so they never
// touch the real clipboard.
var systemClipboard = findClipboard

func findClipboard() editor.Clipboard {
	have := func(name string) bool { _, err := exec.LookPath(name); return err == nil }
	switch {
	case runtime.GOOS == "darwin" && have("pbcopy"):
		return &commandClipboard{copy: []string{"pbcopy"}, paste: []string{"pbpaste"}}
	case os.Getenv("WAYLAND_DISPLAY") != "" && have("wl-copy") && have("wl-paste"):
		return &commandClipboard{
			copy: []string{"wl-copy", "--type", "text/plain"}, paste: []string{"wl-paste", "--no-newline"},
			copyPrimary: []string{"wl-copy", "--primary", "--type", "text/plain"}, pastePrimary: []string{"wl-paste", "--primary", "--no-newline"},
		}
	case os.Getenv("DISPLAY") != "" && have("xclip"):
		return &commandClipboard{
			copy: []string{"xclip", "-i", "-selection", "clipboard"}, paste: []string{"xclip", "-o", "-selection", "clipboard"},
			copyPrimary: []string{"xclip", "-i"}, pastePrimary: []string{"xclip", "-o"},
		}
	case os.Getenv("DISPLAY") != "" && have("xsel"):
		return &commandClipboard{
			copy: []string{"xsel", "-i", "-b"}, paste: []string{"xsel", "-o", "-b"},
			copyPrimary: []string{"xsel", "-i"}, pastePrimary: []string{"xsel", "-o"},
		}
	case runtime.GOOS == "windows" && have("powershell"):
		return &commandClipboard{
			copy:  []string{"powershell", "-NoProfile", "-Command", "$input | Set-Clipboard"},
			paste: []string{"powershell", "-NoProfile", "-Command", "Get-Clipboard -Raw"},
		}
	}
	return nil
}

func (c *commandClipboard) pick(primary bool, normal, prim []string) []string {
	if primary && prim != nil {
		return prim
	}
	return normal
}

func (c *commandClipboard) Read(primary bool) (string, error) {
	cmd := c.pick(primary, c.paste, c.pastePrimary)
	out, err := exec.Command(cmd[0], cmd[1:]...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}

func (c *commandClipboard) Write(primary bool, s string) error {
	cmd := c.pick(primary, c.copy, c.copyPrimary)
	x := exec.Command(cmd[0], cmd[1:]...)
	x.Stdin = bytes.NewBufferString(s)
	return x.Run()
}
