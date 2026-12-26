package sections

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reviewers"
)

// flowReviewersName is the reviewers section's name: its marker is bin/sections/flow/reviewers.
const flowReviewersName = "reviewers"

// flowReviewersEnvBoard is the board's folder, as internal/flow's Context sets it, where
// the split block reads a child epic's parent.
const flowReviewersEnvBoard = "SWARM_BOARD"

// The outcomes columns the section reads.
const (
	flowReviewersPR       = "pr"
	flowReviewersEpic     = "epic"
	flowReviewersDate     = "date"
	flowReviewersTells    = "tells_findings"
	flowReviewersSlug     = "slug"
	flowReviewersRework   = "rework"
	flowReviewersState    = "pr_state"
	flowReviewersMergedAt = "merged_at"
)

// The findings outcomes and the reason the section counts.
const (
	flowReviewersFixed    = "fixed"
	flowReviewersDeclined = "declined"
	flowReviewersStale    = "stale" // a finding the code had already fixed when it was raised
	flowReviewersDeferred = "deferred"
	flowReviewersMerged   = "MERGED" // outcomes' pr_state of a merged PR
	flowReviewersReworked = "1"      // outcomes' rework cell of a PR a later fix reworked
)

// The widths the findings rows are read to: up to the reason, then up to the round.
const (
	flowReviewersReasonWidth = 7
	flowReviewersRoundWidth  = 8
)

// The lines the section prints, as flow_reviewers.py prints them.
const (
	flowReviewersAll          = "all" // the reviewer or kind of a total
	flowReviewersNoRate       = "-"   // the decline rate where nothing was raised
	flowReviewersCountsHeader = "reviewer\tkind\traised\tfixed\tdeclined\tstale\tdecline_rate\trework\tdeferred"
	flowReviewersRoundsHeader = "\nprs\trounds\trounds_per_pr\tmax_rounds"
	flowReviewersByRound      = "\nround\treviewer\tfixed\tdeclined\t"
	flowReviewersShare        = "\tshare_fixed"
	flowReviewersUnknownRound = "unknown"
	flowReviewersStopHeader   = "\nstory\tpr\tstopped_round\twhy"
	flowReviewersNoSlug       = "-"
	flowReviewersUnmerged     = "unmerged"
	flowReviewersAfterFixes   = "merged-after-fixes"
	flowReviewersPass         = "pass"
	flowReviewersPRHeader     = "\npr"
	flowReviewersReworkLine   = "\nrework: outcomes could not list every merged PR with gh (it failed or hit its limit), so some rework is unknown and counts as none."
)

// flowReviewersReasons are the decline reasons the by-round table counts, in its column order.
var flowReviewersReasons = []string{"nit", "out-of-scope", "wrong", flowReviewersDeferred}

// flowReviewersDigitOnly is what Python's str.isdigit takes and int() refuses: Unicode's
// Numeric_Type=Digit, which Go's unicode tables do not hold, as python3 3.14.7 (Unicode 16.0.0)
// lists it. internal/dataset's recDigitOnly is the same table.
var flowReviewersDigitOnly = &unicode.RangeTable{
	R16: []unicode.Range16{
		{0xB2, 0xB3, 1}, {0xB9, 0xB9, 1}, {0x1369, 0x1371, 1}, {0x19DA, 0x19DA, 1}, {0x2070, 0x2070, 1},
		{0x2074, 0x2079, 1}, {0x2080, 0x2089, 1}, {0x2460, 0x2468, 1}, {0x2474, 0x247C, 1},
		{0x2488, 0x2490, 1}, {0x24EA, 0x24EA, 1}, {0x24F5, 0x24FD, 1}, {0x24FF, 0x24FF, 1},
		{0x2776, 0x277E, 1}, {0x2780, 0x2788, 1}, {0x278A, 0x2792, 1},
	},
	R32: []unicode.Range32{
		{0x10A40, 0x10A43, 1}, {0x10E60, 0x10E68, 1}, {0x11052, 0x1105A, 1}, {0x1F100, 0x1F10A, 1},
	},
	LatinOffset: 2,
}

func init() {
	Register(FlowRunner, flowReviewersName, Section{Run: flowReviewers})
}

