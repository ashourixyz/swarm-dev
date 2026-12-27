package main

// prompt_lines.go holds two entries bash runs (bin/lib/lifecycle.sh): _prompt-lines is prompt_lines,
// wait --lead's prompt: lines, and _resend-busy is resend_busy, which resend_pass asks before it reads
// an agent's pane and again before an Enter. Their rules are internal/leadprompt's and
// internal/noagent's procs.go. This file hands _prompt-lines its reads:
//   - herdr's agent list on stdin, with whether herdr answered, own_panes, CO_WRITER_ROLES, the backlog
//     conductor's name, NO_AGENT_ASKS, question_minutes, RESEND_HERDR_WAIT, the seconds left before
//     LEAD_READ_DEADLINE and the reads folder as arguments, and the file holding poll_ps' list when
//     resend_pass read one this poll;
//   - .swarm/lead's stuck, seen and manual records, the reads folder and agents.tsv through the store;
//   - in-process: the candidates (stuck_rows.go's run), each read's kind (stuck_kinds.go's run) and
//     no_agent_exit (no_agent.go's wire);
//   - ps through the herdr adapter's ProcessesWide, only when no list was handed in and a candidate
//     needs it, and each pane read through its ReadPane, within RESEND_HERDR_WAIT;
//   - upgrade_holder in-process (internal/pidlock's UpgradeHolder, its ps read pid_lock.go's), only
//     while .swarm/upgrade.pid is a file;
//   - manual_slug with is_builder through the _lead-reads bridge, and lead_sleep_exit through
//     _lead-starts, each asked only when a line needs it.
//
// A bridge read that fails gives the answer that hands the stop to a person, never one that closes a
// pane or restarts an agent, and says so on stderr: no manual-slug answer is a builder of no ready
// story, and no sleep-exit answer has the lead read the pane before it resumes the agent.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadprompt"
	"github.com/redscaresu/swarm-dev/internal/noagent"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

// The entries.
const (
	promptLinesEntry     = "_prompt-lines"
	promptLinesBusyEntry = "_resend-busy"
)

// _prompt-lines' arguments: <listed> <own panes> <roles> <backlog> <asks> <question minutes> <read
// seconds> <seconds left> <reads dir>, then the ps file or none.
const (
	promptLinesArgs  = 9
	promptLinesUsage = promptLinesEntry + " takes <listed> <own panes> <roles> <backlog> <asks> <question minutes> <read seconds> <seconds left> <reads dir> [<ps file>]"
)

// _resend-busy's arguments: <asks> <name>, then the backlog flag or none; and the flag's one value.
const (
	promptLinesBusyArgs  = 2
	promptLinesBusyFlag  = "1"
	promptLinesBusyUsage = promptLinesBusyEntry + " takes <asks> <name> [" + promptLinesBusyFlag + "]"
)

// The exits _resend-busy gives: 0 while a delivery to the agent runs, promptLinesNotBusy while none
// does, and promptLinesBusyUnread when it could not tell (exitUsage too), which resend_busy reads as
// busy.
const (
	promptLinesNotBusy    = 1
	promptLinesBusyUnread = 2
)

// The .swarm/lead files the prompt: lines keep: stuck, and bash's LEAD_SEEN and LEAD_MANUAL.
const (
	promptLinesLeadDir = "/.swarm/lead"
	promptLinesStuck   = promptLinesLeadDir + "/stuck"
	promptLinesSeen    = promptLinesLeadDir + "/seen"
	promptLinesManual  = promptLinesLeadDir + "/manual"
)

// promptLinesPsColumns is poll_ps' one column, the command line alone (ps -A -ww -o command=).
const promptLinesPsColumns = "command="

// promptLinesBedrock is the setting bedrock_on read, and promptLinesOn the values that turn it on, as
// agent_env_names (bin/lib/agents.sh) reads them.
const promptLinesBedrock = "CLAUDE_CODE_USE_BEDROCK"

var promptLinesOn = []string{"1", "true"}

// agents.tsv's columns manual_mark read: the agent's name (awk's $3) and its session ($7).
const (
	promptLinesNameCol    = 2
	promptLinesSessionCol = 6
)

func init() {
	register(promptLinesEntry, entry{needsFrame: true, run: promptLinesCmd})
	register(promptLinesBusyEntry, entry{needsFrame: true, run: promptLinesBusyCmd})
}

// promptLinesQuery is _prompt-lines' arguments.
type promptLinesQuery struct {
	listed          bool
	own, roles      string // own_panes' output and CO_WRITER_ROLES, as _stuck-rows takes them
	backlog         string
	asks            []string
	questionMinutes int64
	readBound       time.Duration
	left            *time.Duration // the time left before LEAD_READ_DEADLINE; nil when none is set
	readsDir        string
	psFile          string // poll_ps' list this poll; "" when resend_pass read none
}

