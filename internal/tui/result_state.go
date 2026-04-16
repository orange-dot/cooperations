package tui

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cooperations/internal/types"
	"cooperations/internal/tui/views"
	"cooperations/internal/tui/widgets"
	tea "github.com/charmbracelet/bubbletea"
)

// WorkflowResultSummary is the shared summary contract used by the TUI result
// view and non-interactive fallback output.
type WorkflowResultSummary = views.ResultData

func (m *Model) finalizeWorkflowResult(success bool, err error) {
	if success {
		m.SetWorkflowState(WorkflowComplete)
		if m.SessionManager != nil {
			m.SessionManager.SetStatus("complete")
		}
	} else {
		m.SetWorkflowState(WorkflowError)
		if m.SessionManager != nil {
			m.SessionManager.SetStatus("error")
		}
	}

	if err != nil {
		m.LastError = err
		m.LastWorkflowEvent = err.Error()
		m.ShowToast(fmt.Sprintf("Error: %v", err), widgets.ToastLevelError)
		m.AddLogEntry(widgets.LogError, "", err.Error())
	} else {
		m.ShowToast("Workflow completed", widgets.ToastLevelSuccess)
	}

	m.RefreshFileTree()
	result := loadTaskResultData(
		m.RepoRoot,
		m.CurrentTaskID,
		m.TaskDescription,
		success,
		m.CurrentAction,
		m.LastWorkflowEvent,
		errorString(err),
	)
	m.ResultData = &result
	if m.Result != nil {
		m.Result.SetResult(result)
	}
	if success {
		m.SetViewMode(ViewModeCompletion)
	} else {
		m.SetViewMode(ViewModeError)
	}
}

// LoadWorkflowResultSummary loads the generated task summary when available and
// falls back to runtime-derived summary data when it is not.
func LoadWorkflowResultSummary(repoRoot, taskID, taskDescription string, success bool, currentAction, lastEvent, lastError string) WorkflowResultSummary {
	return loadTaskResultData(repoRoot, taskID, taskDescription, success, currentAction, lastEvent, lastError)
}

func loadTaskResultData(repoRoot, taskID, taskDescription string, success bool, currentAction, lastEvent, lastError string) views.ResultData {
	result := views.ResultData{
		Success:     success,
		Title:       map[bool]string{true: "Workflow completed", false: "Workflow failed"}[success],
		Status:      map[bool]string{true: types.TaskStatusCompleted, false: types.TaskStatusFailed}[success],
		TaskID:      strings.TrimSpace(taskID),
		Description: strings.TrimSpace(taskDescription),
		LastError:   strings.TrimSpace(lastError),
	}

	if task, err := loadStoredTask(repoRoot, taskID); err == nil && task != nil {
		if result.TaskID == "" {
			result.TaskID = task.ID
		}
		if result.Description == "" {
			result.Description = task.Description
		}
		if task.Status != "" {
			result.Status = task.Status
		}
		if task.Sandbox != "" {
			result.Sandbox = task.Sandbox
		}
		if len(task.Capabilities) > 0 {
			result.Capabilities = append([]string(nil), task.Capabilities...)
		}
	}

	if taskID != "" {
		summaryPath := filepath.Join(resolveGeneratedRoot(repoRoot), taskID, "README.md")
		if summary, err := parseTaskSummary(repoRoot, summaryPath); err == nil {
			result.SummaryPath = summary.SummaryPath
			result.SummarySource = "generated summary"
			if summary.TaskID != "" {
				result.TaskID = summary.TaskID
			}
			if summary.Description != "" {
				result.Description = summary.Description
			}
			if summary.Status != "" {
				result.Status = summary.Status
			}
			if summary.Sandbox != "" {
				result.Sandbox = summary.Sandbox
			}
			if len(summary.Capabilities) > 0 {
				result.Capabilities = summary.Capabilities
			}
			if summary.SummaryText != "" {
				result.SummaryText = summary.SummaryText
			}
			if len(summary.Artifacts) > 0 {
				result.Artifacts = summary.Artifacts
			}
			if summary.PrimaryArtifact != "" {
				result.PrimaryArtifact = summary.PrimaryArtifact
			}
		}
		if len(result.Artifacts) == 0 {
			result.Artifacts = scanGeneratedArtifacts(repoRoot, taskID)
		}
	}

	if result.PrimaryArtifact == "" {
		result.PrimaryArtifact = choosePrimaryArtifact(result.Artifacts)
	}
	if result.SummaryText == "" {
		result.SummarySource = "runtime fallback"
		result.SummaryText = buildFallbackSummary(result, currentAction, lastEvent)
	}

	return result
}

