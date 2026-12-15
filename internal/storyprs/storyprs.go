// Package storyprs finds the board's stories whose prs: lists a PR, as bin/lib/board.sh's pr_stories
// and stories_prs did before the port. Rows is stories_prs, Match is pr_stories' awk over those rows,
// and Stories is pr_stories: Rows, then Rows again once when a story went between the board's list
// and its read, then Match. It reads through frontmatter.Reader's store at each call, with no report
// snapshot, and writes nothing. A URL under a moved repo's old name matches one under its new name
// when the Repo the caller gives says the two are one repo.
package storyprs

import (
	"bytes"
	"errors"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	storiesDir = "/stories"  // the stories folder under the board, as `board stories` names it
	itemSuffix = ".md"       // a story file's suffix, which its slug drops
	readme     = "README.md" // the one .md file in the folder that is no story
	prsKey     = "prs"       // the key Rows reads
	// pullPath is the part of a PR URL before its number. canon drops the zeros after its first
	// place where a zero follows it.
	pullPath = "/pull/"
	// dropped holds the bytes canon removes: a YAML list's brackets, commas and quotes.
	dropped = "[],\"'"
	// github is the start of a PR URL whose owner/repo Repo may name as another, in canon's spelling.
	github = "https://github.com/"
)

// Repo gives the owner/repo, lower case, that ownerRepo (lower case, as canon spells it) is: origin's
// when GitHub says the two are one repo, as it does for a moved repo's old name, else ownerRepo. Match
// asks it at most once for each owner/repo, and only for a URL that differs from the one it looks
// for in its owner/repo alone. A nil Repo compares owners as spelled.
type Repo func(ownerRepo string) string

// Rows is stories_prs: one "<slug> <prs: value>" row for each story file on the board, in the
// board's order. A story's value is frontmatter's GetFMOrGone (its state file over its front matter),
// with its NUL bytes and trailing newlines dropped, as bash's $( ) dropped them. It stops at the
// first story it cannot read, giving the rows before it and GetFMOrGone's error: frontmatter.ErrGone
// for one that is gone.
func Rows(r frontmatter.Reader) ([]string, error) {
	files, err := stories(r)
	if err != nil {
		return nil, err
	}
	var rows []string
	for _, f := range files {
		prs, _, err := r.GetFMOrGone(f, prsKey)
		if err != nil {
			return rows, err
		}
		name := f[strings.LastIndexByte(f, '/')+1:]
		value := strings.TrimRight(string(bytes.ReplaceAll(prs, []byte{0}, nil)), "\n")
		rows = append(rows, strings.TrimSuffix(name, itemSuffix)+" "+value)
	}
	return rows, nil
}

