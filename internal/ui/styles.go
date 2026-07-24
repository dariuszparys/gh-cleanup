package ui

import "github.com/charmbracelet/lipgloss"

const listWidth = 32 // total width of the left pane incl. border

var (
	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("229")).
			Background(lipgloss.Color("57")).
			Bold(true)

	borderStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	titleStyle   = lipgloss.NewStyle().Bold(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	spinnerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	publicBadge   = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	privateBadge  = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	forkBadge     = lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true)
	archivedBadge = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Bold(true)

	leftPaneStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, true, false, false).
			BorderForeground(lipgloss.Color("240"))

	dialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("57")).
			Padding(1, 3)
)