func loadStoredTask(repoRoot, taskID string) (*types.Task, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("task id is required")
	}

	storePath := filepath.Join(resolveStoreRoot(repoRoot), "tasks.json")
	data, err := os.ReadFile(storePath)
	if err != nil {
		return nil, err
	}

	var tasks []types.Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, err
	}

	for _, task := range tasks {
		if task.ID == taskID {
			copy := task
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("task not found")
}

func parseTaskSummary(repoRoot, summaryPath string) (views.ResultData, error) {
	data, err := os.ReadFile(summaryPath)
	if err != nil {
		return views.ResultData{}, err
	}

	result := views.ResultData{
		SummaryPath: toDisplayPath(repoRoot, summaryPath),
	}

	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	section := ""
	var notes []string
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		switch {
		case strings.HasPrefix(line, "**ID:**"):
			result.TaskID = strings.TrimSpace(strings.TrimPrefix(line, "**ID:**"))
		case strings.HasPrefix(line, "**Description:**"):
			result.Description = strings.TrimSpace(strings.TrimPrefix(line, "**Description:**"))
		case strings.HasPrefix(line, "**Status:**"):
			result.Status = strings.TrimSpace(strings.TrimPrefix(line, "**Status:**"))
		case strings.HasPrefix(line, "**Sandbox:**"):
			result.Sandbox = strings.TrimSpace(strings.TrimPrefix(line, "**Sandbox:**"))
		case strings.HasPrefix(line, "**Capabilities:**"):
			rawCaps := strings.TrimSpace(strings.TrimPrefix(line, "**Capabilities:**"))
			if rawCaps != "" && !strings.EqualFold(rawCaps, "none") {
				for _, item := range strings.Split(rawCaps, ",") {
					item = strings.TrimSpace(item)
					if item != "" {
						result.Capabilities = append(result.Capabilities, item)
					}
				}
			}
		case strings.EqualFold(line, "## Artifacts"):
			section = "artifacts"
		case strings.EqualFold(line, "## Notes"):
			section = "notes"
		case strings.HasPrefix(line, "## "):
			section = ""
		default:
			switch section {
			case "artifacts":
				if artifact, ok := parseArtifactLine(repoRoot, filepath.Dir(summaryPath), line); ok {
					result.Artifacts = append(result.Artifacts, artifact)
				}
			case "notes":
				notes = append(notes, rawLine)
			}
		}
	}

	result.PrimaryArtifact = choosePrimaryArtifact(result.Artifacts)
	result.SummaryText = normalizeDisplayedSummary(strings.TrimSpace(strings.Join(notes, "\n")))
	if result.SummaryText == "" {
		result.SummaryText = buildFallbackSummary(result, "", "")
	}
	return result, nil
}

func parseArtifactLine(repoRoot, baseDir, line string) (views.ResultArtifact, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "- [") {
		return views.ResultArtifact{}, false
	}
	closeIdx := strings.Index(line, "](")
	if closeIdx == -1 || !strings.HasSuffix(line, ")") {
		return views.ResultArtifact{}, false
	}
	label := strings.TrimPrefix(line[:closeIdx], "- [")
	target := strings.TrimSuffix(line[closeIdx+2:], ")")
	target = strings.TrimSpace(target)
	if target == "" {
		return views.ResultArtifact{}, false
	}

	absTarget := target
	if !filepath.IsAbs(absTarget) {
		absTarget = filepath.Join(baseDir, filepath.FromSlash(target))
	}
	return views.ResultArtifact{
		Label: strings.TrimSpace(label),
		Path:  toDisplayPath(repoRoot, absTarget),
	}, true
}

