package merge

// The Python ci_gate's fixed and admin modes, `fixed <owner/repo> <sha> <base> <red sha> <board paths>
// <check>...` and `admin <owner/repo> <base> <sha> <method>`: fixed with its walk of fixedWalk
// commits, admin, and their arms (the Python ci_gate's lines 148-159, :1046-1085, :1104-1108 and :1136-1140),
// over hostCalls' gh. The binary's _ci-gate entry runs them.
//
// Where Python raises on a value fixed or admin reads, this file writes Python's text when it is the
// same from 3.9 to 3.14: .startswith's AttributeError, len()'s TypeError, and %d's errors on an
// infinity or a NaN. Where it changes between them (re.fullmatch's, a set's and %d's TypeError), the
// text is the Go's own. The helpers it shares with rules.go and reads.go keep their own texts.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

func init() {
	registerMode("fixed", fixedMode)
	registerMode("admin", adminMode)
}

// fixedWords is how many arguments fixed reads after <owner/repo> before its checks: <sha>, <base>,
// <red sha> and <board paths>.
const fixedWords = 4

// adminWords is how many arguments admin reads after <owner/repo>: <base>, <sha> and <method>.
const adminWords = 3

// whyNot is the exit of fixed and admin when they print why not.
const whyNot = 1

// fixedSHA is how many lower-case hex digits a parent's sha needs for fixed to step back to it.
const fixedSHA = 40

// fixedNoPass follows a check's name in fixed's why when no check of that name passed.
const fixedNoPass = " (no run that passed)"

// fixedCall is one fixed: whether sha shows the red main of base, red, fixed, on repo, with the
// board's paths and the names of the checks that went red.
type fixedCall struct {
	repo, sha, base, red string
	board, names         []string
}

// adminCall is one admin: whether --admin may merge sha into base on repo with method.
type adminCall struct{ repo, base, sha, method string }

// fixedMode is the Python ci_gate's fixed arm: "fixed" and exit 0 when fixed finds no why, else the why and
// exit whyNot. Python reads <sha>, <base>, <red sha> and <board paths> before fixed runs, so a missing
// one fails before any gh call. <board paths> is one path a line; the arguments after it are the
// checks.
func fixedMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < fixedWords {
		return 0, errors.New(indexOut)
	}
	c := fixedCall{repo: repo, sha: args[0], base: args[1], red: args[2], names: args[fixedWords:]} // outcome-scan: ok ci_gate's command line, no file's columns
	for _, b := range strings.Split(args[3], "\n") {
		if b != "" {
			c.board = append(c.board, b)
		}
	}
	why, err := hostCalls{d.Host}.fixed(cigateContext(d), c)
	switch {
	case err != nil:
		return 0, err
	case why == "":
		printLine(d, "fixed")
		return 0, nil
	}
	printLine(d, why)
	return whyNot, nil
}

// fixed is the Python ci_gate's fixed: why c.sha does not show the red main fixed, or "" when it does. A
// board-only commit may skip its tests in CI, so fixedBack judges it by its first parent. The commit
// judged must hold c.red in its history: a merge that landed before the red one fixes nothing. There
// every check must be green, as main_ci judges a merge commit, with no check run needed of its own.
// When base requires checks and each has a run, only those decide. Until each has a run, every check
// counts, and each missing one waits. When base requires none, each of c.names must have passed
// there: a fix may rename or drop the job that failed, but a check a path filter skipped has no run
// that passed. A base whose required checks cannot be read requires none here. A name that c.red has only
// from a Dependabot update, logged when that still counted, needs no pass (fixedRedNames).
func (h hostCalls) fixed(ctx context.Context, c fixedCall) (string, error) {
	sha, why, err := h.fixedBack(ctx, c)
	if err != nil || why != "" {
		return why, err
	}
	if sha != c.red {
		holds, err := h.fixedHolds(ctx, c, sha)
		if err != nil {
			return "", err
		}
		if !holds {
			return fmt.Sprintf("%s does not have the red %s in its history", cutRunes(sha, shortSHA), cutRunes(c.red, shortSHA)), nil
		}
	}
	req, unread, err := h.required(ctx, c.repo, c.base)
	if err != nil {
		return "", err
	}
	base := requiredRead{checks: req, why: unread}
	runs, items, err := h.ciItems(ctx, c.repo, sha, base)
	if err != nil {
		return "", err
	}
	mine, rest, absent, err := byRule(req, runs, items)
	if err != nil {
		return "", err
	}
	v := judge(mine)
	if len(absent) > 0 {
		r := judge(rest)
		v.red, v.wait = append(v.red, r.red...), append(v.wait, r.wait...)
		for _, a := range absent {
			v.wait = append(v.wait, a+" (required, absent)")
		}
	}
	if len(v.red)+len(v.wait) > 0 {
		return strings.Join(slices.Concat(v.red, v.wait), "; "), nil
	}
	missing, err := fixedMissing(mine, c.names)
	if err != nil || len(missing) == 0 || len(req) > 0 {
		return "", err
	}
	if slices.Contains(missing, dependabotCheck+fixedNoPass) {
		names, err := h.fixedRedNames(ctx, c, base)
		if err != nil {
			return "", err
		}
		if missing, err = fixedMissing(mine, names); err != nil {
			return "", err
		}
	}
	return strings.Join(missing, "; "), nil
}

