// Package gh is a thin wrapper around the authenticated `gh` CLI.
package gh

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrNoReadme is returned when a repository has no README (API 404).
var ErrNoReadme = errors.New("no README")

// ParentRepo is the upstream repository of a fork.
type ParentRepo struct {
	NameWithOwner string `json:"nameWithOwner"`
}

// Repo is a GitHub repository as reported by `gh repo list`.
type Repo struct {
	NameWithOwner  string      `json:"nameWithOwner"`
	Name           string      `json:"name"`
	Visibility     string      `json:"visibility"` // PUBLIC, PRIVATE, INTERNAL
	IsFork         bool        `json:"isFork"`
	IsArchived     bool        `json:"isArchived"`
	StargazerCount int         `json:"stargazerCount"`
	CreatedAt      time.Time   `json:"createdAt"`
	PushedAt       time.Time   `json:"pushedAt"`
	Parent         *ParentRepo `json:"parent"`
}

const repoFields = "nameWithOwner,name,visibility,isFork,isArchived,stargazerCount,createdAt,pushedAt,parent"

// Client shells out to the `gh` CLI.
type Client struct {
	bin string
}

// NewClient returns a Client that invokes the `gh` binary from PATH.
func NewClient() *Client { return &Client{bin: "gh"} }

// run executes gh with stdin detached so interactive prompts fail fast
// instead of hanging the TUI.
func (c *Client) run(args ...string) (stdout, stderr []byte, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Stdin = nil
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

func cliErr(stderr []byte, err error) error {
	if msg := strings.TrimSpace(string(stderr)); msg != "" {
		return errors.New(msg)
	}
	return err
}

// ListRepos returns the authenticated user's repositories ordered by
// creation date, newest first.
func (c *Client) ListRepos() ([]Repo, error) {
	out, stderr, err := c.run("repo", "list", "--json", repoFields, "--limit", "1000")
	if err != nil {
		return nil, cliErr(stderr, err)
	}
	return parseRepoList(out)
}

func parseRepoList(data []byte) ([]Repo, error) {
	var repos []Repo
	if err := json.Unmarshal(data, &repos); err != nil {
		return nil, fmt.Errorf("parsing repo list: %w", err)
	}
	sort.Slice(repos, func(i, j int) bool {
		return repos[i].CreatedAt.After(repos[j].CreatedAt)
	})
	return repos, nil
}

// GetReadme fetches and base64-decodes the repository README.
// Returns ErrNoReadme when the repository has none.
func (c *Client) GetReadme(nameWithOwner string) (string, error) {
	out, stderr, err := c.run("api", "repos/"+nameWithOwner+"/readme", "--jq", ".content")
	if err != nil {
		if strings.Contains(string(stderr), "404") || strings.Contains(string(stderr), "Not Found") {
			return "", ErrNoReadme
		}
		return "", cliErr(stderr, err)
	}
	compact := strings.Join(strings.Fields(string(out)), "")
	raw, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return "", fmt.Errorf("decoding README: %w", err)
	}
	return string(raw), nil
}

// GetCommitCount returns the total number of commits on the default branch,
// derived from the Link header of a per_page=1 request. Empty repositories
// (API 409) report 0.
func (c *Client) GetCommitCount(nameWithOwner string) (int, error) {
	out, stderr, err := c.run("api", "-i", "repos/"+nameWithOwner+"/commits?per_page=1")
	if err != nil {
		if strings.Contains(string(stderr), "409") {
			return 0, nil
		}
		return 0, cliErr(stderr, err)
	}
	return parseCommitCount(string(out)), nil
}

// TokenScopes returns the OAuth scopes granted to the current gh token,
// parsed from the X-Oauth-Scopes response header of `gh api -i user`.
func (c *Client) TokenScopes() ([]string, error) {
	out, stderr, err := c.run("api", "-i", "user")
	if err != nil {
		return nil, cliErr(stderr, err)
	}
	return parseTokenScopes(string(out)), nil
}

// parseTokenScopes extracts the X-Oauth-Scopes header from `gh api -i` output.
func parseTokenScopes(output string) []string {
	headers, _, found := strings.Cut(output, "\r\n\r\n")
	if !found {
		headers, _, _ = strings.Cut(output, "\n\n")
	}
	for _, line := range strings.Split(headers, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "x-oauth-scopes") {
			continue
		}
		var scopes []string
		for _, s := range strings.Split(value, ",") {
			if s = strings.TrimSpace(s); s != "" {
				scopes = append(scopes, s)
			}
		}
		return scopes
	}
	return nil
}

// HasScope reports whether s is among the granted token scopes.
func HasScope(scopes []string, s string) bool {
	for _, sc := range scopes {
		if sc == s {
			return true
		}
	}
	return false
}

// parseCommitCount interprets the output of `gh api -i .../commits?per_page=1`:
// response headers, a blank line, then the JSON body.
func parseCommitCount(output string) int {
	headers, body, found := strings.Cut(output, "\r\n\r\n")
	if !found {
		headers, body, _ = strings.Cut(output, "\n\n")
	}
	for _, line := range strings.Split(headers, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "link") {
			continue
		}
		if n, ok := parseLinkLastPage(value); ok {
			return n
		}
	}
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &arr); err != nil {
		return 0
	}
	if len(arr) > 0 {
		return 1
	}
	return 0
}

var (
	lastLinkRe = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="last"`)
	pageRe     = regexp.MustCompile(`[?&]page=(\d+)`)
)

// parseLinkLastPage extracts the page number of the rel="last" URL from an
// RFC 8288 Link header value, e.g.
// `<https://api.github.com/x?page=2>; rel="next", <https://api.github.com/x?page=34>; rel="last"`.
func parseLinkLastPage(linkHeader string) (int, bool) {
	m := lastLinkRe.FindStringSubmatch(linkHeader)
	if m == nil {
		return 0, false
	}
	p := pageRe.FindStringSubmatch(m[1])
	if p == nil {
		return 0, false
	}
	n, err := strconv.Atoi(p[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// MakePrivate changes a public repository's visibility to private.
func (c *Client) MakePrivate(nameWithOwner string) error {
	_, stderr, err := c.run("repo", "edit", nameWithOwner,
		"--visibility", "private", "--accept-visibility-change-consequences")
	if err != nil {
		return cliErr(stderr, err)
	}
	return nil
}

// Archive archives a repository.
func (c *Client) Archive(nameWithOwner string) error {
	_, stderr, err := c.run("repo", "archive", nameWithOwner, "--yes")
	if err != nil {
		return cliErr(stderr, err)
	}
	return nil
}

// Delete permanently deletes a repository.
func (c *Client) Delete(nameWithOwner string) error {
	_, stderr, err := c.run("repo", "delete", nameWithOwner, "--yes")
	if err != nil {
		return cliErr(stderr, err)
	}
	return nil
}