// flowReviewers is flow's reviewers section, a port of bin/lib/flow_reviewers.py. It prints, in this
// order: findings raised, fixed, declined and stale per reviewer and kind, with the decline rate, the
// reworked PRs among those it raised them on and the declined findings whose reason is deferred;
// internal/reviewers' split block; review rounds per PR; the yield of each review round and the
// round each story's review stopped in; with --epic, the PRs counted; the rework-unknown line; and
// internal/reviewers' merged-without-codex block.
//
// Its context comes from ReadFlow: the window, --epic, events.tsv's and findings.tsv's paths and
// outcomes' rows, those with a PR and, with --epic, that epic's alone. SWARM_BOARD names the board.
// It calls gh only for the split block's PR branches, with --epic, and takes no lock.
//
// Where the Python raises, the section fails through Fail with the text str(e) gives, after the
// lines the Python had printed by then: a row with no column the section reads (a KeyError, the
// quoted column), a tells_findings or round that int() refuses (its ValueError), and each block's
// own error. An events.tsv that is there and cannot be read gives Go's os error text. The wrong
// number of arguments exits 2.
func flowReviewers(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowReviewersName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	s := &flowReviewersRun{in: in, since: arg["since"], until: arg["until"], epic: arg["epic"],
		findings: arg["findings"], events: arg["events"]}
	if err := s.keep(f.Rows); err != nil {
		return in.Fail(err.Error())
	}
	for _, step := range []func() error{s.counts, s.splits, s.rounds, s.byRound, s.prs, s.rework, s.codex} {
		if err := step(); err != nil {
			if _, ok := err.(flowReviewersWriteError); ok {
				return 1
			}
			return in.Fail(err.Error())
		}
	}
	return 0
}

// flowReviewersRun is one run of the section: its context, outcomes' rows it keeps and what one
// part hands the next.
type flowReviewersRun struct {
	in                                   Input
	since, until, epic, findings, events string
	rows                                 []map[string]string
	urls                                 map[string]string // the first URL each PR was written as
	counted                              map[string]bool   // the PRs the window's fixed and declined findings name
	rounded                              map[string]int    // tells_findings per PR in the window
}

// flowReviewersWriteError is a write to stdout that failed: the section exits 1 with no error line.
type flowReviewersWriteError struct{ error }

// flowReviewersKeyError is str(KeyError(key)): the key in quotes.
func flowReviewersKeyError(key string) error { return fmt.Errorf("%s", pyfmt.Repr(key)) }

// flowReviewersCol is row[key], and Python's KeyError where the row has no such column.
func flowReviewersCol(row map[string]string, key string) (string, error) {
	v, ok := row[key]
	if !ok {
		return "", flowReviewersKeyError(key)
	}
	return v, nil
}

// write prints lines, each ended by a newline, as Python's print writes them.
func (s *flowReviewersRun) write(lines ...string) error {
	if _, err := io.WriteString(s.in.Stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return flowReviewersWriteError{err}
	}
	return nil
}

// keep is rows = [r for r in rows if r["pr"] and (not epic or r["epic"] == epic)], then urls.
func (s *flowReviewersRun) keep(rows [][]Field) error {
	for _, fields := range rows {
		r := map[string]string{}
		for _, fl := range fields {
			r[fl.Key] = fl.Value
		}
		pr, err := flowReviewersCol(r, flowReviewersPR)
		if err != nil {
			return err
		}
		if pr == "" {
			continue
		}
		if s.epic != "" {
			e, err := flowReviewersCol(r, flowReviewersEpic)
			if err != nil {
				return err
			}
			if e != s.epic {
				continue
			}
		}
		s.rows = append(s.rows, r)
	}
	s.urls = map[string]string{}
	for i := len(s.rows) - 1; i >= 0; i-- {
		s.urls[report.PRKey(s.rows[i][flowReviewersPR])] = s.rows[i][flowReviewersPR]
	}
	return nil
}

// flowReviewersKey is a reviewer and kind; an all flag is the Python's None, the all of a reviewer or
// kind, apart from a finding whose kind is the word all.
type flowReviewersKey struct {
	who, kind       string
	allWho, allKind bool
}

// flowReviewersCount is one key's counts: by outcome and deferred, and the PRs it was raised on (none for a stale row).
type flowReviewersCount struct {
	n  map[string]int
	on map[string]bool
}

