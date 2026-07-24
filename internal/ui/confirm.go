package ui

import (
	"fmt"

	"gh-cleanup/internal/gh"

	"github.com/charmbracelet/lipgloss"
)

type actionKind int

const (
	actionPrivate actionKind = iota
	actionArchive
	actionDelete
)

// confirmState is the pending modal confirmation.
type confirmState struct {
	kind  actionKind
	repo  gh.Repo
	typed string // typed confirmation for delete
}

// matches reports whether the typed confirmation equals the repository name
// (short or owner/name form — the dialog displays the full name, and users
// reasonably type either).
func (cs *confirmState) matches() bool {
	return cs.typed != "" &&
		(cs.typed == cs.repo.Name || cs.typed == cs.repo.NameWithOwner)
}

func (m *Model) confirmView() string {
	cs := m.confirm
	var title, body string
	switch cs.kind {
	case actionPrivate:
		title = "Make repository private"
		body = fmt.Sprintf("Make %s private?\n\n%s", cs.repo.NameWithOwner,
			dimStyle.Render("[y] confirm   [n/esc] cancel"))
	case actionArchive:
		title = "Archive repository"
		body = fmt.Sprintf("Archive %s?\n\n%s", cs.repo.NameWithOwner,
			dimStyle.Render("[y] confirm   [n/esc] cancel"))
	case actionDelete:
		title = "Delete repository"
		typed := cs.typed
		switch {
		case cs.matches():
			typed = publicBadge.Render(cs.typed)
		case cs.typed != "":
			typed = privateBadge.Render(cs.typed)
		}
		body = fmt.Sprintf("This permanently deletes %s.\nType the repository name (%s) to confirm:\n\n%s\n\n%s",
			cs.repo.NameWithOwner, cs.repo.Name, typed,
			dimStyle.Render("[enter] confirm   [esc] cancel"))
	}
	dialog := dialogStyle.Render(titleStyle.Render(title) + "\n\n" + body)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog)
}

func (m *Model) errorView() string {
	dialog := dialogStyle.Render(
		titleStyle.Render("Error") + "\n\n" +
			errorStyle.Render(m.errMsg) + "\n\n" +
			dimStyle.Render("[esc/enter] dismiss"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog)
}
