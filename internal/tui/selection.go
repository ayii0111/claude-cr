package tui

import (
	"encoding/base64"
	"errors"
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The TUI takes the mouse, so the terminal can't select text itself: dragging
// selects screen cells here instead, and Cmd+C copies them.

type point struct{ x, y int }

// selection runs from anchor to end in reading order, both cells included.
type selection struct{ anchor, end point }

var sSelected = lipgloss.NewStyle().Reverse(true)

// ordered returns the selection's first and last cell in reading order.
func (s selection) ordered() (point, point) {
	a, b := s.anchor, s.end
	if b.y < a.y || (b.y == a.y && b.x < a.x) {
		a, b = b, a
	}
	return a, b
}

// span is the columns [from, to) of line y that the selection covers.
func (s selection) span(y, lineW int) (from, to int, ok bool) {
	a, b := s.ordered()
	if y < a.y || y > b.y {
		return 0, 0, false
	}
	from, to = 0, lineW
	if y == a.y {
		from = a.x
	}
	if y == b.y {
		to = min(to, b.x+1)
	}
	return from, to, from < to
}

// highlight draws the selection over the rendered lines.
func (s selection) highlight(lines []string) []string {
	out := make([]string, len(lines))
	for y, line := range lines {
		w := ansi.StringWidth(line)
		from, to, ok := s.span(y, w)
		if !ok {
			out[y] = line
			continue
		}
		out[y] = ansi.Cut(line, 0, from) + sSelected.Render(ansi.Strip(ansi.Cut(line, from, to))) + ansi.Cut(line, to, w)
	}
	return out
}

// text is the selected text without styling, trailing spaces dropped per line.
func (s selection) text(lines []string) string {
	var parts []string
	for y, line := range lines {
		if from, to, ok := s.span(y, ansi.StringWidth(line)); ok {
			parts = append(parts, strings.TrimRight(ansi.Strip(ansi.Cut(line, from, to)), " "))
		} else if a, b := s.ordered(); y > a.y && y < b.y {
			parts = append(parts, "") // an empty line inside the selection
		}
	}
	return strings.Join(parts, "\n")
}

type copiedMsg struct {
	text string
	err  error
}

// copySelection puts text on the clipboard twice over: OSC 52 through the
// terminal (works over ssh) and the system's own clipboard tool.
func copySelection(text string) tea.Cmd {
	return tea.Batch(tea.SetClipboard(text), func() tea.Msg {
		return copiedMsg{text: text, err: copyNative(text)}
	})
}

func copyNative(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		// clip.exe mangles non-ASCII input, so hand the text to PowerShell as base64.
		enc := base64.StdEncoding.EncodeToString([]byte(text))
		return exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
			"Set-Clipboard -Value ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('"+enc+"')))").Run()
	default:
		if p, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command(p)
		} else if p, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command(p, "-selection", "clipboard")
		} else {
			return errors.New("找不到 wl-copy 或 xclip")
		}
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
