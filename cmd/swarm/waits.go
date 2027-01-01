package main

// waits.go is what waits on the user as rows, each with how long it has waited and its link, and swarm.sh
// waits, which prints them alone. status prints the same rows under Waiting on you (statusWire.waiting), from
// the one waitsRows, so the two differ only in the PRs: waits checks each as swarm.sh ready does
// (waits_ready.go), and status checks none. wait --lead's notification takes the board's rows with no age
// (waitsBoard, lead_notify.go).
//
//	waits [<form>]
//
// Each form beside the plain list is a flag with a file of its own, which registers it from an init
// (registerWaits). The command runs on status's wire (status.go): its deadline, its one herdr agent list, its
// signal catch and its cleanup. It reads no pane, works out no next step and asks gh about the PRs alone.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/status"
)

const (
	waitsEntry   = "waits"
	waitsHeading = "Waiting on you"
	// waitsReady ends the row of a PR that swarm.sh ready's check was not run on.
	waitsReady = " (ready: not checked)"
	// waitsOutside is the row outside herdr, where neither read can run.
	waitsOutside = "  questions and logins: not checked; run this inside a herdr pane"
	waitsNoList  = "  questions and logins: not checked: herdr gave no agent list"
	// waitsBoardPR starts an open board PR's row (next.WaitBoardPRs), before its branch or its URL.
	waitsBoardPR = "  board PR open: "
	waitsURL     = "https://"
)

// The names of the age reads the deadline cuts, in the skipped line.
const (
	waitsItemsRead    = "git log of the board"
	waitsBranchesRead = "git for-each-ref"
	waitsBoardPRsRead = "git reads of the board PRs"
)

// waitsQuestion reads the agent and the whole minutes in a question: row (questionwaits.Questions).
var waitsQuestion = regexp.MustCompile(`^  question: (\S+) waiting ([0-9]+) min, `)

// waitsForm is one form of the command: usage is its flag and arguments, and run gets what follows the flag.
type waitsForm struct {
	usage string
	run   func(c *call, args []string) int
}

// waitsPlain is the plain list's flag: none.
const waitsPlain = ""

// waitsForms is the forms by flag.
var waitsForms = map[string]waitsForm{}

// registerWaits adds f as flag, and panics on a flag that is taken, as register does.
func registerWaits(flag string, f waitsForm) {
	if _, held := waitsForms[flag]; held {
		panic("swarm: two waits forms register the flag " + flag)
	}
	waitsForms[flag] = f
}

func init() {
	register(waitsEntry, entry{needsFrame: true, run: waitsCmd})
	registerWaits(waitsPlain, waitsForm{run: waitsList})
}

// waitsCmd is the waits entry: the form its first argument names, the plain list with none. Any other
// argument exits exitUsage with the usage, before any read.
func waitsCmd(c *call) int {
	signalsIgnorePipe() // a reader that stops early leaves the run to its cleanup, as status does
	flag, args := waitsPlain, c.args
	if len(args) > 0 {
		flag, args = args[0], args[1:]
	}
	f, ok := waitsForms[flag]
	if !ok {
		return waitsBadUsage(c)
	}
	return f.run(c, args)
}

// waitsList is the plain list: every row, each PR checked as swarm.sh ready checks it.
func waitsList(c *call, args []string) int {
	if len(args) != 0 {
		return waitsBadUsage(c)
	}
	return waitsReport(c, waitsHeading, nil)
}

// waitsBadUsage ends a run whose arguments no form takes.
func waitsBadUsage(c *call) int {
	var forms []string
	for _, flag := range slices.Sorted(maps.Keys(waitsForms)) {
		if flag != waitsPlain {
			forms = append(forms, waitsForms[flag].usage)
		}
	}
	usage := "usage: swarm.sh waits"
	if len(forms) > 0 {
		usage += " [" + strings.Join(forms, " | ") + "]"
	}
	return c.die(exitUsage, usage)
}

