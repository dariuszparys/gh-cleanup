package ui

import (
	"fmt"
	"strings"
	"time"

	"gh-cleanup/internal/gh"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// detail holds the lazily loaded, per-repository right-pane data.
type detail struct {
	readmeRaw string
	rendered  string
	renderedW int
	hasReadme bool
	commits   int // -1: commit count unavailable
	loaded    bool
	err       string
}

// renderMarkdown renders markdown sized to the pane width.
func renderMarkdown(md string, width int) string {
	if width < 10 {
		width = 10
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return md
	}
	out, err := r.Render(md)
	if err != nil {
		return md
	}
	return out
}

// relativeTime renders t as a short "x ago" string.
func relativeTime(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/(24*30)))
	default:
		return fmt.Sprintf("%dy ago", int(d.Hours()/(24*365)))
	}
}

// detailView renders the right pane: README viewport, separator, stats footer.
func (m *Model) detailView() string {
	w := m.width - listWidth
	if w < 10 {
		w = 10
	}
	contentH := m.height - 3 // separator + footer + help bar
	if contentH < 1 {
		contentH = 1
	}

	var content string
	sel := m.list.selected()
	switch {
	case sel == nil:
		content = dimStyle.Render("No repositories.")
	case m.busy:
		content = m.spinner.View() + " " + dimStyle.Render(m.busyNote)
	default:
		d := m.details[sel.NameWithOwner]
		switch {
		case d == nil || !d.loaded:
			content = m.spinner.View() + " " + dimStyle.Render("Loading README…")
		case d.err != "":
			content = errorStyle.Render(d.err)
		case !d.hasReadme:
			content = dimStyle.Render("No README found for this repository.")
		default:
			if d.renderedW != w {
				d.rendered = renderMarkdown(d.readmeRaw, w)
				d.renderedW = w
			}
			lines := strings.Split(d.rendered, "\n")
			maxScroll := max(0, len(lines)-contentH)
			if m.scroll > maxScroll {
				m.scroll = maxScroll
			}
			end := min(m.scroll+contentH, len(lines))
			content = strings.Join(lines[m.scroll:end], "\n")
		}
	}

	content = lipgloss.NewStyle().Width(w).Height(contentH).Render(content)
	sep := borderStyle.Render(strings.Repeat("─", w))
	footer := lipgloss.NewStyle().Width(w).MaxWidth(w).Render(m.footerView(sel))
	return lipgloss.JoinVertical(lipgloss.Left, content, sep, footer)
}

// footerView renders the stats line under the README.
func (m *Model) footerView(sel *gh.Repo) string {
	if m.busy {
		return dimStyle.Render(m.busyNote)
	}
	if sel == nil {
		return ""
	}

	var vis string
	switch sel.Visibility {
	case "PUBLIC":
		vis = publicBadge.Render("PUBLIC")
	case "PRIVATE":
		vis = privateBadge.Render("PRIVATE")
	default:
		vis = sel.Visibility
	}

	commits := "…"
	if d := m.details[sel.NameWithOwner]; d != nil && d.loaded {
		if d.commits >= 0 {
			commits = fmt.Sprintf("%d", d.commits)
		} else {
			commits = "?"
		}
	}

	parts := []string{
		vis,
		fmt.Sprintf("★%d", sel.StargazerCount),
		fmt.Sprintf("%s commits", commits),
		"active " + relativeTime(sel.PushedAt),
	}
	if sel.IsArchived {
		parts = append(parts, archivedBadge.Render("ARCHIVED"))
	}
	if sel.IsFork {
		badge := forkBadge.Render("FORK")
		if sel.Parent != nil && sel.Parent.NameWithOwner != "" {
			badge += dimStyle.Render(" of " + sel.Parent.NameWithOwner)
		}
		parts = append(parts, badge)
	}
	return strings.Join(parts, dimStyle.Render(" · "))
}
