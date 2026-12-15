package outcomesjoin

// join.go is outcomes_join.py's body: it reads the meta and the rows bash hands it, joins each
// finding to a build, and prints the header, one line per build and recurring's block. The
// binary's outcomes runs it (internal/outcomes' Report), and so does its _outcomes-join entry.

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/recurring"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// metaFields is how many tab-separated fields a meta line has: slug, kind, risk, PRs, epic and asked.
const metaFields = 6

// The columns of an outcomes_rows row, as outcomes_join.py names them: pulls, then the ones printed
// as they are from asIs (started, the four tokens_*, close_cause and the six escalation steps), then
// the subagent ones (cost, cost by model, tokens), then the slug's review and tell:findings times
// (kind=time, space-separated), read here and not printed.
const (
	dayCol      = 0
	slugCol     = 1
	attemptsCol = 11
	pullsCol    = 12
	asIs        = 13
	asIsN       = 12
	subagentN   = 3
	subagent    = asIs + asIsN
	timesCol    = subagent + subagentN
	rowCols     = timesCol + 1
)

// skippedRow is the stderr line for a row of the wrong width, and skippedCut how many characters of
// the row it quotes.
const (
	skippedRow = "outcomes: skipped a row of %d columns, not %d: %s"
	skippedCut = 80
)

// The verdicts a finding is counted under, the answers of story_merged, and attempts on a first build.
const (
	fixedVerdict    = "fixed"
	declinedVerdict = "declined"
	trueText        = "true"
	falseText       = "false"
	firstAttempt    = "1"
)

// The recurring block's window: a kind fixed on RecurringMinPRs or more PRs in the last RecurringDays
// days, as outcomes_join.py's RECURRING_MIN_PRS and RECURRING_DAYS.
const (
	RecurringMinPRs = 3
	RecurringDays   = 30
)

// boardLogArgs is the board log the waits read: each status change with its committer time, with
// explicit prefixes and no colour, whatever the user's diff.noprefix, diff.dstPrefix or color.ui.
var boardLogArgs = []string{"-p", "-U0", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "-G^status:", "--format=%x01%ct"}

// headHead and headTail are the header's columns before and after the phases' *_min columns. Columns
// are only ever appended, never inserted or reordered: review-yield and flow read them by name, and a
// saved report or a script that cuts by position still lines up with a new one.
const (
	headHead = "date\tslug\tkind\trisk\trole\tmodel\teffort\tcost_usd\ttokens\ttells_findings\ttells_nudge\ttells_resume\tcloses\tfindings_fixed\tpr\tpr_state\tattempts" +
		"\tstarted\ttokens_input\ttokens_cache_write\ttokens_cache_read\ttokens_output\tclose_cause" +
		"\tescalate_at\tdialog_at\tdialog\tescalated_at\treset_at\tdrop_at" +
		"\tepic\tmerged_at\tstory_merged\tfindings_declined\tfindings_fixed_by\tfindings_declined_by" +
		"\tpr_created_at\tstart_to_pr_min\tpr_to_merge_min\tmain_merges\tsubagent_cost_usd\tsubagent_cost_by_model\tsubagent_tokens"
	headTail  = "\trework\theld_min\tready_wait_min\tgreen_to_review_min\treview_wait_spans"
	minSuffix = "_min"
)

// Header is the join's header line, without its newline.
func Header() string {
	var b strings.Builder
	b.WriteString(headHead)
	for _, p := range report.Phases() {
		b.WriteString("\t" + p + minSuffix)
	}
	return b.String() + headTail
}

// Join is what outcomes_join.py reads beyond its three paths: the store, git and the rework column's
// gh, cache and findings reader, then what bash hands it in the environment.
type Join struct {
	Store  iface.Store
	Repo   iface.Repo
	Rework Rework
	// Meta is SWARM_META: per slug, `<slug> <kind> <risk> <PRs> <epic> <asked>` tab-separated, a line
	// each; a line of any other width is no meta.
	Meta string
	// Rows is SWARM_ROWS: outcomes_rows' rows, a line each.
	Rows string
	// Since is SWARM_REWORK_SINCE, which bounds rework's search; "" for none.
	Since string
	// Backlog is SWARM_BACKLOG_CONDUCTOR, the backlog conductor's name today.
	Backlog        string
	Stdout, Stderr io.Writer
	// Block takes the recurring block, which follows the rows; nil writes it to Stdout.
	Block io.Writer
}

// Paths is the join's three arguments: findings.tsv, the board and events.tsv.
type Paths struct {
	Findings, Board, Events string
}

