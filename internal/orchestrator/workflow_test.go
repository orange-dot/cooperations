package orchestrator

import "testing"

func TestSandboxAllowsWorkspaceWrite(t *testing.T) {
	tests := []struct {
		name    string
		sandbox string
		want    bool
	}{
		{name: "read only", sandbox: "read-only", want: false},
		{name: "workspace write", sandbox: "workspace-write", want: true},
		{name: "danger full access", sandbox: "danger-full-access", want: true},
		{name: "empty", sandbox: "", want: false},
		{name: "whitespace", sandbox: "  read-only  ", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sandboxAllowsWorkspaceWrite(tt.sandbox); got != tt.want {
				t.Fatalf("sandboxAllowsWorkspaceWrite(%q) = %v, want %v", tt.sandbox, got, tt.want)
			}
		})
	}
}
