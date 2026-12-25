package release

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// nonfixWaitDefault is SWARM_NON_FIX_WAIT's default: how long, in seconds, the gates' gh calls may
// take outside a report when NonFixWait is unset or is not a whole number of seconds from 1 up. It is
// the report's own default, and with NonFixEnd set the origin read and the gate's gh pr list share
// it, so swarm.sh _step's two calls end inside the lead's Stop hook's 45 s.
const nonfixWaitDefault = 30

// nonfixLimit is the most merged PRs the one gh pr list reads: a change whose PR is past that prints
// as having none.
const nonfixLimit = "1000"

// nonfixDayBack is how far before <from>'s commit date the gh search starts: the day before, so a PR
// merged that day in any time zone is listed.
const nonfixDayBack = 24 * time.Hour

// nonfixDayFormat is the search's day, as perl's strftime("%Y-%m-%d") gives it.
const nonfixDayFormat = "2006-01-02"

// nonfixFloor is within's floor on a report's deadline: under a millisecond before it, gh never runs
// and the call reads as cut at once.
const nonfixFloor = time.Millisecond

// within's exit for a call it cut, and the signal that gives the same exit. bash reads gh's own exit
// 142, or a gh killed by SIGALRM, as a cut call too, since within cannot tell them apart.
const (
	nonfixCutExit   = 142
	nonfixCutSignal = 14
)

// nonfixMaxWait is the longest wait a Go duration holds, for a NonFixWait too long to hold.
const nonfixMaxWait = math.MaxInt64 / int64(time.Second)

// nonfixNegZero is the one int literal Python prints otherwise than it is written.
const nonfixNegZero = "-0"

// nonfixPrefix starts every why the walk gives, as non_fix_change starts its stderr lines.
const nonfixPrefix = "non_fix_change: "

var (
	// nonfixWait is a valid NonFixWait: a whole number of seconds from 1 up.
	nonfixWait = regexp.MustCompile(`^[1-9][0-9]*$`)
	// nonfixRepo is an <owner>/<repo>.
	nonfixRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	// nonfixDigits is a commit date as git's %ct gives it.
	nonfixDigits = regexp.MustCompile(`^[0-9]+$`)
	// nonfixOid is a merge commit's SHA as gh lists it: SHA-1 or SHA-256, lower-case hex.
	nonfixOid = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	// nonfixInt is a JSON number Python's json reads as an int: no fraction and no exponent.
	nonfixInt = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)$`)
	// nonfixRevertLine is a line of a commit's message that names what it reverts: git revert's
	// `This reverts commit <sha>` (its full SHA, 1), or GitHub's revert PR body `Reverts <owner/repo>#<n>`
	// (the repo, 2, and the PR's number, 3).
	nonfixRevertLine = regexp.MustCompile(`(?m)^(?:This reverts commit ([0-9a-f]{64}|[0-9a-f]{40})\b|Reverts ([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)#([1-9][0-9]*)\b)`)
)

// nonfixIndexLine starts a patch's index line, which names the blobs on its two sides.
const nonfixIndexLine = "index "

// nonfixPR is one merged PR as the gate reads it from gh's list: its number, head and author login,
// "-" for an author gh names none for.
type nonfixPR struct {
	number, head, author string
}

// NonFixChange is non_fix_change <repo> <from> <ref>, the one definition of a fix for next and merge
// --release: each change in from..ref that no fix made, one line each, oldest first, and none when
// every change is a fix. A change is a commit on the first-parent line that touches a file outside
// the board (Excludes); JudgeChange judges each one but the two of each revert pair
// (nonfixRevertPairs), in the own repo with the range's Patch-touches trailers (nonfixAccepts). Its PR
// comes from one gh pr list of the PRs merged from the day before from's commit date (UTC), through
// Host under a context made here that ends at the report's deadline (ReportEnd), else after
// NonFixWait seconds (30 when it is not a whole number from 1 up), or what is left of them when
// NonFixEnd shares them with an earlier gh call. A deadline under a millisecond away cuts the call at
// once, and gh never starts.
//
// The error, its text the line bash prints on stderr, is for a board outside the repo, a repo that is
// no <owner>/<repo>, a from or ref git cannot read as a commit (or that starts with -), a commit list
// or date git cannot give, and a gh call that was cut, failed or gave no list. A caller counts it as a
// non-fix change.
//
// The answer comes from the cache (Reads.NonFixGet) under NonFixRule, the repo, BoardRel and both
// SHAs when it holds one. Else it goes there (Reads.NonFixPut) only when git and gh both answered and
// every change's judge and the revert pairs' reads kept it: no line says no merged PR, no read passed a
// commit no PR lists, no change sits at a shallow clone's edge, and no revert pair's git read failed. A range with no change answers nothing and is not cached, as
// bash returns before its put.
func (d Deps) NonFixChange(repo, from, ref string) ([]string, error) {
	lines, _, err := d.nonfixGate(repo, from, ref)
	return lines, err
}