// promptLinesCmd is the _prompt-lines entry: `_prompt-lines <listed> <own panes> <roles> <backlog>
// <asks> <question minutes> <read seconds> <seconds left> <reads dir> [<ps file>]`, herdr's agent list
// on stdin. It prints leadprompt.Lines' lines and exits 0, rewriting .swarm/lead/stuck and the manual
// marks as Lines does; a read that fails is Lines' to fall back on, so it still exits 0. <seconds left>
// is empty when the poll set no read budget; it may be 0 or less once the budget is spent. Bad
// arguments exit exitUsage.
func promptLinesCmd(c *call) int {
	q, err := promptLinesArgsRead(c.args)
	if err != nil {
		return c.die(exitUsage, promptLinesEntry+": "+err.Error())
	}
	nameMax, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || nameMax < 0 {
		return c.die(exitUsage, promptLinesEntry+": the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	agents, agentsErr := io.ReadAll(c.stdin)
	x := newPromptLinesWire(c, q, nameMax, agents)
	if agentsErr != nil {
		x.warn(errors.New("reading herdr's agent list: " + agentsErr.Error()))
		x.agentsErr = agentsErr
	}
	lines := leadprompt.Lines(x.deps())
	x.flush()
	return leadLinesPrint(c, lines)
}

// promptLinesArgsRead is _prompt-lines' arguments as a query.
func promptLinesArgsRead(args []string) (promptLinesQuery, error) {
	var q promptLinesQuery
	if len(args) != promptLinesArgs && len(args) != promptLinesArgs+1 {
		return q, errors.New("takes <listed> <own panes> <roles> <backlog> <asks> <question minutes> <read seconds> <seconds left> <reads dir> [<ps file>], and was given " + strconv.Quote(strings.Join(args, " ")))
	}
	listed, err := noAgentListedArg(args[0])
	if err != nil {
		return q, err
	}
	minutes, err := strconv.ParseInt(args[5], 10, 64)
	if err != nil || minutes < 1 {
		return q, errors.New("<question minutes> is a whole number of 1 or more, not " + strconv.Quote(args[5]))
	}
	read, err := strconv.Atoi(args[6])
	if err != nil || read < 1 {
		return q, errors.New("<read seconds> is a whole number of 1 or more, not " + strconv.Quote(args[6]))
	}
	asks := strings.Fields(args[4]) // outcome-scan: ok args[4] is the <asks> argument; this line reads no file's column
	q = promptLinesQuery{listed: listed, own: args[1], roles: args[2], backlog: args[3], asks: asks,
		questionMinutes: minutes, readBound: time.Duration(read) * time.Second, readsDir: args[8]}
	if args[7] != "" {
		n, err := strconv.Atoi(args[7])
		if err != nil {
			return q, errors.New("<seconds left> is a whole number or empty, not " + strconv.Quote(args[7]))
		}
		left := time.Duration(n) * time.Second
		q.left = &left
	}
	if q.readsDir == "" {
		return q, errors.New("<reads dir> is empty")
	}
	if len(args) > promptLinesArgs {
		if q.psFile = args[promptLinesArgs]; q.psFile == "" {
			return q, errors.New("<ps file> is empty")
		}
	}
	return q, nil
}

// promptLinesWire is one _prompt-lines run's reads: the call its inner runs copy, the query, the
// process list once read, each bridge answer kept for the run, and the warnings for stderr.
type promptLinesWire struct {
	c         *call // the run, its die and fields files cleared, so an inner run that fails writes neither
	q         promptLinesQuery
	nameMax   int
	agents    []byte
	agentsErr error
	ps        []byte
	start     time.Time
	slugs     map[string]leadReadsManual
	exits     *noAgentWire
	warnings  []string
}

// newPromptLinesWire sets a run's reads up over c.
func newPromptLinesWire(c *call, q promptLinesQuery, nameMax int, agents []byte) *promptLinesWire {
	sub := *c
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	return &promptLinesWire{c: &sub, q: q, nameMax: nameMax, agents: agents, start: clock.Real(),
		slugs: map[string]leadReadsManual{}}
}

// deps is what Lines reads.
func (x *promptLinesWire) deps() leadprompt.Deps {
	c := x.c
	d := leadprompt.Deps{
		Store: c.store, LeadStuck: c.frame.project + promptLinesStuck, LeadSeen: c.frame.project + promptLinesSeen,
		Manual: c.frame.project + promptLinesManual, ReadsDir: x.q.readsDir, AgentsOK: x.q.listed,
		Bedrock: promptLinesBedrockOn(os.Getenv), Backlog: x.q.backlog, Now: clock.Real().Unix(),
		QuestionMinutes: x.q.questionMinutes,
		Rows:            x.rows,
		PollPS:          x.pollPS,
		Busy: func(name string, backlog bool) bool {
			return x.procs().ResendBusy(name, backlog)
		},
		Waiting:  func(name string) bool { return x.procs().ResendWaitBusy(name) },
		ReadPane: x.readPane,
		Classify: x.classify,
		ManualSlug: func(name string) (string, bool) {
			m := x.manualSlug(name)
			return m.Slug, m.Builder
		},
		SessionID:   x.session,
		NoAgentExit: x.noAgentExit,
		SleepExit:   x.sleepExit,
	}
	// Only a poll that read herdr's list asks whether an upgrade runs: Lines reads no further without one.
	d.Upgrading = x.q.listed && x.upgrading()
	if x.q.left != nil {
		left := *x.q.left
		d.PastDeadline = func() bool { return clock.Real().Sub(x.start) >= left }
	}
	return d
}

// warn keeps a line for stderr.
func (x *promptLinesWire) warn(err error) {
	x.warnings = append(x.warnings, nextWarnHead+promptLinesEntry+": "+err.Error())
}

// flush writes the no-agent exit's warnings, then this run's own.
func (x *promptLinesWire) flush() {
	if x.exits != nil {
		x.exits.flush(promptLinesEntry)
		x.exits.w.close(false)
	}
	for _, l := range x.warnings {
		_, _ = fmt.Fprintln(x.c.stderr, l) // a stderr that fails to take a warning cannot change the lines
	}
}

// promptLinesBedrockOn is bedrock_on: the session running swarm.sh uses Bedrock.
func promptLinesBedrockOn(getenv func(string) string) bool {
	v := getenv(promptLinesBedrock)
	for _, on := range promptLinesOn {
		if v == on {
			return true
		}
	}
	return false
}

// upgrading is `[[ -f "${UPGRADE_PID}" ]] && [[ -n "$(upgrade_holder)" ]]`: true while an upgrade runs
// here, read in-process (pidlock.UpgradeHolder). A ps read that fails names none, as upgrade_holder's did.
func (x *promptLinesWire) upgrading() bool {
	file := x.c.frame.project + noAgentUpgradePID
	if !x.c.store.IsFile(file) {
		return false
	}
	h, _ := pidlock.UpgradeHolder(pidLockReads(x.c), file)
	return h != ""
}

// rows is the candidates: _stuck-rows' run over the agent list, in-process. A list that could not be
// read, or a run that fails, is an error.
func (x *promptLinesWire) rows() ([]string, error) {
	if x.agentsErr != nil {
		return nil, x.agentsErr
	}
	var out bytes.Buffer
	sub := *x.c
	sub.args = []string{sub.frame.agentsLog, sub.frame.claudeProjects, sub.frame.project + promptLinesStuck, x.q.own, x.q.roles}
	sub.stdin, sub.stdout, sub.stderr = bytes.NewReader(x.agents), &out, io.Discard
	if code := stuckRows(&sub); code != 0 {
		return nil, fmt.Errorf("_stuck-rows exited %d", code)
	}
	return nextLines(out.String()), nil
}

// pollPS is poll_ps: the list resend_pass read this poll when one was handed in, else a ps read of its
// own. false when it could not be read.
func (x *promptLinesWire) pollPS() bool {
	if x.q.psFile != "" {
		b, err := x.c.store.ReadFile(x.q.psFile)
		if err != nil {
			return false
		}
		x.ps = b
		return true
	}
	ps, err := herdr.Runner{}.ProcessesWide(promptLinesPsColumns, noAgentPsBound)
	if err != nil {
		return false
	}
	x.ps = []byte(ps)
	return true
}

// procs is the readers over the poll's process list.
func (x *promptLinesWire) procs() noagent.Procs {
	return noagent.Procs{PS: x.ps, Asks: x.q.asks, NameMax: x.nameMax}
}

// readPane is `within RESEND_HERDR_WAIT herdr agent read <pane> --source recent-unwrapped`: a read that
// fails or runs past the bound is an error.
func (x *promptLinesWire) readPane(pane string) (string, error) {
	text, _, err := herdr.Runner{}.ReadPane(pane, x.q.readBound)
	if err != nil {
		return "", err
	}
	return text, nil
}

// classify is _stuck-kinds' run over the read files, in-process: one kind a file, up to a file it could
// not read, after which the rest read as unread.
func (x *promptLinesWire) classify(files []string) []string {
	var out bytes.Buffer
	sub := *x.c
	sub.args, sub.stdout, sub.stderr = files, &out, io.Discard
	_ = stuckKinds(&sub, herdr.Runner{}, os.Getenv) // a file it could not read ends its kinds there
	return nextLines(out.String())
}

// manualSlug is manual_slug and is_builder through the bridge's manual-slug kind, each agent asked once
// a run. A read that fails answers a builder of no ready story, whose exits hand the stop to the user.
func (x *promptLinesWire) manualSlug(name string) leadReadsManual {
	if m, ok := x.slugs[name]; ok {
		return m
	}
	m := leadReadsManual{Builder: true}
	got, err := leadReadsManualSlug(leadLinesReads(x.c), []string{name})
	switch {
	case err != nil:
		x.warn(errors.New(err.Error() + ", so " + name + " was taken for a builder of no ready story"))
	case len(got) != 1:
		x.warn(errors.New("_lead-reads manual-slug answered " + strconv.Itoa(len(got)) + " of 1, so " + name + " was taken for a builder of no ready story"))
	default:
		m = got[0]
	}
	x.slugs[name] = m
	return m
}

// session is manual_mark's read of agents.tsv: the session field ($7) of the newest line whose name
// field ($3) is name, "" when no line names it, the line has no seventh field, or the file cannot be read.
// It is not sessions.SessionID, which also drops a line of another kind or length: restart reads the
// session as manual_mark's awk does (internal/restart's agentLine), and its ManualMarked compares the two.
func (x *promptLinesWire) session(name string) string {
	b, err := x.c.store.ReadFile(x.c.frame.agentsLog)
	if err != nil {
		return ""
	}
	s := ""
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, "\t")
		if len(f) <= promptLinesNameCol || f[promptLinesNameCol] != name {
			continue
		}
		s = ""
		if len(f) > promptLinesSessionCol {
			s = f[promptLinesSessionCol]
		}
	}
	return s
}