// counts prints the per reviewer and kind table over the window's findings. A stale row counts in the
// stale column alone: raised, the decline rate, rework and --epic's PR list leave it out.
func (s *flowReviewersRun) counts() error {
	outcomes := []string{flowReviewersFixed, flowReviewersDeclined, flowReviewersStale}
	rows, err := report.Findings{Store: s.in.Store}.FindingRows(s.findings, outcomes, flowReviewersReasonWidth)
	if err != nil {
		return err
	}
	c := map[flowReviewersKey]*flowReviewersCount{}
	var order []flowReviewersKey
	get := func(k flowReviewersKey) *flowReviewersCount {
		if c[k] == nil {
			c[k] = &flowReviewersCount{n: map[string]int{}, on: map[string]bool{}}
			order = append(order, k)
		}
		return c[k]
	}
	s.counted = map[string]bool{}
	for _, r := range rows {
		day, kind, pr, outcome, reviewer, reason := r[0], r[1], r[2], r[4], r[5], r[6] // outcome-scan: ok findings.tsv's outcome, not events.tsv's
		key := report.PRKey(pr)
		if s.since > day || day > s.until {
			continue
		}
		if _, ok := s.urls[key]; s.epic != "" && !ok {
			continue
		}
		stale := outcome == flowReviewersStale
		if !stale {
			s.counted[key] = true
		}
		for _, k := range []flowReviewersKey{{who: reviewer, kind: kind}, {who: reviewer, allKind: true},
			{allWho: true, kind: kind}, {allWho: true, allKind: true}} {
			got := get(k)
			got.n[outcome]++
			if outcome == flowReviewersDeclined && reason == flowReviewersDeferred {
				got.n[flowReviewersDeferred]++
			}
			if !stale {
				got.on[key] = true
			}
		}
	}
	reworked := map[string]bool{}
	for _, r := range s.rows {
		if r[flowReviewersRework] == flowReviewersReworked {
			reworked[report.PRKey(r[flowReviewersPR])] = true
		}
	}
	line := func(k flowReviewersKey) string {
		got := c[k]
		if got == nil {
			got = &flowReviewersCount{}
		}
		fixed, declined := got.n[flowReviewersFixed], got.n[flowReviewersDeclined]
		raised := fixed + declined
		rate := flowReviewersNoRate
		if raised > 0 {
			rate = fmt.Sprintf("%d%%", int(float64(100*declined)/float64(raised)+0.5))
		}
		rework := 0
		for pr := range got.on {
			if reworked[pr] {
				rework++
			}
		}
		who, kind := k.who, k.kind
		if k.allWho {
			who = flowReviewersAll
		}
		if k.allKind {
			kind = flowReviewersAll
		}
		return strings.Join([]string{who, kind, fmt.Sprint(raised), fmt.Sprint(fixed), fmt.Sprint(declined),
			fmt.Sprint(got.n[flowReviewersStale]), rate, fmt.Sprint(rework), fmt.Sprint(got.n[flowReviewersDeferred])}, "\t")
	}
	kinds := func(allWho bool, who string) []flowReviewersKey {
		var ks []flowReviewersKey
		for _, k := range order {
			if k.allWho == allWho && k.who == who && !k.allKind {
				ks = append(ks, k)
			}
		}
		slices.SortStableFunc(ks, func(a, b flowReviewersKey) int {
			if d := c[b].n[flowReviewersDeclined] - c[a].n[flowReviewersDeclined]; d != 0 {
				return d
			}
			return strings.Compare(a.kind, b.kind)
		})
		return ks
	}
	lines := []string{flowReviewersCountsHeader}
	var whos []string
	for _, k := range order {
		if !k.allWho && !slices.Contains(whos, k.who) {
			whos = append(whos, k.who)
		}
	}
	slices.Sort(whos) // UTF-8's byte order is Python's code point order
	for _, who := range whos {
		lines = append(lines, line(flowReviewersKey{who: who, allKind: true}))
		for _, k := range kinds(false, who) {
			lines = append(lines, line(k))
		}
	}
	for _, k := range kinds(true, "") {
		lines = append(lines, line(k))
	}
	lines = append(lines, line(flowReviewersKey{allWho: true, allKind: true}))
	return s.write(lines...)
}

// splits prints internal/reviewers' split block.
func (s *flowReviewersRun) splits() error {
	text, err := reviewers.SplitBlock(reviewers.SplitInput{Store: s.in.Store, Repo: s.in.Repo, Host: s.in.Host,
		Findings: s.findings, Board: s.in.Getenv(flowReviewersEnvBoard), Epic: s.epic, Since: s.since, Until: s.until})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(s.in.Stdout, text); err != nil {
		return flowReviewersWriteError{err}
	}
	return nil
}

