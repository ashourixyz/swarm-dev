package next

// patch_kinds.go reads what each change since the tag is, for the patch rule (patch_verdict.go): a
// loop fix, a port of a group, another fix, or a change a patch only carries. PatchHold calls it.
//
// Each change is judged through its merged PR and story, as merge --release judges it
// (internal/release's JudgeChange), with the story file and its epic's file read at the change's
// base, never the board now. So the answer for a pair of commits never changes, and is cached under a
// rule of its own.

import (
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

const (
	// patchKindsRule is the cache rule the kinds are kept under, beside the patch gate's
	// release.NonFixRule, whose answers they must never be read as. A change to how a kind is read
	// bumps it.
	patchKindsRule = "kinds2"
	// patchKindsPrefix starts every error PatchKinds gives.
	patchKindsPrefix = "patch kinds: "
	// The board's folders, under BoardRel, and a board file's ending.
	patchKindsStories = "stories/"
	patchKindsEpics   = "epics"
	patchKindsExt     = ".md"
	// The front-matter keys and the one value they are read for.
	patchKindsFix   = "fix"
	patchKindsLoop  = "loop"
	patchKindsPort  = "port"
	patchKindsEpic  = "epic"
	patchKindsGroup = "group"
	patchKindsTrue  = "true"
	// patchKindsNoSlug is what Reads.FirstSlug gives for a value with no slug.
	patchKindsNoSlug = "-"
	// patchKindsNoCommit is a row's base or parent when the walk found none.
	patchKindsNoCommit = "-"
	// patchKindsComment starts a front-matter comment, and patchKindsSpace is what is trimmed off a
	// value's end, as the patch gate trims fix: and port:.
	patchKindsComment = "#"
	patchKindsSpace   = " \t\n\v\f\r"
	// patchKindsShort is how many characters of a SHA an error shows.
	patchKindsShort = 7
	// The cached answer: one line per change, oldest first.
	patchKindsLoopLine    = "loop"
	patchKindsOtherLine   = "other"
	patchKindsCarriedLine = "carried"
	patchKindsPortLine    = "port "
	patchKindsLineSep     = "\n"
)

var (
	// patchKindsFixMain is a fix-main build's head, as the patch gate matches it
	// (internal/release/nonfix_rules.go's nonfixRulesFixMain).
	patchKindsFixMain = regexp.MustCompile(`^story/fix-main-[0-9a-f]{7}$`)
	// patchKindsStory is a story branch's head, with its slug (nonfixRulesStory there).
	patchKindsStory = regexp.MustCompile(`^story/([a-z0-9-]+)$`)
	// patchKindsSlug is an epic's slug, safe to put in a path.
	patchKindsSlug = regexp.MustCompile(`^[a-z0-9-]+$`)
	// patchKindsWhole is a group: value: a whole number from 1 up.
	patchKindsWhole = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// PatchKindsRead is what PatchKinds read. Changes is one kind per change since the tag, oldest first.
// Open is the port groups the board's epics carry, in the order the board lists them.
type PatchKindsRead struct {
	Changes []PatchChange
	Open    []PatchGroup
}

// PatchKinds is the kinds of the changes from tag's commit (tag.Commit, origin's) to origin/<base>,
// and the board's open port groups, for PatchDecide. The caller asks only once ReleaseFixes has said
// every change is a fix. For each row of ChangeRows:
//   - a head of story/fix-main-<sha7> is carried, checked first as the patch gate checks it;
//   - a story/<slug> head with no base (no listed PR's commit before it) is carried: the patch gate
//     passes it only as a tests-only change;
//   - else a story/<slug> head has its story file read at the row's base: loop: true beside fix: true is a
//     loop fix, and fix: true alone another fix; port: true with no fix: is a port of the group: its
//     epic: carries, the epic's file read at the same base, and carried when that file has no group:; a
//     story with neither, or no file there (a tests-only change), is carried;
//   - any other head is another fix when it is a bot's bump of what ships (release's BumpShips), else
//     carried.
//
// The kinds come from the cache (Reads.NonFixGet) under patchKindsRule, the repo, BoardRel and both
// commits' SHAs when it holds them. Else ChangeRows makes its one gh pr list. A walk where every read answered and every story
// base is its change's first parent is cached (Reads.NonFixPut), as the patch gate caches its own.
//
// The error names the read that failed: the board, the origin's name, the walk (ChangeRows' error), a
// change no merged PR has, a story or epic file or a bot's diff git cannot read, or a group: value that
// is no whole number from 1 up.
func PatchKinds(d release.Deps, tag release.OriginTag, base string) (PatchKindsRead, error) {
	open, err := patchKindsOpen(d)
	if err != nil {
		return PatchKindsRead{}, err
	}
	changes, err := patchKindsChanges(d, tag.Commit, releaseOrigin+base)
	if err != nil {
		return PatchKindsRead{}, err
	}
	return PatchKindsRead{Changes: changes, Open: open}, nil
}

// patchKindsOpen is the port groups the board's epics carry: each group in the order its first epic
// comes, with its epics' slugs in board order.
func patchKindsOpen(d release.Deps) ([]PatchGroup, error) {
	files, err := d.Reads.Files(patchKindsEpics)
	if err != nil {
		return nil, patchKindsFail("the board's epics cannot be read: " + err.Error())
	}
	var open []PatchGroup
	for _, f := range files {
		v, err := d.Reads.FM(f, patchKindsGroup)
		if err != nil {
			return nil, patchKindsFail(f + "'s group: cannot be read: " + err.Error())
		}
		v = patchKindsValue(v)
		if v == "" {
			continue
		}
		g, ok := patchKindsGroupOf(v)
		if !ok {
			return nil, patchKindsFail(f + " has group: " + strconv.Quote(v) + ", not a whole number from 1 up")
		}
		open = patchKindsAdd(open, g, strings.TrimSuffix(filepath.Base(f), patchKindsExt))
	}
	return open, nil
}

// patchKindsAdd is open with slug added to group g's epics, g added at the end when it is new.
func patchKindsAdd(open []PatchGroup, g int, slug string) []PatchGroup {
	for i := range open {
		if open[i].Group == g {
			open[i].Epics = append(open[i].Epics, slug)
			return open
		}
	}
	return append(open, PatchGroup{Group: g, Epics: []string{slug}})
}

// patchKindsChanges is one kind per change in from..ref, from the cache when it holds them, else from
// ChangeRows and each change's story and epic at its base.
func patchKindsChanges(d release.Deps, from, ref string) ([]PatchChange, error) {
	repo := ""
	if d.BoardInRepo {
		own, err := d.OriginNWO()
		if err != nil {
			return nil, patchKindsFail(err.Error())
		}
		repo = own
	}
	key, keyed := patchKindsKey(d, repo, from, ref)
	if keyed {
		if answer, ok := d.Reads.NonFixGet(key); ok {
			if changes, ok := patchKindsParse(answer); ok {
				return changes, nil
			}
		}
	}
	// A keyed walk runs over the key's SHAs, so a fetch that moves origin/<base> meanwhile cannot put
	// another range's kinds under this key.
	if keyed {
		from, ref = key.From, key.To
	}
	rows, err := d.ChangeRows(repo, from, ref)
	if err != nil {
		return nil, patchKindsFail(err.Error())
	}
	keep := true
	changes := make([]PatchChange, 0, len(rows))
	for _, r := range rows {
		c, k, err := patchKindsJudge(d, r)
		if err != nil {
			return nil, err
		}
		keep = keep && k
		changes = append(changes, c)
	}
	if keyed && keep && len(rows) > 0 {
		d.Reads.NonFixPut(key, patchKindsFormat(changes))
	}
	return changes, nil
}

// patchKindsKey is the cache key for from..ref: keyed is false on a board outside the repo, and when
// git cannot read either as a commit, so ChangeRows gives the error.
func patchKindsKey(d release.Deps, repo, from, ref string) (release.NonFixKey, bool) {
	if !d.BoardInRepo || repo == "" {
		return release.NonFixKey{}, false
	}
	fromSHA, ok := patchKindsCommit(d, from)
	if !ok {
		return release.NonFixKey{}, false
	}
	toSHA, ok := patchKindsCommit(d, ref)
	if !ok {
		return release.NonFixKey{}, false
	}
	return release.NonFixKey{Rule: patchKindsRule, Repo: repo, Board: d.BoardRel, From: fromSHA, To: toSHA}, true
}

// patchKindsCommit is the full SHA of the commit q names, false for a q that starts with - and for one
// git cannot read.
func patchKindsCommit(d release.Deps, q string) (string, bool) {
	if strings.HasPrefix(q, "-") {
		return "", false
	}
	r, answered := d.Git("rev-parse", "-q", "--verify", q+"^{commit}")
	if !answered || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// patchKindsJudge is one change's kind. keep is false when the answer must not be cached: the story
// was read at a base that is not the change's first parent, or there was no base, either of which
// rests on gh's list being whole.
func patchKindsJudge(d release.Deps, r release.NonFixRow) (PatchChange, bool, error) {
	other, carried := PatchChange{Kind: PatchOtherFix}, PatchChange{Kind: PatchCarried}
	if r.Number == "" {
		return carried, false, patchKindsFail(patchKindsCut(r.Change) + ": no merged PR has this commit")
	}
	if patchKindsFixMain.MatchString(r.Head) {
		return carried, true, nil
	}
	what := patchKindsCut(r.Change) + " #" + r.Number + " " + r.Head + ": "
	m := patchKindsStory.FindStringSubmatch(r.Head)
	if m == nil {
		ships, known := d.BumpShips(r)
		if !known {
			return carried, false, patchKindsFail(what + "git cannot list the files it changes")
		}
		if ships {
			return other, true, nil
		}
		return carried, true, nil
	}
	// With no listed PR's commit before it, the patch gate passed it only as a tests-only change, which
	// it checks before it needs a base: carried, not cached, as the gate caches no such answer.
	if r.Base == patchKindsNoCommit {
		return carried, false, nil
	}
	keep := r.Parent == r.Base
	txt, found, err := patchKindsShow(d, r.Base, d.BoardRel+patchKindsStories+m[1]+patchKindsExt, what)
	if err != nil || !found {
		return carried, keep, err
	}
	fix := patchKindsValue(d.Reads.FMText(txt, patchKindsFix))
	if fix == patchKindsTrue {
		if patchKindsValue(d.Reads.FMText(txt, patchKindsLoop)) == patchKindsTrue {
			return PatchChange{Kind: PatchLoopFix}, keep, nil
		}
		return other, keep, nil
	}
	if fix != "" || patchKindsValue(d.Reads.FMText(txt, patchKindsPort)) != patchKindsTrue {
		return carried, keep, nil
	}
	c, err := patchKindsPortOf(d, r.Base, txt, what)
	return c, keep, err
}

// patchKindsPortOf is the kind of a port: true story with text txt: a port of the group its epic's
// file carries at base, else carried.
func patchKindsPortOf(d release.Deps, base, txt, what string) (PatchChange, error) {
	carried := PatchChange{Kind: PatchCarried}
	epic, err := d.Reads.FirstSlug(d.Reads.FMText(txt, patchKindsEpic))
	if err != nil {
		return carried, patchKindsFail(what + "its story's epic: cannot be read: " + err.Error())
	}
	if epic == patchKindsNoSlug {
		return carried, nil
	}
	if !patchKindsSlug.MatchString(epic) {
		return carried, patchKindsFail(what + "its story's epic: " + strconv.Quote(epic) + " is no slug")
	}
	p := d.BoardRel + patchKindsEpics + "/" + epic + patchKindsExt
	etxt, found, err := patchKindsShow(d, base, p, what)
	if err != nil || !found {
		return carried, err
	}
	v := patchKindsValue(d.Reads.FMText(etxt, patchKindsGroup))
	if v == "" {
		return carried, nil
	}
	g, ok := patchKindsGroupOf(v)
	if !ok {
		return carried, patchKindsFail(what + p + " had group: " + strconv.Quote(v) + " at " + patchKindsCut(base) + ", not a whole number from 1 up")
	}
	return PatchChange{Kind: PatchPort, Group: g}, nil
}

// patchKindsShow is file p at commit base, as git show gives it with its NUL bytes and trailing
// newlines off. found is false when git lists base's tree and p is not in it. The error is a show git
// did not answer, or one that failed where the tree cannot be listed or holds p, such as a blob a
// partial clone never fetched.
func patchKindsShow(d release.Deps, base, p, what string) (txt string, found bool, err error) {
	unread := patchKindsFail(what + "git cannot read " + p + " at " + patchKindsCut(base))
	r, answered := d.Git("show", base+":"+p)
	if !answered {
		return "", false, unread
	}
	if r.Code == 0 {
		return strings.TrimRight(strings.ReplaceAll(r.Stdout, "\x00", ""), "\n"), true, nil
	}
	r, answered = d.Git("ls-tree", "--full-tree", "--name-only", base, "--", p)
	if !answered || r.Code != 0 || r.Stdout != "" {
		return "", false, unread
	}
	return "", false, nil
}

// patchKindsGroupOf is a group: value as a number, false when it is no whole number from 1 up.
func patchKindsGroupOf(v string) (int, bool) {
	if !patchKindsWhole.MatchString(v) {
		return 0, false
	}
	g, err := strconv.Atoi(v)
	return g, err == nil
}

// patchKindsValue is a front-matter value as the patch gate trims fix: and port:: cut at its first #,
// then its trailing blanks off.
func patchKindsValue(v string) string {
	v, _, _ = strings.Cut(v, patchKindsComment)
	return strings.TrimRight(v, patchKindsSpace)
}

// patchKindsFormat is the cached answer for changes: a line for each, loop, other, carried or port <n>.
func patchKindsFormat(changes []PatchChange) string {
	lines := make([]string, 0, len(changes))
	for _, c := range changes {
		switch c.Kind {
		case PatchLoopFix:
			lines = append(lines, patchKindsLoopLine)
		case PatchPort:
			lines = append(lines, patchKindsPortLine+strconv.Itoa(c.Group))
		case PatchOtherFix:
			lines = append(lines, patchKindsOtherLine)
		default:
			lines = append(lines, patchKindsCarriedLine)
		}
	}
	return strings.Join(lines, patchKindsLineSep)
}

// patchKindsParse reads a cached answer back, false when a line is none patchKindsFormat writes, so
// the kinds are read again.
func patchKindsParse(answer string) ([]PatchChange, bool) {
	if answer == "" {
		return nil, false
	}
	var changes []PatchChange
	for _, line := range strings.Split(answer, patchKindsLineSep) {
		switch {
		case line == patchKindsLoopLine:
			changes = append(changes, PatchChange{Kind: PatchLoopFix})
		case line == patchKindsOtherLine:
			changes = append(changes, PatchChange{Kind: PatchOtherFix})
		case line == patchKindsCarriedLine:
			changes = append(changes, PatchChange{Kind: PatchCarried})
		case strings.HasPrefix(line, patchKindsPortLine):
			g, ok := patchKindsGroupOf(strings.TrimPrefix(line, patchKindsPortLine))
			if !ok {
				return nil, false
			}
			changes = append(changes, PatchChange{Kind: PatchPort, Group: g})
		default:
			return nil, false
		}
	}
	return changes, true
}

// patchKindsFail is the error for why.
func patchKindsFail(why string) error {
	return errors.New(patchKindsPrefix + why)
}

// patchKindsCut is a SHA's first seven characters.
func patchKindsCut(sha string) string {
	if len(sha) <= patchKindsShort {
		return sha
	}
	return sha[:patchKindsShort]
}
