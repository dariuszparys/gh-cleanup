# gh-cleanup

A terminal UI for reviewing and cleaning up your GitHub repositories, built on top of the [`gh`](https://cli.github.com/) CLI.

Browse all your repos in a two-pane view — repo list on the left, rendered README and stats on the right — and make repositories private, archive them, or delete them without leaving the terminal.

## Features

- Lists all your repositories, newest first (by creation date)
- README rendered as markdown (via [Glamour](https://github.com/charmbracelet/glamour))
- Stats footer: visibility, stars, commit count, latest activity, fork badge
- Archived repos hidden by default, toggleable
- Actions with confirmation dialogs:
  - make a public repository private
  - archive a repository
  - delete a repository (requires typing the repo name to confirm)
- Vim-style navigation

## Requirements

- Go 1.26+
- [GitHub CLI](https://cli.github.com/) (`gh`), authenticated: `gh auth login`
- For the delete action, your token needs the `delete_repo` scope:

  ```
  gh auth refresh -h github.com -s delete_repo
  ```

  If the scope is missing, gh-cleanup detects it and tells you — all other actions work without it.

## Build & run

```
go build -o gh-cleanup .
./gh-cleanup
```

## Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | move selection |
| `g` / `G` | jump to top / bottom |
| `PgUp` / `PgDn` | page through the list |
| `J` / `K` | scroll the README |
| `p` | make repository private (public repos only) |
| `a` | archive repository |
| `A` | toggle showing archived repositories |
| `d` | delete repository (type the name to confirm) |
| `r` | refresh the list |
| `q` / `Ctrl+C` | quit |

## Development

```
go build ./...
go vet ./...
go test ./...
```

Data access lives in `internal/gh` (a thin wrapper around the `gh` CLI); the Bubble Tea UI lives in `internal/ui`.

## License

[MIT](LICENSE)