// nonfixGate is NonFixChange with used beside its lines: an `accepted:` line for each revert pair it
// judged neither of (nonfixRevertPairs), then JudgeChange's `accepted:` line for each Patch-touches
// trailer a change needed, oldest change first. An answer from the cache names none, so a caller that
// prints them reads past it (checkFresh).
func (d Deps) nonfixGate(repo, from, ref string) (lines, used []string, err error) {
	shas, err := d.nonfixShas(repo, from, ref)
	if err != nil {
		return nil, nil, err
	}
	key := NonFixKey{Rule: NonFixRule, Repo: repo, Board: d.BoardRel, From: shas[0], To: shas[1]}
	if answer, ok := d.Reads.NonFixGet(key); ok {
		return nonfixLines(strings.TrimRight(answer, "\n")), nil, nil
	}
	rows, prs, err := d.nonfixRows(repo, shas[0], shas[1])
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	// Only the own repo has the touches rule a Patch-touches trailer answers; a pair needs two rows.
	own := d.Own(repo)
	var log []string
	logged := false
	if own || len(rows) > 1 {
		log, logged = d.nonfixLog(shas[0], shas[1])
	}
	var accepts PatchTouches
	if own {
		if !logged {
			return nil, nil, nonfixFail("git cannot read the commit messages in " + nonfixRulesCut(shas[0]) + ".." + nonfixRulesCut(shas[1]))
		}
		accepts = nonfixAccepts(log, prs)
	}
	paired, used, keep := d.nonfixRevertPairs(repo, log, logged, prs, rows)
	lines = []string{}
	for i, r := range rows {
		if paired[i] {
			continue
		}
		line, u, k := d.JudgeChange(own, shas[0], r, accepts)
		keep, used = keep && k, append(used, u...)
		if line != "" {
			lines = append(lines, line)
		}
	}
	if keep {
		d.Reads.NonFixPut(key, strings.Join(lines, "\n"))
	}
	return lines, used, nil
}

// nonfixLog is from..to's first-parent commits, newest first, each its full SHA, a newline and its
// message, from one git log. ok is false when git cannot give them.
func (d Deps) nonfixLog(from, to string) (log []string, ok bool) {
	res, answered := d.Git("log", "-z", "--first-parent", "--no-show-signature", "--format=%H%n%B", from+".."+to)
	if !answered || res.Code != 0 {
		return nil, false
	}
	return strings.Split(res.Stdout, "\x00"), true
}

// nonfixAccepts is the Patch-touches trailers on the range's commits, log as nonfixLog gives them and
// prs being the range's merged PRs by commit. A trailer counts only on a commit whose PR came from a
// board/ branch; one on any other PR's commit is left out, and one on a commit prs lacks is kept with no
// commit. A trailer on two commits names the older.
func nonfixAccepts(log []string, prs map[string]nonfixPR) PatchTouches {
	accepts := PatchTouches{}
	for _, c := range log {
		sha, msg, _ := strings.Cut(c, "\n")
		pr, listed := prs[sha]
		if listed && !strings.HasPrefix(pr.head, nonfixRulesBoard) {
			continue
		}
		for _, m := range nonfixRulesTrailer.FindAllStringSubmatch(msg, -1) {
			k := PatchTouch{Number: m[1], Path: m[2]}
			if listed {
				accepts[k] = sha
			} else if _, ok := accepts[k]; !ok {
				accepts[k] = ""
			}
		}
	}
	return accepts
}

