// Package hld finds the agreed HLD over a story or epic and reads an HLD's grants, as
// bin/lib/board.sh's item_hld, hld_grants and one_hld do. It reads only through frontmatter.Reader
// and its iface.Store. cmd/swarm/reader_hld.go's _reader forms run ItemHLD and Grants for bash's
// item_hld, hld_grants, staged_draft and granted_merge; OneHLD has no caller yet.
//
// bash reads a value it cannot read as empty and goes on, with the read's error on stderr. ItemHLD
// and Grants do the same: they give the answer bash prints, and the read errors beside it.
package hld

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// The keys ItemHLD and Grants read.
const (
	epicKey   = "epic"
	parentKey = "parent"
	hldKey    = "hld"
	statusKey = "status"
	grantsKey = "grants"
)

const (
	// agreed is the one status of an HLD that ItemHLD gives.
	agreed = "agreed"
	// storiesSuffix ends the folder of a file item_hld reads as a story (`*/stories`).
	storiesSuffix = "/stories"
	// itemExt ends every board file's name.
	itemExt = ".md"
	// defaultEpics and defaultHLDs are the folders under the board item_hld reads by default.
	defaultEpics = "/epics"
	defaultHLDs  = "/hld"
	// hldDelimiter is the line that opens and closes front matter.
	hldDelimiter = "---"
	// hldSpace is awk's [:space:] for ASCII.
	hldSpace = " \t\n\v\f\r"
	// hldIFS is the IFS that read -a splits on by default.
	hldIFS = " \t\n"
	// hldComment starts the part of a line hld_grants' awk drops.
	hldComment = "#"
	// blockItem starts a line of a YAML block list, after its indent.
	blockItem = "-"
)

// The die messages of hld_grants, after `<file>:<line>: `.
const (
	errBlockList = "grants must be a one-line [..] list"
	errBadGrant  = "grants must be epics, stories, merge or release"
)

// grantValues is bin/lib/board.sh's GRANTS: the values an HLD's grants: may hold.
var grantValues = []string{"epics", "stories", "merge", "release"}

