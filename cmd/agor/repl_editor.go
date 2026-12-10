package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// errInterrupted is returned by lineEditor.ReadLine when the user presses
// Ctrl+C: the current line is abandoned (like a shell or Python's REPL),
// not the whole session — Ctrl+D on an empty line is what exits.
var errInterrupted = errors.New("interrupted")

// lineEditor is a minimal readline-style input reader for the REPL: left/
// right/up/down arrows, backspace/delete, Tab completion, and a history
// file persisted across sessions. When stdin isn't a real terminal (piped
// input, `agor repl < script.txt`, a test harness), it transparently
// falls back to plain buffered line reading — raw mode only makes sense,
// and only works, on an actual tty.
//
// It reads through a caller-supplied *bufio.Reader rather than owning its
// own, because the `input()` builtin reads from the same os.Stdin during
// program execution between REPL prompts (see cmdRepl) — a second,
// independent bufio.Reader on the same fd could buffer-ahead bytes that
// were meant for the other one and silently eat part of a later input()
// call's line.
type lineEditor struct {
	fd          int
	interactive bool
	in          *bufio.Reader

	history     []string
	historyPath string
	completer   func(prefix string) []string
}

func newLineEditor(in *bufio.Reader, historyPath string, completer func(string) []string) *lineEditor {
	fd := int(os.Stdin.Fd())
	le := &lineEditor{
		fd:          fd,
		interactive: term.IsTerminal(fd),
		in:          in,
		historyPath: historyPath,
		completer:   completer,
	}
	if le.interactive {
		le.loadHistory()
	}
	return le
}

func (le *lineEditor) loadHistory() {
	data, err := os.ReadFile(le.historyPath)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" {
			le.history = append(le.history, line)
		}
	}
}

// appendHistory records line both in memory (so it's recallable for the
// rest of this session) and on disk (so it's recallable in the next one).
func (le *lineEditor) appendHistory(line string) {
	if line == "" || !le.interactive {
		return
	}
	if len(le.history) > 0 && le.history[len(le.history)-1] == line {
		return // don't duplicate an immediate repeat
	}
	le.history = append(le.history, line)
	f, err := os.OpenFile(le.historyPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, line)
}