// nonfixRevertPairs is which of rows a later row of the range takes back out, and is taken back out by:
// the gate judges neither of a pair. A later change pairs with an earlier one when its message names it
// (nonfixRevertNames), the change it names is an earlier row of the walk, and their diffs outside the
// board are each other's reverse (nonfixReverses). Each row is in one pair at most, so a revert of a
// revert finds the first revert taken and pairs with nothing. log is the range's messages as nonfixLog
// gives them, logged false when git could not, and prs the merged PRs by commit. used is an `accepted:`
// line for each pair, in the order of the later rows. keep is false when a git read failed: what it
// would have paired is judged, and the answer must not be cached.
func (d Deps) nonfixRevertPairs(repo string, log []string, logged bool, prs map[string]nonfixPR, rows []NonFixRow) (paired []bool, used []string, keep bool) {
	paired = make([]bool, len(rows))
	if len(rows) < 2 {
		return paired, nil, true
	}
	if !logged {
		return paired, nil, false
	}
	msgs, at := map[string]string{}, map[string]int{}
	for _, c := range log {
		sha, msg, _ := strings.Cut(c, "\n")
		msgs[sha] = msg
	}
	for i, r := range rows {
		at[r.Change] = i
	}
	keep = true
	for j, later := range rows {
		if !nonfixRevertable(later) {
			continue
		}
		for _, sha := range nonfixRevertNames(repo, msgs[later.Change], prs) {
			// The range check: only an earlier row of this walk pairs.
			i, in := at[sha]
			if !in || i >= j || paired[i] || !nonfixRevertable(rows[i]) {
				continue
			}
			same, ok := d.nonfixReverses(sha, later)
			keep = keep && ok
			if same {
				paired[i], paired[j] = true, true
				used = append(used, "accepted: "+nonfixRulesCut(sha)+" #"+rows[i].Number+" reverted by "+
					nonfixRulesCut(later.Change)+" #"+later.Number)
				break
			}
		}
	}
	return paired, used, keep
}

// nonfixRevertable is whether r can be in a revert pair: it has a merged PR, for the accepted: line, and
// a first parent to diff against.
func nonfixRevertable(r NonFixRow) bool {
	return r.Number != "" && r.Parent != "-"
}

// nonfixRevertNames is the commits msg says it reverts, in the order msg names them: the full SHA a
// `This reverts commit <sha>` line names, as git revert writes it, and the merge commit prs gives for the
// PR a `Reverts <owner>/<repo>#<n>` line names for repo, as GitHub's revert PR writes it. A PR prs does
// not list names nothing.
func nonfixRevertNames(repo, msg string, prs map[string]nonfixPR) []string {
	var names []string
	for _, m := range nonfixRevertLine.FindAllStringSubmatch(msg, -1) {
		if m[1] != "" {
			names = append(names, m[1])
			continue
		}
		if !strings.EqualFold(m[2], repo) {
			continue
		}
		for oid, pr := range prs {
			if pr.number == m[3] {
				names = append(names, oid)
			}
		}
	}
	return names
}

// nonfixReverses is whether later's diff from its first parent, past the board's excludes, is exactly
// the diff of earlier, a commit, from its first parent, reversed. Each patch's index lines are left
// out, as they name the whole files' blobs, which another change to the same file between the two
// moves. ok is false when git cannot give either diff.
func (d Deps) nonfixReverses(earlier string, later NonFixRow) (same, ok bool) {
	back, ok := d.nonfixPatch(earlier, earlier+"^1")
	if !ok {
		return false, false
	}
	forth, ok := d.nonfixPatch(later.Parent, later.Change)
	if !ok {
		return false, false
	}
	return back != "" && back == forth, true
}

// nonfixPatch is git's binary patch from a to b, past the board's excludes, with no rename read and
// without its index lines.
func (d Deps) nonfixPatch(a, b string) (string, bool) {
	args := append([]string{"diff-tree", "-r", "-p", "--binary", "--no-renames", a, b, "--", "."}, d.Excludes...)
	res, answered := d.Git(args...)
	if !answered || res.Code != 0 {
		return "", false
	}
	lines := strings.SplitAfter(res.Stdout, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, nonfixIndexLine) }), ""), true
}

