package next

// front.go is next's front lines: the lines next prints before its step, from the board, its board
// state, .swarm/state's tab records, the conductors' reports and events.tsv alone, so no read of herdr
// or gh, and no time limit on one, can cut them.

import (
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/collected"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// The front matter the front lines read, and the values they compare against.
const (
	frontKeyStatus  = "status"
	frontKeyDepends = "depends_on"
	frontKeyParent  = "parent"
	frontKeyEpic    = "epic"
	frontKeyHeldFor = "held_for"
	frontKeyKind    = "kind"
	frontActive     = "active"
	frontReady      = "ready"
	frontItemSuffix = ".md"
)

// The tab records: next_pane writes "<pane> <name>" lines into .swarm/state/<tab>, and start_conductor
// names its pane conductor, in a tab named for its epic (its parent: picks only the workspace). A tab
// past the first is <tab>-<n>. A record may also name the conductor itself: conductor_name,
// conduct-<epic> as agent_name cuts it.
const (
	frontConductorRecord = "conductor"
	frontConductorPrefix = "conduct-"
	frontNameMax         = 32 // bash's AGENT_NAME_MAX
	frontTabSep          = "-"
)

// frontPaneRe is a tab record's pane id, as own_panes and cut_names read it.
var frontPaneRe = regexp.MustCompile(`^[A-Za-z0-9]+:[A-Za-z0-9]+$`)

// FrontBoard is what Front reads: the board through Opener, the tab records (FrontReadRecords), and
// Reported, true for an epic whose conductor left a report the lead has not collected
// (FrontReportOutstanding).
// HeldOnly leaves the conduct lines out: next_report sets it while a red main's fix-main is the step,
// which comes ahead of every other build.
// Reports are the conductors' reports on disk, with their times, and Events is events.tsv's rows
// (FrontEventRows): the idle lines read them alone.
// Held is each story slug under the lead's hold (FrontLeadHolds): no conductor starts one, so it gives
// its epic no conduct line. Nil holds none.
type FrontBoard struct {
	Opener   *unblockscan.Opener
	Records  FrontRecords
	Reported func(epic string) bool
	HeldOnly bool
	Reports  []collected.Report
	Events   [][]string
	Held     map[string]bool
}

// FrontRecords is what the tab records say: Tabs, each tab with a line whose name is conductor, and
// Names, every name a line gives.
type FrontRecords struct {
	Tabs, Names map[string]bool
}

// Front gives next's front lines, in this order:
//
//   - `conduct <epic>` for each epic that is active, still open (open_item), has a ready story of a
//     kind an agent builds that is not under the lead's hold (Held), has no open entry in its
//     depends_on less its parent: (open_deps, as epic_deps reads it), and no conductor record: a conductor line in a tab that is its own (frontTabOwner), or a line naming
//     conduct-<epic>, and no report its conductor left that is not collected yet;
//   - `finish <epic>: no story left on the board` for each epic FrontFinishes names;
//   - `held <slug> (<held_for>), exit: swarm.sh reset <slug> <reason>` for each story with held_for:
//     (get_fm: its board state, else its front matter);
//   - `idle: conductor <name> has reported (<time>), exit: read <file> and relay it, then swarm.sh close
//     <name>` for each of Reports that the lead has not collected (collected.Uncollected over Events),
//     in the order given, its time in UTC as events.tsv writes it and <file> the report's path as the
//     caller found it. HeldOnly keeps these: collecting a report starts no build.
//   - `lead <slug> is ready and holds <epics>, exit: do its steps, then swarm.sh finish <slug>` for each
//     ready lead story that holds an epic open (frontLeads), the epics that wait on it directly or
//     through other epics. HeldOnly keeps these too: the lead's own steps start no build.
//
// An epic with no story ready to build gets no conduct line: a conductor would start nothing, and
// next_step names its plan, its report or the gate itself.
// Nor does one with a report not yet collected: collecting it comes first.
// HeldOnly leaves the finish lines out with the conduct lines, as a finish opens a board PR to merge
// and nothing else merges while main is red.
// A conductor record is never checked against herdr, so one left by a conductor whose pane closed
// still counts. Epics and stories come in the store's order. Its error is a read that failed.
func Front(b FrontBoard) ([]string, error) {
	var lines []string
	if !b.HeldOnly {
		epics, err := FrontConducts(b)
		if err != nil {
			return nil, err
		}
		for _, e := range epics {
			lines = append(lines, "conduct "+e)
		}
		finishes, err := FrontFinishes(b)
		if err != nil {
			return nil, err
		}
		for _, e := range finishes {
			lines = append(lines, "finish "+e+FrontFinishWhy)
		}
	}
	for _, s := range b.Opener.Stories() {
		held, err := b.Opener.GetFM(s, frontKeyHeldFor)
		if err != nil {
			return nil, err
		}
		if held != "" {
			slug := frontSlug(s)
			lines = append(lines, "held "+slug+" ("+held+"), exit: swarm.sh reset "+slug+" <reason>")
		}
	}
	for _, r := range collected.Uncollected(b.Reports, b.Events) {
		lines = append(lines, "idle: conductor "+r.Conductor+" has reported ("+r.Time.UTC().Format(frontTimeLayout)+"), exit: read "+r.File+" and relay it, then swarm.sh close "+r.Conductor)
	}
	leads, err := frontLeads(b.Opener)
	if err != nil {
		return nil, err
	}
	return append(lines, leads...), nil
}

// FrontConducts is the epic of each of Front's conduct lines, every one that qualifies and not only
// the first, in the store's order, whatever HeldOnly says: the epics the drive starts a conductor for.
// Its error is a read that failed.
func FrontConducts(b FrontBoard) ([]string, error) {
	var epics []string
	for _, e := range b.Opener.Epics() {
		ok, err := frontConductless(b, e)
		if err != nil {
			return nil, err
		}
		if ok {
			epics = append(epics, frontSlug(e))
		}
	}
	return epics, nil
}

// FrontFinishWhy ends a finish line, after its epic.
const FrontFinishWhy = ": no story left on the board"

// FrontFinishes is the epic of each of Front's finish lines, whatever HeldOnly says, in the store's
// order: the epics the drive may finish. Each is active, has no story on the board whose epic: names
// it (in any status, an after: lead story too), no child epic (one whose parent: names it), an ok
// conduct line in Events (its stories were planned, since an epic nobody planned has none either, as
// swarm.sh stalls' no-stories-left line reads it), and no conductor at work (frontConductorHeld). Its
// error is a read that failed.
func FrontFinishes(b FrontBoard) ([]string, error) {
	var epics []string
	for _, e := range b.Opener.Epics() {
		ok, err := frontFinishable(b, e)
		if err != nil {
			return nil, err
		}
		if ok {
			epics = append(epics, frontSlug(e))
		}
	}
	return epics, nil
}

// frontFinishable is FrontFinishes' rule for the epic file e.
func frontFinishable(b FrontBoard, e string) (bool, error) {
	o := b.Opener
	status, err := o.FM(e, frontKeyStatus)
	if err != nil || status != frontActive {
		return false, err
	}
	slug := frontSlug(e)
	for _, s := range o.Stories() {
		if epic, err := o.FM(s, frontKeyEpic); err != nil || epic == slug {
			return false, err
		}
	}
	for _, c := range o.Epics() {
		parent, err := o.FMList(c, frontKeyParent)
		if err != nil || slices.Contains(strings.Fields(parent), slug) {
			return false, err
		}
	}
	return frontConducted(b.Events, slug) && !frontConductorHeld(b, slug), nil
}

// frontConducted reports whether rows (events.tsv's) hold an ok conduct line for epic: five columns,
// its outcome without its tail ok or starting "ok (", as ok_events reads one.
func frontConducted(rows [][]string, epic string) bool {
	for _, row := range rows {
		if len(row) != frontEventCols || row[1] != frontEventConduct || row[2] != epic {
			continue
		}
		if out := eventsoutcome.Outcome(row); out == frontOutcomeOK || strings.HasPrefix(out, frontOutcomeOKDetail) {
			return true
		}
	}
	return false
}

// frontTimeLayout is an idle line's report time: events.tsv's time column, UTC to the second, so the
// lead can match it against the log.
const frontTimeLayout = "2006-01-02T15:04:05Z"

// FrontLeadHolds is each story slug under the lead's hold in events (events.tsv's text), as hold.Leads
// reads them: the set FrontBoard's Held and ReadyDeps' Held take. Empty for a nil log.
func FrontLeadHolds(events []byte) map[string]bool {
	held := map[string]bool{}
	for _, h := range hold.Leads(events) {
		held[h.Slug] = true
	}
	return held
}

// FrontEventRows is events (events.tsv's text) as awk -F'\t' reads it: a row per line, split at tabs.
func FrontEventRows(events []byte) [][]string {
	var rows [][]string
	for _, l := range strings.Split(string(events), "\n") {
		if l != "" {
			rows = append(rows, strings.Split(l, "\t"))
		}
	}
	return rows
}

// frontConductless is Front's conduct rule for the epic file e.
func frontConductless(b FrontBoard, e string) (bool, error) {
	o := b.Opener
	status, err := o.FM(e, frontKeyStatus)
	if err != nil || status != frontActive {
		return false, err
	}
	if open, err := o.OpenItem(e); err != nil || !open {
		return false, err
	}
	slug := frontSlug(e)
	if has, err := frontHasReadyStory(o, b.Held, slug); err != nil || !has {
		return false, err
	}
	parent, err := o.FMList(e, frontKeyParent)
	if err != nil {
		return false, err
	}
	deps, err := o.FMList(e, frontKeyDepends)
	if err != nil {
		return false, err
	}
	var own []string
	for _, d := range strings.Fields(deps) {
		if !strings.Contains(" "+parent+" ", " "+d+" ") {
			own = append(own, d)
		}
	}
	if open, err := o.OpenDeps(strings.Join(own, " ")); err != nil || open != "" {
		return false, err
	}
	return !frontConductorHeld(b, slug), nil
}

// frontConductorHeld reports whether a conductor holds epic: a conductor line in a tab that is its own
// (frontTabOwner), a line naming conduct-<epic>, or a report its conductor left that is not collected.
func frontConductorHeld(b FrontBoard, epic string) bool {
	if b.Records.Names[FrontConductor(epic)] || b.Reported(epic) {
		return true
	}
	for t := range b.Records.Tabs {
		if frontTabOwner(t, b.Opener) == epic {
			return true
		}
	}
	return false
}

// frontHasReadyStory is true when a story on the board names epic in its epic: (fm), is ready, is of
// a kind an agent builds (stalls.AgentKinds), and is not in held, the lead's holds: work a conductor
// would start.
func frontHasReadyStory(o *unblockscan.Opener, held map[string]bool, epic string) (bool, error) {
	for _, s := range o.Stories() {
		e, err := o.FM(s, frontKeyEpic)
		if err != nil {
			return false, err
		}
		if e != epic || held[frontSlug(s)] {
			continue
		}
		status, err := o.FM(s, frontKeyStatus)
		if err != nil {
			return false, err
		}
		kind, err := o.FM(s, frontKeyKind)
		if err != nil {
			return false, err
		}
		if status == frontReady && slices.Contains(stalls.AgentKinds, kind) {
			return true, nil
		}
	}
	return false, nil
}

// FrontConductor is conductor_name <epic>: conduct-<epic> as agent_name cuts it.
func FrontConductor(epic string) string {
	return agentnames.Cut(frontConductorPrefix+epic, frontNameMax)
}

// The events.tsv lines that say the lead collected a report, as report_collected reads them.
const (
	frontEventClose      = "close"
	frontEventCloseStep  = "close:"
	frontEventIdleClose  = "close-when-idle"
	frontOutcomeOK       = "ok"
	frontOutcomeOKDetail = "ok ("
	frontEventConduct    = "conduct"
	frontOutcomeClosed   = "closed "
	frontEventCols       = 5
)

// FrontReportOutstanding is ! report_collected <conductor> <report>: true unless events (events.tsv's
// text) has a line at or after at (the report's time, as date -u -r gives it) for conductor that is an
// ok close (close, or close:<step>, its outcome ok without its key=value tail) or a close-when-idle
// whose outcome starts "closed ".
func FrontReportOutstanding(events []byte, conductor, at string) bool {
	for _, l := range strings.Split(string(events), "\n") {
		row := strings.Split(l, "\t")
		if len(row) < frontEventCols || row[2] != conductor || row[0] < at {
			continue
		}
		out := eventsoutcome.Outcome(row)
		kind := row[1]
		if (kind == frontEventClose || strings.HasPrefix(kind, frontEventCloseStep)) && out == frontOutcomeOK {
			return false
		}
		if kind == frontEventIdleClose && strings.HasPrefix(out, frontOutcomeClosed) {
			return false
		}
	}
	return true
}

// frontTabOwner is the epic a conductor line in tab t belongs to, as tab_conductor reads it: t, or for
// a numbered overflow <label>-<n> that no epic on the board is named for, <label>.
func frontTabOwner(t string, o *unblockscan.Opener) string {
	i := strings.LastIndex(t, frontTabSep)
	if i < 0 || i == len(t)-1 || strings.Trim(t[i+1:], "0123456789") != "" {
		return t
	}
	for _, e := range o.Epics() {
		if frontSlug(e) == t {
			return t
		}
	}
	return t[:i]
}

// FrontReadRecords reads the tab records in dir (.swarm/state). A record is a line of exactly two
// words, a pane id and a name. As cut_names reads them, only regular files whose name holds no dot are
// tab records: codex's briefs (brief-<name>.md) and .tmp files are not. A folder that is not there
// holds none. Its error is a list or a read that failed.
func FrontReadRecords(st iface.Store, dir string) (FrontRecords, error) {
	r := FrontRecords{Tabs: map[string]bool{}, Names: map[string]bool{}}
	entries, err := st.ReadDir(dir)
	if err != nil {
		if _, serr := st.Stat(dir); serr != nil {
			return r, nil
		}
		return FrontRecords{}, err
	}
	for _, en := range entries {
		name := en.Name()
		p := dir + "/" + name
		if strings.Contains(name, ".") || !st.IsFile(p) {
			continue
		}
		data, err := st.ReadFile(p)
		if err != nil {
			return FrontRecords{}, err
		}
		for _, l := range strings.Split(string(data), "\n") {
			f := strings.Fields(l)
			if len(f) != 2 || !frontPaneRe.MatchString(f[0]) {
				continue
			}
			r.Names[f[1]] = true
			if f[1] == frontConductorRecord {
				r.Tabs[name] = true
			}
		}
	}
	return r, nil
}

// frontSlug is `basename <file> .md`.
func frontSlug(f string) string {
	return strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], frontItemSuffix)
}