// rounds prints the window's PRs, their review rounds (tells_findings), the rounds per PR rounded to
// one place, and the most rounds of one PR.
func (s *flowReviewersRun) rounds() error {
	s.rounded = map[string]int{}
	var order []string
	for _, r := range s.rows {
		day, err := flowReviewersCol(r, flowReviewersDate)
		if err != nil {
			return err
		}
		if s.since > day || day > s.until {
			continue
		}
		n, err := flowReviewersTellsOf(r)
		if err != nil {
			return err
		}
		k := report.PRKey(r[flowReviewersPR])
		if _, ok := s.rounded[k]; !ok {
			order = append(order, k)
		}
		s.rounded[k] += n
	}
	total, most := 0, 0
	for i, k := range order {
		total += s.rounded[k]
		if i == 0 || s.rounded[k] > most {
			most = s.rounded[k]
		}
	}
	per := "0"
	if len(order) > 0 {
		per = pyfmt.G(pyfmt.RoundTo(float64(total)/float64(len(order)), 1))
	}
	return s.write(flowReviewersRoundsHeader, fmt.Sprintf("%d\t%d\t%s\t%d", len(order), total, per, most))
}

// flowReviewersTellsOf is int(r["tells_findings"]).
func flowReviewersTellsOf(r map[string]string) (int, error) {
	v, err := flowReviewersCol(r, flowReviewersTells)
	if err != nil {
		return 0, err
	}
	return pyfmt.Int(v)
}

// flowReviewersRound is a by-round key: a round (known false where the row has none) and a
// reviewer (all where the Python's is None).
type flowReviewersRound struct {
	n          int
	known, all bool
	who        string
}

// byRound prints, once a row in the window has a round, the yield of each review round per
// reviewer and in all, then the round each story PR's review stopped in, and why.
func (s *flowReviewersRun) byRound() error {
	rows, err := report.Findings{Store: s.in.Store}.FindingRows(s.findings, nil, flowReviewersRoundWidth)
	if err != nil {
		return err
	}
	byRound := map[flowReviewersRound]map[string]int{}
	perPR := map[string]map[int]int{}
	seen, seenOrder := map[string]string{}, []string{}
	for _, r := range rows {
		day, pr, outcome, reviewer, reason, round := r[0], r[2], r[4], r[5], r[6], r[7] // outcome-scan: ok findings.tsv's outcome, not events.tsv's
		key := report.PRKey(pr)
		if _, ok := s.urls[key]; s.epic != "" && !ok {
			continue
		}
		n, known := 0, false
		if flowReviewersIsDigit(round) {
			if n, err = pyfmt.Int(round); err != nil {
				return err
			}
			known = true
		}
		if n != 0 {
			if perPR[key] == nil {
				perPR[key] = map[int]int{}
			}
			perPR[key][n] += flowReviewersBool(outcome == flowReviewersFixed) // a round with no fix still counts as logged
		}
		if s.since > day || day > s.until {
			continue
		}
		for _, k := range []flowReviewersRound{{n: n, known: known, who: reviewer}, {n: n, known: known, all: true}} {
			if byRound[k] == nil {
				byRound[k] = map[string]int{}
			}
			byRound[k][outcome]++
			if outcome == flowReviewersDeclined {
				byRound[k][reason]++ // a reason shares the outcomes' counter, as the Python's Counter does
			}
		}
		if _, ok := seen[key]; n != 0 && !ok {
			seen[key] = pr
			seenOrder = append(seenOrder, key)
		}
	}
	if err := s.roundTable(byRound); err != nil {
		return err
	}
	if !flowReviewersAnyRound(byRound) {
		return nil
	}
	return s.stops(perPR, seen, seenOrder)
}

// flowReviewersAnyRound is whether a key of byRound has a round.
func flowReviewersAnyRound(byRound map[flowReviewersRound]map[string]int) bool {
	for k := range byRound {
		if k.known {
			return true
		}
	}
	return false
}

// flowReviewersIsDigit is Python's str.isdigit: s is not empty and each character is a decimal digit
// or one of Unicode's other digits.
func flowReviewersIsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) && !unicode.Is(flowReviewersDigitOnly, r) {
			return false
		}
	}
	return true
}

