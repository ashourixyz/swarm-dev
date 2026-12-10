package sections

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowFeaturesName is the flow section's name, and its marker bin/sections/flow/features.
const flowFeaturesName = "features"

func init() {
	Register(FlowRunner, flowFeaturesName, Section{Run: flowFeatures})
}

// flowFeaturesDays is the verdict's window in days, and the default window's when no --since is given.
const flowFeaturesDays = 30

// The window's ends flow passes when --since or --until is not given.
const (
	flowFeaturesNoSince = "0000-00-00"
	flowFeaturesNoUntil = "9999-12-30"
)

// The widths of the log lines the section reads: a line of any other width is skipped.
const (
	flowFeaturesEventCols   = 5
	flowFeaturesAgentCols   = 7
	flowFeaturesFindingCols = 6
)

// The use kinds, and the parts of a features.tsv row the section reads.
const (
	flowFeaturesEvent    = "event"
	flowFeaturesRole     = "role"
	flowFeaturesAgent    = "agent"
	flowFeaturesReviewer = "reviewer"
	flowFeaturesEffectOf = "effect:"
	flowFeaturesUnlogged = "unlogged:"
	flowFeaturesFields   = 5 // feature, landed, metric, baseline, uses
)

// The section's own text.
const (
	flowFeaturesHeader = "feature\tuses\tmetric\tbaseline\tverdict"
	flowFeaturesNoList = "no feature list at "
	flowFeaturesDelete = "delete?"
	flowFeaturesOff    = "off"
	flowFeaturesNone   = "-"
)

// The features file's repo: its config, the board it names and the default board.
const (
	flowFeaturesConfig   = ".claude/swarm/config"
	flowFeaturesBoardKey = "board_dir"
	flowFeaturesBoard    = "docs"
	flowFeaturesEpics    = "epics"
	flowFeaturesExt      = ".md"
)

// The environment the effects read, as bin/lib/reports.sh's flow_sections sets it.
const (
	flowFeaturesEnvStall = "SWARM_STALL_MINUTES"
	flowFeaturesEnvGoal  = "SWARM_GOAL"
)

// flowFeaturesGitBound is how long each git call may run before it is killed: report's fetch bound,
// where the Python's calls have none.
const flowFeaturesGitBound = report.FetchSeconds * time.Second

// The two git queries: every commit's day and subject, and the day a path was deleted.
var (
	flowFeaturesLogArgs  = []string{"log", "--format=%cs %s", "HEAD"}
	flowFeaturesGoneArgs = []string{"log", "-1", "--diff-filter=D", "--format=%cs", "HEAD", "--"}
)

// flowFeaturesEpicRE is a landed value that may name an epic.
var flowFeaturesEpicRE = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// The events.tsv commands and outcomes the effects read.
const (
	flowFeaturesOk          = "ok"
	flowFeaturesRestart     = "restart"
	flowFeaturesFreshOk     = "ok (fresh on "
	flowFeaturesIncident    = "incident"
	flowFeaturesStalled     = "stalled:"
	flowFeaturesCodexReview = "codex-review"
	flowFeaturesSlugField   = "slug"
	flowFeaturesClose       = "close:"
	flowFeaturesGoalOff     = "off"
)

var (
	flowFeaturesNudges   = []string{"nudge", "tell:nudge"}        // wait's own nudge, and one a conductor or the lead sends
	flowFeaturesMoves    = []string{"pr-opened", "first-green"}   // the build's PR opened or went green
	flowFeaturesStarts   = []string{"story", "escalate"}          // a build starts: its story, or a step-up's next rung
	flowFeaturesGoalEnds = []string{"met", "bound", "impossible"} // the close causes of a build under a goal
)

// flowFeaturesUse is one use the logs hold: its source kind, its name and its day.
type flowFeaturesUse struct{ kind, name, day string }

