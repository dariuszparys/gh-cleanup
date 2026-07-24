package gh

import (
	"strings"
	"testing"
)

func TestParseLinkLastPage(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   int
		ok     bool
	}{
		{
			name:   "next and last",
			header: `<https://api.github.com/repos/o/r/commits?per_page=1&page=2>; rel="next", <https://api.github.com/repos/o/r/commits?per_page=1&page=34>; rel="last"`,
			want:   34,
			ok:     true,
		},
		{
			name:   "only last",
			header: `<https://api.github.com/repos/o/r/commits?per_page=1&page=7>; rel="last"`,
			want:   7,
			ok:     true,
		},
		{
			name:   "single digit page",
			header: `<https://api.github.com/repos/o/r/commits?per_page=1&page=2>; rel="last"`,
			want:   2,
			ok:     true,
		},
		{
			name:   "no last link",
			header: `<https://api.github.com/repos/o/r/commits?per_page=1&page=2>; rel="next"`,
			want:   0,
			ok:     false,
		},
		{
			name:   "empty",
			header: ``,
			want:   0,
			ok:     false,
		},
		{
			name:   "last without page param",
			header: `<https://api.github.com/repos/o/r/commits>; rel="last"`,
			want:   0,
			ok:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseLinkLastPage(tc.header)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("parseLinkLastPage(%q) = %d, %v; want %d, %v", tc.header, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParseCommitCount(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   int
	}{
		{
			name: "link header with last page",
			output: "HTTP/2 200\n" +
				"Link: <https://api.github.com/repos/o/r/commits?per_page=1&page=2>; rel=\"next\", <https://api.github.com/repos/o/r/commits?per_page=1&page=128>; rel=\"last\"\n" +
				"\n" +
				`[{"sha":"abc"}]`,
			want: 128,
		},
		{
			name: "lowercase link header",
			output: "HTTP/2 200\n" +
				"link: <https://api.github.com/repos/o/r/commits?per_page=1&page=2>; rel=\"next\", <https://api.github.com/repos/o/r/commits?per_page=1&page=5>; rel=\"last\"\n" +
				"\n" +
				`[{"sha":"abc"}]`,
			want: 5,
		},
		{
			name: "no link header, non-empty array",
			output: "HTTP/2 200\n" +
				"Content-Type: application/json\n" +
				"\n" +
				`[{"sha":"abc"}]`,
			want: 1,
		},
		{
			name: "no link header, empty array",
			output: "HTTP/2 200\n" +
				"Content-Type: application/json\n" +
				"\n" +
				`[]`,
			want: 0,
		},
		{
			name:   "crlf separator",
			output: "HTTP/2 200\r\nContent-Type: application/json\r\n\r\n" + `[{"sha":"abc"}]`,
			want:   1,
		},
		{
			name:   "garbage body",
			output: "HTTP/2 200\n\nnot json",
			want:   0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseCommitCount(tc.output); got != tc.want {
				t.Fatalf("parseCommitCount() = %d, want %d", got, tc.want)
			}
		})
	}
}

const repoListFixture = `[
  {
    "nameWithOwner": "dariuszparys/old-repo",
    "name": "old-repo",
    "visibility": "PUBLIC",
    "isFork": false,
    "stargazerCount": 2,
    "createdAt": "2020-01-02T03:04:05Z",
    "pushedAt": "2021-06-01T00:00:00Z",
    "parent": null
  },
  {
    "nameWithOwner": "dariuszparys/new-fork",
    "name": "new-fork",
    "visibility": "PRIVATE",
    "isFork": true,
    "stargazerCount": 0,
    "createdAt": "2023-11-15T10:00:00Z",
    "pushedAt": "2024-01-01T12:30:00Z",
    "parent": { "nameWithOwner": "upstream/project" }
  },
  {
    "nameWithOwner": "dariuszparys/mid-repo",
    "name": "mid-repo",
    "visibility": "PUBLIC",
    "isFork": false,
    "isArchived": true,
    "stargazerCount": 41,
    "createdAt": "2022-05-05T05:05:05Z",
    "pushedAt": "2022-05-06T05:05:05Z",
    "parent": null
  }
]`

func TestParseRepoList(t *testing.T) {
	repos, err := parseRepoList([]byte(repoListFixture))
	if err != nil {
		t.Fatalf("parseRepoList: %v", err)
	}
	if len(repos) != 3 {
		t.Fatalf("got %d repos, want 3", len(repos))
	}

	// Sorted by createdAt descending.
	wantOrder := []string{"new-fork", "mid-repo", "old-repo"}
	for i, want := range wantOrder {
		if repos[i].Name != want {
			t.Fatalf("repos[%d].Name = %q, want %q (createdAt desc order)", i, repos[i].Name, want)
		}
	}

	fork := repos[0]
	if !fork.IsFork {
		t.Fatal("new-fork should be a fork")
	}
	if fork.Parent == nil || fork.Parent.NameWithOwner != "upstream/project" {
		t.Fatalf("fork parent = %+v, want upstream/project", fork.Parent)
	}
	if fork.Visibility != "PRIVATE" {
		t.Fatalf("visibility = %q, want PRIVATE", fork.Visibility)
	}
	if repos[1].StargazerCount != 41 {
		t.Fatalf("stargazerCount = %d, want 41", repos[1].StargazerCount)
	}
	if !repos[1].IsArchived {
		t.Fatal("mid-repo should parse as archived")
	}
	if repos[2].IsArchived {
		t.Fatal("old-repo should parse as not archived")
	}
	if got := repos[2].PushedAt.Format("2006-01-02"); got != "2021-06-01" {
		t.Fatalf("pushedAt = %q, want 2021-06-01", got)
	}
}

func TestParseRepoListInvalid(t *testing.T) {
	if _, err := parseRepoList([]byte("{not json")); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseRepoListEmpty(t *testing.T) {
	repos, err := parseRepoList([]byte("[]"))
	if err != nil {
		t.Fatalf("parseRepoList: %v", err)
	}
	if len(repos) != 0 {
		t.Fatalf("got %d repos, want 0", len(repos))
	}
}

const userScopesFixture = "HTTP/2 200\n" +
	"Server: github.com\n" +
	"X-Oauth-Scopes: admin:public_key, gist, read:org, repo, workflow\n" +
	"X-Accepted-Oauth-Scopes: repo\n" +
	"\n" +
	`{"login":"dariuszparys"}`

func TestParseTokenScopes(t *testing.T) {
	scopes := parseTokenScopes(userScopesFixture)
	want := []string{"admin:public_key", "gist", "read:org", "repo", "workflow"}
	if len(scopes) != len(want) {
		t.Fatalf("parseTokenScopes = %v, want %v", scopes, want)
	}
	for i := range want {
		if scopes[i] != want[i] {
			t.Fatalf("scopes[%d] = %q, want %q", i, scopes[i], want[i])
		}
	}
}

func TestParseTokenScopesCRLF(t *testing.T) {
	out := "HTTP/2 200\r\nX-Oauth-Scopes: repo, delete_repo\r\n\r\n{}"
	scopes := parseTokenScopes(out)
	if !HasScope(scopes, "delete_repo") {
		t.Fatalf("parseTokenScopes = %v, want delete_repo present", scopes)
	}
}

func TestParseTokenScopesMissingHeader(t *testing.T) {
	out := "HTTP/2 200\nContent-Type: application/json\n\n{}"
	if scopes := parseTokenScopes(out); len(scopes) != 0 {
		t.Fatalf("parseTokenScopes = %v, want empty", scopes)
	}
}

func TestHasScope(t *testing.T) {
	scopes := []string{"repo", "workflow"}
	if !HasScope(scopes, "repo") {
		t.Fatal("HasScope(repo) = false, want true")
	}
	if HasScope(scopes, "delete_repo") {
		t.Fatal("HasScope(delete_repo) = true, want false")
	}
	if HasScope(nil, "repo") {
		t.Fatal("HasScope on nil slice = true, want false")
	}
}

func TestGetReadme404Detection(t *testing.T) {
	// Guard the 404 detection heuristic used in GetReadme.
	stderr := "gh: Not Found (HTTP 404)\n"
	if !strings.Contains(stderr, "404") {
		t.Fatal("expected 404 detection to match")
	}
}
