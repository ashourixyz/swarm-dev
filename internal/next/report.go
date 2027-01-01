package next

// report.go is swarm.sh next's report as it moves to Go, rule for rule from bin/lib/board.sh:
// next_report's order and its one write (Report), next_seen (Seen), unlisted_prs (Unlisted) and
// next_lines (Lines), which status prints. Nothing runs it yet: every read the report makes past
// these comes in as a func in ReportDeps, so the step, conduct_ready, the queued lines, the report's
// window and the idle lines stay their own stories'.

import (
	"context"
	"encoding/json"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/ghrest"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// UnlistedLimit is the most open PRs of the gh user's one list Unlisted reads (UNLISTED_LIMIT).
const UnlistedLimit = 1000

// The step kinds Report starts conduct_ready after, as the step's first word and its space.
const (
	reportWaitStep    = "wait "
	reportNoAgentStep = "no-agent "
)

// The warning Report adds after conduct_ready's lines when it fails, around its exit code.
const (
	reportStartFailed    = "warning: starting conductors for ready work failed (exit "
	reportStartFailedEnd = ")"
)

// reportNoAgentLine starts each no-agent: line of the agent read, the lines Seen keeps.
const reportNoAgentLine = "no-agent: "

// reportStepHead is how many of the step's lines come before the queued lines: the step and its why.
const reportStepHead = 2

// The exit codes Unlisted names for a gh run that did not exit, as within gives them: 127 when it
// could not start, and 128 plus the signal that killed it.
const (
	reportNoStartExit = 127
	reportSignalBase  = 128
	// reportCutExit is within's exit for a read the deadline cut, which bash took for a cut whatever
	// ended the read: a gh that exited 142, or one SIGALRM killed (128 plus 14), was named cut too.
	reportCutExit = 142
)

// Unlisted's lines: the not-checked line around its why, each why, and the line for an unlisted PR
// around its URL and head branch.
const (
	reportUnlistedNotChecked = "unlisted: not checked: open PRs of yours that no story or epic lists ("
	reportUnlistedNotEnd     = ")"
	reportUnlistedGraphQL    = "gh pr list"
	reportUnlistedREST       = "gh api"
	reportUnlistedCut        = " cut at "
	reportUnlistedCutEnd     = " s"
	reportUnlistedFailed     = " failed, exit "
	reportUnlistedNoList     = reportUnlistedGraphQL + " gave no list of PRs"
	reportUnlistedHead       = "unlisted: "
	reportUnlistedBranch     = " ("
	reportUnlistedWhy        = "): no story or epic lists it; list it under the kind: lead story that covers it with swarm.sh review <slug> "
	reportUnlistedThen       = ", then swarm.sh merge "
	reportUnlistedEnd        = "; with none, it waits on the user"
)

// The head branches swarm-dev opens PRs from, which Unlisted never names: a story's, a board PR's and
// a release's.
var reportOwnHeads = []string{"story/", "board/", "release/v"}

// reportPRURL is the form of a PR's URL Unlisted takes, the whole URL, as the inline python3's
// re.fullmatch took it.
var reportPRURL = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pull/[0-9]+$`)

// The keys of each PR in gh's list.
const (
	reportKeyURL  = "url"
	reportKeyHead = "headRefName"
	// reportUnlistedFields is what Unlisted reads of each PR, as --json takes it.
	reportUnlistedFields = reportKeyURL + "," + reportKeyHead
)

// ReportStep is what next_step left for the report: the lines it printed (the step, its why, then any
// more) and the globals it set.
type ReportStep struct {
	Lines []string
	// ReleaseHeld is RELEASE_HELD: the release-held: line, or "" when there is none.
	ReleaseHeld string
	// NoAgent is NEXT_NO_AGENT: the no-agent: line the step named, or "".
	NoAgent string
	// NoAgentChecked is NO_AGENT_CHECKED: the agent read ran and worked.
	NoAgentChecked bool
	// NoAgentNow is NO_AGENT_NOW: that read's lines.
	NoAgentNow []string
}

// ReportDeps is what Report reads. Every func must be set. A func that gives lines gives what its
// bash function printed, a line each.
type ReportDeps struct {
	// HerdrEnv is HERDR_ENV=1: next runs inside herdr.
	HerdrEnv bool
	// Step is next_step. Its error stops next, and Report prints nothing.
	Step func() (ReportStep, error)
	// Prompts is PromptLines over wait --lead's queue: the prompt: lines of agents still stopped.
	Prompts func() []string
	// Queued is next_queued: every working conductor's queued: lines.
	Queued func() []string
	// Running is running_conductors: this project's conductors in herdr, a name a line.
	Running func() []string
	// ConductReady is conduct_ready: the lines it printed and its exit code.
	ConductReady func() ([]string, int)
	// ConductReview is ConductDeps.ConductReview: the starts for groups in review with no conductor,
	// its lines and its exit code as ConductReady's.
	ConductReview func() ([]string, int)
	// Holds is lead_hold_lines: the lead-hold: lines.
	Holds func() []string
	// Unlisted is unlisted_prs (Unlisted, wired to the report's window).
	Unlisted func() []string
	// Skipped is report_skipped: the skipped line, or "".
	Skipped func() string
	// Idle is idle_lines, given the step's first line.
	Idle func(step string) []string
	// Bottleneck is lead_bottleneck, given the step's lines (st.Lines, so its also: lines) and the idle lines.
	Bottleneck func(step string, idle []string) []string
	// Store and SeenFile are where Seen keeps the no-agent: lines next named (.swarm/lead/next-seen).
	Store    iface.StampStore
	SeenFile string
	// Out is next's stdout.
	Out io.Writer
}

// Report is next_report after its front lines: next's step and the lines after it, worked out first
// and written to Out in one write, whose error is dropped, so a reader that stops after the step
// (`next | head -1`) leaves next exiting 0. The reads run in next_report's order: the step, the
// queued lines, Seen, conduct_ready, the unlisted lines, the skipped line, the holds, then the idle
// and bottleneck lines; the prompt: lines, which bash's next never printed, are read after the step.
// It prints, a line each:
//   - the step's first two lines: the step and its why;
//   - the prompt: lines of agents wait --lead found stopped and still there (Prompts), so a lead that
//     only runs next sees an agent waiting on a question;
//   - after a wait step, or a no-agent step inside herdr while a conductor runs, conduct_ready's lines,
//     and its warning when it fails (it starts conductors for ready work, so it runs after no other step);
//   - after any other step inside herdr, ConductReview's lines and its warning when it fails: the starts
//     for each group with a story in review that a review agent has still to act on and no conductor,
//     as only a conductor starts that review agent;
//   - every working conductor's queued: lines, after any step;
//   - the step's third and later lines;
//   - the release-held: line, the lead-hold: lines, the unlisted: lines and the skipped line;
//   - the idle: lines, then the bottleneck line.
//
// Each read's lines are taken as $( ) takes them, the empty lines at their end cut off. A write to a
// closed pipe on stdout kills a Go program unless it ignores SIGPIPE, as bash's subshell did with its
// PIPE trap: the entry that wires Out to stdout ignores it, so the dropped error is all that is left.
func Report(d ReportDeps) error {
	st, err := d.Step()
	if err != nil {
		return err
	}
	step := reportText(st.Lines)
	prompts := reportText(d.Prompts())
	queued := reportText(d.Queued())
	Seen(d.Store, d.SeenFile, d.HerdrEnv, st)
	start := d.ConductReady
	if !strings.HasPrefix(step, reportWaitStep) &&
		!(strings.HasPrefix(step, reportNoAgentStep) && d.HerdrEnv && reportText(d.Running()) != "") {
		start = nil
		if d.HerdrEnv {
			start = d.ConductReview
		}
	}
	if start != nil {
		lines, code := start()
		started := reportText(lines)
		if code != 0 {
			started = reportJoin(started, reportStartFailed+strconv.Itoa(code)+reportStartFailedEnd)
		}
		queued = reportJoin(started, queued)
	}
	queued = reportJoin(prompts, queued)
	unlisted := reportText(d.Unlisted())
	skipped := reportText([]string{d.Skipped()})
	if queued != "" {
		head, rest := reportSplit(step)
		step = reportJoin(head+"\n"+queued, rest)
	}
	holds := reportText(d.Holds())
	for _, s := range []string{st.ReleaseHeld, holds, unlisted, skipped} {
		if s != "" {
			step += "\n" + s
		}
	}
	first, _, _ := strings.Cut(step, "\n")
	idle := reportText(d.Idle(first))
	bottleneck := reportText(d.Bottleneck(reportText(st.Lines), reportLines(idle)))
	idle = reportJoin(idle, bottleneck)
	out := step + "\n"
	if idle != "" {
		out += idle + "\n"
	}
	_, _ = io.WriteString(d.Out, out) // a reader that stopped early is no error of next's
	return nil
}

// Seen is next_seen: inside herdr, it adds the no-agent: line the step named to the file (next-seen),
// and after an agent read that worked it keeps only the lines that read still has, so a line that
// leaves (an agent came back, a hold) is named again if it comes back. With no line named and no
// read that worked, or with no file there, it leaves the file as it is. It writes a temp file beside
// the file and renames it over it; a write that fails is dropped, the temp file removed, so next still
// prints its step. With nothing to keep and no line named, the file holds one empty line, as bash's
// printf leaves it.
func Seen(store iface.StampStore, file string, herdrEnv bool, st ReportStep) {
	if !herdrEnv || (st.NoAgent == "" && (!st.NoAgentChecked || !store.IsFile(file))) {
		return
	}
	keep := ""
	if data, err := store.ReadFile(file); err == nil {
		keep = reportText([]string{string(data)})
	}
	if st.NoAgentChecked {
		keep = reportSeenKept(keep, st.NoAgentNow)
	}
	data := ""
	for _, s := range []string{keep, st.NoAgent} {
		if s != "" {
			data += s + "\n"
		}
	}
	if data == "" {
		data = "\n"
	}
	if store.MkdirAll(path.Dir(file)) != nil {
		return
	}
	tmp, err := store.CreateTemp(file, []byte(data))
	if err != nil {
		return
	}
	if store.Rename(tmp, file) != nil {
		_ = store.Remove(tmp) // the rename failed: the temp file is all there is to clean
	}
}

// reportSeenKept is the lines of keep that are, whole, a no-agent: line of now, in keep's order.
func reportSeenKept(keep string, now []string) string {
	live := map[string]bool{}
	for _, l := range now {
		if strings.HasPrefix(l, reportNoAgentLine) {
			live[l] = true
		}
	}
	var kept []string
	for _, l := range strings.Split(keep, "\n") {
		if live[l] {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// UnlistedDeps is what Unlisted reads.
type UnlistedDeps struct {
	// Origin is the project's origin URL, or "" when it has none.
	Origin string
	// Repo is the owner/repo Origin names on GitHub, or "" when it names none, and REST is set for a
	// list by REST in place of GraphQL. One GitHub's hourly limit refused is read by REST too.
	// With no Repo no list is read by REST.
	Repo string
	REST bool
	// Host runs gh.
	Host iface.CodeHost
	// Window is the report's window, whose deadline bounds the gh read.
	Window reportwindow.Window
	// Now is the time, from internal/clock.
	Now func() time.Time
	// Kept is the report cache's answer to a gh read, when it keeps one (kept_read), or nil for
	// no cache. A kept answer is taken even past the deadline, as it costs no read.
	Kept func(args []string) ([]byte, bool)
	// Prs is the prs: value of every story and epic on the board, as fm gives it.
	Prs func() []string
}

// UnlistedArgs is the gh read Unlisted makes for origin (unlisted_read): the gh user's open PRs in
// it, each with its URL and head branch.
func UnlistedArgs(origin string) []string {
	return []string{"pr", "list", "-R", origin, "--author", "@me", "--state", "open",
		"--limit", strconv.Itoa(UnlistedLimit), "--json", reportUnlistedFields}
}

// Unlisted is unlisted_prs: next's unlisted: lines, one per open PR in the project's origin that the
// gh user opened, whose head is no story/*, board/* or release/v* branch, and whose URL no story or
// epic lists on its prs: line (the match merge_pr makes). swarm.sh merge refuses such a PR, so without
// the line it waits unseen. One gh read (UnlistedArgs), or by REST the user's login and the open list's
// pages (ghrest's OpenPRs), each the cache's kept answer when there is one, else within the window's
// deadline. A check that cannot run gives one `unlisted: not checked: <what>
// (<why>)` line, never nothing: a read that fails or is cut at the deadline, or an answer that is not a
// list of PRs, each with a URL of github.com's PR form and a head branch with no space or control
// character in it. A project with no origin gives no line and no gh read.
func Unlisted(d UnlistedDeps) []string {
	if d.Origin == "" {
		return nil
	}
	out, why := reportUnlistedList(d)
	var rows [][2]string
	if why == "" {
		var ok bool
		if rows, ok = reportUnlistedRows(out); !ok {
			why = reportUnlistedNoList
		}
	}
	if why != "" {
		return []string{reportUnlistedNotChecked + why + reportUnlistedNotEnd}
	}
	if len(rows) == 0 {
		return nil
	}
	listed := " " + strings.Join(d.Prs(), " ") + " "
	var lines []string
	for _, r := range rows {
		url, head := r[0], r[1]
		if strings.Contains(listed, " "+url+" ") {
			continue
		}
		lines = append(lines, reportUnlistedHead+url+reportUnlistedBranch+head+reportUnlistedWhy+url+
			reportUnlistedThen+url+reportUnlistedEnd)
	}
	return lines
}

// reportKept is kept's answer to args, when kept is set and has one.
func reportKept(kept func([]string) ([]byte, bool), args []string) ([]byte, bool) {
	if kept == nil {
		return nil, false
	}
	return kept(args)
}

// reportUnlistedHost is Unlisted's gh: each read is the cache's kept answer, else one run within the
// window's deadline. A read with no time left never starts, and is cut like one the deadline stops.
type reportUnlistedHost struct{ d UnlistedDeps }

// Run gives gh's answer to args.
func (h reportUnlistedHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if kept, ok := reportKept(h.d.Kept, args); ok {
		return iface.GhResult{Stdout: kept}
	}
	bound, ok := h.d.Window.Left(h.d.Now())
	if !ok {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	return h.d.Host.Run(ctx, args...)
}

// reportUnlistedList is the list of the user's open PRs as gh pr list gives it, or why there is none.
func reportUnlistedList(d UnlistedDeps) ([]byte, string) {
	ctx, host := context.Background(), reportUnlistedHost{d}
	list := ghrest.OpenPRs{Host: host, Repo: d.Repo, Fields: reportUnlistedFields, Mine: true}
	res, rest := list.ListOr(ctx, d.REST && d.Repo != "", func() iface.GhResult { return host.Run(ctx, UnlistedArgs(d.Origin)...) })
	read, code := reportUnlistedGraphQL, res.Exit
	if rest {
		read = reportUnlistedREST
	}
	switch {
	case res.CutShort:
		code = reportCutExit
	case res.NoStart != nil:
		code = reportNoStartExit
	case res.Signal != 0:
		code = reportSignalBase + res.Signal
	}
	switch code {
	case 0:
		return res.Stdout, ""
	case reportCutExit:
		return nil, read + reportUnlistedCut + strconv.Itoa(d.Window.Seconds) + reportUnlistedCutEnd
	}
	return nil, read + reportUnlistedFailed + strconv.Itoa(code)
}

// reportUnlistedRows is each PR of gh's answer whose head is not one of reportOwnHeads, as its URL
// and head, in the answer's order; false when the answer is no JSON list of PRs, or one PR has no
// URL of reportPRURL's form or no head of reportHeadOK's.
func reportUnlistedRows(out []byte) ([][2]string, bool) {
	var prs []map[string]any
	if json.Unmarshal(out, &prs) != nil || prs == nil {
		return nil, false
	}
	var rows [][2]string
	for _, p := range prs {
		url, uok := p[reportKeyURL].(string)
		head, hok := p[reportKeyHead].(string)
		if !uok || !hok || !reportPRURL.MatchString(url) || !reportHeadOK(head) {
			return nil, false
		}
		own := false
		for _, h := range reportOwnHeads {
			own = own || strings.HasPrefix(head, h)
		}
		if !own {
			rows = append(rows, [2]string{url, head})
		}
	}
	return rows, true
}

// reportHeadOK is true for a head branch of one character or more with no space and no control
// character below 0x20 in it: python3's re.fullmatch(r"[^\s\x00-\x1f]+"), \s being Unicode's spaces.
func reportHeadOK(head string) bool {
	if head == "" {
		return false
	}
	for _, r := range head {
		if r < ' ' || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// LinesDeps is what Lines reads.
type LinesDeps struct {
	// Step is next_step.
	Step func() (ReportStep, error)
	// Holds is lead_hold_lines.
	Holds func() []string
}

// Lines is next_lines, what status shows of next: the step's lines, then its release-held: line when
// it has one, then the lead-hold: lines. The step's error is Lines'.
func Lines(d LinesDeps) ([]string, error) {
	st, err := d.Step()
	if err != nil {
		return nil, err
	}
	lines := append([]string(nil), st.Lines...)
	if st.ReleaseHeld != "" {
		lines = append(lines, st.ReleaseHeld)
	}
	return append(lines, d.Holds()...), nil
}

// reportText is lines as $( ) takes what printed them: joined by newlines, every newline at the end
// cut off.
func reportText(lines []string) string {
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// reportLines is text's lines, none for "".
func reportLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// reportJoin is a and b on lines of their own, either left out when it is "".
func reportJoin(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n" + b
}

// reportSplit is the step's first reportStepHead lines, and the rest, as sed -n 1,2p and '3,$p'
// give them.
func reportSplit(step string) (string, string) {
	lines := strings.Split(step, "\n")
	if len(lines) <= reportStepHead {
		return step, ""
	}
	return reportText(lines[:reportStepHead]), reportText(lines[reportStepHead:])
}

// The lead queue's prompt: lines, as prompt_lines (bin/lib/lifecycle.sh) writes them into wait
// --lead's seen file: `prompt: <agent> (<kind>)[ waiting <N> min], exit: <exit>`.
const (
	reportPromptHead    = "prompt: "
	reportPromptKind    = " ("
	reportPromptKindEnd = ")"
	reportPromptExit    = ", exit: "
	reportPromptWaiting = " waiting "
	reportPromptMin     = " min"
	// reportPromptAsk is the kind of a stop on a question or a dialog, the one kind whose record
	// keeps when it was first found, and so the one whose line names its wait.
	reportPromptAsk = "prompt"
	// reportPromptManual is manual mode, a state wait --lead carries while the agent works.
	reportPromptManual = "manual"
	// reportPromptCarry is the row key of a working agent whose last read found manual mode.
	reportPromptCarry = "carry"
	// reportPromptNoWork is a row key's work when no own work was found in the session log.
	reportPromptNoWork = "-"
	reportPromptSep    = ":"
)

// The fields of a line of wait --lead's stuck record: agent, pane, key, kind, read time and, for a
// prompt, when the stop was first found.
const (
	reportStuckPane   = 1
	reportStuckKey    = 2
	reportStuckKind   = 3
	reportStuckSince  = 5
	reportStuckFields = 6
	reportStuckMin    = 5
)

// reportSecondsPerMinute turns question_minutes into seconds.
const reportSecondsPerMinute = 60

// PromptIn is what PromptLines reads. Every field comes from a file or a read the wiring made.
type PromptIn struct {
	// Seen is wait --lead's queue at its last read (.swarm/lead/seen).
	Seen []byte
	// Stuck is wait --lead's stuck record (.swarm/lead/stuck): one line per agent it read.
	Stuck []byte
	// Rows is stuckrows.Rows' rows over this run's herdr list, `<agent>\t<pane>\t<key>` each: the agents
	// herdr shows stopped in a pane this project opened, each keyed by its status and newest own work.
	Rows []string
	// Checked is true when Rows came from a herdr list that worked. With false, no line is dropped.
	Checked bool
	// Now is the time in epoch seconds, from internal/clock.
	Now int64
	// QuestionMinutes is the question_minutes setting.
	QuestionMinutes int
}

// reportStuck is one agent's line in the stuck record.
type reportStuck struct {
	name, pane, key, kind, since string
}

// PromptLines is the prompt: lines next prints after the step's why: each one wait --lead's queue
// holds, with the same text and exit, while the agent still sits at that stop. It starts no read of
// its own: the queue and the stuck record are wait --lead's, and the rows come from the herdr list
// next already read. With Checked, a line goes when the agent has moved on: no stuck record for it, a
// record of another kind, no row for the record's pane (herdr shows it working or gone), or a row whose
// newest own work is known and differs from the record's (it did work since, so it was answered; after
// a prompt record with no work found, only work later than its first-found time counts). A
// manual line stays while herdr lists the agent in that pane, working (a carry row) or stopped after
// more turns, since only a pane read ends manual mode. A prompt stop the record first found
// question_minutes or more ago reads `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`, N the
// whole periods of question_minutes it has waited, as prompt_lines words it. Without Checked every
// queue line stays, as wait --lead keeps LEAD_SEEN's when it cannot check (internal/leadprompt's promptSeen).
func PromptLines(in PromptIn) []string {
	stuck := reportStuckRecords(in.Stuck)
	rows := map[[2]string]string{}
	for _, r := range in.Rows {
		if f := strings.Split(r, "\t"); len(f) == 3 {
			rows[[2]string{f[0], f[1]}] = f[2]
		}
	}
	var out []string
	for _, l := range strings.Split(string(in.Seen), "\n") {
		name, kind, exit, ok := reportPromptParse(l)
		if !ok {
			continue
		}
		rec, has := stuck[name]
		if in.Checked && !reportPromptStands(rec, has, kind, rows) {
			continue
		}
		if kind == reportPromptAsk {
			l = reportPromptHead + name + reportPromptKind + kind + reportPromptKindEnd +
				reportPromptWaited(rec, has, in.Now, in.QuestionMinutes) + reportPromptExit + exit
		}
		out = append(out, l)
	}
	return out
}

// reportPromptParse is a queue line's agent, kind and exit, and true when it is a prompt: line.
func reportPromptParse(l string) (name, kind, exit string, ok bool) {
	rest, isPrompt := strings.CutPrefix(l, reportPromptHead)
	head, exit, hasExit := strings.Cut(rest, reportPromptExit)
	name, after, hasKind := strings.Cut(head, reportPromptKind)
	kind, _, closed := strings.Cut(after, reportPromptKindEnd)
	if !isPrompt || !hasExit || !hasKind || !closed || name == "" || strings.Contains(name, " ") {
		return "", "", "", false
	}
	return name, kind, exit, true
}

// reportPromptStands is true while the agent still sits at the stop its record names: a record of the
// line's kind and a row for its pane, whose work is the record's or unknown (-), or, for a record with
// no work found then, work no later than when the prompt was first found. A manual line needs only the row, a
// carry row or any other.
func reportPromptStands(rec reportStuck, has bool, kind string, rows map[[2]string]string) bool {
	if !has || rec.kind != kind {
		return false
	}
	key, listed := rows[[2]string{rec.name, rec.pane}]
	if !listed {
		return false
	}
	// Manual mode is a state, not a stop: a turn since leaves it on, and only a pane read ends it.
	if kind == reportPromptManual {
		return true
	}
	if key == reportPromptCarry {
		return false
	}
	// No own work found now (no log, or a read that failed) is no sign of work since, as for
	// prompt_lines' new stop.
	work, was := reportPromptWork(key), reportPromptWork(rec.key)
	if work == reportPromptNoWork || work == was {
		return true
	}
	// A prompt record with no work found when the stop was first found: only work after that is work
	// since. The record's read time is no such mark, as a read that failed moves it too. A record of
	// another kind keeps no such time, so any work found counts, as prompt_lines' new stop takes it.
	return was == reportPromptNoWork && !reportPromptAfter(work, rec.since)
}

// reportPromptAfter is true unless work and since are both epoch seconds and work is no later.
func reportPromptAfter(work, since string) bool {
	w, werr := strconv.ParseInt(work, 10, 64)
	s, serr := strconv.ParseInt(since, 10, 64)
	return werr != nil || serr != nil || w > s
}

// reportPromptWork is a key's newest own work: the part after its status, or the whole key with none.
func reportPromptWork(key string) string {
	_, work, found := strings.Cut(key, reportPromptSep)
	if !found {
		return key
	}
	return work
}

// reportPromptWaited is ` waiting <N> min` for a prompt stop first found question_minutes or more ago,
// N rounded down to whole periods of question_minutes, else "".
func reportPromptWaited(rec reportStuck, has bool, now int64, minutes int) string {
	if !has || rec.kind != reportPromptAsk || minutes <= 0 {
		return ""
	}
	if rec.since == "" || strings.Trim(rec.since, "0123456789") != "" {
		return ""
	}
	since, err := strconv.ParseInt(rec.since, 10, 64)
	period := int64(minutes) * reportSecondsPerMinute
	if err != nil || now-since < period {
		return ""
	}
	return reportPromptWaiting + strconv.FormatInt((now-since)/period*int64(minutes), 10) + reportPromptMin
}

// reportStuckRecords is each agent's last line in the stuck record, by its name: the 5-field lines of
// a kind with no first-found time, and the 6-field lines of a prompt.
func reportStuckRecords(data []byte) map[string]reportStuck {
	out := map[string]reportStuck{}
	for _, l := range strings.Split(string(data), "\n") {
		f := strings.Split(l, "\t")
		if len(f) < reportStuckMin || len(f) > reportStuckFields {
			continue
		}
		rec := reportStuck{name: f[0], pane: f[reportStuckPane], key: f[reportStuckKey], kind: f[reportStuckKind]}
		if len(f) == reportStuckFields {
			rec.since = f[reportStuckSince]
		}
		out[f[0]] = rec
	}
	return out
}
