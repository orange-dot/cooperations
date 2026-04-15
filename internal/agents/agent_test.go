package agents

import "testing"

func TestSanitizeCodexOutput(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "code block with next",
			content:  "Here is code:\n```go\npackage main\n\nfunc main() {}\n```\n\nNEXT: done",
			expected: "package main\n\nfunc main() {}",
		},
		{
			name:     "plain code with next line",
			content:  "package main\n\nNEXT: done",
			expected: "package main",
		},
		{
			name:     "plain code only",
			content:  "package main\n\nfunc main() {}",
			expected: "package main\n\nfunc main() {}",
		},
		{
			name:     "empty",
			content:  " \n",
			expected: "",
		},
		{
			name:     "strips leading narration",
			content:  "I'm going to update the file now.\npackage main\n\nfunc main() {}\nNEXT: done",
			expected: "package main\n\nfunc main() {}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeCodexOutput(tt.content)
			if got != tt.expected {
				t.Errorf("sanitizeCodexOutput(%q) = %q, want %q", tt.content, got, tt.expected)
			}
		})
	}
}

func TestSanitizeTargetFileOutput(t *testing.T) {
	tests := []struct {
		name       string
		targetPath string
		content    string
		want       string
		wantErr    bool
	}{
		{
			name:       "plain text strips narrative preamble",
			targetPath: "hello.txt",
			content:    "Creating `hello.txt` in the current directory now with exactly one line: `HELLO`.\nHELLO",
			want:       "HELLO",
		},
		{
			name:       "markdown accepts prose body",
			targetPath: "README.md",
			content:    "I'm going to summarize the file now.\nThis README describes a small fixture repository.",
			want:       "This README describes a small fixture repository.",
		},
		{
			name:       "code-like rejects narration only",
			targetPath: "main.go",
			content:    "I'm going to update main.go now.",
			wantErr:    true,
		},
		{
			name:       "structured file block exact match wins",
			targetPath: "main.go",
			content:    "FILE: main.go\npackage main\n\nfunc main() {}\nEND_FILE\nFILE: other.go\npackage other\nEND_FILE",
			want:       "package main\n\nfunc main() {}",
		},
		{
			name:       "structured file block mismatch fails",
			targetPath: "main.go",
			content:    "FILE: other.go\npackage other\nEND_FILE",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SanitizeTargetFileOutput(tt.content, tt.targetPath)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SanitizeTargetFileOutput() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Fatalf("SanitizeTargetFileOutput() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseCodexFileBlocks(t *testing.T) {
	content := "FILE: a/b.go\npackage main\n\nfunc main() {}\nEND_FILE\nFILE: README.md\n# Hello\nEND_FILE\n"
	blocks := parseCodexFileBlocks(content)
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(blocks))
	}
	if blocks[0].path != "a/b.go" {
		t.Errorf("first path = %q, want %q", blocks[0].path, "a/b.go")
	}
	if blocks[1].path != "README.md" {
		t.Errorf("second path = %q, want %q", blocks[1].path, "README.md")
	}
	if blocks[0].content == "" || blocks[1].content == "" {
		t.Errorf("expected non-empty content for both blocks")
	}
}