// roundTable prints the by-round table, when a key has a round: rounds in order, unknown last, each
// reviewer by name, then all.
func (s *flowReviewersRun) roundTable(byRound map[flowReviewersRound]map[string]int) error {
	if !flowReviewersAnyRound(byRound) {
		return nil
	}
	keys := make([]flowReviewersRound, 0, len(byRound))
	for k := range byRound {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b flowReviewersRound) int {
		switch {
		case a.known != b.known:
			return flowReviewersBool(!a.known) - flowReviewersBool(!b.known)
		case a.n != b.n:
			return a.n - b.n
		case a.all != b.all:
			return flowReviewersBool(a.all) - flowReviewersBool(b.all)
		}
		return strings.Compare(a.who, b.who)
	})
	lines := []string{flowReviewersByRound + strings.Join(flowReviewersReasons, "\t") + flowReviewersShare}
	for _, k := range keys {
		got := byRound[k]
		round, who := flowReviewersUnknownRound, k.who
		if k.known {
			round = fmt.Sprint(k.n)
		}
		if k.all {
			who = flowReviewersAll
		}
		f := []string{round, who, fmt.Sprint(got[flowReviewersFixed]), fmt.Sprint(got[flowReviewersDeclined])}
		for _, reason := range flowReviewersReasons {
			f = append(f, fmt.Sprint(got[reason]))
		}
		raised := got[flowReviewersFixed] + got[flowReviewersDeclined]
		f = append(f, fmt.Sprintf("%d%%", int(float64(100*got[flowReviewersFixed])/float64(raised)+0.5)))
		lines = append(lines, strings.Join(f, "\t"))
	}
	return s.write(lines...)
}

// flowReviewersBool is a bool as Python sorts it: 0 for false, 1 for true.
func flowReviewersBool(b bool) int {
	if b {
		return 1
	}
	return 0
}

// stops prints each story PR the window's rounds name, by slug, with the round its review stopped
// in: its tells_findings over every row plus one, never below its last logged round.
func (s *flowReviewersRun) stops(perPR map[string]map[int]int, seen map[string]string, order []string) error {
	slugOf := map[string]string{}
	for _, r := range s.rows {
		slug, err := flowReviewersCol(r, flowReviewersSlug)
		if err != nil {
			return err
		}
		slugOf[report.PRKey(r[flowReviewersPR])] = slug
	}
	sent := map[string]int{}
	for _, r := range s.rows {
		n, err := flowReviewersTellsOf(r)
		if err != nil {
			return err
		}
		sent[report.PRKey(r[flowReviewersPR])] += n
	}
	merged := map[string]bool{}
	for _, r := range s.rows {
		if r[flowReviewersState] == flowReviewersMerged || r[flowReviewersMergedAt] != "" {
			merged[report.PRKey(r[flowReviewersPR])] = true
		}
	}
	slug := func(k string) string {
		if v, ok := slugOf[k]; ok {
			return v
		}
		return flowReviewersNoSlug
	}
	keys := slices.Clone(order)
	slices.SortFunc(keys, func(a, b string) int {
		if c := strings.Compare(slug(a), slug(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	lines := []string{flowReviewersStopHeader}
	for _, k := range keys {
		stop := sent[k] + 1
		for n := range perPR[k] {
			stop = max(stop, n)
		}
		why := flowReviewersPass
		switch {
		case !merged[k]:
			why = flowReviewersUnmerged
		case perPR[k][stop] != 0:
			why = flowReviewersAfterFixes
		}
		url, ok := s.urls[k]
		if !ok {
			url = seen[k]
		}
		lines = append(lines, fmt.Sprintf("%s\t%s\t%d\t%s", slug(k), url, stop, why))
	}
	return s.write(lines...)
}

// prs prints, with --epic, the PRs the window's fixed and declined findings and its rounds counted, sorted.
func (s *flowReviewersRun) prs() error {
	if s.epic == "" {
		return nil
	}
	var prs []string
	for k := range s.counted {
		prs = append(prs, s.urls[k])
	}
	for k := range s.rounded {
		if !s.counted[k] {
			prs = append(prs, s.urls[k])
		}
	}
	slices.Sort(prs)
	return s.write(append([]string{flowReviewersPRHeader}, prs...)...)
}

// rework prints the rework-unknown line when outcomes could not judge some PR's rework.
func (s *flowReviewersRun) rework() error {
	unknown, err := report.ReworkUnknown(s.rows, s.since)
	if err != nil || !unknown {
		return err
	}
	return s.write(flowReviewersReworkLine)
}

// codex prints internal/reviewers' merged-without-codex block, from events.tsv and the rows alone.
func (s *flowReviewersRun) codex() error {
	for _, r := range s.rows {
		if r[flowReviewersMergedAt] == "" {
			continue
		}
		if _, err := flowReviewersCol(r, flowReviewersSlug); err != nil {
			return err
		}
	}
	var events []byte
	if _, err := s.in.Store.Stat(s.events); err == nil {
		if events, err = s.in.Store.ReadFile(s.events); err != nil {
			return err
		}
	}
	text, err := reviewers.CodexBlock(reviewers.CodexInput{Events: events, Rows: s.rows, Since: s.since, Until: s.until})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(s.in.Stdout, text); err != nil {
		return flowReviewersWriteError{err}
	}
	return nil
}
