package storyprs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// url is the PR the cases look for, in the spelling bash's callers pass.
const url = "https://github.com/o/r/pull/7"

// board is a temp project with its board in docs/: the reader over it, and its stories folder.
type board struct {
	t       *testing.T
	r       frontmatter.Reader
	stories string
}

func newBoard(t *testing.T) board {
	t.Helper()
	root := t.TempDir()
	b := board{t: t, r: frontmatter.Reader{Store: store.Files{}, Board: root + "/docs", ProjectDir: root}, stories: root + "/docs/stories"}
	if err := os.MkdirAll(b.stories, 0o755); err != nil {
		t.Fatal(err)
	}
	return b
}

// story writes the story file name (with its .md) holding a front matter of lines.
func (b board) story(name string, lines ...string) string {
	b.t.Helper()
	text := "---\n"
	for _, l := range lines {
		text += l + "\n"
	}
	p := filepath.Join(b.stories, name)
	if err := os.WriteFile(p, []byte(text+"---\n# "+name+"\n"), 0o644); err != nil {
		b.t.Fatal(err)
	}
	return p
}

// If pr_stories' spelling rules drift (case, brackets, quotes, commas, leading zeros), a story's
// own PR stops being found and the money hold lets its merge through; if they loosen (another owner,
// a number that only starts the same), a story holds a PR it does not list. Each row is one story
// on the board, and the slugs Stories finds for url, or for the row's own URL.
func TestStoriesSpellings(t *testing.T) {
	for _, tc := range []struct {
		name string
		prs  string
		url  string // url when empty
		want []string
	}{
		{"the same URL", "prs: " + url, "", []string{"s"}},
		{"the story's URL in another case", "prs: https://GitHub.com/O/R/pull/7", "", []string{"s"}},
		{"the asked URL in another case", "prs: " + url, "https://GITHUB.COM/o/R/pull/7", []string{"s"}},
		{"in brackets with double quotes", `prs: ["https://github.com/o/r/pull/7"]`, "", []string{"s"}},
		{"in brackets with single quotes", `prs: ['https://github.com/o/r/pull/7']`, "", []string{"s"}},
		{"the story's number with leading zeros", "prs: https://github.com/o/r/pull/007", "", []string{"s"}},
		{"the asked number with leading zeros", "prs: " + url, "https://github.com/o/r/pull/007", []string{"s"}},
		{"the asked URL with a trailing comma", "prs: " + url, url + ",", []string{"s"}},
		{"the second of two, after a comma and a space", "prs: [https://github.com/o/r/pull/9, https://github.com/o/r/pull/7]", "", []string{"s"}},
		{"the second of two, glued by a comma", "prs: https://github.com/o/r/pull/9,https://github.com/o/r/pull/7", "", []string{"s"}},
		{"the second of two, after a tab", "prs: https://github.com/o/r/pull/9\thttps://github.com/o/r/pull/7", "", []string{"s"}},
		{"the first of two", "prs: https://github.com/o/r/pull/7 https://github.com/o/r/pull/9", "", []string{"s"}},
		{"the old owner's URL, after a repo move", "prs: https://github.com/old/r/pull/7", "", nil},
		{"another repo", "prs: https://github.com/o/x/pull/7", "", nil},
		{"a number that starts the same", "prs: https://github.com/o/r/pull/70", "", nil},
		{"a number with a zero inside", "prs: https://github.com/o/r/pull/707", "https://github.com/o/r/pull/77", nil},
		{"no prs: line", "status: ready", "", nil},
		{"an empty prs: line", "prs:", "", nil},
	} {
		b := newBoard(t)
		b.story("s.md", tc.prs)
		u := tc.url
		if u == "" {
			u = url
		}
		got, err := Stories(b.r, u, nil)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Stories(%q) over %q = %q, %v; want %q, nil", tc.name, u, tc.prs, got, err, tc.want)
		}
	}
}

// If canon's zero rule moved off awk's sub(/\/pull\/0+/, "/pull/"), which changes only the first
// place a zero follows /pull/, or its dropped bytes or its lowering changed, a row goes red. The
// wants are what pr_stories' awk printed for canon on each input (macOS awk 20200816, 2026-12-10).
func TestCanon(t *testing.T) {
	for in, want := range map[string]string{
		"https://GitHub.com/O/R/pull/007":    "https://github.com/o/r/pull/7",
		"https://github.com/o/r/pull/0":      "https://github.com/o/r/pull/",
		"x/pull/1/pull/02":                   "x/pull/1/pull/2",
		"x/pull/00/pull/00":                  "x/pull//pull/00",
		`["https://github.com/o/r/pull/7",]`: "https://github.com/o/r/pull/7",
		"x/pu[ll/07":                         "x/pull/7",
		"\tA\r":                              "\ta\r",
	} {
		if got := canon(in); got != want {
			t.Errorf("canon(%q) = %q; want %q", in, got, want)
		}
	}
}