// Match is pr_stories' awk over rows: each row's first word, once, when a word after it, split at
// commas, has a part that is url in canon's spelling. Words are split at runs of spaces and tabs, as
// awk's default field split does, so a slug with a space in it gives only its first word. url is taken
// as given: awk's -v read a backslash in it as an escape, and no GitHub PR URL holds one. A part
// whose canon differs from url's only in its owner/repo matches too when repo names both as one.
func Match(rows []string, url string, repo Repo) []string {
	want := matcher{url: canon(url), repo: repo, seen: map[string]string{}}
	want.name, want.rest, _ = split(want.url)
	var slugs []string
	for _, row := range rows {
		words := strings.FieldsFunc(row, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(words) < 2 {
			continue
		}
		for _, w := range words[1:] {
			if want.listed(w) {
				slugs = append(slugs, words[0])
				break
			}
		}
	}
	return slugs
}

// Stories is pr_stories: the slugs Match finds for url over Rows. When a story is gone between the
// board's list and its read (a merge deleted it), it lists the board again, once, and fails when that
// read fails too, a story gone again included. Any other failure fails at once, with no second list.
func Stories(r frontmatter.Reader, url string, repo Repo) ([]string, error) {
	rows, err := Rows(r)
	if errors.Is(err, frontmatter.ErrGone) {
		rows, err = Rows(r)
	}
	if err != nil {
		return nil, err
	}
	return Match(rows, url, repo), nil
}

// matcher is Match's URL in canon's spelling, its owner/repo and the rest after it (both "" for a URL
// split does not take), and the Repo with its answers so far.
type matcher struct {
	url, name, rest string
	repo            Repo
	seen            map[string]string
}

// listed reports whether word, split at each comma, has a part whose canon is m's URL, or differs from
// it only in an owner/repo that m's Repo names as the same. An empty part counts too, as awk's split
// gives one.
func (m matcher) listed(word string) bool {
	for _, part := range strings.Split(word, ",") {
		c := canon(part)
		if c == m.url {
			return true
		}
		if m.repo == nil || m.name == "" {
			continue
		}
		if name, rest, ok := split(c); ok && rest == m.rest && m.is(name) == m.is(m.name) {
			return true
		}
	}
	return false
}

// is is m's Repo's answer for name, asked once.
func (m matcher) is(name string) string {
	if got, ok := m.seen[name]; ok {
		return got
	}
	got := m.repo(name)
	m.seen[name] = got
	return got
}

// split is a canon URL's owner/repo and what follows it, from github on, or false when it does not
// start with github or its owner or repo is empty or holds a byte GitHub's names do not: no letter,
// digit, '-', '_' or '.'. That keeps the owner/repo Repo is asked about a plain name.
func split(c string) (string, string, bool) {
	tail, ok := strings.CutPrefix(c, github)
	if !ok {
		return "", "", false
	}
	owner, after, _ := strings.Cut(tail, "/")
	name, rest, ok := strings.Cut(after, "/")
	if !ok || !plain(owner) || !plain(name) {
		return "", "", false
	}
	return owner + "/" + name, "/" + rest, true
}

// plain reports whether s is a non-empty run of lower-case letters, digits, '-', '_' and '.'.
func plain(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return s != ""
}

// OriginRepo is the owner/repo, lower case, of a git origin URL, as merge.sh's pr_fetch reads it: its
// last two parts, less a trailing '/' and ".git", from https://host/o/r(.git), git@host:o/r(.git) or a
// path. It gives "" when either part is not plain.
func OriginRepo(origin string) string {
	u := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(origin), "/"), ".git")
	at := strings.LastIndexByte(u, '/')
	if at < 0 {
		return ""
	}
	name, u := strings.ToLower(u[at+1:]), u[:at]
	owner := strings.ToLower(u[strings.LastIndexAny(u, "/:")+1:])
	if !plain(owner) || !plain(name) {
		return ""
	}
	return owner + "/" + name
}

// canon is pr_stories' canon(u), in its order: tolower(u) over the letters A to Z (awk lowers other
// letters by platform and locale, and a GitHub URL holds none), then every byte of dropped removed,
// then sub(/\/pull\/0+/, "/pull/"): the zeros after the first "/pull/" that a zero follows are dropped.
// Only that first place is changed, and a /pull/ whose number does not start with a zero is left as
// it is, even before it.
func canon(u string) string {
	b := make([]byte, 0, len(u))
	for i := 0; i < len(u); i++ {
		switch c := u[i]; {
		case c >= 'A' && c <= 'Z':
			b = append(b, c+('a'-'A'))
		case strings.IndexByte(dropped, c) < 0:
			b = append(b, c)
		}
	}
	s := string(b)
	at := strings.Index(s, pullPath+"0")
	if at < 0 {
		return s
	}
	num := at + len(pullPath)
	return s[:num] + strings.TrimLeft(s[num:], "0")
}

// stories is `board stories` as stories_prs read it: each path in the board's stories folder that
// *.md matches, sorted, a dot name never, that is there with its symlinks followed, the README aside.
// bash read that list a line at a time, so a name with a newline in it is read as the paths on either
// side of it.
func stories(r frontmatter.Reader) ([]string, error) {
	paths, err := r.Store.Glob(r.Board+storiesDir, "*"+itemSuffix)
	if err != nil {
		return nil, err
	}
	var listed []string
	for _, p := range paths {
		if p[strings.LastIndexByte(p, '/')+1:] == readme {
			continue
		}
		if _, err := r.Store.Stat(p); err != nil {
			continue
		}
		listed = append(listed, p)
	}
	if len(listed) == 0 {
		return nil, nil
	}
	return strings.Split(strings.Join(listed, "\n"), "\n"), nil
}