// waitsReport prints heading, then the rows pick keeps, as status prints them, then the line that names each
// read the deadline cut. With a nil pick it keeps every row and checks each PR (waitsReadyRows). It exits 0, and
// 1 when the deadline cannot start.
func waitsReport(c *call, heading string, pick func([]waitsRow) []waitsRow) int {
	s := &statusWire{c: c}
	ctx, stop := signalsReportCatch(context.Background(), s.remove, os.Exit)
	defer stop()
	c.ctx = ctx // before start: the wire takes its copy of the call then
	c.stdout, c.stderr = statusMuted{ctx: ctx, w: c.stdout}, statusMuted{ctx: ctx, w: c.stderr}
	window, err := s.start()
	if err != nil {
		return c.die(1, waitsEntry+": cannot start the deadline: "+err.Error())
	}
	defer s.end()
	agents := ""
	if s.w.herdrEnv {
		if agents, err = s.agentList(); err == nil {
			s.waitsLogins(agents)
		}
	}
	rows := s.waitsRows(agents)
	if pick == nil {
		rows = waitsReadyRows(s, rows)
	} else {
		rows = pick(rows)
	}
	out := heading + "\n" + status.WaitingRows(waitsText(rows), "") + "\n"
	if cut, err := window.Skipped(s.w.base); err == nil && cut != "" {
		out += "\n" + cut + "\n"
	}
	if _, err := io.WriteString(c.stdout, out); err != nil {
		return c.die(1, waitsEntry+": cannot print: "+err.Error())
	}
	return 0
}

// waitsRow is one thing that waits on the user.
type waitsRow struct {
	Text string        // the row's start, which briefs and docs quote
	Item next.WaitItem // what waits, as data: its kind, its slug and what it holds up; zero for a question, a login, a board PR and a read that failed
	// Said says Text is the whole row: a question, whose text has its age and its pane, or a read that failed.
	Said   bool
	Since  time.Time // when the wait began, the zero time when no record says
	Link   string    // what follows the age: a search link, a board file or a pane; "" when Text has the link
	PR     bool
	URLs   []string // the PRs Text names
	Branch string   // the head branch of a PR Text names no URL for
	File   string   // its board file, "" for a row of no one item

	// What --decisions reads (waits_decisions.go).
	Decision bool     // next.WaitItem's, or a question
	HoldsUp  []string // next.WaitItem's
	Agent    string   // the agent whose question it is

	// What the check of a PR sets and reads (waits_ready.go).
	End    string               // what ends a PR's row, "" for waitsReady
	Sinces map[string]time.Time // when the wait of each of URLs began, by URL
}

// line is the row as it is printed at now.
func (r waitsRow) line(now time.Time) string {
	l := strings.TrimRight(r.Text, " ")
	if r.Said {
		return l
	}
	if age := next.WaitAgeWords(r.Since, now); age == next.WaitAgeUnknown {
		l += ", " + age
	} else {
		l += ", waiting " + age
	}
	if r.Link != "" {
		l += ", " + r.Link
	}
	if r.PR {
		l += cmp.Or(r.End, waitsReady)
	}
	return l
}

// waitsText is the rows, one a line.
func waitsText(rows []waitsRow) string {
	now, lines := clock.Real(), make([]string, len(rows))
	for i, r := range rows {
		lines[i] = r.line(now)
	}
	return strings.Join(lines, "\n")
}

// waitsRows is everything that waits on the user, worked out anew on each call: the questions, the board's
// items, the expired logins (s.logins, which the caller read, then .swarm/logins') and the open board PRs, each
// with its age. What herdr could not say is a row too. agents is herdr's agent list, "" when there is none.
func (s *statusWire) waitsRows(agents string) []waitsRow {
	b := s.waitsBoard()
	logins := s.logins
	switch {
	case !s.w.herdrEnv:
		logins = []waitsRow{{Text: waitsOutside, Said: true}}
	case agents == "":
		logins = []waitsRow{{Text: waitsNoList, Said: true}}
	}
	rows := slices.Concat(s.waitsQuestions(agents), b.items, logins, s.loginFileRows(), b.prs)
	s.waitsAges(rows, b.holds)
	s.w.flush()
	return rows
}

