package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func copyToClipboard(value string) error {
	if value == "" {
		return fmt.Errorf("nothing to copy")
	}

	commands := [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"pbcopy"},
		{"clip"},
	}

	for _, parts := range commands {
		if _, err := exec.LookPath(parts[0]); err != nil {
			continue
		}
		cmd := exec.Command(parts[0], parts[1:]...)
		cmd.Stdin = strings.NewReader(value)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}

	return fmt.Errorf("no supported clipboard command found")
}

func openInEditor(path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}

	if editor := os.Getenv("VISUAL"); editor != "" {
		return exec.Command(editor, path).Start()
	}
	if editor := os.Getenv("EDITOR"); editor != "" {
		return exec.Command(editor, path).Start()
	}

	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			return exec.Command("xdg-open", path).Start()
		}
	}

	return fmt.Errorf("no editor or opener configured")
}
