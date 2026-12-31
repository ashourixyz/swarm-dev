package merge

// redbase.go is merge.sh's red_base and red_required, rule for rule: merge's freeze on a red base, for
// a story PR. Merge runs it under its lock, right before its merge or enqueue (direct.go's
// directRounded, enqueue.go's take, which queue_flake's retake runs too), so it reads the base after
// every wait. cmd/swarm/merge_branch.go wires its reads. The lead queue leaves out the unmerged: line of a
// PR this freeze holds, by the same two rules: RedBaseFix and RedBaseRequired.

import (
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// redBaseHeadWait is BASE_HEAD_WAIT: how long the read of the base's head commit may take.
	redBaseHeadWait = 30
	// redBaseCIWait is BASE_CI_WAIT: how long each read of CI at that head may take.
	redBaseCIWait = 60
	// redBaseConclusions is CI_CONCLUSIONS: what GitHub concludes a check with, which follows its name
	// in ci_gate's lines as " (<conclusion>)".
	redBaseConclusions = `failure|cancelled|timed_out|action_required|startup_failure|stale|error|skipped|neutral|success`
	// redBaseFixPrefix starts a fix-main story's slug, which its red's short sha ends.
	redBaseFixPrefix = "fix-main-"
	// redBaseStories is the board's stories folder, from the board's path.
	redBaseStories = "/stories/"
	// redBaseErrorWord starts ci_gate's line for a read that failed.
	redBaseErrorWord = "error "
	// redBaseAgain ends a refusal whose read may pass when run again.
	redBaseAgain = "; run swarm.sh merge again"
	// redBasePending is ci_gate base's exit for a head with checks still running, or none yet.
	redBasePending = 2
)

// redBaseFix is a fix-main story's slug, its red's short sha the match.
var redBaseFix = regexp.MustCompile(`^` + redBaseFixPrefix + `([0-9a-f]{7})$`)

// redBaseCheck is one red check as red_names_only leaves it: its name, then its conclusion.
var redBaseCheck = regexp.MustCompile(`^(.*) \((` + redBaseConclusions + `)\)$`)

// redBaseShut and redBaseRed match the start of RedBase's two refusals for a base that is closed, not one
// that cannot be read: redBaseOpen's, its base and repo the matches, and redBaseCI's red head, its base.
var (
	redBaseShut = regexp.MustCompile(`^` + redBaseFixPrefix + `[0-9a-f]{7}(?: and ` + redBaseFixPrefix + `[0-9a-f]{7})* is open, as (\S+) of (\S+) went red: `)
	redBaseRed  = regexp.MustCompile(`^(\S+) is red at [0-9a-f]{7}: `)
)

// RedBaseRefused reads why, the outcome of a merge line in events.tsv, back: the base, and ok, when it is
// RedBase's refusal for a red head or an open fix-main story. repo is the base's, "" for a red head's,
// whose line names none. A refusal for a read that failed is not ok: that merge can run again at once.
func RedBaseRefused(why string) (base, repo string, ok bool) {
	if m := redBaseShut.FindStringSubmatch(why); m != nil {
		return m[1], m[2], true
	}
	if m := redBaseRed.FindStringSubmatch(why); m != nil {
		return m[1], "", true
	}
	return "", "", false
}

// RedBaseIn is the PR red_base judges: its repo and base, its slug (Target), its item in review's file
// ("" for none), the board's path, events.tsv's path, and Key, MainKey's key for the repo and base.
type RedBaseIn struct {
	Repo, Base, Target, Item, Board, Events, Key string
}

// RedBaseReads are red_base's reads.
type RedBaseReads struct {
	// KeyReds is key_reds <key> [live]: the shas of the key's main-red lines, with live only those no
	// main-green has cleared. An events.tsv that is not there holds none; one that is there and
	// cannot be read is the error.
	KeyReds func(key string, live bool) ([]string, error)
	// IsFile is [[ -f <path> ]].
	IsFile func(path string) bool
	// Read is net_read <seconds> <code> <form> <args>...: o's bound and code (o.Nap unset), gh or
	// ci_gate as form, NetRead's last try.
	Read func(o NetReadOpts, form string, args ...string) NetTry
	// CIData is ci_data over text as $( ) gives it, and RedNamesOnly red_names_only.
	CIData, RedNamesOnly func(text string) string
	// Stderr takes ci_gate's stderr, as net_read printed it there.
	Stderr io.Writer
}

