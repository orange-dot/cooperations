package agents

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var narrativeLinePattern = regexp.MustCompile(`(?i)^(?:i['’]?m\b|i am\b|i'll\b|i will\b|here(?:'s| is)\b|creating\b|writing\b|reading\b|updating\b|returning\b|the file\b|the readme\b|let me\b|now\b|done\b)`)

// SanitizeTargetFileOutput extracts safe single-file content for a specific target path.
// It fails closed when structured file blocks do not match the requested target or when
// the remaining content still does not look trustworthy for the target file type.
func SanitizeTargetFileOutput(rawContent, targetPath string) (string, error) {
	target := normalizeTargetPath(targetPath)
	if target == "" {
		return "", fmt.Errorf("target path is required")
	}

	if blocks := parseCodexFileBlocks(rawContent); len(blocks) > 0 {
		for _, block := range blocks {
			if normalizeTargetPath(block.path) != target {
				continue
			}
			content := strings.TrimRight(block.content, "\n")
			if strings.TrimSpace(content) == "" {
				return "", fmt.Errorf("structured file block for %q is empty", target)
			}
			return content, nil
		}
		return "", fmt.Errorf("no structured file block matched target path %q", target)
	}

	content := strings.TrimRight(sanitizeCodexOutput(rawContent), "\n")
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("sanitized target content is empty")
	}
	if requiresStructuredFileContent(target) && !looksLikeStructuredFileContent(target, content) {
		return "", fmt.Errorf("sanitized target content for %q still looks like narration instead of file content", target)
	}

	return content, nil
}

func stripNarrativeEnvelope(content string) string {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	start := 0
	for start < len(lines) {
		line := strings.TrimSpace(lines[start])
		if line == "" {
			start++
			continue
		}
		if !narrativeLinePattern.MatchString(line) {
			break
		}
		start++
	}
	if start >= len(lines) {
		return ""
	}
	return strings.TrimSpace(strings.Join(lines[start:], "\n"))
}

func normalizeTargetPath(path string) string {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "." || clean == "" {
		return ""
	}
	return clean
}

func requiresStructuredFileContent(targetPath string) bool {
	switch strings.ToLower(filepath.Ext(targetPath)) {
	case ".md", ".txt", ".rst":
		return false
	default:
		return true
	}
}

func looksLikeStructuredFileContent(targetPath, content string) bool {
	first := firstMeaningfulLine(content)
	if first == "" {
		return false
	}
	if narrativeLinePattern.MatchString(first) {
		return false
	}

	switch strings.ToLower(filepath.Ext(targetPath)) {
	case ".go":
		return hasAnyPrefix(first, "package ", "import ", "func ", "type ", "var ", "const ", "//", "/*")
	case ".js", ".jsx", ".ts", ".tsx":
		return hasAnyPrefix(first, "import ", "export ", "const ", "let ", "var ", "function ", "class ", "interface ", "type ", "//", "/*", "'use ", "\"use ", "async ")
	case ".py":
		return hasAnyPrefix(first, "def ", "class ", "import ", "from ", "#", "@", "if ", "for ", "while ", "\"\"\"", "'''")
	case ".json":
		return hasAnyPrefix(first, "{", "[", "\"", "null", "true", "false", "-") || isDigitPrefix(first)
	case ".yaml", ".yml":
		return strings.HasPrefix(first, "#") || strings.HasPrefix(first, "- ") || strings.Contains(first, ":")
	case ".toml":
		return strings.HasPrefix(first, "#") || strings.HasPrefix(first, "[") || strings.Contains(first, "=")
	default:
		return true
	}
}

func firstMeaningfulLine(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func hasAnyPrefix(value string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func isDigitPrefix(value string) bool {
	if value == "" {
		return false
	}
	return value[0] >= '0' && value[0] <= '9'
}