// flowFeaturesTimed is an events.tsv line of five columns whose time reads.
type flowFeaturesTimed struct {
	t pyfmt.Datetime
	f []string
}

// flowFeaturesBuild is one build of a story: the slug and the place of its last start line at or
// before a line, -1 when none was.
type flowFeaturesBuild struct {
	slug  string
	start int
}

// flowFeaturesNudge is a nudge of a build: its line's place and time.
type flowFeaturesNudge struct {
	i int
	t pyfmt.Datetime
}

// flowFeaturesEffect is what an effect:<name> feature did over a window: the uses cell, whether its
// setting is on, and whether it did anything.
type flowFeaturesEffect struct {
	cell    string
	on, did bool
}

// flowFeaturesEffects are the effects a features row may name, by name.
var flowFeaturesEffects = map[string]func(*flowFeaturesState, string, string) (flowFeaturesEffect, error){
	"stall": (*flowFeaturesState).stallEffect,
	"goal":  (*flowFeaturesState).goalEffect,
}

// flowFeaturesState is one run of the section: its context, what it read and the text it printed so far.
type flowFeaturesState struct {
	in                   Input
	arg                  map[string]string
	builds               [][]Field
	since, until, recent string
	uses                 []flowFeaturesUse
	timed                []flowFeaturesTimed
	root, boardDir       string
	merged               map[string]string
	out                  strings.Builder
}

// flowFeatures is flow's features section, which flow_features.py was: each feature of the features
// file, its uses from --since (by default the 30 days up to --until, or up to today) to --until, its
// metric and baseline, and delete? when it is unused or unmeasured.
//   - A use is an ok events.tsv line by its local day, matching event:<name> or a command that starts
//     <name>:; an agents.tsv line's role and agent; or a findings.tsv row's reviewer.
//   - delete? reads the last 30 days' uses, whatever the window, and only for a feature that is
//     settled: landed 30 days ago or more, or an epic deleted from the board that long ago or never on
//     it. A landed value is a date, a #PR whose oldest `(#N)` commit day git log knows in the
//     features file's repo, or an epic of that repo's board (board_dir in its .claude/swarm/config,
//     else docs). Any other value warns on stderr and is judged by its uses.
//   - An unlogged: feature shows - and is judged on its metric alone.
//   - An effect:<name> feature shows what it did (stall or goal), off while its setting is off, and
//     delete? only when it is on and settled and did nothing in the last 30 days.
//   - With no features file it prints one line saying so.
//
// It reads the logs as open(path, errors="ignore") does, and the repo's config and git's output as
// strict UTF-8, so a byte that is not UTF-8 there fails the section with Python's UnicodeDecodeError
// text. Where the Python raises, it fails through in.Fail with Python's text. A file it cannot read,
// or a git that cannot start, fails with Go's error text. Each git call has report.FetchSeconds as
// its bound, where the Python waits forever: git cut short reads as git failing.
func flowFeatures(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowFeaturesName+": "+err.Error())
		return 2
	}
	s := &flowFeaturesState{in: in, arg: map[string]string{}, builds: f.Rows, merged: map[string]string{}}
	for _, a := range f.Args {
		s.arg[a.Key] = a.Value
	}
	err = s.report()
	if _, werr := io.WriteString(in.Stdout, s.out.String()); werr != nil {
		return 1
	}
	if err != nil {
		return in.Fail(err.Error())
	}
	return 0
}

// report reads the logs and the repo in the Python's order, then prints the table, so a failure
// comes after the lines the Python printed before it raised.
func (s *flowFeaturesState) report() error {
	for _, step := range []func() error{s.window, s.readUses, s.readRepo} {
		if err := step(); err != nil {
			return err
		}
	}
	return s.table()
}