func scanGeneratedArtifacts(repoRoot, taskID string) []views.ResultArtifact {
	if strings.TrimSpace(taskID) == "" {
		return nil
	}

	taskDir := filepath.Join(resolveGeneratedRoot(repoRoot), taskID)
	var artifacts []views.ResultArtifact

	addIfExists := func(label, path string) {
		if _, err := os.Stat(path); err == nil {
			artifacts = append(artifacts, views.ResultArtifact{
				Label: label,
				Path:  toDisplayPath(repoRoot, path),
			})
		}
	}

	addIfExists("Design Document", filepath.Join(taskDir, "design.md"))
	addIfExists("Review Feedback", filepath.Join(taskDir, "review.md"))

	codeDir := filepath.Join(taskDir, "code")
	if path := firstViewableFile(codeDir); path != "" {
		artifacts = append(artifacts, views.ResultArtifact{
			Label: "Generated Code",
			Path:  toDisplayPath(repoRoot, path),
		})
	}
	if path := firstDebugArtifact(codeDir); path != "" {
		artifacts = append(artifacts, views.ResultArtifact{
			Label: "Debug Artifact",
			Path:  toDisplayPath(repoRoot, path),
		})
	}

	return artifacts
}

func choosePrimaryArtifact(artifacts []views.ResultArtifact) string {
	if len(artifacts) == 0 {
		return ""
	}
	for _, artifact := range artifacts {
		if strings.Contains(strings.ToLower(artifact.Label), "design") {
			return artifact.Path
		}
	}
	for _, artifact := range artifacts {
		if strings.Contains(strings.ToLower(artifact.Label), "generated code") {
			return artifact.Path
		}
	}
	return artifacts[0].Path
}

func buildFallbackSummary(result views.ResultData, currentAction, lastEvent string) string {
	var lines []string
	if result.Success {
		lines = append(lines, "Workflow completed successfully.")
	} else {
		lines = append(lines, "Workflow ended with an error.")
	}
	if result.Description != "" {
		lines = append(lines, "Task: "+result.Description)
	}
	if currentAction != "" {
		lines = append(lines, "Last action: "+currentAction)
	}
	if lastEvent != "" {
		lines = append(lines, "Last event: "+lastEvent)
	}
	if result.LastError != "" {
		lines = append(lines, "Error: "+result.LastError)
	}
	if len(result.Artifacts) > 0 {
		var labels []string
		for _, artifact := range result.Artifacts {
			if artifact.Label != "" {
				labels = append(labels, artifact.Label)
			}
		}
		if len(labels) > 0 {
			lines = append(lines, "Artifacts: "+strings.Join(labels, ", "))
		}
	}
	return strings.Join(lines, "\n")
}

func normalizeDisplayedSummary(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}

	lines := strings.Split(text, "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if shouldOmitSummaryLine(trimmed) {
			continue
		}
		filtered = append(filtered, line)
	}

	cleaned := strings.TrimSpace(strings.Join(filtered, "\n"))
	if cleaned == "" {
		return text
	}
	return cleaned
}

func shouldOmitSummaryLine(line string) bool {
	if line == "" {
		return false
	}
	lower := strings.ToLower(line)
	return strings.HasPrefix(lower, "i'm going to ") ||
		strings.HasPrefix(lower, "i’m going to ") ||
		strings.HasPrefix(lower, "i'm doing ") ||
		strings.HasPrefix(lower, "i’m doing ") ||
		strings.HasPrefix(lower, "i'm just ") ||
		strings.HasPrefix(lower, "i’m just ") ||
		strings.HasPrefix(lower, "i've confirmed ") ||
		strings.HasPrefix(lower, "i’ve confirmed ") ||
		strings.HasPrefix(lower, "i've got ") ||
		strings.HasPrefix(lower, "i’ve got ") ||
		strings.HasPrefix(lower, "next:")
}

func resolveGeneratedRoot(repoRoot string) string {
	root := os.Getenv("COOPERATIONS_GENERATED_DIR")
	if root == "" {
		root = "generated"
	}
	if filepath.IsAbs(root) {
		return root
	}
	if repoRoot == "" {
		return root
	}
	return filepath.Join(repoRoot, root)
}