// The patterns item_hld checks: an epic slug it follows (one that is empty too), and an HLD name,
// which has no /.
var (
	epicSlugRE = regexp.MustCompile(`^[a-z0-9-]*$`)
	hldNameRE  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// DieError is the error hld_grants dies with. Its text is die's message without the `swarm: ` that
// die adds: `<file>:<line>: ` and what is wrong.
type DieError struct{ Msg string }

func (e *DieError) Error() string { return e.Msg }

// ItemHLD is `item_hld <item> [epics dir] [hld dir]`: the agreed HLD file over a story or epic, or "".
// An empty epicsDir is r.Board's epics folder, and an empty hldDir its hld folder, as bash reads an
// empty argument. A file whose folder ends /stories starts at its epic: in epicsDir. From there each
// epic with an hld: answers, and one without goes on to its parent: in epicsDir. The answer is
// <hldDir>/<name>.md when that is a file with status: agreed (get_fm's value, as it is), and "" for a
// draft or superseded HLD, a missing HLD file or epic, an hld: name with a / or another character
// outside [A-Za-z0-9._-], a slug outside [a-z0-9-], a story with no epic, or a loop in parent:. bash
// ends a loop at a path it has seen, as a substring of its list; the Go keeps the paths as a set.
// The error joins the reads that failed, each read as no value.
func ItemHLD(r frontmatter.Reader, item, epicsDir, hldDir string) (string, error) {
	if epicsDir == "" {
		epicsDir = r.Board + defaultEpics
	}
	if hldDir == "" {
		hldDir = r.Board + defaultHLDs
	}
	var errs []error
	list := func(file, key string) string {
		v, err := graph.FMList(r, file, key)
		errs = append(errs, err)
		return v
	}
	f, next := item, ""
	if strings.HasSuffix(hldFolder(f), storiesSuffix) {
		next = list(f, epicKey)
		f = epicsDir + "/" + next + itemExt
	}
	seen := map[string]bool{}
	for epicSlugRE.MatchString(next) && r.Store.IsFile(f) && !seen[f] {
		seen[f] = true
		if h := list(f, hldKey); h != "" {
			// Two statements: Go leaves open whether errs is read before agreedHLD adds to it.
			found := agreedHLD(r, hldDir, h, &errs)
			return found, errors.Join(errs...)
		}
		next = list(f, parentKey)
		f = epicsDir + "/" + next + itemExt
	}
	return "", errors.Join(errs...)
}

// agreedHLD is item_hld's answer for an epic whose hld: is name: <hldDir>/<name>.md when the name
// has no / and that file is there with status: agreed, else "". A failed read goes on errs.
func agreedHLD(r frontmatter.Reader, hldDir, name string, errs *[]error) string {
	if !hldNameRE.MatchString(name) {
		return ""
	}
	h := hldDir + "/" + name + itemExt
	if !r.Store.IsFile(h) {
		return ""
	}
	status, _, err := r.GetFM(h, statusKey)
	*errs = append(*errs, err)
	if strings.TrimRight(string(status), "\n") != agreed {
		return ""
	}
	return h
}

// hldFolder is ${f%/*}: f cut at its last /, or f itself when it has none.
func hldFolder(f string) string {
	if i := strings.LastIndexByte(f, '/'); i >= 0 {
		return f[:i]
	}
	return f
}

// Grants is `hld_grants <hld file>`: the grants in its front matter's grants: (get_fm's value, as a
// slug list), in their order. An absent line has none. It dies, as bash does, with a *DieError
// naming the file and the grants: line, for a grants: whose value has a [ and no ], one with no
// value whose next line (past blank and comment lines) starts a YAML block list, and a value outside
// epics, stories, merge and release; the grants before a bad value come back with it, as bash
// printed them. A file that cannot be read is no grants and no die, as in bash, and the read's
// error comes back.
func Grants(r frontmatter.Reader, file string) ([]string, error) {
	b, err := r.Store.ReadFile(file)
	if err != nil {
		return nil, err
	}
	n, block := grantsLine(b)
	if block {
		return nil, &DieError{Msg: file + ":" + strconv.Itoa(n) + ": " + errBlockList}
	}
	v, err := graph.FMList(r, file, grantsKey) // the grants: value, as get_fm and slug_list read it
	if err != nil {
		return nil, err
	}
	var out []string
	for _, g := range strings.FieldsFunc(v, func(c rune) bool { return strings.ContainsRune(hldIFS, c) }) {
		if !slices.Contains(grantValues, g) {
			return out, &DieError{Msg: file + ":" + strconv.Itoa(n) + ": " + errBadGrant}
		}
		out = append(out, g)
	}
	return out, nil
}

// GrantsData is Grants over b, an HLD's bytes read already, as the epic guard reads an HLD at a PR's
// base or head: its grants, in their order. Where Grants dies it gives the grants: line's number and
// an error that says what is wrong and names no file; the grants before a bad value come back with
// it, as Grants gives them. The value is get_fm's over b, as Grants reads it from the file: an HLD's
// path has no board state.
func GrantsData(b []byte) (grants []string, line int, err error) {
	n, block := grantsLine(b)
	if block {
		return nil, n, errors.New(errBlockList)
	}
	v, _, _ := frontmatter.Reader{}.GetFMText(b, grantsKey)
	list := graph.SlugList(strings.TrimRight(string(v), "\n"))
	for _, g := range strings.FieldsFunc(list, func(c rune) bool { return strings.ContainsRune(hldIFS, c) }) {
		if !slices.Contains(grantValues, g) {
			return grants, n, errors.New(errBadGrant)
		}
		grants = append(grants, g)
	}
	return grants, 0, nil
}

// grantsLine is hld_grants' two awk reads of b: n is the line number of the first line inside the
// front matter that starts grants:, or 0. block says it dies there: its value, cut at its first #,
// has a [ and no ], or has nothing but spaces and the next line that is not blank or a comment, before
// the front matter's closing ---, starts (after its indent) with a -. The front matter is the lines
// after the first line that is exactly ---, wherever it is, and before the second.
func grantsLine(b []byte) (n int, block bool) {
	delims, open := 0, false
	for i, l := range hldLines(b) {
		if l == hldDelimiter {
			if delims++; delims == 2 {
				return n, false
			}
		}
		switch {
		case open:
			t := strings.TrimLeft(l, hldSpace)
			if t == "" || strings.HasPrefix(t, hldComment) {
				continue
			}
			return n, strings.HasPrefix(t, blockItem)
		case delims == 1 && n == 0 && strings.HasPrefix(l, grantsKey+":"):
			n = i + 1
			v, _, _ := strings.Cut(l[len(grantsKey)+1:], hldComment)
			if strings.Contains(v, "[") && !strings.Contains(v, "]") {
				return n, true
			}
			if strings.TrimLeft(v, hldSpace) != "" {
				return n, false
			}
			open = true
		}
	}
	return n, false
}

// hldLines splits b as awk reads records: at each newline, with a last line that has none kept.
func hldLines(b []byte) []string {
	s := string(b)
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		if len(b) == 0 {
			return nil
		}
		return []string{""}
	}
	return strings.Split(s, "\n")
}

// OneHLD is one_hld over answers, ItemHLD's answers one for each item: the HLD they all name, or ""
// when there is no answer, one is empty (an item under no HLD), or two differ.
func OneHLD(answers []string) string {
	if len(answers) == 0 {
		return ""
	}
	for _, a := range answers {
		if a == "" || a != answers[0] {
			return ""
		}
	}
	return answers[0]
}