// waitsBoardRows is the rows the board gives, none with an age: its items' and the open board PRs', each with
// whether all its reads worked. holds is waitsHolds' text, which the ages take.
type waitsBoardRows struct {
	holds              string
	items, prs         []waitsRow
	itemsRead, prsRead bool
}

// waitsBoard works waitsBoardRows out. It runs no git log of the board, claude or herdr.
func (s *statusWire) waitsBoard() waitsBoardRows {
	var b waitsBoardRows
	var held bool
	b.holds, held = s.waitsHolds()
	var listed []string
	b.items, listed, b.itemsRead = s.waitsItems(b.holds)
	b.itemsRead = b.itemsRead && held
	b.prs, b.prsRead = s.waitsBoardPRs(listed)
	return b
}

// waitsHolds is next.ProtectedHolds' text, the PRs swarm.sh merge holds for the user, as they are now, and
// whether it was read whole.
func (s *statusWire) waitsHolds() (holds string, read bool) {
	live := s.w.live(func(c *call) { // one cut at the deadline leaves mergeRows cut too, which says so
		h, err := next.ProtectedHolds(nextReadsRowsDeps(c), false)
		if err != nil {
			readerStoryPRsSay(c, err)
		}
		holds, read = strings.TrimRight(h, "\n"), err == nil
	})
	return holds, live && read
}

// waitsItems is a row for each of next's WaitItems, the items' own rows, and whether every read worked.
func (s *statusWire) waitsItems(holds string) (rows []waitsRow, listed []string, read bool) {
	items, err := s.w.wait().WaitItems(holds, true)
	s.w.warn(err)
	origin := ""
	for _, it := range items {
		if it.Branch != "" && origin == "" {
			origin = storyprsRepoOrigin(s.c, s.waitsRepo())
		}
		r := waitsRow{Text: it.Row, URLs: it.URLs, Branch: it.Branch, File: it.File, Decision: it.Decision, HoldsUp: it.HoldsUp}
		r.Item, r.Since = it, it.Since
		switch it.Kind {
		case next.WaitMerge, next.WaitRefused, next.WaitKept, next.WaitStagePR, next.WaitPlanPR, next.WaitFinishPR:
			r.PR = true
		}
		switch {
		case it.Branch != "":
			r.Link = next.WaitBoardPRLink(origin, it.Branch)
		case len(it.URLs) == 0:
			r.Link = strings.TrimPrefix(it.File, s.c.frame.project+"/")
		}
		rows, listed = append(rows, r), append(listed, it.Row)
	}
	return rows, listed, err == nil
}

// waitsBoardPRs is a row for each of boardPRRows, given listed, the board items' own rows. Each names its
// branch and its link, or its PR. read is whether every read worked.
func (s *statusWire) waitsBoardPRs(listed []string) (rows []waitsRow, read bool) {
	lines, read := s.boardPRRows(listed)
	for _, l := range lines {
		r := waitsRow{Text: l, PR: true}
		pr, ok := strings.CutPrefix(l, waitsBoardPR)
		switch {
		case !ok: // the branches could not be listed
			r.PR, r.Said = false, true
		case strings.HasPrefix(pr, waitsURL):
			r.URLs = []string{pr}
		default:
			r.Branch, _, _ = strings.Cut(pr, ", ") // git takes no space in a branch's name
		}
		rows = append(rows, r)
	}
	return rows, read
}

// waitsQuestions is a row for each of questionRows, whose text gives its age to the minute.
func (s *statusWire) waitsQuestions(agents string) []waitsRow {
	now := clock.Real()
	var rows []waitsRow
	for _, l := range s.questionRows(agents) {
		r := waitsRow{Text: l, Said: true, Decision: true}
		if m := waitsQuestion.FindStringSubmatch(l); m != nil {
			minutes, _ := strconv.Atoi(m[2]) // the pattern takes digits alone
			r.Agent, r.Since = m[1], now.Add(-time.Duration(minutes)*time.Minute)
		}
		rows = append(rows, r)
	}
	return rows
}