// window sets recent, the first of the last 30 days, and the window's since: --since, or the 30 days
// before --until or today.
func (s *flowFeaturesState) window() error {
	today, err := clock.Today()
	if err != nil {
		return err
	}
	if s.recent, err = flowFeaturesDaysBefore(today, flowFeaturesDays); err != nil {
		return err
	}
	s.since, s.until = s.arg["since"], s.arg["until"]
	if s.since != flowFeaturesNoSince {
		return nil
	}
	end := today
	if s.until != flowFeaturesNoUntil {
		day, ok := pyfmt.DateFromISO(s.until)
		if !ok {
			//lint:ignore ST1005 Python's ValueError text, word for word, starts with a capital
			return fmt.Errorf("Invalid isoformat string: %s", pyfmt.Repr(s.until))
		}
		if end, err = time.Parse(time.DateOnly, day); err != nil {
			return err
		}
	}
	s.since, err = flowFeaturesDaysBefore(end, flowFeaturesDays)
	return err
}

// flowFeaturesDaysBefore is (day - timedelta(days=n)).isoformat(), failing with Python's OverflowError
// text before year 1.
func flowFeaturesDaysBefore(day time.Time, n int) (string, error) {
	d := day.AddDate(0, 0, -n)
	if d.Year() < 1 {
		return "", pyfmt.ErrDateRange
	}
	return d.Format(time.DateOnly), nil
}

// readUses reads every use from events.tsv, agents.tsv and findings.tsv, and events.tsv's timed lines.
func (s *flowFeaturesState) readUses() error {
	events, err := flowFeaturesRows(s.in.Store, s.arg["events"])
	if err != nil {
		return err
	}
	for _, f := range events {
		if len(f) != flowFeaturesEventCols || !strings.HasPrefix(eventsoutcome.Outcome(f), flowFeaturesOk) {
			continue
		}
		day, ok, err := flowFeaturesLocalDay(f[0])
		if err != nil {
			return err
		}
		if ok {
			s.uses = append(s.uses, flowFeaturesUse{flowFeaturesEvent, f[1], day})
		}
	}
	agents, err := flowFeaturesRows(s.in.Store, s.arg["agents"])
	if err != nil {
		return err
	}
	for _, f := range agents {
		if len(f) == flowFeaturesAgentCols {
			s.uses = append(s.uses, flowFeaturesUse{flowFeaturesRole, f[1], f[0]}, flowFeaturesUse{flowFeaturesAgent, f[2], f[0]})
		}
	}
	findings, err := report.Findings{Store: s.in.Store}.FindingRows(s.arg["findings"], nil, flowFeaturesFindingCols)
	if err != nil {
		return err
	}
	for _, f := range findings {
		s.uses = append(s.uses, flowFeaturesUse{flowFeaturesReviewer, f[5], f[0]})
	}
	for _, f := range events {
		if len(f) != flowFeaturesEventCols {
			continue
		}
		if t, ok := pyfmt.FromISO(f[0]); ok {
			s.timed = append(s.timed, flowFeaturesTimed{t, f})
		}
	}
	return nil
}

// flowFeaturesLocalDay is local_day(t): t's local day, false when t does not read or cannot be read in
// time.Local (Python's ValueError, which it catches). A day out of range fails, as its OverflowError
// is not caught.
func flowFeaturesLocalDay(t string) (string, bool, error) {
	at, ok := pyfmt.FromISO(t)
	if !ok {
		return "", false, nil
	}
	day, err := pyfmt.LocalDate(at)
	switch {
	case err == pyfmt.ErrDateRange:
		return "", false, err
	case err != nil:
		return "", false, nil
	}
	return day, true, nil
}

// flowFeaturesRows is rows(path): each line of path split on tabs, without its newline, read as
// open(path, errors="ignore") reads it; none when path is not there.
func flowFeaturesRows(st iface.Store, path string) ([][]string, error) {
	if !flowFeaturesExists(st, path) {
		return nil, nil
	}
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		rows = append(rows, strings.Split(strings.TrimRight(l, "\n"), "\t"))
	}
	return rows, nil
}