// ChangeRows is the rows NonFixChange judges for repo over from..ref: one per change, oldest first,
// each with its base, its first parent and its merged PR's number, head and author, as the walk joins
// them. A caller reads each change through its merged PR and head as merge --release does, and gives
// JudgeChange each row, with from's full SHA, for NonFixChange's lines where no Patch-touches trailer
// counts: it reads none.
//
// It makes NonFixChange's checks first and fails with its error text: a board outside the repo, a
// repo that is no <owner>/<repo>, a from or ref git cannot read as a commit, a commit list or date git
// cannot give, and a gh call that was cut, failed or gave no list. A range with no change gives no
// row, no error and no gh call. It reads and keeps no cache: each call that finds a change makes the
// one gh pr list, so a caller that asks twice keeps the answer itself.
func (d Deps) ChangeRows(repo, from, ref string) ([]NonFixRow, error) {
	shas, err := d.nonfixShas(repo, from, ref)
	if err != nil {
		return nil, err
	}
	rows, _, err := d.nonfixRows(repo, shas[0], shas[1])
	return rows, err
}

// nonfixShas is the checks NonFixChange and ChangeRows make before the walk, in bash's order: the
// board in the repo, repo as <owner>/<repo>, then from and ref each read as a commit. It gives both
// commits' full SHAs, from's first, or the error for the first check that fails.
func (d Deps) nonfixShas(repo, from, ref string) ([2]string, error) {
	var shas [2]string
	if !d.BoardInRepo {
		return shas, nonfixFail("the board is outside the repo, so git holds no story history to read")
	}
	if !nonfixRepo.MatchString(repo) {
		return shas, nonfixFail("'" + repo + "' is not <owner>/<repo>")
	}
	for i, q := range []string{from, ref} {
		sha, ok := d.nonfixCommit(q)
		if !ok {
			return shas, nonfixFail("git cannot read the commit '" + q + "'")
		}
		shas[i] = sha
	}
	return shas, nil
}

// nonfixFail is the error for why, as non_fix_change's stderr line.
func nonfixFail(why string) error {
	return errors.New(nonfixPrefix + why)
}

// nonfixLines is answer's lines, none for an empty answer.
func nonfixLines(answer string) []string {
	if answer == "" {
		return nil
	}
	return strings.Split(answer, "\n")
}

// nonfixCommit is the full SHA of the commit q names, as git rev-parse -q --verify q^{commit} gives
// it. ok is false for a q that starts with -, which git would read as an option, and for one git
// cannot read or did not answer for.
func (d Deps) nonfixCommit(q string) (sha string, ok bool) {
	if strings.HasPrefix(q, "-") {
		return "", false
	}
	res, answered := d.Git("rev-parse", "-q", "--verify", q+"^{commit}")
	if !answered || res.Code != 0 {
		return "", false
	}
	return nonfixRulesSubst(res.Stdout), true
}

// nonfixRows is the walk over from..to: one row per change, oldest first, with its base, its first
// parent and its merged PR. The changes are one rev-list (--full-history keeps a --no-ff merge that
// is TREESAME to its second parent, on a git that compares a first-parent walk's merges with later
// parents too); every commit on the first-parent line, with its parents, is a second, to find each
// base in. prs is gh's merged PRs by commit. No row and no error when there is no change: gh is then
// never called.
func (d Deps) nonfixRows(repo, from, to string) (rows []NonFixRow, prs map[string]nonfixPR, err error) {
	span := from + ".." + to
	unlisted := nonfixFail("git cannot list the commits in " + nonfixRulesCut(from) + ".." + nonfixRulesCut(to))
	args := append([]string{"rev-list", "--reverse", "--first-parent", "--full-history", span, "--", "."}, d.Excludes...)
	res, answered := d.Git(args...)
	if !answered || res.Code != 0 {
		return nil, nil, unlisted
	}
	changes := nonfixRulesSubst(res.Stdout)
	if changes == "" {
		return nil, nil, nil
	}
	res, answered = d.Git("rev-list", "--reverse", "--first-parent", "--parents", span)
	if !answered || res.Code != 0 {
		return nil, nil, unlisted
	}
	all := nonfixRulesSubst(res.Stdout)
	day, err := d.nonfixDay(from)
	if err != nil {
		return nil, nil, err
	}
	prs, err = d.nonfixList(repo, day)
	if err != nil {
		return nil, nil, err
	}
	return nonfixJoin(from, prs, changes, all), prs, nil
}

