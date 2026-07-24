package main

import (
	"fmt"
	"os"

	"gh-cleanup/internal/gh"
	"gh-cleanup/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	p := tea.NewProgram(ui.NewModel(gh.NewClient()), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "gh-cleanup:", err)
		os.Exit(1)
	}
}