// fixedRedNames is those of c.names that a check or a workflow run on c.red still has, once its Dependabot
// updates are left out (ciItems). An update's red may stand in events.tsv: from before updates were left
// out, or from a read that could not tell one. No later update of that name counts as a pass, so without
// this the red would never clear.
func (h hostCalls) fixedRedNames(ctx context.Context, c fixedCall, base requiredRead) ([]string, error) {
	runs, items, err := h.ciItems(ctx, c.repo, c.red, base)
	if err != nil {
		return nil, err
	}
	on := slices.Concat(runs, items)
	return slices.DeleteFunc(slices.Clone(c.names), func(n string) bool {
		return !slices.ContainsFunc(on, func(r *Object) bool { return isStr(pyGet(r, "name"), n) })
	}), nil
}

// fixedBack is fixed's walk: from c.sha back by first parent over each commit whose every file is on
// the board's paths (OnBoard), at most fixedWalk commits. It gives the first commit that is not
// board-only, or with no board paths the head, or a why: a board-only commit whose first parent is
// not a full sha, or fixedWalk board-only commits in a row.
func (h hostCalls) fixedBack(ctx context.Context, c fixedCall) (sha, why string, err error) {
	sha = c.sha
	for range fixedWalk {
		files, parents, err := h.fixedCommit(ctx, c.repo, sha)
		if err != nil {
			return "", "", err
		}
		only, err := fixedBoardOnly(files, c.board)
		if err != nil || !only {
			return sha, "", err
		}
		parent, err := fixedParent(parents)
		switch {
		case err != nil:
			return "", "", err
		case parent == "":
			return "", cutRunes(sha, shortSHA) + " changes only the board's files", nil
		}
		sha = parent
	}
	return "", fmt.Sprintf("no commit that is not board-only within %d of the head", fixedWalk), nil
}

// fixedCommit reads commit sha's pages as the Python ci_gate's fixed does: each page's files' filenames, a
// falsy one as "", and the shas of the last page that lists a parent that is an object. A page that
// is not an object whose files are a list is the Err "unreadable commit <sha[:7]>".
func (h hostCalls) fixedCommit(ctx context.Context, repo, sha string) (files, parents []any, err error) {
	pages, err := h.docs(ctx, "repos/"+repo+"/commits/"+sha)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range pages {
		o, ok := d.(*Object)
		var list []any
		if ok {
			list, ok = pyGet(o, "files").([]any)
		}
		if !ok {
			return nil, nil, errf("unreadable commit %s", cutRunes(sha, shortSHA))
		}
		for _, f := range list {
			name, err := pyDotGet(f, "filename")
			if err != nil {
				return nil, nil, err
			}
			files = append(files, pyOr(name, ""))
		}
		var ps, page []any
		if v := pyGet(o, "parents"); pyTruthy(v) {
			if ps, err = pyLoop(v); err != nil {
				return nil, nil, err
			}
		}
		for _, p := range ps {
			if po, ok := p.(*Object); ok {
				page = append(page, pyGet(po, "sha"))
			}
		}
		if len(page) > 0 {
			parents = page
		}
	}
	return files, parents, nil
}

// fixedBoardOnly reports whether every one of files is on board, as Python's all over on_board has
// it: false with no board or no file, and false at the first file off the board.
func fixedBoardOnly(files []any, board []string) (bool, error) {
	if len(board) == 0 || len(files) == 0 {
		return false, nil
	}
	for _, f := range files {
		on, err := fixedOnBoard(f, board)
		if err != nil || !on {
			return false, err
		}
	}
	return true, nil
}

// fixedOnBoard is on_board on a filename f, which OnBoard reads when it is a string. Any other f is
// what json.loads gave, and on_board's entries meet it in order: a folder's startswith fails on it, a
// file's == is false, and a glob's len() fails on any f but a list or an object, whose startswith then
// fails once it is long enough.
func fixedOnBoard(f any, board []string) (bool, error) {
	if s, ok := f.(string); ok {
		return OnBoard(s, board), nil
	}
	noStart := fmt.Errorf("'%s' object has no attribute 'startswith'", pyTypeName(f))
	for _, b := range board {
		switch {
		case strings.HasSuffix(b, "/"):
			return false, noStart
		case !strings.Contains(b[strings.LastIndexByte(b, '/')+1:], "*"):
			continue
		}
		var n int
		switch v := f.(type) {
		case []any:
			n = len(v)
		case *Object:
			n = len(v.keys)
		default:
			return false, fmt.Errorf("object of type '%s' has no len()", pyTypeName(f))
		}
		if n >= utf8.RuneCountInString(b)-1 { // the glob's text either side of its last *
			return false, noStart
		}
	}
	return false, nil
}