// flowFeaturesExists is os.path.exists(path): path, a symlink followed, is there.
func flowFeaturesExists(st iface.Store, path string) bool {
	if path == "" {
		return false
	}
	_, err := st.Stat(path)
	return err == nil
}

// readRepo reads the features file's repo: the oldest commit day of each #N a subject's last `(#N)`
// names, and the board its config names.
func (s *flowFeaturesState) readRepo() error {
	root, err := flowFeaturesRoot(s.in.Store, s.arg["features"])
	if err != nil {
		return err
	}
	s.root = root
	log, err := s.git(flowFeaturesLogArgs...)
	if err != nil {
		return err
	}
	for _, line := range splitLines(log) {
		if pr, day, ok := flowFeaturesMergedLine(line); ok {
			s.merged["#"+pr] = day
		}
	}
	s.boardDir, err = s.readBoardDir()
	return err
}

// flowFeaturesRoot is dirname(dirname(os.path.abspath(features))), the features file's repo. A
// relative path is read from the working folder, as Python's os.getcwd() gives it.
func flowFeaturesRoot(st iface.Store, features string) (string, error) {
	if !filepath.IsAbs(features) {
		cwd, err := st.RealPath(".")
		if err != nil {
			return "", err
		}
		features = filepath.Join(cwd, features)
	}
	return filepath.Dir(filepath.Dir(filepath.Clean(features))), nil
}

// git is `git -C <root> <args>`'s stdout as subprocess's text=True gives it: "" when git exits
// non-zero or is cut short. Its stdout, then its stderr, not UTF-8 fails with Python's
// UnicodeDecodeError text.
func (s *flowFeaturesState) git(args ...string) (string, error) {
	got, err := s.in.Repo.Run(iface.GitCall{Dir: s.root, Bound: flowFeaturesGitBound, Args: args})
	if err != nil {
		return "", err
	}
	text, err := pytext.Strict([]byte(got.Stdout))
	if err != nil {
		return "", err
	}
	if _, err := pytext.Strict([]byte(got.Stderr)); err != nil {
		return "", err
	}
	if got.Code != 0 || got.TimedOut {
		return "", nil
	}
	return text, nil
}

// flowFeaturesMergedLine is re.fullmatch(r"(\S+) .*\(#(\d+)\)", line): the #N's digits and the
// day before the first space, when the line is a day, a space and a subject that ends `(#N)`.
// Python's \S is any character str.isspace refuses, and \d any Unicode decimal digit.
func flowFeaturesMergedLine(line string) (pr, day string, ok bool) {
	sp := strings.IndexFunc(line, flowFeaturesSpace)
	if sp <= 0 || line[sp] != ' ' {
		return "", "", false
	}
	body, closed := strings.CutSuffix(line[sp+1:], ")")
	if !closed {
		return "", "", false
	}
	i := len(body)
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(body[:i])
		if !unicode.Is(unicode.Nd, r) {
			break
		}
		i -= size
	}
	if i == len(body) || !strings.HasSuffix(body[:i], "(#") {
		return "", "", false
	}
	return body[i:], line[:sp], true
}

// readBoardDir is the board the repo's config names: re.search(r"^\s*board_dir\s*=\s*(\S+)", text,
// re.M) over the config, else docs when there is no match or the config cannot be opened. A config
// that is not UTF-8 fails with Python's UnicodeDecodeError text, as open().read() raises it.
func (s *flowFeaturesState) readBoardDir() (string, error) {
	data, err := s.in.Store.ReadFile(flowFeaturesJoin(s.root, flowFeaturesConfig))
	if err != nil {
		return flowFeaturesBoard, nil
	}
	text, err := pytext.Strict(data)
	if err != nil {
		return "", err
	}
	for p := 0; ; {
		if v, ok := flowFeaturesBoardAt(text[p:]); ok {
			return v, nil
		}
		i := strings.IndexByte(text[p:], '\n')
		if i < 0 {
			return flowFeaturesBoard, nil
		}
		p += i + 1
	}
}

