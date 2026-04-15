package capabilities

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePromptSection_WithSkillAndPlugin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)

	if err := os.MkdirAll(filepath.Join(home, "skills", "playwright"), 0755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, "skills", "playwright", "SKILL.md"), []byte("Playwright skill instructions"), 0644); err != nil {
		t.Fatalf("write skill: %v", err)
	}

	pluginRoot := filepath.Join(home, "plugins", "cache", "local-studio-plugins", "authorial-player-models", "0.1.0")
	if err := os.MkdirAll(filepath.Join(pluginRoot, ".codex-plugin"), 0755); err != nil {
		t.Fatalf("mkdir plugin manifest dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(pluginRoot, "skills", "authorial-bassist"), 0755); err != nil {
		t.Fatalf("mkdir plugin skill dir: %v", err)
	}
	pluginJSON := `{
  "name": "authorial-player-models",
  "description": "Music plugin",
  "interface": {
    "displayName": "Authorial Player Models",
    "longDescription": "Plugin long description",
    "defaultPrompt": ["Prompt A"]
  }
}`
	if err := os.WriteFile(filepath.Join(pluginRoot, ".codex-plugin", "plugin.json"), []byte(pluginJSON), 0644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "skills", "authorial-bassist", "SKILL.md"), []byte("Bassist skill instructions"), 0644); err != nil {
		t.Fatalf("write plugin skill: %v", err)
	}

	section, err := ResolvePromptSection([]string{
		"plugin:authorial-player-models",
		"plugin_skill:authorial-player-models:authorial-bassist",
		"skill:playwright",
	})
	if err != nil {
		t.Fatalf("ResolvePromptSection() error = %v", err)
	}

	for _, fragment := range []string{
		"plugin:authorial-player-models",
		"Authorial Player Models",
		"authorial-bassist",
		"Bassist skill instructions",
		"skill:playwright",
		"Playwright skill instructions",
	} {
		if !strings.Contains(section, fragment) {
			t.Fatalf("section %q does not contain %q", section, fragment)
		}
	}
}

func TestResolvePromptSection_FailsForMissingCapability(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())

	if _, err := ResolvePromptSection([]string{"skill:missing"}); err == nil {
		t.Fatal("expected error for missing capability")
	}
}
