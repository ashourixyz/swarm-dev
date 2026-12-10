// Package storyprs finds the board's stories whose prs: lists a PR, as bin/lib/board.sh's pr_stories
// and stories_prs did before the port. Rows is stories_prs, Match is pr_stories' awk over those rows,
// and Stories is pr_stories: Rows, then Rows again once when a story went between the board's list
// and its read, then Match. It reads through frontmatter.Reader's store at each call, with no report
// snapshot, and writes nothing.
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
)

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
// as given: awk's -v read a backslash in it as an escape, and no GitHub PR URL holds one.
func Match(rows []string, url string) []string {
	want := canon(url)
	var slugs []string
	for _, row := range rows {
		words := strings.FieldsFunc(row, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(words) < 2 {
			continue
		}
		for _, w := range words[1:] {
			if listed(w, want) {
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
func Stories(r frontmatter.Reader, url string) ([]string, error) {
	rows, err := Rows(r)
	if errors.Is(err, frontmatter.ErrGone) {
		rows, err = Rows(r)
	}
	if err != nil {
		return nil, err
	}
	return Match(rows, url), nil
}

// listed reports whether word, split at each comma, has a part whose canon is want. An empty part
// counts too, as awk's split gives one.
func listed(word, want string) bool {
	for _, part := range strings.Split(word, ",") {
		if canon(part) == want {
			return true
		}
	}
	return false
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