// flowFeaturesBoardAt is the board_dir value when text, from a line's start, holds whitespace,
// board_dir, whitespace, =, whitespace and a run of non-space characters. Each \s* runs over line
// breaks too, as Python's does.
func flowFeaturesBoardAt(text string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeftFunc(text, flowFeaturesSpace), flowFeaturesBoardKey)
	if !ok {
		return "", false
	}
	if rest, ok = strings.CutPrefix(strings.TrimLeftFunc(rest, flowFeaturesSpace), "="); !ok {
		return "", false
	}
	rest = strings.TrimLeftFunc(rest, flowFeaturesSpace)
	if end := strings.IndexFunc(rest, flowFeaturesSpace); end >= 0 {
		rest = rest[:end]
	}
	return rest, rest != ""
}

// flowFeaturesJoin is os.path.join(a, p): p alone when it is absolute.
func flowFeaturesJoin(a, p string) string {
	switch {
	case strings.HasPrefix(p, "/"):
		return p
	case a == "" || strings.HasSuffix(a, "/"):
		return a + p
	}
	return a + "/" + p
}

// flowFeaturesSpace is Python's str.isspace on one character: Go's unicode.IsSpace and U+001C to
// U+001F.
func flowFeaturesSpace(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' }

// flowFeaturesBlank is `not text.strip()`.
func flowFeaturesBlank(text string) bool { return strings.TrimFunc(text, flowFeaturesSpace) == "" }

// table prints the header, or the no-list line, then a row per feature.
func (s *flowFeaturesState) table() error {
	path := s.arg["features"]
	if flowFeaturesExists(s.in.Store, path) {
		s.out.WriteString(flowFeaturesHeader + "\n")
	} else {
		s.out.WriteString(flowFeaturesNoList + path + "\n")
	}
	rows, err := flowFeaturesRows(s.in.Store, path)
	if err != nil {
		return err
	}
	for i, f := range rows {
		if i == 0 {
			continue
		}
		if err := s.row(f); err != nil {
			return err
		}
	}
	return nil
}

// row prints one feature's row, padded to its five fields; a row with no feature prints nothing.
func (s *flowFeaturesState) row(f []string) error {
	c := make([]string, flowFeaturesFields)
	copy(c, f)
	feature, landed, metric, baseline, sources := c[0], c[1], c[2], c[3], c[4] // outcome-scan: ok features.tsv's uses column, not events.tsv's
	if feature == "" {
		return nil
	}
	if name, ok := strings.CutPrefix(sources, flowFeaturesEffectOf); ok {
		return s.effectRow(feature, landed, metric, baseline, name)
	}
	unlogged := strings.HasPrefix(sources, flowFeaturesUnlogged)
	settled, err := s.settled(feature, landed)
	if err != nil {
		return err
	}
	stale := settled && !unlogged && s.count(sources, s.recent, flowFeaturesNoUntil) == 0
	uses := flowFeaturesNone
	if !unlogged {
		uses = strconv.Itoa(s.count(sources, s.since, s.until))
	}
	verdict := ""
	if flowFeaturesBlank(metric) || stale {
		verdict = flowFeaturesDelete
	}
	s.print(feature, uses, metric, baseline, verdict)
	return nil
}

// effectRow prints an effect:<name> feature's row: what it did over the window, off while its
// setting is off, and delete? when it has no metric, or is on, did nothing in the last 30 days and
// is settled. An unknown name prints its own row.
func (s *flowFeaturesState) effectRow(feature, landed, metric, baseline, name string) error {
	effect, known := flowFeaturesEffects[name]
	if !known {
		s.print(feature, "no effect named "+pyfmt.Repr(name), metric, baseline, flowFeaturesDelete)
		return nil
	}
	got, err := effect(s, s.since, s.until)
	if err != nil {
		return err
	}
	verdict := flowFeaturesOff
	if got.on {
		last, err := effect(s, s.recent, flowFeaturesNoUntil)
		if err != nil {
			return err
		}
		idle := false
		if !last.did {
			if idle, err = s.settled(feature, landed); err != nil {
				return err
			}
		}
		verdict = ""
		if flowFeaturesBlank(metric) || idle {
			verdict = flowFeaturesDelete
		}
	}
	s.print(feature, got.cell, metric, baseline, verdict)
	return nil
}

// print adds one tab-joined line to the section's text.
func (s *flowFeaturesState) print(cells ...string) {
	s.out.WriteString(strings.Join(cells, "\t") + "\n")
}

// count is the uses from after to upto, both local days, of each <kind>:<name> in sources; an event
// also counts when its command starts <name>:.
func (s *flowFeaturesState) count(sources, after, upto string) int {
	n := 0
	for _, src := range pyFields(sources) {
		kind, want, _ := strings.Cut(src, ":")
		for _, u := range s.uses {
			if u.kind == kind && after <= u.day && u.day <= upto &&
				(u.name == want || kind == flowFeaturesEvent && strings.HasPrefix(u.name, want+":")) {
				n++
			}
		}
	}
	return n
}

// settled is whether a feature's uses can judge it: landed 30 days ago or more, or an epic that has
// left the board, 30 days ago or more or at a day git cannot say. A landed value that is none of a
// date, a #PR git log knows or an epic warns on stderr and is settled.
func (s *flowFeaturesState) settled(feature, landed string) (bool, error) {
	v := landed
	if m, ok := s.merged[landed]; ok {
		v = m
	}
	day, isDay := pyfmt.DateFromISO(v)
	if !isDay && flowFeaturesEpicRE.MatchString(landed) {
		epic := flowFeaturesJoin(flowFeaturesJoin(s.boardDir, flowFeaturesEpics), landed+flowFeaturesExt)
		if flowFeaturesExists(s.in.Store, flowFeaturesJoin(s.root, epic)) {
			return false, nil
		}
		out, err := s.git(append(slices.Clone(flowFeaturesGoneArgs), epic)...)
		if err != nil {
			return false, err
		}
		gone := strings.TrimFunc(out, flowFeaturesSpace)
		return gone == "" || gone < s.recent, nil
	}
	if isDay {
		return day < s.recent, nil
	}
	_, _ = fmt.Fprintf(s.in.Stderr, "swarm.sh flow: features: %s: landed %s is not a date, a #PR git log knows, or an epic; judged by its uses\n",
		feature, pyfmt.Repr(landed))
	return true, nil
}

// onDays is whether t's local day is from after to upto. A time that cannot be read in time.Local
// fails, as the Python catches nothing there.
func flowFeaturesOnDays(t pyfmt.Datetime, after, upto string) (bool, error) {
	day, err := pyfmt.LocalDate(t)
	if err != nil {
		return false, err
	}
	return after <= day && day <= upto, nil
}

// within is the timed lines whose local day is from after to upto.
func (s *flowFeaturesState) within(after, upto string) ([]flowFeaturesTimed, error) {
	var in []flowFeaturesTimed
	for _, tf := range s.timed {
		on, err := flowFeaturesOnDays(tf.t, after, upto)
		if err != nil {
			return nil, err
		}
		if on {
			in = append(in, tf)
		}
	}
	return in, nil
}

// buildsIn is the outcomes rows whose date is from after to upto.
func (s *flowFeaturesState) buildsIn(after, upto string) int {
	n := 0
	for _, row := range s.builds {
		date := ""
		for _, c := range row {
			if c.Key == "date" {
				date = c.Value
				break
			}
		}
		if after <= date && date <= upto {
			n++
		}
	}
	return n
}

// flowFeaturesOkLine is whether an events.tsv line's command is one of cmds and its outcome starts ok.
func flowFeaturesOkLine(f []string, cmds []string) bool {
	return slices.Contains(cmds, f[1]) && strings.HasPrefix(eventsoutcome.Outcome(f), flowFeaturesOk)
}

// flowFeaturesStalledLine is a stall wait --stall caught: its stalled incident line.
func flowFeaturesStalledLine(f []string) bool {
	return f[1] == flowFeaturesIncident && strings.HasPrefix(eventsoutcome.Outcome(f), flowFeaturesStalled)
}

// flowFeaturesMoved is the story a line shows moving, its PR opening or going green or its
// codex-review run, or "" for none.
func flowFeaturesMoved(f []string) string {
	if flowFeaturesOkLine(f, flowFeaturesMoves) {
		return f[2]
	}
	if f[1] == flowFeaturesCodexReview {
		return eventsoutcome.Fields(f)[flowFeaturesSlugField]
	}
	return ""
}

// flowFeaturesStartsBuild is a build's first line: its story, a step-up's next rung, or a restart in
// a fresh session.
func flowFeaturesStartsBuild(f []string) bool {
	return flowFeaturesOkLine(f, flowFeaturesStarts) ||
		f[1] == flowFeaturesRestart && strings.HasPrefix(eventsoutcome.Outcome(f), flowFeaturesFreshOk)
}

// attempts is each story's build start lines, by their place among the timed lines, and the story a
// nudge's agent name is: the one full slug report.CutRecords cuts to it, or the name itself.
func (s *flowFeaturesState) attempts() (map[string][]int, func(string) string) {
	begun := map[string][]int{}
	for i, tf := range s.timed {
		if flowFeaturesStartsBuild(tf.f) {
			begun[tf.f[2]] = append(begun[tf.f[2]], i)
		}
	}
	var names []string
	for slug := range begun {
		names = append(names, slug)
	}
	for _, tf := range s.timed {
		if m := flowFeaturesMoved(tf.f); m != "" {
			names = append(names, m)
		}
	}
	slices.Sort(names)
	full := report.CutRecords(names)
	return begun, func(name string) string {
		if f := full[name]; f != "" {
			return f
		}
		return name
	}
}

// flowFeaturesBuildOf is a story's build at line i: its last start at or before i, so a rebuild is a
// build of its own.
func flowFeaturesBuildOf(begun map[string][]int, slug string, i int) flowFeaturesBuild {
	b := flowFeaturesBuild{slug: slug, start: -1}
	for _, j := range begun[slug] {
		if j <= i && j > b.start {
			b.start = j
		}
	}
	return b
}

// flowFeaturesPer100 is n per 100 of, to the nearest whole number.
func flowFeaturesPer100(n, of int) string { return pyfmt.Fixed(100*float64(n)/float64(of), 0) }

// flowFeaturesMany is n and word, plural when n is not 1.
func flowFeaturesMany(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// stallEffect is effect:stall over a window: the stalls caught and nudges sent per 100 builds, and
// the nudged builds that moved within stall_minutes of a nudge. It did something when it caught a
// stall or a nudged build moved.
func (s *flowFeaturesState) stallEffect(after, upto string) (flowFeaturesEffect, error) {
	minutes, err := pyfmt.Int(s.in.Getenv(flowFeaturesEnvStall))
	if err != nil {
		return flowFeaturesEffect{}, err
	}
	n := s.buildsIn(after, upto)
	in, err := s.within(after, upto)
	if err != nil {
		return flowFeaturesEffect{}, err
	}
	caught := 0
	for _, tf := range in {
		if flowFeaturesStalledLine(tf.f) {
			caught++
		}
	}
	begun, story := s.attempts()
	if err := pyfmt.DeltaMinutes(minutes); err != nil {
		return flowFeaturesEffect{}, err
	}
	nudged, sent, err := s.nudged(begun, story, after, upto)
	if err != nil {
		return flowFeaturesEffect{}, err
	}
	went, err := s.went(begun, nudged, minutes)
	if err != nil {
		return flowFeaturesEffect{}, err
	}
	rate := " (no builds, so no rate)"
	if n > 0 {
		rate = " (" + flowFeaturesPer100(caught, n) + " and " + flowFeaturesPer100(sent, n) + " per 100 builds)"
	}
	afterNudge := "no build nudged"
	if len(nudged) > 0 {
		afterNudge = fmt.Sprintf("%d of %s moved within %d min", went, flowFeaturesMany(len(nudged), "nudged build"), minutes)
	}
	cell := flowFeaturesMany(caught, "stall") + " caught, " + flowFeaturesMany(sent, "nudge") + " sent over " +
		flowFeaturesMany(n, "build") + rate + "; " + afterNudge
	return flowFeaturesEffect{cell: cell, on: true, did: caught > 0 || went > 0}, nil
}

// nudged is each build's ok nudges on a day of the window, and how many there are in all.
func (s *flowFeaturesState) nudged(begun map[string][]int, story func(string) string, after, upto string) (map[flowFeaturesBuild][]flowFeaturesNudge, int, error) {
	nudged := map[flowFeaturesBuild][]flowFeaturesNudge{}
	sent := 0
	for i, tf := range s.timed {
		on, err := flowFeaturesOnDays(tf.t, after, upto)
		if err != nil {
			return nil, 0, err
		}
		if on && flowFeaturesOkLine(tf.f, flowFeaturesNudges) {
			b := flowFeaturesBuildOf(begun, story(tf.f[2]), i)
			nudged[b] = append(nudged[b], flowFeaturesNudge{i, tf.t})
			sent++
		}
	}
	return nudged, sent, nil
}

// went is how many nudged builds moved: a line after a nudge, and no later than minutes after it,
// shows the build move.
func (s *flowFeaturesState) went(begun map[string][]int, nudged map[flowFeaturesBuild][]flowFeaturesNudge, minutes int) (int, error) {
	moved := map[flowFeaturesBuild]bool{}
	for i, tf := range s.timed {
		m := flowFeaturesMoved(tf.f)
		if m == "" {
			continue
		}
		b := flowFeaturesBuildOf(begun, m, i)
		for _, nu := range nudged[b] {
			if nu.i >= i {
				continue
			}
			end, err := pyfmt.AddMinutes(nu.t, minutes)
			if err != nil {
				return 0, err
			}
			c, err := pyfmt.Compare(tf.t, end)
			if err != nil {
				return 0, err
			}
			if c <= 0 {
				moved[b] = true
				break
			}
		}
	}
	return len(moved), nil
}

// goalEffect is effect:goal over a window: the builds closed under a goal that met it, off while the
// goal setting is off (or unset). It did something when one met its goal.
func (s *flowFeaturesState) goalEffect(after, upto string) (flowFeaturesEffect, error) {
	if turns := s.in.Getenv(flowFeaturesEnvGoal); turns == "" || turns == flowFeaturesGoalOff {
		return flowFeaturesEffect{cell: flowFeaturesNone}, nil
	}
	in, err := s.within(after, upto)
	if err != nil {
		return flowFeaturesEffect{}, err
	}
	var closes []string
	for _, c := range flowFeaturesGoalEnds {
		closes = append(closes, flowFeaturesClose+c)
	}
	ends, total := map[string]int{}, 0
	for _, tf := range in {
		if flowFeaturesOkLine(tf.f, closes) {
			ends[strings.TrimPrefix(tf.f[1], flowFeaturesClose)]++
			total++
		}
	}
	if total == 0 {
		return flowFeaturesEffect{cell: "no build closed under a goal", on: true}, nil
	}
	cell := fmt.Sprintf("%d of %s closed under a goal met it (%d bound, %d impossible)",
		ends["met"], flowFeaturesMany(total, "build"), ends["bound"], ends["impossible"])
	return flowFeaturesEffect{cell: cell, on: true, did: ends["met"] > 0}, nil
}
