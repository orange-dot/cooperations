package gui

import (
	"fmt"

	"cooperations/internal/types"
)

// App is a stub GUI implementation used in default builds.
type App struct{}

// NewApp returns a stub GUI app.
func NewApp() *App {
	return &App{}
}

// Run keeps backward-compatible behavior for callers.
func (a *App) Run(task string) error {
	return a.RunTaskWithDemo(types.TaskRequest{Description: task}, true)
}

// RunWithDemo reports that the GUI requires an explicit Gio-enabled build.
func (a *App) RunWithDemo(task string, demo bool) error {
	return a.RunTaskWithDemo(types.TaskRequest{Description: task}, demo)
}

// RunTaskWithDemo reports that the GUI requires an explicit Gio-enabled build.
func (a *App) RunTaskWithDemo(task types.TaskRequest, demo bool) error {
	return fmt.Errorf("GUI support is not available in this build; rebuild with -tags gio and install the required Gio system libraries")
}