// noAgentExit is no_agent_exit <slug>: no_agent.go's wire, set up on the first exit a line needs. Its
// failed reads read as no value, which never gives a restart or a merge, and flush says so.
func (x *promptLinesWire) noAgentExit(slug string) string {
	if x.exits == nil {
		w, err := newNoAgentWire(x.c)
		if err != nil {
			x.warn(errors.New("the no-agent exit could not be set up: " + err.Error() + ", so " + slug + " gets the hold alone"))
			return "swarm.sh hold " + slug + " <reason>"
		}
		x.exits = w
	}
	return x.exits.exit(slug)
}

// sleepExit is lead_sleep_exit through _lead-starts' sleep-exit kind. A start that fails may or may not
// have resumed the agent, so the line has the lead read its pane before any resume of its own.
func (x *promptLinesWire) sleepExit(s leadprompt.SleepStop) (bool, string) {
	isNew, exit, err := leadStartsSleepExit(noAgentStarts(x.c), leadStartsSleep{Agent: s.Name, Stop: s.Stop,
		Read: s.ReadFile, Pane: s.Pane, New: s.New, LastKind: s.LastKind, Kind: s.Kind})
	if err != nil {
		x.warn(errors.New(err.Error() + ", so whether " + s.Name + "'s resume went is not known"))
		return s.New, "herdr agent read " + s.Name + ", then swarm.sh tell " + s.Name + " resume <file> only if it is still on the " +
			s.Kind + " stop, since wait --lead could not tell whether its resume went"
	}
	return isNew, exit
}