// ReadLine reads one line of input, showing prompt first. In
// non-interactive mode this is a plain buffered read (returning io.EOF at
// end of input); interactively it's the raw-mode editor described on
// lineEditor, returning errInterrupted on Ctrl+C and io.EOF on Ctrl+D at
// an empty prompt.
func (le *lineEditor) ReadLine(prompt string) (string, error) {
	if !le.interactive {
		fmt.Print(prompt)
		line, err := le.in.ReadString('\n')
		if err != nil && line == "" {
			return "", io.EOF
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	return le.readLineRaw(prompt)
}

func (le *lineEditor) readLineRaw(prompt string) (string, error) {
	oldState, err := term.MakeRaw(le.fd)
	if err != nil {
		// Couldn't get raw mode for some reason — degrade to a plain read
		// rather than hanging or crashing the whole REPL over it.
		fmt.Print(prompt)
		line, rerr := le.in.ReadString('\n')
		if rerr != nil && line == "" {
			return "", io.EOF
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	defer term.Restore(le.fd, oldState)

	var buf []rune
	pos := 0                   // cursor index into buf
	histPos := len(le.history) // == len(history) means "not currently recalling"
	saved := ""                // the in-progress line, stashed while browsing history

	// Cursor math below assumes every rune is one terminal column, which
	// is wrong for double-width characters (e.g. Hangul) — typing and
	// submitting a line is unaffected since a full redraw always starts
	// by returning to column 0, but editing in the *middle* of a line
	// containing wide characters can leave the cursor a column or two off
	// until the next redraw. Not worth a terminal-width-table dependency
	// for a REPL's line editor.
	redraw := func() {
		fmt.Print("\r\x1b[K", prompt, string(buf))
		if pos < len(buf) {
			fmt.Printf("\x1b[%dD", len(buf)-pos)
		}
	}
	redraw()

	for {
		r, _, err := le.in.ReadRune()
		if err != nil {
			return "", io.EOF
		}
		switch r {
		case '\r', '\n':
			fmt.Print("\r\n")
			return string(buf), nil
		case 3: // Ctrl+C
			fmt.Print("\r\n")
			return "", errInterrupted
		case 4: // Ctrl+D
			if len(buf) == 0 {
				fmt.Print("\r\n")
				return "", io.EOF
			}
			if pos < len(buf) { // delete-forward, like most readlines
				buf = append(buf[:pos], buf[pos+1:]...)
				redraw()
			}
		case 127, 8: // Backspace (DEL or BS)
			if pos > 0 {
				buf = append(buf[:pos-1], buf[pos:]...)
				pos--
				redraw()
			}
		case 9: // Tab
			le.complete(&buf, &pos)
			redraw()
		case 1: // Ctrl+A: start of line
			pos = 0
			redraw()
		case 5: // Ctrl+E: end of line
			pos = len(buf)
			redraw()
		case 11: // Ctrl+K: kill to end of line
			buf = buf[:pos]
			redraw()
		case 21: // Ctrl+U: kill to start of line
			buf = append([]rune{}, buf[pos:]...)
			pos = 0
			redraw()
		case 27: // ESC — start of an arrow-key/escape sequence
			b2, _, err := le.in.ReadRune()
			if err != nil || b2 != '[' {
				continue
			}
			b3, _, err := le.in.ReadRune()
			if err != nil {
				continue
			}
			switch b3 {
			case 'A': // Up: recall older history
				if histPos > 0 {
					if histPos == len(le.history) {
						saved = string(buf)
					}
					histPos--
					buf = []rune(le.history[histPos])
					pos = len(buf)
					redraw()
				}
			case 'B': // Down: recall newer history (or back to the in-progress line)
				if histPos < len(le.history) {
					histPos++
					if histPos == len(le.history) {
						buf = []rune(saved)
					} else {
						buf = []rune(le.history[histPos])
					}
					pos = len(buf)
					redraw()
				}
			case 'C': // Right
				if pos < len(buf) {
					pos++
					redraw()
				}
			case 'D': // Left
				if pos > 0 {
					pos--
					redraw()
				}
			case '3': // Delete key is ESC [ 3 ~
				b4, _, err := le.in.ReadRune()
				if err == nil && b4 == '~' && pos < len(buf) {
					buf = append(buf[:pos], buf[pos+1:]...)
					redraw()
				}
			}
		default:
			if r >= 32 { // printable, including multi-byte UTF-8 (e.g. Hangul)
				buf = append(buf[:pos:pos], append([]rune{r}, buf[pos:]...)...)
				pos++
				redraw()
			}
		}
	}
}

// complete expands the identifier fragment ending at *pos using
// le.completer: a unique match is inserted directly; multiple matches are
// listed on the line below without disturbing buf, for the caller to
// redraw over.
func (le *lineEditor) complete(buf *[]rune, pos *int) {
	start := *pos
	for start > 0 && isIdentRune((*buf)[start-1]) {
		start--
	}
	prefix := string((*buf)[start:*pos])
	if prefix == "" {
		return
	}
	matches := le.completer(prefix)
	switch len(matches) {
	case 0:
		return
	case 1:
		rest := []rune(matches[0][len(prefix):])
		if len(rest) == 0 {
			return
		}
		merged := append([]rune{}, (*buf)[:*pos]...)
		merged = append(merged, rest...)
		merged = append(merged, (*buf)[*pos:]...)
		*buf = merged
		*pos += len(rest)
	default:
		fmt.Print("\r\n", strings.Join(matches, "  "), "\r\n")
	}
}

func isIdentRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
