package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	xterm "github.com/charmbracelet/x/term"
)

// ErrTTYUnavailable indicates that the interactive TUI cannot start because no
// controlling TTY is available.
var ErrTTYUnavailable = errors.New("interactive TUI requires a controlling TTY")

var (
	isInteractiveTerminal = func(file *os.File) bool {
		if file == nil {
			return false
		}
		return xterm.IsTerminal(file.Fd())
	}
	openControllingTTY = func() (*os.File, error) {
		return os.OpenFile("/dev/tty", os.O_RDWR, 0)
	}
)

// CheckInteractiveTTY validates that the current process can start the Bubble
// Tea TUI with a real controlling TTY.
func CheckInteractiveTTY() error {
	if !isInteractiveTerminal(os.Stdin) || !isInteractiveTerminal(os.Stdout) {
		return fmt.Errorf("%w: stdin and stdout must be interactive terminals", ErrTTYUnavailable)
	}

	tty, err := openControllingTTY()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTTYUnavailable, err)
	}
	_ = tty.Close()
	return nil
}

// IsTTYStartupError reports whether an error is a TTY/startup failure that
// should trigger non-interactive fallback behavior.
func IsTTYStartupError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrTTYUnavailable) {
		return true
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "could not open a new tty") ||
		strings.Contains(msg, "failed to initialize terminal") ||
		strings.Contains(msg, "/dev/tty")
}