// promptLinesBusyCmd is the _resend-busy entry: `_resend-busy <asks> <name> [1]`, the poll's process
// list on stdin. It exits 0 while a swarm.sh command that may deliver <name> a prompt runs
// (noagent.Procs' ResendBusy, with 1 for the backlog conductor), promptLinesNotBusy while none does,
// and promptLinesBusyUnread, saying why, when it cannot tell: a list it could not read. Bad arguments
// exit exitUsage. resend_busy reads every exit but promptLinesNotBusy as busy, so a check that fails
// skips the agent this poll.
func promptLinesBusyCmd(c *call) int {
	if len(c.args) != promptLinesBusyArgs && len(c.args) != promptLinesBusyArgs+1 {
		return c.die(exitUsage, promptLinesBusyUsage+", and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	backlog := false
	if len(c.args) > promptLinesBusyArgs {
		switch c.args[promptLinesBusyArgs] {
		case promptLinesBusyFlag:
			backlog = true
		case "":
		default:
			return c.die(exitUsage, promptLinesBusyUsage+": the backlog flag is "+promptLinesBusyFlag+" or empty, not "+strconv.Quote(c.args[promptLinesBusyArgs]))
		}
	}
	nameMax, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || nameMax < 0 {
		return c.die(exitUsage, promptLinesBusyEntry+": the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	ps, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(promptLinesBusyUnread, promptLinesBusyEntry+": reading the process list: "+err.Error())
	}
	p := noagent.Procs{PS: ps, Asks: strings.Fields(c.args[0]), NameMax: nameMax}
	if p.ResendBusy(c.args[1], backlog) {
		return 0
	}
	return promptLinesNotBusy
}