// meta is one slug's meta line, past its slug.
type meta struct {
	kind, risk, prs, epic, asked string
}

// build is one row the join keeps: its columns, its slug's meta and its PR (PROf).
type build struct {
	f    []string
	meta meta
	pr   PR
}

// counts is a build's findings by verdict and reviewer.
type counts map[[2]string]int

// lineBreaks are the characters Python's str.splitlines ends a line at, besides \r\n.
const lineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// splitLines is Python's str.splitlines: \r\n or any of lineBreaks ends a line, and a last line
// that ends in one adds no empty line.
func splitLines(s string) []string {
	var lines []string
	for s != "" {
		i := strings.IndexAny(s, lineBreaks)
		if i < 0 {
			return append(lines, s)
		}
		lines = append(lines, s[:i])
		if strings.HasPrefix(s[i:], "\r\n") {
			s = s[i+2:]
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		s = s[i+size:]
	}
	return lines
}

// readMeta is outcomes_join.py's meta: each line of six tab-separated fields, by its slug, the last
// line of a slug winning.
func readMeta(text string) map[string]meta {
	m := map[string]meta{}
	for _, l := range splitLines(text) {
		f := strings.Split(l, "\t")
		if len(f) == metaFields {
			m[f[0]] = meta{kind: f[1], risk: f[2], prs: f[3], epic: f[4], asked: f[5]} // outcome-scan: ok a SWARM_META line, not a row of events.tsv
		}
	}
	return m
}

// cutRunes is s cut to its first n characters, as Python's s[:n].
func cutRunes(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

// readRows is the rows of rowCols columns, each with its meta and PR. A row of another width (a
// damaged log, or the two files out of step) is skipped with a line for stderr, never the report.
func readRows(text string, metas map[string]meta) ([]build, []string) {
	var builds []build
	var notes []string
	for _, line := range splitLines(text) {
		f := strings.Split(line, "\t")
		if len(f) != rowCols {
			notes = append(notes, fmt.Sprintf(skippedRow, len(f), rowCols, pyfmt.Repr(cutRunes(line, skippedCut))))
			continue
		}
		m := metas[f[slugCol]]
		builds = append(builds, build{f: f, meta: m, pr: PROf(m.prs, f[pullsCol])})
	}
	return builds, notes
}

// joinFindings gives each finding to the latest build on its PR that started on or before the
// finding (both are local dates), so a PR two builds share counts each finding once.
func joinFindings(builds []build, rows [][]string) []counts {
	found := make([]counts, len(builds))
	for i := range found {
		found[i] = counts{}
	}
	for _, r := range rows {
		day, key, verdict, reviewer := r[0], report.PRKey(r[2]), r[4], r[5] // outcome-scan: ok findings.tsv's verdict, not events.tsv's outcome
		on := -1
		for i, b := range builds {
			if b.pr.URL != "" && report.PRKey(b.pr.URL) == key && b.f[dayCol] <= day {
				on = i
			}
		}
		if on >= 0 {
			found[on][[2]string{verdict, reviewer}]++
		}
	}
	return found
}

// by is by(c, outcome): each reviewer's count of the verdict, as <reviewer>:<n>, sorted by reviewer.
func by(c counts, verdict string) string {
	var who []string
	for k := range c {
		if k[0] == verdict {
			who = append(who, k[1])
		}
	}
	slices.Sort(who)
	out := make([]string, len(who))
	for i, w := range who {
		out[i] = w + ":" + strconv.Itoa(c[[2]string{verdict, w}])
	}
	return strings.Join(out, " ")
}

// total is the findings of the verdict, from every reviewer.
func total(c counts, verdict string) string {
	n := 0
	for k, v := range c {
		if k[0] == verdict {
			n += v
		}
	}
	return strconv.Itoa(n)
}

// Run is outcomes_join.py over p: it prints the rows' notes and rework's to Stderr, and the header,
// a line per build and, after a blank line, the recurring block to Stdout. It gives an error where
// the Python raises, once it has printed what the Python printed by then.
func (j Join) Run(p Paths) error {
	metas := readMeta(j.Meta)
	builds, notes := readRows(j.Rows, metas)
	if err := j.note(notes); err != nil {
		return err
	}
	findings, err := j.Rework.Findings.FindingRows(p.Findings, nil, findingsWidth)
	if err != nil {
		return err
	}
	found := joinFindings(builds, findings)
	events, err := ReadEvents(j.Store, p.Events)
	if err != nil {
		return err
	}
	named := NamedReviews(events, slugPRs(metas))
	w := NewWaits(j.Store, p.Events, j.Backlog)
	log, err := recurring.BoardLog(j.Repo, p.Board, boardLogArgs...)
	if err != nil {
		return err
	}
	if err := w.ReadBoard(log); err != nil {
		return err
	}
	w.ReadOKLines(events)
	rework, notes, err := j.Rework.Column(reworkBuilds(builds), j.Since, p.Findings)
	if nerr := j.note(notes); nerr != nil {
		return nerr
	}
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(j.Stdout, Header()); err != nil {
		return err
	}
	for i, b := range builds {
		if _, err := fmt.Fprintln(j.Stdout, strings.Join(b.line(found[i], rework[i], named, w), "\t")); err != nil {
			return err
		}
	}
	return j.recurringBlock(p)
}

// note prints each line to Stderr.
func (j Join) note(lines []string) error {
	for _, l := range lines {
		if _, err := fmt.Fprintln(j.Stderr, l); err != nil {
			return err
		}
	}
	return nil
}

// slugPRs is each slug's PRs, Parsed from its meta, which a bare review's open PR is read from.
func slugPRs(metas map[string]meta) map[string][]PR {
	prs := map[string][]PR{}
	for slug, m := range metas {
		prs[slug] = Parsed(m.prs)
	}
	return prs
}

// reworkBuilds is what the rework column reads of each build.
func reworkBuilds(builds []build) []Build {
	out := make([]Build, len(builds))
	for i, b := range builds {
		out[i] = Build{Asked: b.meta.asked != "", PR: b.pr.URL, State: b.pr.State, MergedAt: b.pr.MergedAt}
	}
	return out
}

// line is one build's printed columns.
func (b build) line(c counts, rework string, named map[string][]string, w *Waits) []string {
	f, m, pr := b.f, b.meta, b.pr
	slug, attempts := f[slugCol], f[attemptsCol]
	// Unknown (empty) unless gh answered for a story it could read: then true when any PR of its head merged.
	storyMerged := ""
	if m.asked != "" {
		storyMerged = falseText
		if slices.ContainsFunc(Parsed(m.prs), func(p PR) bool { return p.State == mergedState }) {
			storyMerged = trueText
		}
	}
	merged := ""
	if m.asked != "" && pr.State == mergedState {
		merged = pr.MergedAt
	}
	times := strings.FieldsFunc(f[timesCol], pySpace)
	if pr.URL != "" {
		times = append(times, named[report.PRKey(pr.URL)]...)
	}
	out := slices.Concat(f[:slugCol+1], []string{m.kind, m.risk}, f[slugCol+1:attemptsCol],
		[]string{total(c, fixedVerdict), pr.URL, pr.State, attempts}, f[asIs:subagent],
		[]string{m.epic, merged, storyMerged, total(c, declinedVerdict), by(c, fixedVerdict), by(c, declinedVerdict),
			pr.CreatedAt, Minutes(f[asIs], pr.CreatedAt), Minutes(pr.CreatedAt, merged), pr.MainMerges},
		f[subagent:timesCol], TimeInState(f[asIs], merged, pr, times), []string{rework})
	if attempts == firstAttempt {
		out = append(out, w.Held(slug, m.epic, f[asIs]), w.ReadyWait(slug, f[asIs]))
	} else {
		out = append(out, "", "")
	}
	return append(out, w.GreenToReview(slug, pr), ReviewWaitSpans(f[asIs], merged, pr, times))
}

// recurringBlock prints, after a blank line, recurring's block: the kinds fixed (or escaped) on
// RecurringMinPRs or more PRs in the last RecurringDays days. flow and review-yield skip these lines:
// they are not a row's width. Nothing when no kind recurs.
func (j Join) recurringBlock(p Paths) error {
	today, err := clock.Today()
	if err != nil {
		return err
	}
	fixes, err := recurring.DatedFixes(j.Rework.Findings, p.Findings, today)
	if err != nil {
		return err
	}
	var checkErr error
	check := func(kind string) (recurring.Check, bool) {
		c, ok, err := recurring.CheckStory(j.Repo, p.Board, kind)
		if err != nil && checkErr == nil {
			checkErr = err
		}
		return c, ok
	}
	lines := recurring.Block(fixes, check, recurring.Window{Today: today, Days: RecurringDays, MinPRs: RecurringMinPRs})
	if checkErr != nil {
		return checkErr
	}
	if len(lines) == 0 {
		return nil
	}
	block := j.Block
	if block == nil {
		block = j.Stdout
	}
	_, err = fmt.Fprint(block, "\n"+strings.Join(lines, "\n")+"\n")
	return err
}
