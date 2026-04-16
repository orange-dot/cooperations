package tui

import (
	"errors"
	"os"
	"testing"
)

func TestCheckInteractiveTTY(t *testing.T) {
	originalIsInteractive := isInteractiveTerminal
	originalOpenTTY := openControllingTTY
	t.Cleanup(func() {
		isInteractiveTerminal = originalIsInteractive
		openControllingTTY = originalOpenTTY
	})

	t.Run("requires interactive stdio", func(t *testing.T) {
		isInteractiveTerminal = func(_ *os.File) bool {
			return false
		}
		openControllingTTY = func() (*os.File, error) {
			t.Fatal("openControllingTTY should not be called")
			return nil, nil
		}
		if err := CheckInteractiveTTY(); !IsTTYStartupError(err) {
			t.Fatalf("CheckInteractiveTTY() error = %v, want TTY startup error", err)
		}
	})

	t.Run("requires controlling tty", func(t *testing.T) {
		isInteractiveTerminal = func(_ *os.File) bool {
			return true
		}
		openControllingTTY = func() (*os.File, error) {
			return nil, errors.New("open /dev/tty: no such device")
		}
		if err := CheckInteractiveTTY(); !IsTTYStartupError(err) {
			t.Fatalf("CheckInteractiveTTY() error = %v, want TTY startup error", err)
		}
	})
}

func TestIsTTYStartupError(t *testing.T) {
	if !IsTTYStartupError(ErrTTYUnavailable) {
		t.Fatal("expected ErrTTYUnavailable to be recognized")
	}

	err := errors.New("could not open a new TTY: open /dev/tty: no such device or address")
	if !IsTTYStartupError(err) {
		t.Fatal("expected Bubble Tea tty error to be recognized")
	}

	if IsTTYStartupError(errors.New("ordinary failure")) {
		t.Fatal("did not expect ordinary error to be treated as tty startup failure")
	}
}