// waitsLogins works out s.logins for a run that draws no Agents rows, as rows does for status: from herdr's
// pane list and claude agents, each read once.
func (s *statusWire) waitsLogins(agents string) {
	panes, err := s.paneList()
	if err != nil {
		s.logins = statusWaitsNoPanes()
		return
	}
	sessions, claudeErr := s.w.claudeRead(s.c)
	if claudeErr != nil {
		sessions = ""
	}
	s.logins = s.loginRows(s.agentsInput(agents, panes, sessions), claudeErr)
}

// waitsAges sets Since on each row that gives its age after its text: a row of PRs waits since the first of
// them did, but a refused merge since its note, which next.WaitItems read. A time no record holds is left zero.
func (s *statusWire) waitsAges(rows []waitsRow, holds string) {
	var files, urls, branches []string
	for _, r := range rows {
		switch {
		case r.Said, r.Item.Kind == next.WaitRefused:
		case len(r.URLs) > 0:
			urls = append(urls, r.URLs...)
		case r.Branch != "":
			branches = append(branches, r.Branch)
		case r.File != "":
			files = append(files, r.File)
		}
	}
	a := next.WaitAges{Reader: s.w.reader, Repo: refsRepo(s.c.readCtx()), Now: clock.Real()}
	byFile := s.waitsRead(waitsItemsRead, files, a, next.WaitAges.Items)
	byBranch := s.waitsRead(waitsBranchesRead, branches, a, next.WaitAges.Branches)
	a.Reader.Store = s.w.base // the holds are read as they are now, not as the run began
	byURL, err := a.PRs(urls, holds)
	s.w.warn(err)
	for i, r := range rows {
		switch {
		case r.Said, r.Item.Kind == next.WaitRefused:
		case len(r.URLs) > 0:
			rows[i].Sinces = byURL
			for _, u := range r.URLs {
				if at := byURL[u]; !at.IsZero() && (rows[i].Since.IsZero() || at.Before(rows[i].Since)) {
					rows[i].Since = at
				}
			}
		case r.Branch != "":
			rows[i].Since = byBranch[r.Branch]
		case r.File != "":
			rows[i].Since = byFile[r.File]
		}
	}
}

// waitsRepo is the git the board PR rows read: each run ends at the report's deadline, or sooner at its own
// bound, and none starts past it. The skip file names them once the deadline cut one.
type waitsRepo struct {
	iface.Repo
	w *nextWire
}

func (s *statusWire) waitsRepo() iface.Repo { return waitsRepo{refsRepo(s.c.readCtx()), s.w} }

// Run is Repo.Run held to the deadline.
func (r waitsRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	left, ok := r.w.window.Left(clock.Real())
	if !ok {
		r.w.cut(waitsBoardPRsRead)
		return iface.GitResult{}, errors.New("the report's time ran out")
	}
	call.Bound = min(call.Bound, left)
	got, err := r.Repo.Run(call)
	if got.TimedOut && call.Bound == left {
		r.w.cut(waitsBoardPRsRead)
	}
	return got, err
}

// waitsWarn keeps a git read's error for stderr, but for a read the deadline cut, which the skipped line
// names, and one a signal cut, after which the run says nothing.
func (s *statusWire) waitsWarn(err error) {
	if _, ok := s.w.window.Left(clock.Real()); ok && s.c.readCtx().Err() == nil {
		s.w.warn(err)
	}
}

// waitsRead is read's times for names, its git run cut at the report's deadline. One the deadline cut, or
// that would start past it, is named in the skip file, and its times are not known.
func (s *statusWire) waitsRead(name string, names []string, a next.WaitAges,
	read func(next.WaitAges, []string) (map[string]time.Time, error)) map[string]time.Time {
	if len(names) == 0 {
		return nil
	}
	left, ok := s.w.window.Left(clock.Real())
	if !ok {
		s.w.cut(name)
		return nil
	}
	a.Bound = left
	got, err := read(a, names)
	if _, ok := s.w.window.Left(clock.Real()); err != nil && !ok {
		s.w.cut(name)
		return got
	}
	s.waitsWarn(err)
	return got
}