// If Match printed a slug once per matching URL, took more than the row's first word as the slug, or
// skipped awk's empty parts, a row goes red: each row is pr_stories' awk's answer on the same rows.
func TestMatchRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []string
		url  string
		want []string
	}{
		{"a story listing the PR twice, once", []string{"s " + url + " " + url}, url, []string{"s"}},
		{"two stories, in row order", []string{"b " + url, "a x " + url}, url, []string{"b", "a"}},
		{"a slug with a space gives its first word", []string{"a b " + url}, url, []string{"a"}},
		{"a row with no value", []string{"s "}, url, nil},
		{"an empty URL matches an empty part", []string{"s x,,y"}, "", []string{"s"}},
	} {
		if got := Match(tc.rows, tc.url, nil); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Match(%q, %q) = %q; want %q", tc.name, tc.rows, tc.url, got, tc.want)
		}
	}
}

// If Rows read a file the board does not list (the README, a dot name, a dangling symlink), or left
// the board's order, a slug goes missing or comes out of place: Stories must give a and c, in that
// order, from a board where each file lists the PR.
func TestStoriesBoardFiles(t *testing.T) {
	b := newBoard(t)
	b.story("c.md", "prs: "+url)
	b.story("a.md", "prs: "+url)
	b.story("README.md", "prs: "+url)
	b.story(".hidden.md", "prs: "+url)
	b.story("notes.txt", "prs: "+url)
	if err := os.Symlink(filepath.Join(b.stories, "nowhere.md"), filepath.Join(b.stories, "b.md")); err != nil {
		t.Fatal(err)
	}
	got, err := Stories(b.r, url, nil)
	if want := []string{"a", "c"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Stories = %q, %v; want %q, nil", got, err, want)
	}
}

// If Rows read prs: from the front matter alone, a PR swarm.sh wrote to the story's state file would
// be missed: s lists it only there.
func TestStoriesStateFile(t *testing.T) {
	b := newBoard(t)
	b.story("s.md", "status: review")
	state := filepath.Join(b.r.ProjectDir, ".swarm", "board-state", "stories")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "s"), []byte("prs: "+url+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Stories(b.r, url, nil)
	if want := []string{"s"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Stories = %q, %v; want %q, nil", got, err, want)
	}
}