// RedBase is red_base: why the PR may not merge into its base now, or "". A fix-main story's PR is
// the fix, and goes on: its slug is fix-main-<short sha>, its item a story, and the key has a main-red
// for a sha that starts with it. Any other PR refuses when:
//   - a fix-main story is on the board for a red of the key that no main-green has cleared: the line
//     names the story;
//   - else a check the base requires is red at its head: ci_gate base lists the head's red checks
//     (every check run and commit status on it, so a scheduled workflow's run counts as a push run's
//     does, but not a Dependabot update's: dependabot.go), and ci_gate required, read only when one is red, says which of them count
//     (RedBaseRequired). The line names the head and those checks, URLs off. A head red only on
//     checks the base does not require goes on, as no story would ever turn it green.
//
// An events.tsv that cannot be read refuses, as does a head, its CI or a red head's required checks
// that cannot be read, each saying so. A head that is pending, or has no check run or status yet,
// goes on, as a green one does. It records nothing: merge's refusal path records the line.
func RedBase(in RedBaseIn, r RedBaseReads) string {
	own, open, err := RedBaseFix(in, r.KeyReds, r.IsFile)
	if err != nil {
		return "cannot tell whether a fix-main story is open for " + in.Base + ": " + in.Events + " cannot be read; run swarm.sh merge again once it can"
	}
	if own {
		return ""
	}
	if open != "" {
		return open + " is open, as " + in.Base + " of " + in.Repo + " went red: nothing but a fix-main story's PR merges into " +
			in.Base + " until that fix lands and CI there is green; run swarm.sh merge again then"
	}
	sha, why := redBaseHead(in, r)
	if why != "" {
		return why
	}
	return redBaseCI(in, r, sha)
}

// RedBaseFix is the part of red_base that reads no CI, over RedBaseReads' KeyReds and IsFile: own is
// whether in is the PR of a fix-main story of its base, which goes on whatever the base's CI, and open
// names each live red's fix-main story on the board, joined by " and ", or "" for none or an own PR. The
// error is keyReds'.
func RedBaseFix(in RedBaseIn, keyReds func(key string, live bool) ([]string, error), isFile func(path string) bool) (own bool, open string, err error) {
	reds, err := keyReds(in.Key, false)
	if err != nil {
		return false, "", err
	}
	live, err := keyReds(in.Key, true)
	if err != nil {
		return false, "", err
	}
	if fix := redBaseFix.FindStringSubmatch(in.Target); fix != nil && strings.HasPrefix(in.Item, in.Board+redBaseStories) &&
		slices.ContainsFunc(reds, func(s string) bool { return cutRunes(s, shortSHA) == fix[1] }) {
		return true, "", nil
	}
	var stories []string
	for _, s := range live {
		if story := redBaseFixPrefix + cutRunes(s, shortSHA); fullSHA.MatchString(s) && isFile(in.Board+redBaseStories+story+".md") {
			stories = append(stories, story)
		}
	}
	return false, strings.Join(stories, " and "), nil
}

