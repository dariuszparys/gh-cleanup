package ui

import (
	"strings"

	"gh-cleanup/internal/gh"
)

// repoList is the left-pane list of repositories with a scroll window that
// follows the cursor.
type repoList struct {
	repos  []gh.Repo
	cursor int
	offset int
	height int
}

func (l *repoList) selected() *gh.Repo {
	if l.cursor < 0 || l.cursor >= len(l.repos) {
		return nil
	}
	return &l.repos[l.cursor]
}

func (l *repoList) clamp() {
	if len(l.repos) == 0 {
		l.cursor, l.offset = 0, 0
		return
	}
	if l.cursor >= len(l.repos) {
		l.cursor = len(l.repos) - 1
	}
	if l.cursor < 0 {
		l.cursor = 0
	}
	l.follow()
}

// follow keeps the scroll window containing the cursor.
func (l *repoList) follow() {
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.height > 0 && l.cursor >= l.offset+l.height {
		l.offset = l.cursor - l.height + 1
	}
	if l.offset < 0 {
		l.offset = 0
	}
}

func (l *repoList) up()       { l.cursor--; l.clamp() }
func (l *repoList) down()     { l.cursor++; l.clamp() }
func (l *repoList) top()      { l.cursor = 0; l.clamp() }
func (l *repoList) bottom()   { l.cursor = len(l.repos) - 1; l.clamp() }
func (l *repoList) pageUp()   { l.cursor -= l.height; l.clamp() }
func (l *repoList) pageDown() { l.cursor += l.height; l.clamp() }

func (l *repoList) view() string {
	var b strings.Builder
	for row := 0; row < l.height; row++ {
		i := l.offset + row
		line := ""
		if i < len(l.repos) {
			repo := l.repos[i]
			name := repo.Name
			suffix := ""
			if repo.IsArchived {
				suffix = " [A]"
			}
			if w := listWidth - 4 - len(suffix); len(name) > w && w > 0 {
				name = name[:w]
			}
			line = " " + name + suffix
			switch {
			case i == l.cursor:
				line = selectedStyle.Width(listWidth - 2).Render(line)
			case repo.IsArchived:
				line = dimStyle.Render(line + strings.Repeat(" ", max(0, listWidth-2-len(line))))
			default:
				line = line + strings.Repeat(" ", max(0, listWidth-2-len(line)))
			}
		}
		b.WriteString(line)
		if row < l.height-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
