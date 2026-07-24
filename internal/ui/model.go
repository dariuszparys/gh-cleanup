package ui

import (
	"errors"
	"fmt"
	"time"

	"gh-cleanup/internal/gh"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type mode int

const (
	modeBrowse mode = iota
	modeConfirm
	modeError
)

// Messages exchanged between commands and the update loop.
type (
	reposLoadedMsg struct {
		repos []gh.Repo
		err   error
	}
	scopesLoadedMsg struct {
		scopes []string
		err    error
	}
	debounceMsg     struct{ token int }
	detailLoadedMsg struct {
		nameWithOwner string
		readme        string
		hasReadme     bool
		commits       int
		err           string
	}
	actionDoneMsg struct {
		kind          actionKind
		nameWithOwner string
		err           error
	}
)

// Model is the root bubbletea model.
type Model struct {
	client   *gh.Client
	allRepos []gh.Repo // unfiltered, sorted createdAt desc
	list     repoList  // filtered view of allRepos
	details  map[string]*detail

	// showArchived toggles visibility of archived repos (hidden by default).
	showArchived bool

	scroll int // right-pane scroll offset (lines)
	token  int // debounce token for lazy detail loading

	width  int
	height int
	ready  bool

	// loading is true while the initial repository list is being fetched.
	loading bool
	spinner spinner.Model

	// Token scopes, fetched once at startup to pre-flight the delete action.
	scopes       []string
	scopesErr    error
	scopesLoaded bool

	mode     mode
	confirm  *confirmState
	errMsg   string
	busy     bool
	busyNote string
}

// NewModel builds the initial model.
func NewModel(client *gh.Client) *Model {
	sp := spinner.New(spinner.WithSpinner(spinner.Line), spinner.WithStyle(spinnerStyle))
	return &Model{
		client:  client,
		details: map[string]*detail{},
		loading: true,
		spinner: sp,
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.loadReposCmd(), m.loadScopesCmd(), m.spinner.Tick)
}

func (m *Model) loadReposCmd() tea.Cmd {
	return func() tea.Msg {
		repos, err := m.client.ListRepos()
		return reposLoadedMsg{repos: repos, err: err}
	}
}

func (m *Model) loadScopesCmd() tea.Cmd {
	return func() tea.Msg {
		scopes, err := m.client.TokenScopes()
		return scopesLoadedMsg{scopes: scopes, err: err}
	}
}

func (m *Model) fetchDetailCmd(nameWithOwner string) tea.Cmd {
	return func() tea.Msg {
		msg := detailLoadedMsg{nameWithOwner: nameWithOwner, commits: -1}
		md, err := m.client.GetReadme(nameWithOwner)
		switch {
		case errors.Is(err, gh.ErrNoReadme):
			msg.hasReadme = false
		case err != nil:
			msg.err = err.Error()
		default:
			msg.hasReadme = true
			msg.readme = md
		}
		if n, err := m.client.GetCommitCount(nameWithOwner); err == nil {
			msg.commits = n
		}
		return msg
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.height = m.height - 1 // one row for the help bar
		m.list.clamp()
		m.ready = true
		return m, nil

	case reposLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.mode = modeError
			return m, nil
		}
		m.allRepos = msg.repos
		m.applyFilter()
		return m, m.selectionChanged()

	case scopesLoadedMsg:
		m.scopes = msg.scopes
		m.scopesErr = msg.err
		m.scopesLoaded = true
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case debounceMsg:
		if msg.token != m.token {
			return m, nil
		}
		if sel := m.list.selected(); sel != nil {
			return m, m.fetchDetailCmd(sel.NameWithOwner)
		}
		return m, nil

	case detailLoadedMsg:
		d := &detail{
			readmeRaw: msg.readme,
			hasReadme: msg.hasReadme,
			commits:   msg.commits,
			loaded:    true,
			err:       msg.err,
		}
		m.details[msg.nameWithOwner] = d
		return m, nil

	case actionDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.mode = modeError
			return m, nil
		}
		switch msg.kind {
		case actionPrivate:
			for i := range m.allRepos {
				if m.allRepos[i].NameWithOwner == msg.nameWithOwner {
					m.allRepos[i].Visibility = "PRIVATE"
				}
			}
			delete(m.details, msg.nameWithOwner)
			m.applyFilter()
			return m, m.selectionChanged()
		case actionArchive, actionDelete:
			for i, r := range m.allRepos {
				if r.NameWithOwner == msg.nameWithOwner {
					m.allRepos = append(m.allRepos[:i], m.allRepos[i+1:]...)
					break
				}
			}
			delete(m.details, msg.nameWithOwner)
			m.scroll = 0
			m.applyFilter()
			return m, m.selectionChanged()
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// applyFilter rebuilds the visible list from allRepos according to
// showArchived, preserving the createdAt-desc order and keeping the
// selection on the same repository when possible (clamping to the nearest
// remaining entry otherwise).
func (m *Model) applyFilter() {
	selected := ""
	if sel := m.list.selected(); sel != nil {
		selected = sel.NameWithOwner
	}
	var filtered []gh.Repo
	for _, r := range m.allRepos {
		if r.IsArchived && !m.showArchived {
			continue
		}
		filtered = append(filtered, r)
	}
	m.list.repos = filtered
	if selected != "" {
		for i := range filtered {
			if filtered[i].NameWithOwner == selected {
				m.list.cursor = i
				break
			}
		}
	}
	m.list.clamp()
}

// selectionChanged resets the right pane and schedules a debounced detail
// load for the newly selected repository.
func (m *Model) selectionChanged() tea.Cmd {
	m.scroll = 0
	sel := m.list.selected()
	if sel == nil {
		return nil
	}
	if d, ok := m.details[sel.NameWithOwner]; ok && d.loaded {
		return nil
	}
	m.token++
	token := m.token
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg {
		return debounceMsg{token: token}
	})
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.mode {
	case modeError:
		switch msg.String() {
		case "esc", "enter", "q":
			m.mode = modeBrowse
		}
		return m, nil
	case modeConfirm:
		return m.handleConfirmKey(msg)
	}

	if m.busy {
		return m, nil
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.list.up()
		return m, m.selectionChanged()
	case "down", "j":
		m.list.down()
		return m, m.selectionChanged()
	case "g":
		m.list.top()
		return m, m.selectionChanged()
	case "G":
		m.list.bottom()
		return m, m.selectionChanged()
	case "pgup":
		m.list.pageUp()
		return m, m.selectionChanged()
	case "pgdown":
		m.list.pageDown()
		return m, m.selectionChanged()
	case "J":
		m.scroll++
	case "K":
		if m.scroll > 0 {
			m.scroll--
		}
	case "r":
		m.details = map[string]*detail{}
		m.scroll = 0
		return m, m.loadReposCmd()
	case "p":
		if sel := m.list.selected(); sel != nil && sel.Visibility == "PUBLIC" {
			m.confirm = &confirmState{kind: actionPrivate, repo: *sel}
			m.mode = modeConfirm
		}
	case "a":
		if sel := m.list.selected(); sel != nil && !sel.IsArchived {
			m.confirm = &confirmState{kind: actionArchive, repo: *sel}
			m.mode = modeConfirm
		}
	case "A":
		m.showArchived = !m.showArchived
		m.applyFilter()
		return m, m.selectionChanged()
	case "d":
		if sel := m.list.selected(); sel != nil {
			m.confirm = &confirmState{kind: actionDelete, repo: *sel}
			m.mode = modeConfirm
		}
	}
	return m, nil
}

func (m *Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	cs := m.confirm
	if cs == nil {
		m.mode = modeBrowse
		return m, nil
	}

	if cs.kind == actionDelete {
		switch msg.String() {
		case "esc":
			m.confirm = nil
			m.mode = modeBrowse
		case "enter":
			if cs.matches() {
				return m.startAction()
			}
		case "backspace":
			if len(cs.typed) > 0 {
				cs.typed = cs.typed[:len(cs.typed)-1]
			}
		default:
			if len(msg.Runes) > 0 {
				cs.typed += string(msg.Runes)
			}
		}
		return m, nil
	}

	switch msg.String() {
	case "y", "Y":
		return m.startAction()
	case "n", "N", "esc":
		m.confirm = nil
		m.mode = modeBrowse
	}
	return m, nil
}

func (m *Model) startAction() (tea.Model, tea.Cmd) {
	cs := m.confirm
	m.confirm = nil
	m.mode = modeBrowse
	nwo := cs.repo.NameWithOwner
	kind := cs.kind

	// Pre-flight: deleting needs the delete_repo scope. If we know the token
	// lacks it, fail with an actionable message instead of calling gh.
	// When scopes could not be determined, fall through and let gh try.
	if kind == actionDelete && m.scopesLoaded && m.scopesErr == nil &&
		!gh.HasScope(m.scopes, "delete_repo") {
		m.errMsg = "Your GitHub token is missing the delete_repo scope, so repositories cannot be deleted.\n\n" +
			"Run:\n  gh auth refresh -h github.com -s delete_repo\n\nthen restart gh-cleanup."
		m.mode = modeError
		return m, nil
	}

	m.busy = true
	switch kind {
	case actionPrivate:
		m.busyNote = fmt.Sprintf("Making %s private…", nwo)
	case actionArchive:
		m.busyNote = fmt.Sprintf("Archiving %s…", nwo)
	case actionDelete:
		m.busyNote = fmt.Sprintf("Deleting %s…", nwo)
	}
	return m, func() tea.Msg {
		var err error
		switch kind {
		case actionPrivate:
			err = m.client.MakePrivate(nwo)
		case actionArchive:
			err = m.client.Archive(nwo)
		case actionDelete:
			err = m.client.Delete(nwo)
		}
		return actionDoneMsg{kind: kind, nameWithOwner: nwo, err: err}
	}
}

func (m *Model) View() string {
	if !m.ready {
		return m.spinner.View() + " Loading…"
	}
	if m.mode == modeConfirm && m.confirm != nil {
		return m.confirmView()
	}
	if m.mode == modeError {
		return m.errorView()
	}
	if m.loading {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			m.spinner.View()+" Loading repositories…")
	}
	left := leftPaneStyle.Height(m.height - 1).Render(m.list.view())
	right := m.detailView()
	main := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	return lipgloss.JoinVertical(lipgloss.Left, main, m.helpView())
}

// helpView renders the persistent one-line keybinding bar, dimmed, with a
// shorter variant for narrow terminals.
func (m *Model) helpView() string {
	toggle := "A show archived"
	if m.showArchived {
		toggle = "A hide archived"
	}
	help := "↑/k ↓/j move · J/K scroll readme · p private · a archive · " + toggle + " · d delete · r refresh · q quit"
	if lipgloss.Width(help) > m.width {
		help = "↑↓/jk · J/K · p priv · a arch · " + toggle + " · d del · r · q"
	}
	return dimStyle.MaxWidth(m.width).Render(help)
}