// nonfixDay is the day before from's commit date, in UTC, as perl's gmtime gives it.
func (d Deps) nonfixDay(from string) (string, error) {
	res, answered := d.Git("show", "-s", "--format=%ct", from)
	ct := ""
	if answered && res.Code == 0 {
		ct = nonfixRulesSubst(res.Stdout)
	}
	sec, err := strconv.ParseInt(ct, 10, 64)
	if !nonfixDigits.MatchString(ct) || err != nil {
		return "", nonfixFail("git cannot read the date of " + nonfixRulesCut(from))
	}
	return time.Unix(sec, 0).UTC().Add(-nonfixDayBack).Format(nonfixDayFormat), nil
}

// nonfixList is the one gh pr list of the PRs merged from day on, by merge commit, read as
// nonfixParse reads it. The call is bounded by a context made here: the report's deadline under a
// report, else the gate's wait (nonfixWaitLeft).
func (d Deps) nonfixList(repo, day string) (map[string]nonfixPR, error) {
	what := "gh pr list --repo " + repo + " --state merged"
	bound, cut := d.nonfixBound()
	if cut {
		return nil, d.nonfixCut(what)
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "list", "--repo", repo, "--state", "merged", "--search", "merged:>="+day,
		"--json", "number,headRefName,mergeCommit,author", "--limit", nonfixLimit)
	switch {
	case res.CutShort || res.Exit == nonfixCutExit || res.Signal == nonfixCutSignal:
		return nil, d.nonfixCut(what)
	case res.NoStart != nil || res.Exit != 0:
		return nil, nonfixFail(what + " failed")
	}
	prs, ok := nonfixParse(res.Stdout)
	if !ok {
		return nil, nonfixFail("gh pr list --repo " + repo + " gave no list of merged PRs")
	}
	return prs, nil
}

// nonfixBound is how long the gh call may run: the time left to the report's deadline under a
// report, else what nonfixWaitLeft gives. cut is true when that deadline is under nonfixFloor away, or
// no clock tells how far it is, so gh must not start.
func (d Deps) nonfixBound() (bound time.Duration, cut bool) {
	if d.ReportEnd.IsZero() {
		return d.nonfixWaitLeft()
	}
	if d.Clock == nil {
		return 0, true
	}
	left := d.ReportEnd.Sub(d.Clock())
	return left, left < nonfixFloor
}

// nonfixWaitLeft is how long a gate's gh call may run outside a report: with NonFixEnd set, the time
// left to it, the first call setting it NonFixWait seconds on; else NonFixWait seconds of the call's
// own. cut is true when under nonfixFloor of the shared wait is left, or no clock tells how much, so gh
// must not start.
func (d Deps) nonfixWaitLeft() (left time.Duration, cut bool) {
	wait := time.Duration(d.nonfixWaitSeconds()) * time.Second
	if d.NonFixEnd == nil {
		return wait, false
	}
	if d.Clock == nil {
		return 0, true
	}
	now := d.Clock()
	if d.NonFixEnd.IsZero() {
		*d.NonFixEnd = now.Add(wait)
	}
	left = d.NonFixEnd.Sub(now)
	return left, left < nonfixFloor
}

// nonfixWaitSeconds is NonFixWait as a number of seconds: nonfixWaitDefault unless it is a whole
// number from 1 up, and at most nonfixMaxWait.
func (d Deps) nonfixWaitSeconds() int64 {
	if !nonfixWait.MatchString(d.NonFixWait) {
		return nonfixWaitDefault
	}
	n, err := strconv.ParseInt(d.NonFixWait, 10, 64)
	if err != nil || n > nonfixMaxWait {
		return nonfixMaxWait
	}
	return n
}

// nonfixCut is the error for a gh call cut at its bound: at the report's deadline under a report,
// else at the gate's wait.
func (d Deps) nonfixCut(what string) error {
	if !d.ReportEnd.IsZero() {
		return nonfixFail(what + " was cut at the report's " + d.ReportSeconds + " s deadline")
	}
	wait := d.NonFixWait
	if !nonfixWait.MatchString(wait) {
		wait = strconv.Itoa(nonfixWaitDefault)
	}
	return nonfixFail(what + " gave no answer within " + wait + " s")
}

