// Package views provides TUI view components.
package views

import (
	"fmt"
	"strings"

	"cooperations/internal/tui/styles"
	"github.com/charmbracelet/lipgloss"
)

// ResultArtifact describes a summary or artifact path shown in the result view.
type ResultArtifact struct {
	Label string
	Path  string
}

// ResultData is the renderable end-state payload for a workflow.
type ResultData struct {
	Success         bool
	Title           string
	Status          string
	TaskID          string
	Description     string
	Sandbox         string
	Capabilities    []string
	SummaryText     string
	SummaryPath     string
	SummarySource   string
	LastError       string
	PrimaryArtifact string
	Artifacts       []ResultArtifact
}

// ResultView renders completion and error states.
type ResultView struct {
	Width          int
	Height         int
	Data           ResultData
	SelectedAction int
}

// NewResultView creates a new result view.
func NewResultView(width, height int) *ResultView {
	return &ResultView{Width: width, Height: height}
}

// Resize adjusts the view dimensions.
func (r *ResultView) Resize(width, height int) {
	r.Width = width
	r.Height = height
}

// SetResult updates the rendered result data.
func (r *ResultView) SetResult(data ResultData) {
	r.Data = data
	r.SelectedAction = 0
}

// ActionCount returns the number of available actions.
func (r *ResultView) ActionCount() int {
	return 3
}

// NextAction moves to the next action.
func (r *ResultView) NextAction() {
	r.SelectedAction = (r.SelectedAction + 1) % r.ActionCount()
}

// PrevAction moves to the previous action.
func (r *ResultView) PrevAction() {
	r.SelectedAction--
	if r.SelectedAction < 0 {
		r.SelectedAction = r.ActionCount() - 1
	}
}

// SelectedActionLabel returns the active action label.
func (r *ResultView) SelectedActionLabel() string {
	labels := r.actionLabels()
	if r.SelectedAction < 0 || r.SelectedAction >= len(labels) {
		return ""
	}
	return labels[r.SelectedAction]
}

// View renders the result screen.
func (r *ResultView) View() string {
	width := r.Width - 4
	if width < 60 {
		width = r.Width
	}

	header := r.renderHeader(width)
	meta := r.renderMeta(width)
	summary := r.renderSummary(width)
	artifacts := r.renderArtifacts(width)
	actions := r.renderActions(width)
	footer := styles.MutedStyle.Render("↑/↓ select  Enter/o open  Esc dashboard  q quit")

	return strings.Join([]string{
		header,
		meta,
		summary,
		artifacts,
		actions,
		footer,
	}, "\n\n")
}

func (r *ResultView) renderHeader(width int) string {
	title := strings.TrimSpace(r.Data.Title)
	if title == "" {
		if r.Data.Success {
			title = "Workflow Completed"
		} else {
			title = "Workflow Failed"
		}
	}

	statusText := "COMPLETE"
	badgeColor := styles.Current.Success
	if !r.Data.Success {
		statusText = "ERROR"
		badgeColor = styles.Current.Error
	}

	badge := lipgloss.NewStyle().
		Foreground(styles.Current.Background).
		Background(badgeColor).
		Bold(true).
		Padding(0, 2).
		Render(statusText)

	source := r.Data.SummarySource
	if source == "" {
		source = "runtime fallback"
	}
	sourceText := styles.MutedStyle.Render("Source: " + source)
	line := badge + " " + styles.TitleStyle.Render(title)
	padding := width - lipgloss.Width(line) - lipgloss.Width(sourceText)
	if padding < 1 {
		padding = 1
	}
	return line + strings.Repeat(" ", padding) + sourceText
}

func (r *ResultView) renderMeta(width int) string {
	lines := []string{
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Task:"), renderOrDash(r.Data.Description)),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Task ID:"), renderOrDash(r.Data.TaskID)),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Status:"), renderOrDash(r.Data.Status)),
		fmt.Sprintf("%s %s", styles.MutedStyle.Render("Sandbox:"), renderOrDash(r.Data.Sandbox)),
	}
	if len(r.Data.Capabilities) > 0 {
		lines = append(lines, fmt.Sprintf("%s %s", styles.MutedStyle.Render("Capabilities:"), strings.Join(r.Data.Capabilities, ", ")))
	} else {
		lines = append(lines, fmt.Sprintf("%s %s", styles.MutedStyle.Render("Capabilities:"), styles.MutedStyle.Render("none")))
	}
	if r.Data.LastError != "" {
		lines = append(lines, fmt.Sprintf("%s %s", styles.MutedStyle.Render("Error:"), styles.StatusError.Render(r.Data.LastError)))
	}

	return styles.PanelStyle.Width(width).Render(strings.Join(lines, "\n"))
}

func (r *ResultView) renderSummary(width int) string {
	content := strings.TrimSpace(r.Data.SummaryText)
	if content == "" {
		content = "No summary content available."
	}
	preview := clampLines(content, 10)
	header := styles.SubHeaderStyle.Render("Summary")
	return styles.PanelStyle.Width(width).Render(header + "\n" + preview)
}

func (r *ResultView) renderArtifacts(width int) string {
	header := styles.SubHeaderStyle.Render("Artifacts")
	if len(r.Data.Artifacts) == 0 {
		return styles.PanelStyle.Width(width).Render(header + "\n" + styles.MutedStyle.Render("No generated artifacts"))
	}

	lines := make([]string, 0, len(r.Data.Artifacts))
	for _, artifact := range r.Data.Artifacts {
		line := fmt.Sprintf("• %s", artifact.Label)
		if artifact.Path != "" {
			line += "  " + styles.MutedStyle.Render(artifact.Path)
		}
		if artifact.Path == r.Data.PrimaryArtifact && artifact.Path != "" {
			line += "  " + styles.StatusRunning.Render("[main]")
		}
		lines = append(lines, line)
	}
	return styles.PanelStyle.Width(width).Render(header + "\n" + strings.Join(lines, "\n"))
}

func (r *ResultView) renderActions(width int) string {
	header := styles.SubHeaderStyle.Render("Actions")
	labels := r.actionLabels()
	parts := make([]string, 0, len(labels))
	for i, label := range labels {
		style := styles.ButtonStyle
		if i == r.SelectedAction {
			style = styles.ButtonActiveStyle
		}
		if i == 1 && strings.TrimSpace(r.Data.PrimaryArtifact) == "" {
			style = styles.MutedStyle
		}
		parts = append(parts, style.Render(label))
	}
	return styles.PanelStyle.Width(width).Render(header + "\n" + strings.Join(parts, " "))
}

func (r *ResultView) actionLabels() []string {
	summaryLabel := "Open summary"
	artifactLabel := "Open main artifact"
	if !r.Data.Success {
		summaryLabel = "Open details"
		if strings.TrimSpace(r.Data.PrimaryArtifact) == "" {
			artifactLabel = "Open debug artifact"
		}
	}
	return []string{summaryLabel, artifactLabel, "Quit"}
}

func clampLines(value string, maxLines int) string {
	if maxLines <= 0 {
		return value
	}
	lines := strings.Split(value, "\n")
	if len(lines) <= maxLines {
		return value
	}
	lines = append(lines[:maxLines], styles.MutedStyle.Render("…"))
	return strings.Join(lines, "\n")
}

func renderOrDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "—"
	}
	return value
}
