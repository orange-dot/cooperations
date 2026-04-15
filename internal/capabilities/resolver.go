package capabilities

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Kind string

const (
	KindPlugin      Kind = "plugin"
	KindPluginSkill Kind = "plugin_skill"
	KindSkill       Kind = "skill"
)

type Reference struct {
	Kind      Kind
	Plugin    string
	Skill     string
	Canonical string
}

type pluginManifest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Interface   struct {
		DisplayName      string   `json:"displayName"`
		ShortDescription string   `json:"shortDescription"`
		LongDescription  string   `json:"longDescription"`
		DefaultPrompt    []string `json:"defaultPrompt"`
	} `json:"interface"`
}

func NormalizeReferences(refs []string) ([]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}

	seen := make(map[string]struct{}, len(refs))
	out := make([]string, 0, len(refs))
	for _, raw := range refs {
		ref, err := ParseReference(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[ref.Canonical]; ok {
			continue
		}
		seen[ref.Canonical] = struct{}{}
		out = append(out, ref.Canonical)
	}
	return out, nil
}

func ParseReference(raw string) (Reference, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Reference{}, fmt.Errorf("capability reference cannot be empty")
	}

	parts := strings.Split(value, ":")
	switch Kind(strings.ToLower(parts[0])) {
	case KindPlugin:
		if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
			return Reference{}, fmt.Errorf("invalid plugin capability %q", raw)
		}
		plugin := strings.TrimSpace(parts[1])
		return Reference{
			Kind:      KindPlugin,
			Plugin:    plugin,
			Canonical: "plugin:" + plugin,
		}, nil
	case KindSkill:
		if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
			return Reference{}, fmt.Errorf("invalid skill capability %q", raw)
		}
		skill := strings.TrimSpace(parts[1])
		return Reference{
			Kind:      KindSkill,
			Skill:     skill,
			Canonical: "skill:" + skill,
		}, nil
	case KindPluginSkill:
		if len(parts) != 3 || strings.TrimSpace(parts[1]) == "" || strings.TrimSpace(parts[2]) == "" {
			return Reference{}, fmt.Errorf("invalid plugin skill capability %q", raw)
		}
		plugin := strings.TrimSpace(parts[1])
		skill := strings.TrimSpace(parts[2])
		return Reference{
			Kind:      KindPluginSkill,
			Plugin:    plugin,
			Skill:     skill,
			Canonical: "plugin_skill:" + plugin + ":" + skill,
		}, nil
	default:
		return Reference{}, fmt.Errorf("unsupported capability reference %q", raw)
	}
}

func ResolvePromptSection(refs []string) (string, error) {
	normalized, err := NormalizeReferences(refs)
	if err != nil {
		return "", err
	}
	if len(normalized) == 0 {
		return "", nil
	}

	var b strings.Builder
	for i, canonical := range normalized {
		ref, err := ParseReference(canonical)
		if err != nil {
			return "", err
		}

		section, err := resolveReferenceSection(ref)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(section)
	}

	return b.String(), nil
}

func resolveReferenceSection(ref Reference) (string, error) {
	switch ref.Kind {
	case KindSkill:
		content, err := os.ReadFile(skillPath(ref.Skill))
		if err != nil {
			return "", fmt.Errorf("capability %q is not available locally", ref.Canonical)
		}
		return fmt.Sprintf("### Capability %s\nUse this installed Codex skill when relevant.\n\n%s", ref.Canonical, strings.TrimSpace(string(content))), nil
	case KindPlugin:
		root, err := pluginRoot(ref.Plugin)
		if err != nil {
			return "", fmt.Errorf("capability %q is not available locally", ref.Canonical)
		}
		manifest, err := readPluginManifest(root)
		if err != nil {
			return "", fmt.Errorf("read plugin manifest for %q: %w", ref.Plugin, err)
		}
		skills, err := pluginSkillNames(root)
		if err != nil {
			return "", err
		}

		var b strings.Builder
		b.WriteString("### Capability ")
		b.WriteString(ref.Canonical)
		b.WriteString("\nUse this installed Codex plugin when relevant.\n")
		if manifest.Interface.DisplayName != "" {
			b.WriteString("\nDisplay name: ")
			b.WriteString(manifest.Interface.DisplayName)
		}
		if manifest.Description != "" {
			b.WriteString("\nDescription: ")
			b.WriteString(manifest.Description)
		}
		if manifest.Interface.LongDescription != "" {
			b.WriteString("\n\n")
			b.WriteString(strings.TrimSpace(manifest.Interface.LongDescription))
		}
		if len(skills) > 0 {
			b.WriteString("\n\nAvailable plugin skills:\n")
			for _, skill := range skills {
				b.WriteString("- ")
				b.WriteString(skill)
				b.WriteString("\n")
			}
		}
		if len(manifest.Interface.DefaultPrompt) > 0 {
			b.WriteString("\nPlugin default prompts:\n")
			for _, prompt := range manifest.Interface.DefaultPrompt {
				b.WriteString("- ")
				b.WriteString(strings.TrimSpace(prompt))
				b.WriteString("\n")
			}
		}
		return strings.TrimSpace(b.String()), nil
	case KindPluginSkill:
		root, err := pluginRoot(ref.Plugin)
		if err != nil {
			return "", fmt.Errorf("capability %q is not available locally", ref.Canonical)
		}
		content, err := os.ReadFile(filepath.Join(root, "skills", ref.Skill, "SKILL.md"))
		if err != nil {
			return "", fmt.Errorf("capability %q is not available locally", ref.Canonical)
		}
		return fmt.Sprintf("### Capability %s\nUse this installed plugin skill when relevant.\n\n%s", ref.Canonical, strings.TrimSpace(string(content))), nil
	default:
		return "", fmt.Errorf("unsupported capability kind %q", ref.Kind)
	}
}

func skillPath(name string) string {
	return filepath.Join(codexHome(), "skills", name, "SKILL.md")
}

func pluginRoot(name string) (string, error) {
	pattern := filepath.Join(codexHome(), "plugins", "cache", "*", name, "*", ".codex-plugin", "plugin.json")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("plugin %q not found", name)
	}
	sort.Strings(matches)
	pluginJSON := matches[len(matches)-1]
	return filepath.Dir(filepath.Dir(pluginJSON)), nil
}

func readPluginManifest(root string) (pluginManifest, error) {
	path := filepath.Join(root, ".codex-plugin", "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return pluginManifest{}, err
	}

	var manifest pluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return pluginManifest{}, err
	}
	return manifest, nil
}

func pluginSkillNames(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "skills", entry.Name(), "SKILL.md")); err == nil {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func codexHome() string {
	if home := strings.TrimSpace(os.Getenv("CODEX_HOME")); home != "" {
		return home
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return ".codex"
	}
	return filepath.Join(userHome, ".codex")
}