// nonfixParse reads gh's list as non_fix_change's Python reads it: the output as a command
// substitution leaves it, one JSON array, each item an object. ok is false when it does not parse,
// is not an array, or has an item that is no object (the Python's p.get fails there). An item is kept
// only with a merge commit oid of 40 or 64 lower-case hex, a number Python reads as an int, and a
// head of one or more characters with no whitespace and no control byte; the author is its login when
// that reads the same way, else "-". An item that does not read is left out, so its commit prints as
// having no PR. Two items with one oid keep the later, as awk's map does.
//
// Where the Go differs, it fails where the Python may answer, never the other way round. Output that
// is not UTF-8, which the Python fails on under a UTF-8 locale, fails here under every locale. JSON's
// NaN and Infinity, which Python's json reads, fail here. And a kept head or login that holds U+FFFD
// fails the list: the Python fails there only for a lone surrogate escape, but Go's json reads that
// escape as U+FFFD, so the two cannot be told apart.
func nonfixParse(out []byte) (map[string]nonfixPR, bool) {
	text := nonfixRulesSubst(string(out))
	if !utf8.ValidString(text) {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var items []any
	if err := dec.Decode(&items); err != nil || items == nil {
		return nil, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	prs := map[string]nonfixPR{}
	for _, item := range items {
		p, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		m, _ := p["mergeCommit"].(map[string]any)
		oid, _ := m["oid"].(string)
		n, isNum := p["number"].(json.Number)
		head, _ := p["headRefName"].(string)
		if !nonfixOid.MatchString(oid) || !isNum || !nonfixInt.MatchString(string(n)) || !nonfixWord(head) {
			continue
		}
		author := "-"
		if a, ok := p["author"].(map[string]any); ok {
			if who, ok := a["login"].(string); ok && nonfixWord(who) {
				author = who
			}
		}
		// A lone surrogate escape, which Go reads as U+FFFD, in a row the Python prints fails its
		// print, and so the whole list.
		if strings.ContainsRune(head, utf8.RuneError) || strings.ContainsRune(author, utf8.RuneError) {
			return nil, false
		}
		prs[oid] = nonfixPR{number: nonfixNumber(n), head: head, author: author}
	}
	return prs, true
}

// nonfixNumber is n, an int literal nonfixInt matched, as Python prints the int it reads: -0 as 0,
// and every other literal as it is written, however many digits it has.
func nonfixNumber(n json.Number) string {
	if n == nonfixNegZero {
		return "0"
	}
	return string(n)
}

// nonfixWord is Python's re.fullmatch(r"[^\s\x00-\x1f\x7f]+", s): one or more characters, none of
// them whitespace as Python's str reads it, an ASCII control byte or DEL. Python's whitespace is
// unicode.IsSpace's but for U+001C to U+001F, which are control bytes anyway.
func nonfixWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < ' ' || r == 0x7f || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// nonfixJoin is non_fix_change's awk: one row per commit of all (a commit and its parents a line,
// oldest first) that changes lists, in all's order. Its parent is its first parent, "-" for none (a
// shallow clone's edge). Its base is that parent for a merge commit (two parents or more), else the
// last commit before it on the line that prs names, else from when prs names it, else "-". Its PR's
// fields are prs', all "" when prs names none.
func nonfixJoin(from string, prs map[string]nonfixPR, changes, all string) []NonFixRow {
	isChange := map[string]bool{}
	for _, line := range strings.Split(changes, "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			isChange[f[0]] = true
		}
	}
	last := "-"
	if _, ok := prs[from]; ok {
		last = from
	}
	var rows []NonFixRow
	for _, line := range strings.Split(all, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		c, parent := f[0], "-"
		if len(f) > 1 {
			parent = f[1]
		}
		pr, listed := prs[c]
		if isChange[c] {
			base := last
			if len(f) > 2 {
				base = parent
			}
			rows = append(rows, NonFixRow{Change: c, Base: base, Parent: parent, Number: pr.number, Head: pr.head, Author: pr.author})
		}
		if listed {
			last = c
		}
	}
	return rows
}