// If a row kept the value's NUL bytes or trailing newline, or dropped the space after a slug with no
// value, it would differ from stories_prs' line: each row is what bash printed for the same file.
func TestRowsText(t *testing.T) {
	b := newBoard(t)
	b.story("a.md", "prs:  [x, y] ")
	b.story("b.md", "status: ready")
	if err := os.WriteFile(filepath.Join(b.stories, "c.md"), []byte("---\nprs: u\x00v\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Rows(b.r)
	if want := []string{"a [x, y] ", "b ", "c uv"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Rows = %q, %v; want %q, nil", got, err, want)
	}
}

// goneStore is the real store, but each path in victims is deleted at its first read, as a merge
// deletes a story between the board's list and its read. lists counts the board's lists.
type goneStore struct {
	store.Files
	victims map[string]bool
	lists   int
}

func (g *goneStore) Glob(dir, pattern string) ([]string, error) {
	g.lists++
	return g.Files.Glob(dir, pattern)
}

func (g *goneStore) ReadFile(path string) ([]byte, error) {
	if g.victims[path] {
		delete(g.victims, path)
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	return g.Files.ReadFile(path)
}

// gone puts b's reader on a goneStore whose victims are the stories named, each written first.
func (b board) gone(names ...string) *goneStore {
	g := &goneStore{victims: map[string]bool{}}
	for _, n := range names {
		g.victims[b.story(n+".md", "status: ready")] = true
	}
	return g
}

// If Stories stopped listing the board again when a story went between the list and its read, a
// merge that deleted one story's file would fail every caller closed (merge held, grants none); if it
// listed it again without end, or past a second gone story, a board that keeps changing would never
// answer. c lists the PR.
func TestStoriesGone(t *testing.T) {
	b := newBoard(t)
	b.story("a.md", "prs: https://github.com/o/r/pull/1")
	b.story("c.md", "prs: "+url)
	g := b.gone("b")
	b.r.Store = g
	got, err := Stories(b.r, url, nil)
	if want := []string{"c"}; err != nil || !slices.Equal(got, want) || g.lists != 2 {
		t.Errorf("one story gone: Stories = %q, %v after %d lists; want %q, nil after 2", got, err, g.lists, want)
	}

	b = newBoard(t)
	b.story("c.md", "prs: "+url)
	g = b.gone("b", "d")
	b.r.Store = g
	got, err = Stories(b.r, url, nil)
	if !errors.Is(err, frontmatter.ErrGone) || got != nil || g.lists != 2 {
		t.Errorf("a story gone on each list: Stories = %q, %v after %d lists; want nil, ErrGone after 2", got, err, g.lists)
	}
}

// If a story that is there but cannot be read were read as gone, or as no value, the money hold would
// let a PR through whose story says costs: money: Stories must fail, with the read's error and no
// second list, and Rows must give the rows before it.
func TestStoriesUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no read mode")
	}
	b := newBoard(t)
	b.story("a.md", "prs: "+url)
	u := b.story("u.md", "prs: "+url)
	if err := os.Chmod(u, 0); err != nil {
		t.Fatal(err)
	}
	g := &goneStore{}
	b.r.Store = g
	got, err := Stories(b.r, url, nil)
	if err == nil || errors.Is(err, frontmatter.ErrGone) || got != nil || g.lists != 1 {
		t.Errorf("Stories = %q, %v after %d lists; want nil, the read's error after 1", got, err, g.lists)
	}
	rows, err := Rows(b.r)
	if want := []string{"a " + url}; err == nil || !slices.Equal(rows, want) {
		t.Errorf("Rows = %q, %v; want %q and the read's error", rows, err, want)
	}
}

// If Match stopped asking Repo about a URL that differs only in its owner/repo, a story whose prs:
// holds a moved repo's old name loses its PR; if it took any answer as a match, or asked about a URL
// that also differs in its number, a story would hold another repo's PR or cost a lookup for nothing.
// Repo here says old/r is o/r, the URL's repo, and that x/r is itself; any other name fails, which a
// Repo gives back as asked.
func TestMatchMovedRepo(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  string
		url  string
		want []string
		asks []string
	}{
		{"the old owner, which Repo names as the URL's repo", "s https://github.com/old/r/pull/7", url, []string{"s"}, []string{"old/r", "o/r"}},
		{"the old owner in another case, with leading zeros", "s https://github.com/OLD/R/pull/007", url, []string{"s"}, []string{"old/r", "o/r"}},
		{"the URL under the old owner, the row under the new", "s " + url, "https://github.com/old/r/pull/7", []string{"s"}, []string{"o/r", "old/r"}},
		{"an owner Repo names as another repo", "s https://github.com/x/r/pull/7", url, nil, []string{"x/r", "o/r"}},
		{"an owner whose lookup fails", "s https://github.com/gone/r/pull/7", url, nil, []string{"gone/r", "o/r"}},
		{"the old owner with another number: no lookup", "s https://github.com/old/r/pull/8", url, nil, nil},
		{"an owner that is no plain name: no lookup", "s https://github.com/o%2fr/r/pull/7", url, nil, nil},
		{"two rows of the old owner ask once", "a https://github.com/old/r/pull/7\nb https://github.com/old/r/pull/7", url, []string{"a", "b"}, []string{"old/r", "o/r"}},
	} {
		var asks []string
		repo := func(name string) string {
			asks = append(asks, name)
			if name == "old/r" {
				return "o/r"
			}
			return name
		}
		if got := Match(strings.Split(tc.row, "\n"), tc.url, repo); !slices.Equal(got, tc.want) || !slices.Equal(asks, tc.asks) {
			t.Errorf("%s: Match(%q, %q) = %q asking %q; want %q asking %q", tc.name, tc.row, tc.url, got, asks, tc.want, tc.asks)
		}
	}
}

// If OriginRepo read another part of origin's URL than pr_fetch does, Repo would compare against the
// wrong repo and every moved URL would miss.
func TestOriginRepo(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/AshouriXYZ/Swarm-Dev.git\n": "ashourixyz/swarm-dev",
		"git@github.com:o/r.git":                        "o/r",
		"https://github.com/o/r/":                       "o/r",
		"/srv/acme/widget.git":                          "acme/widget",
		"widget":                                        "",
		"":                                              "",
	} {
		if got := OriginRepo(in); got != want {
			t.Errorf("OriginRepo(%q) = %q; want %q", in, got, want)
		}
	}
}