func resolveStoreRoot(repoRoot string) string {
	root := os.Getenv("COOPERATIONS_DIR")
	if root == "" {
		root = ".cooperations"
	}
	if filepath.IsAbs(root) {
		return root
	}
	if repoRoot == "" {
		return root
	}
	return filepath.Join(repoRoot, root)
}

func toDisplayPath(repoRoot, path string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	if repoRoot != "" {
		if rel, err := filepath.Rel(repoRoot, path); err == nil && rel != "" && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

func firstViewableFile(root string) string {
	var best string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(path)
		if strings.Contains(rel, "/_debug/") {
			return nil
		}
		best = path
		return fs.SkipAll
	})
	return best
}

func firstDebugArtifact(root string) string {
	var best string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(path)
		if strings.Contains(rel, "/_debug/") {
			best = path
			return fs.SkipAll
		}
		return nil
	})
	return best
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (m *Model) executeResultAction() tea.Cmd {
	if m.Result == nil {
		return nil
	}

	switch m.Result.SelectedAction {
	case 0:
		return m.openResultSummary()
	case 1:
		return m.openResultArtifact()
	default:
		return tea.Quit
	}
}

func (m *Model) openResultSummary() tea.Cmd {
	if m.ResultData == nil {
		return nil
	}
	if strings.TrimSpace(m.ResultData.SummaryPath) != "" {
		return m.openResultPath(m.ResultData.SummaryPath)
	}
	return m.openVirtualDocument("summary.md", m.ResultData.SummaryText)
}

func (m *Model) openResultArtifact() tea.Cmd {
	if m.ResultData == nil || strings.TrimSpace(m.ResultData.PrimaryArtifact) == "" {
		m.ShowToast("No main artifact available", widgets.ToastLevelWarning)
		return nil
	}
	return m.openResultPath(m.ResultData.PrimaryArtifact)
}

func (m *Model) openResultPath(path string) tea.Cmd {
	absPath := m.ResolvePath(path)
	viewable := resolveViewablePath(absPath)
	if viewable == "" {
		m.ShowToast("No readable artifact found", widgets.ToastLevelWarning)
		return nil
	}

	content, err := os.ReadFile(viewable)
	if err != nil {
		m.ShowToast("Open failed: "+err.Error(), widgets.ToastLevelWarning)
		return nil
	}

	displayPath := toDisplayPath(m.RepoRoot, viewable)
	m.SetCodeContent(string(content), detectTUILanguage(viewable), displayPath)
	if m.Dashboard != nil {
		m.Dashboard.CenterMode = 1
		m.Dashboard.ActivePanel = 1
	}
	if m.Focus != nil {
		m.Focus.Mode = views.FocusModeCode
	}

	m.RefreshFileTree()
	if m.Dashboard != nil && m.Dashboard.FileTree != nil {
		m.Dashboard.RightMode = 1
		m.Dashboard.ActivePanel = 2
		m.Dashboard.FileTree.SelectPath(displayPath)
	}

	m.SetViewMode(ViewModeFocus)
	return nil
}

func (m *Model) openVirtualDocument(filename, content string) tea.Cmd {
	if strings.TrimSpace(content) == "" {
		m.ShowToast("No summary content available", widgets.ToastLevelWarning)
		return nil
	}
	m.SetCodeContent(content, detectTUILanguage(filename), filename)
	if m.Dashboard != nil {
		m.Dashboard.CenterMode = 1
		m.Dashboard.ActivePanel = 1
	}
	if m.Focus != nil {
		m.Focus.Mode = views.FocusModeCode
	}
	m.SetViewMode(ViewModeFocus)
	return nil
}

func resolveViewablePath(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		return path
	}
	if nested := firstViewableFile(path); nested != "" {
		return nested
	}
	if nested := firstDebugArtifact(path); nested != "" {
		return nested
	}
	return ""
}

func detectTUILanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".md":
		return "markdown"
	case ".txt":
		return "text"
	default:
		return ""
	}
}