// fixedParent is the commit fixed steps back to: the first parent's sha, or "" when there is no
// parent or its sha is not fixedSHA lower-case hex digits, as re.fullmatch has it on (sha or "").
func fixedParent(parents []any) (string, error) {
	if len(parents) == 0 {
		return "", nil
	}
	first := pyOr(parents[0], "")
	s, ok := first.(string)
	if !ok {
		return "", fmt.Errorf("the first parent's sha is %s, which Python's re.fullmatch cannot read", Repr(first))
	}
	if len(s) != fixedSHA {
		return "", nil
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) && (s[i] < 'a' || s[i] > 'f') {
			return "", nil
		}
	}
	return s, nil
}

// fixedHolds reports whether sha holds c.red in its history: compare <red>...<sha>'s behind_by is 0,
// by Python's ==, so 0.0 and false count too. An answer that is not an object has no .get, an error.
func (h hostCalls) fixedHolds(ctx context.Context, c fixedCall, sha string) (bool, error) {
	path := "repos/" + c.repo + "/compare/" + c.red + "..." + sha
	out, err := h.gh(ctx, "api", path)
	if err != nil {
		return false, err
	}
	v, err := Loads(out)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	n, err := pyDotGet(v, "behind_by")
	return pyEq(n, Int("0")), err
}

// fixedMissing gives each of names that no check of mine passed (completed with success) as "<name>
// (no run that passed)". A passed check's name that is a list or an object is an error, as Python's
// set cannot hold one.
func fixedMissing(mine []*Object, names []string) ([]string, error) {
	passed := map[string]bool{}
	for _, r := range mine {
		if !isStr(pyGet(r, "status"), "completed") || !isStr(pyGet(r, "conclusion"), "success") {
			continue
		}
		k, err := pyKey(pyGet(r, "name"))
		if err != nil {
			return nil, fmt.Errorf("a check that passed is named %s, which Python's set cannot hold", Repr(pyGet(r, "name")))
		}
		passed[k] = true
	}
	var missing []string
	for _, n := range names {
		if k, _ := pyKey(n); !passed[k] { // a string always has a key
			missing = append(missing, n+fixedNoPass)
		}
	}
	return missing, nil
}

// adminMode is the Python ci_gate's admin arm: nothing and exit 0 when admin finds no why, else its whys on
// one line, joined by "; ", and exit whyNot. Python reads <base>, <sha> and <method> before admin
// runs, so a missing one fails before any gh call.
func adminMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < adminWords {
		return 0, errors.New(indexOut)
	}
	why, err := hostCalls{d.Host}.admin(cigateContext(d), adminCall{repo: repo, base: args[0], sha: args[1], method: args[2]})
	switch {
	case err != nil:
		return 0, err
	case len(why) == 0:
		return 0, nil
	}
	printLine(d, strings.Join(why, "; "))
	return whyNot, nil
}

// admin is the Python ci_gate's admin: why --admin may not merge c.sha into c.base with c.method, since it
// must stand in for the review only. Each rule baseRules finds that --admin would skip is a why, then
// each red and each waiting check of the head, judged against the base's required checks. A strict
// base then reads compare <base>...<sha>, the base one path segment, and a behind_by that is truthy
// is a why that says how far behind the head is. Its behind_by is read as Python's ["behind_by"]
// does: one that is missing is a KeyError, whose text is the key in quotes.
func (h hostCalls) admin(ctx context.Context, c adminCall) ([]string, error) {
	set, err := h.baseRules(ctx, c.repo, c.base, c.method)
	if err != nil {
		return nil, err
	}
	var why []string
	for _, r := range set.skip {
		why = append(why, r+", which --admin would skip")
	}
	v, _, err := h.checks(ctx, checkCall{repo: c.repo, sha: c.sha, required: set.req})
	if err != nil {
		return nil, err
	}
	if why = slices.Concat(why, v.red, v.wait); !set.strict {
		return why, nil
	}
	b, _ := pathSegment(c.base) // baseRules has quoted it
	path := "repos/" + c.repo + "/compare/" + b + "..." + c.sha
	out, err := h.gh(ctx, "api", path)
	if err != nil {
		return nil, err
	}
	answer, err := Loads(out)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	behind, err := pyIndex(answer, "behind_by")
	if err != nil || !pyTruthy(behind) {
		return why, err
	}
	n, err := adminCount(behind)
	if err != nil {
		return nil, err
	}
	return append(why, fmt.Sprintf("%s requires the head up to date, and it is %s commit(s) behind %s", c.base, n, c.base)), nil
}

// adminCount is Python's "%d" % behind on a truthy behind_by: an int's digits, a float's whole part,
// True's 1. An infinity or a NaN fails with Python's text; any other value with the Go's own.
func adminCount(behind any) (string, error) {
	n, err := pyD(behind)
	f, isFloat := behind.(float64)
	switch {
	case err == nil:
		return n, nil
	case isFloat && math.IsNaN(f):
		return "", errors.New("cannot convert float NaN to integer")
	case isFloat:
		return "", errors.New("cannot convert float infinity to integer")
	}
	return "", fmt.Errorf("behind_by is %s, which Python's %%d cannot print", Repr(behind))
}
