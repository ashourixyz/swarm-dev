package merge

// route.go is merge_pr's front (bin/lib/merge.sh), rule for rule: the arguments, the claim, the PR
// read, the head pin, and then the item lookup on the story route, lead_pr's glue on --lead, or the
// own-repo checks on --board and --release. Run orders these steps, and
// the binary's merge (cmd/swarm/merge.go) fills RouteDeps. A refusal goes back as a plain string for merge-run-go's one refusal
// path, which records it under the target, releases the claim and dies `merge: <why>`.

import (
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// The route flags. Any two of them clash; --upgrade goes only with --release, and --asked-file with none
// of --board, --lead and --release.
const (
	RouteBoard   = "--board"
	RouteRelease = "--release"
	routeHead    = "--head"
	routeUpgrade = "--upgrade"
	routeAsked   = "--asked-file"
)

// routeUsage is the refusal for any other command line.
const routeUsage = "usage: swarm.sh merge [--board|--lead|--release [--upgrade]|--asked-file <file>] [--head <sha>] <pr-url>"

// routeNoTarget is the target merge's line goes under before the command line names a URL.
const routeNoTarget = "-"

// routeViewFields is the one gh pr view the front makes, and routeOpen the state a PR must be in.
const (
	routeViewFields = "state,headRefOid,baseRefName,changedFiles,headRefName"
	routeOpen       = "OPEN"
)

// routeCommand is the claim's command when merge's own command line (CALL_LINE) is not known.
const routeCommand = "merge"

// routeClaimError starts the claim's answer when the claim could not be made, as bash's
// `out="error ${out##*$'\n'}"` read the binary's die line: routeClaimDie and the store's error, or
// routeClaimUsage for a number the entry refuses.
const (
	routeClaimError = "error "
	routeClaimDie   = "swarm: _merge-waiter claim: "
	routeClaimUsage = "swarm: _merge-waiter takes claim <owner/repo> <n> <pid> <command>, check <owner/repo> <n> <since|-> [--clock] or release <owner/repo> <n> <pid>: <n> is a PR number, not '"
)

// routeDie starts a die line bash reads back from the binary's 2>&1, and cuts.
const routeDie = "swarm: "

// routeMergesUnread is what the pin's refusal says in place of the mergesOnlyWho that starts the fetch's
// stop line.
const routeMergesUnread = "its merges cannot be read: "

// The board's folders, the item keys the lookup reads, and the status an item must be in to merge.
const (
	routeStories  = "stories"
	routeEpics    = "epics"
	routeItemExt  = ".md"
	routePrsKey   = "prs"
	routeStateKey = "status"
	routeEpicKey  = "epic"
	routeReview   = "review"
	routeNoEpic   = "-"
)

// routePluginFile is the one file a --release PR may change.
const routePluginFile = ".claude-plugin/plugin.json"

// The command line's URL, a full SHA, and the head, base and file count the PR read must give.
var (
	routeURL     = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$`)
	routeSHA     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	routeBaseRE  = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	routeCountRE = regexp.MustCompile(`^[0-9]+$`)
)

// RouteArgs is merge's command line, parsed.
type RouteArgs struct {
	Only    string // RouteBoard, LeadFlag or RouteRelease; "" for the story route
	Want    string // --head's SHA; "" for none
	Upgrade bool
	Asked   string // --asked-file's path, - for stdin; "" for none
	URL     string
	Repo    string // owner/repo, as the URL spells it
	N       string // the PR's number, the URL's digits
}

// RouteDeps are what the front reads through, each a func of plain types, called in bash's order and
// only where bash calls it.
type RouteDeps struct {
	// Caller is merge_caller: why this pane may not merge, "" when it may; ok false when it failed.
	Caller func(url, only string) (why string, ok bool)
	// Superseded is the line to refuse with when another lead took over from this session, "" when none
	// did. RouteStart calls it once Caller passes, before the claim; nil checks nothing.
	Superseded func() string
	// Waiter, Pid and Command are the claim's: the PR is claimed for Pid (bash's $$), naming Command,
	// merge's own command line, or routeCommand when it is "".
	Waiter  Waiter
	Pid     int
	Command string
	// Gh runs gh with args and gives its stdout, ok false when it failed.
	Gh func(args ...string) (stdout []byte, ok bool)
	// MergesOnly is base_merges_only for a pin: MergesOnly's result, or err for the fetch's stop.
	MergesOnly func(repo, n, reviewed, head, base string) (merges []string, carried bool, why string, err error)
	// Say prints a line on stdout, and Record appends record_event's fields in order to events.tsv.
	Say    func(line string)
	Record func(fields ...string)
	// Board and Project are BOARD and PROJECT_DIR; BoardInRepo is BOARD_IN_REPO == 1; BoardPaths is
	// board_paths, one entry each.
	Board, Project string
	BoardInRepo    bool
	BoardPaths     []string
	// List is `board <dir>`, the item files in <Board>/<dir>; Field is fm, a key's value in a file.
	List  func(dir string) []string
	Field func(file, key string) string
	// CanList says whether a folder is not there, or is there and can be listed (-r and -x).
	CanList func(dir string) bool
	// LeadPR is the binary's _lead-pr: its output, stdout and stderr together, and its exit code.
	LeadPR func(url, headRef string) (out string, code int)
	// Origin is origin_repo, the project's GitHub repo in lower case, or its line when ok is false.
	Origin func() (own string, ok bool)
	// Files is `ci_gate files <repo> <n> <changed>`: every path the PR changes, one a line, or its
	// line when ok is false.
	Files func(repo, n, changed string) (out string, ok bool)
}

// RoutePR is what the PR read gave: the head (the head every later check reads), the base, the count
// of changed files, and the head branch, routeNoEpic's - when gh named none.
type RoutePR struct {
	Head, Base, Changed, HeadRef string
}

// RouteStarted is where RouteStart left the merge: the PR it read, the claim's start in epoch seconds
// (- with no claim, so the wait has no limit), whether this run holds a claim that every end of the
// merge releases, and the refusal, "" when the merge goes on.
type RouteStarted struct {
	PR      RoutePR
	Since   string
	Claimed bool
	Why     string
}

// RouteFound is what RouteItem found: the target merge's lines go under from now (the item's slug on
// the story route, else the URL), the story's epic for _story-note (- for none, "" for an epic or
// another route), the files a --board or --release PR changes, one a line, and the refusal.
type RouteFound struct {
	Target string
	Epic   string
	Files  string
	Why    string
	// Unlisted says, on an --asked-file run, that no item's prs: line names the PR as a word. It is no
	// leave to merge: List and Field drop their read errors, so the caller asks AskedUnlistedWhy first.
	Unlisted bool
}

// RouteParse parses args as merge_pr did, and --asked-file: --board, --lead, --release, --head <sha>,
// --upgrade and --asked-file <file> before the URL, the last argument never read as a flag. It gives the
// target merge's line goes under (the URL, or - when there is none) and the refusal, "" when there is
// none: a clash of two route flags (the last two named), then --asked-file with a route flag, then the
// usage line, then an empty --asked-file, then a URL that is not a PR's, then a --head that is not a full
// SHA. An empty --head is none.
func RouteParse(args []string) (a RouteArgs, target, why string) {
	clash, asked := "", false
parse:
	for len(args) > 1 {
		switch args[0] {
		case RouteBoard, LeadFlag, RouteRelease:
			if a.Only != "" && a.Only != args[0] {
				clash = a.Only + " and " + args[0]
			}
			a.Only, args = args[0], args[1:]
		case routeHead:
			a.Want, args = args[1], args[2:]
		case routeUpgrade:
			a.Upgrade, args = true, args[1:]
		case routeAsked:
			asked, a.Asked, args = true, args[1], args[2:]
		default:
			break parse
		}
	}
	if len(args) > 0 {
		a.URL = args[0]
	}
	target = a.URL
	if target == "" {
		target = routeNoTarget
	}
	if clash != "" {
		return a, target, clash + " do not go together"
	}
	if asked && a.Only != "" {
		return a, target, routeAsked + " does not go with " + a.Only
	}
	if len(args) != 1 || a.Upgrade && a.Only != RouteRelease {
		return a, target, routeUsage
	}
	if asked && a.Asked == "" {
		return a, target, routeAsked + " takes a file, or - for stdin"
	}
	m := routeURL.FindStringSubmatch(a.URL)
	if m == nil {
		return a, target, "not a PR URL: " + a.URL
	}
	a.Repo, a.N = m[1], m[2]
	if a.Want != "" && !routeSHA.MatchString(a.Want) {
		return a, target, "--head takes a full 40-character SHA, not '" + a.Want + "'"
	}
	return a, target, ""
}

// RouteStart is merge_pr's front after the parse, up to the money hold: merge_caller, then Superseded,
// which bash never had, then the claim, so a pane or a superseded lead refused claims nothing on any
// route, then the PR read, then the pin. Each refusal ends it.
func RouteStart(d RouteDeps, a RouteArgs) RouteStarted {
	why, ok := d.Caller(a.URL, a.Only)
	if !ok {
		why = "cannot tell whose pane this is"
	}
	if why == "" && d.Superseded != nil {
		why = d.Superseded()
	}
	if why != "" {
		return RouteStarted{Since: routeNoTarget, Why: why}
	}
	s := routeClaim(d, a)
	if s.Why != "" {
		return s
	}
	s.PR, s.Why = routeRead(d, a)
	if s.Why == "" {
		s.Why = routePin(d, a, s.PR)
	}
	return s
}

// routeClaim is merge_claim: the PR claimed through the Waiter. `claimed <since>` hands the start on;
// `held <why>` refuses with why, naming the merge that holds it; any other answer (a store that fails,
// a number the binary would not take) says so and goes on with no claim and no limit on the wait.
func routeClaim(d RouteDeps, a RouteArgs) RouteStarted {
	s := RouteStarted{Since: routeNoTarget}
	out := routeClaimError + routeClaimUsage + a.N + "'"
	if n, ok := routeClaimN(a.N); ok {
		command := d.Command
		if command == "" {
			command = routeCommand
		}
		line, err := d.Waiter.WaiterClaim(WaiterPR{Repo: a.Repo, N: n, Pid: d.Pid}, command)
		out = line
		if err != nil {
			out = routeClaimError + routeLast(prFetchSubst(routeClaimDie+err.Error()))
		}
	}
	if since, ok := strings.CutPrefix(out, WaiterClaimed+" "); ok {
		s.Since, s.Claimed = since, true
		return s
	}
	if held, ok := strings.CutPrefix(out, WaiterHeld+" "); ok {
		s.Why = held
		return s
	}
	d.Say("warning: could not claim https://github.com/" + a.Repo + "/pull/" + a.N + " for this merge (" + out +
		"), so a second merge of it is not stopped and this one's wait has no limit")
	return s
}

// routeClaimN is the PR number as the binary's _merge-waiter takes one: at most ten digits, above 0
// and no more than math.MaxInt32.
func routeClaimN(s string) (int, bool) {
	if len(s) > len(strconv.Itoa(math.MaxInt32)) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0 && n <= math.MaxInt32
}

// routeRead is the PR read: gh pr view's five fields as python's '%s %s %s %d %s' gives them, the head
// branch - when it is empty or none, read back as `read -r` splits a line. A gh that fails, or an
// answer the format cannot take, is "gh cannot read"; a head that is not a full SHA, a base that is no
// branch name or a count that is not digits is "gh gave no"; a PR not open is refused with its state.
func routeRead(d RouteDeps, a RouteArgs) (RoutePR, string) {
	out, ok := d.Gh("pr", "view", a.N, "--repo", a.Repo, "--json", routeViewFields)
	line, parsed := routeViewLine(out)
	if !ok || !parsed {
		return RoutePR{}, "gh cannot read " + a.URL
	}
	f := routeReadFields(line)
	pr := RoutePR{Head: f[1], Base: f[2], Changed: f[3], HeadRef: f[4]} // outcome-scan: ok the gh pr view line's head branch, no file
	if !routeSHA.MatchString(pr.Head) || !routeBaseRE.MatchString(pr.Base) || !routeCountRE.MatchString(pr.Changed) {
		return pr, "gh gave no head SHA, base branch or file count for " + a.URL
	}
	if f[0] != routeOpen {
		return pr, a.URL + " is " + f[0] + ", not open"
	}
	return pr, ""
}

// routeViewLine is json's print of the view: state, head, base and count by key, a missing one a
// KeyError, the count as %d takes it, and headRefName by .get, its falsy values -. ok is false where
// python fails.
func routeViewLine(out []byte) (string, bool) {
	v, err := Loads(string(out))
	o, ok := v.(*Object)
	if err != nil || !ok {
		return "", false
	}
	var f [4]any
	for i, k := range strings.Split(routeViewFields, ",")[:4] {
		if f[i], ok = o.Get(k); !ok {
			return "", false
		}
	}
	count, ok := routeCount(f[3])
	if !ok {
		return "", false
	}
	ref := "-"
	if r, _ := o.Get("headRefName"); pyTruthy(r) {
		ref = Str(r)
	}
	return Str(f[0]) + " " + Str(f[1]) + " " + Str(f[2]) + " " + count + " " + ref, true
}

// routeCount is python's '%d' % v: an int or a bool as its number, a float cut toward zero; anything
// else, or a float that is no number, fails.
func routeCount(v any) (string, bool) {
	switch v := v.(type) {
	case Int:
		return string(v), true
	case bool:
		if v {
			return "1", true
		}
		return "0", true
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return "", false
		}
		t := math.Trunc(v)
		if t == 0 {
			t = 0 // -0.0 is python's 0
		}
		return strconv.FormatFloat(t, 'f', 0, 64), true
	}
	return "", false
}

// routeReadFields is `read -r state head base changed headref <<< "$(...)"`: the command substitution's
// text (NULs and trailing newlines off), its first line, split at runs of spaces and tabs, the last
// field taking the rest with its trailing blanks cut.
func routeReadFields(line string) [5]string {
	line, _, _ = strings.Cut(prFetchSubst(line), "\n")
	var f [5]string
	rest := strings.TrimLeft(line, " \t")
	for i := 0; i < 4 && rest != ""; i++ {
		j := strings.IndexAny(rest, " \t")
		if j < 0 {
			f[i], rest = rest, ""
			break
		}
		f[i], rest = rest[:j], strings.TrimLeft(rest[j:], " \t")
	}
	f[4] = strings.TrimRight(rest, " \t") // outcome-scan: ok read -r's last field of the gh pr view line, no file
	return f
}

// routePin is the head pin: with a --head other than the PR's head, base_merges_only decides. A head
// that adds only clean merges of the base is taken with an accepted: line; one whose merges leave the
// PR's own diff as it was, with a review carried: line. Any other is refused: review the new head, with
// base_merges_only's last line, its control characters dropped, as the reason.
func routePin(d RouteDeps, a RouteArgs, pr RoutePR) string {
	if a.Want == "" || a.Want == pr.Head {
		return ""
	}
	want, head := cutRunes(a.Want, shortSHA), cutRunes(pr.Head, shortSHA)
	merges, carried, why, err := d.MergesOnly(a.Repo, a.N, a.Want, pr.Head, pr.Base)
	if err != nil || why != "" {
		text := why
		if err != nil {
			text = routeDie + err.Error()
		}
		text = strings.TrimPrefix(mergesOnlyClean(text), routeDie)
		if rest, ok := strings.CutPrefix(text, mergesOnlyWho+":"); ok {
			text = routeMergesUnread + strings.TrimPrefix(rest, " ")
		}
		if text == "" {
			text = "the read of its merges said nothing"
		}
		return "the head of " + a.URL + " is " + head + ", not " + want + ", and " + text + ": review the new head"
	}
	if carried {
		d.Say("review carried: " + want + " -> " + head + " (base merged only)")
		return ""
	}
	d.Say("accepted: " + a.URL + "'s head " + head + " adds only clean merges of " + pr.Base + " (" + ShortSHAs(merges) +
		") to " + want + ", the reviewed head; merging " + head)
	return ""
}

// RouteItem is merge_pr's step after the money hold: the item lookup on the story route, lead_pr on
// --lead, and the own-repo checks on --board and --release (the release check after them is not here).
func RouteItem(d RouteDeps, a RouteArgs, pr RoutePR) RouteFound {
	switch a.Only {
	case "":
		return routeLookup(d, a)
	case LeadFlag:
		return routeLead(d, a, pr)
	}
	return routeOwn(d, a, pr)
}

// routeLookup is the story route's lookup: the board's stories, then its epics, the first whose prs:
// line names the URL as a word, and the first of those in review wins. None listing it refuses under
// the URL, or on an --asked-file run goes on under it as Unlisted; one listing it but none in review
// refuses under the first one's slug, whatever the run. The target becomes the slug, and a story's epic
// (- for none) goes on for its note.
func routeLookup(d RouteDeps, a RouteArgs) RouteFound {
	items := append(d.List(routeStories), d.List(routeEpics)...)
	first, found := "", ""
	for _, p := range items {
		if !strings.Contains(" "+d.Field(p, routePrsKey)+" ", " "+a.URL+" ") {
			continue
		}
		if first == "" {
			first = p
		}
		if d.Field(p, routeStateKey) == routeReview {
			found = p
			break
		}
	}
	if first == "" && a.Asked != "" {
		return RouteFound{Target: a.URL, Unlisted: true}
	}
	if first == "" {
		return RouteFound{Target: a.URL, Why: "no story or epic lists " + a.URL +
			" on its prs: line: run swarm.sh review <slug> " + a.URL + " first, or pass --board for a board-only PR"}
	}
	if found == "" {
		slug := routeSlug(first)
		return RouteFound{Target: slug, Why: slug + " is " + d.Field(first, routeStateKey) + ", not review"}
	}
	r := RouteFound{Target: routeSlug(found)}
	if strings.HasPrefix(found, d.Board+"/"+routeStories+"/") {
		if r.Epic = d.Field(found, routeEpicKey); r.Epic == "" {
			r.Epic = routeNoEpic
		}
	}
	return r
}

// routeSlug is `basename <file> .md`.
func routeSlug(file string) string {
	base := path.Base(file)
	if s := strings.TrimSuffix(base, routeItemExt); s != "" {
		return s
	}
	return base
}

// routeLead is lead_pr: a board stories/ or epics/ folder that is there but cannot be listed refuses
// first, as the binary's glob would read it as empty; then _lead-pr judges the PR. Its failure refuses
// with its last line, its die prefix cut, under one --lead: prefix, or says it said nothing; a PR it
// takes has its line printed and recorded under the URL.
func routeLead(d RouteDeps, a RouteArgs, pr RoutePR) RouteFound {
	r := RouteFound{Target: a.URL}
	for _, dir := range []string{d.Board + "/" + routeStories, d.Board + "/" + routeEpics} {
		if !d.CanList(dir) {
			r.Why = LeadFlag + ": cannot list " + dir + ", so whether a story or epic lists " + a.URL + " is unknown"
			return r
		}
	}
	out, code := d.LeadPR(a.URL, pr.HeadRef)
	out = prFetchSubst(out)
	if code != 0 {
		out = strings.TrimPrefix(routeLast(out), routeDie)
		if out == "" {
			out = "the binary _lead-pr failed (exit " + strconv.Itoa(code) + ") and said nothing"
		}
		if !strings.HasPrefix(out, LeadFlag+":") {
			out = LeadFlag + ": " + out
		}
		r.Why = out
		return r
	}
	d.Say(out)
	d.Record("merge", r.Target, out)
	return r
}

// routeOwn is the own-repo checks of --board and --release: the board in the project's repo
// (--board), the project's repo named, the PR in it (the URL's repo in lower case), every file it
// changes listed, and each on the board (under the board's folder, or on its paths at the project
// root) or, for --release, only the plugin's manifest.
func routeOwn(d RouteDeps, a RouteArgs, pr RoutePR) RouteFound {
	r := RouteFound{Target: a.URL}
	whose := "the project's"
	if a.Only == RouteBoard {
		if !d.BoardInRepo {
			r.Why = RouteBoard + ": the board is not in the project's repo"
			return r
		}
		whose = "the board's"
	}
	own, ok := d.Origin()
	own = prFetchSubst(own)
	if !ok {
		if own == "" {
			own = d.Project + ", " + whose + " repo, has no origin"
		}
		r.Why = a.Only + ": " + own
		return r
	}
	if prHLDLower(a.Repo) != own {
		r.Why = a.Only + ": " + a.URL + " is not in " + own + ", " + whose + " repo"
		return r
	}
	files, ok := d.Files(a.Repo, a.N, pr.Changed)
	files = prFetchSubst(files)
	if !ok {
		r.Why = a.Only + ": cannot list every file " + a.URL + " changes: " + files
		return r
	}
	r.Files = files
	r.Why = routeOwnPaths(d, a, files)
	return r
}

// routeOwnPaths is the refusal for the first of files, one a line (an empty list one empty line, as
// `read` gives it), that --board or --release may not change; "" when every one is allowed.
func routeOwnPaths(d RouteDeps, a RouteArgs, files string) string {
	rel := routeRel(d.Board, d.Project)
	for p := range strings.SplitSeq(files, "\n") {
		switch {
		case a.Only == RouteBoard && rel == "":
			if !OnBoard(p, d.BoardPaths) {
				return RouteBoard + ": " + a.URL + " changes " + p + ", outside the board's paths (" +
					strings.ReplaceAll(strings.Join(d.BoardPaths, " "), " ", ", ") + ")"
			}
		case a.Only == RouteBoard:
			if !strings.HasPrefix(p, rel) {
				return RouteBoard + ": " + a.URL + " changes " + p + ", outside " + rel
			}
		case p != routePluginFile:
			return RouteRelease + ": " + a.URL + " changes " + p + ", not only " + routePluginFile
		}
	}
	return ""
}

// routeRel is board_rel: the board's folder under the project, ending in /, or "" for a board at the
// project root.
func routeRel(board, project string) string {
	if board == project {
		return ""
	}
	return strings.TrimPrefix(board, project+"/") + "/"
}

// routeLast is ${s##*$'\n'}: the text after s's last newline.
func routeLast(s string) string {
	return s[strings.LastIndexByte(s, '\n')+1:]
}