// redBaseHead is the base's head sha, read as gh_answer merge_gh runs it ("/" in the base quoted, as
// release/x is one ref), or why it cannot be read: the last line of what the read printed (gh's
// stderr only when it failed).
func redBaseHead(in RedBaseIn, r RedBaseReads) (sha, why string) {
	got := r.Read(NetReadOpts{Seconds: redBaseHeadWait, AnyCode: true}, "gh",
		"api", "--jq", ".sha", "repos/"+in.Repo+"/commits/"+strings.ReplaceAll(in.Base, "/", "%2F"))
	out := redBaseTrim(got.Stdout)
	if got.Code != 0 {
		if out != "" {
			out += "\n"
		}
		out = redBaseTrim(out + got.Stderr)
	}
	sha = out[strings.LastIndex(out, "\n")+1:]
	if got.Code == 0 && fullSHA.MatchString(sha) {
		return sha, ""
	}
	line := r.CIData(sha)
	if got.Code == NetCut {
		line = "no answer within " + strconv.Itoa(redBaseHeadWait) + " s"
	}
	if line == "" {
		line = "gh exited " + strconv.Itoa(got.Code) + " with no line"
	}
	return "", "cannot tell whether " + in.Base + " is green: its head cannot be read: " + line + redBaseAgain
}

// redBaseCI is ci_gate base at sha, and ci_gate required when it is red: the refusal, or "".
func redBaseCI(in RedBaseIn, r RedBaseReads, sha string) string {
	at := "cannot tell whether " + in.Base + " is green at " + cutRunes(sha, shortSHA) + ": "
	got := redBaseGate(r, "base", in.Repo, sha, in.Base)
	switch got.Code {
	case ciOK, redBasePending:
		return ""
	case ciRed:
		checks := r.RedNamesOnly(redBaseFirst(got.Stdout))
		req := redBaseGate(r, "required", in.Repo, in.Base)
		if req.Code != 0 {
			return at + r.CIData(checks) + " is red there, and the checks " + in.Base + " requires cannot be read: " +
				redBaseWhy(r, req, "ci_gate required") + redBaseAgain
		}
		hard := r.CIData(RedBaseRequired(checks, redBaseTrim(req.Stdout)))
		if hard == "" {
			return ""
		}
		return in.Base + " is red at " + cutRunes(sha, shortSHA) + ": " + hard + "; nothing but a fix-main story's PR merges into " +
			in.Base + " until CI there is green; run swarm.sh merge again then"
	}
	return at + redBaseWhy(r, got, "ci_gate base") + redBaseAgain
}

// redBaseGate is net_read BASE_CI_WAIT CI_GATE_ERROR ci_gate <args>, its stderr on r.Stderr.
func redBaseGate(r RedBaseReads, args ...string) NetTry {
	got := r.Read(NetReadOpts{Seconds: redBaseCIWait, Code: ciError}, "ci_gate", args...)
	_, _ = io.WriteString(r.Stderr, got.Stderr)
	return got
}

// redBaseWhy is why a ci_gate read failed: its first line through ci_data, less ci_gate's "error ",
// "no answer within" its bound for one that was cut, or that the form exited so with no line.
func redBaseWhy(r RedBaseReads, got NetTry, form string) string {
	if got.Code == NetCut {
		return "no answer within " + strconv.Itoa(redBaseCIWait) + " s"
	}
	if why := strings.TrimPrefix(r.CIData(redBaseFirst(got.Stdout)), redBaseErrorWord); why != "" {
		return why
	}
	return form + " exited " + strconv.Itoa(got.Code)
}

// RedBaseRequired is red_required: those of checks (red_names_only's line, joined by "; ") that the
// base requires, each a line of required, or all of them when it requires none. One whose conclusion
// is not in redBaseConclusions has no name to compare, so it counts.
func RedBaseRequired(checks, required string) string {
	if required == "" {
		return checks
	}
	names := strings.Split(required, "\n")
	var hard []string
	for c := range strings.SplitSeq(checks, "; ") {
		if m := redBaseCheck.FindStringSubmatch(c); m != nil && !slices.Contains(names, m[1]) {
			continue
		}
		hard = append(hard, c)
	}
	return strings.Join(hard, "; ")
}

// redBaseTrim is s with its trailing newlines cut, as $( ) cuts them.
func redBaseTrim(s string) string { return strings.TrimRight(s, "\n") }

// redBaseFirst is the first line of s as $( ) gives it.
func redBaseFirst(s string) string {
	s = redBaseTrim(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
