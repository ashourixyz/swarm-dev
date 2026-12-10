package sections

import (
	"fmt"
	"io"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/flowcost"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowCostName is the cost section's name: its marker is bin/sections/flow/cost.
const flowCostName = "cost"

func init() {
	Register(FlowRunner, flowCostName, Section{Run: flowCost})
}

// The agents.tsv line the section reads: its width and its columns.
const (
	flowCostColumns    = 7
	flowCostColDate    = 0
	flowCostColRole    = 1
	flowCostColName    = 2
	flowCostColKind    = 3
	flowCostColModel   = 4
	flowCostColSession = 6
)

// The roles, kind and window values the section reads or gives.
const (
	flowCostCritic      = "critic"
	flowCostSplitCritic = "split-critic" // the critic's agent name, and the role it gets
	flowCostLead        = "lead"
	flowCostClaude      = "claude"
	flowCostNoSince     = "0000-00-00" // flow's since when --since is not given
	flowCostLogSuffix   = ".jsonl"
	flowCostTimestamp   = "timestamp"
)

// flowCostChunk is how many bytes Python's text reader decodes at a time (TextIOWrapper's chunk), so
// a bad byte's position in its UnicodeDecodeError counts from the start of that read.
const flowCostChunk = 8192

// flowCostEndOfData ends pytext.Strict's text for a sequence the bytes cut short, which Python's
// reader keeps for its next read rather than refuse.
const flowCostEndOfData = "unexpected end of data"

// A UTF-8 continuation byte is one whose top two bits are 10.
const (
	flowCostTopBits      = 0xc0
	flowCostContinuation = 0x80
)

// The token units the role table writes, and where it moves from one to the other.
const (
	flowCostMillion  = 1e6
	flowCostThousand = 1e3
)

// flowCostRank is the ladder's order, lowest first, as internal/flowcost orders the reach table; any
// other model sorts after these, by name.
var flowCostRank = []string{"haiku", "sonnet", "opus", "fable"}

// flowCostAgent is one agent the role table counts: its role, kind and session, and the path of the
// lead's own session it came from, or "" to find its log by session.
type flowCostAgent struct{ role, kind, session, path string }

// flowCostRole is one row of the role table, with what it adds up.
type flowCostRole struct {
	name             string
	agents, unpriced int
	models           map[string]bool
	tok              report.Tokens
	usd              float64
}

// flowCostPriced is one session's tokens, all four summed, and estimated dollars.
type flowCostPriced struct{ tok, usd float64 }

// flowCostRun is one run of the section: its context and what the role table counted.
type flowCostRun struct {
	in                                   Input
	logs                                 report.Logs
	since, until, projects, archive, own string
	built                                map[string][][]string // builder lines by agent name
	priced                               map[string]flowCostPriced
}

// flowCost is flow's cost section, which flow_cost.py was. It prints, in this order:
//   - the role table: tokens and estimated cost per role, in the window. An agents.tsv line counts when
//     its day is in the window; the split-critic (/plan-epic's check on a large epic's split) is a
//     critic with a row of its own. The calling pane's session, and each of the lead's own sessions
//     (the project's folder under Claude's projects dir), counts as lead when agents.tsv does not name
//     it and its first timestamp's local day is in the window; one with no timestamp, or no log,
//     counts only without --since. A codex agent, or one with no log, is listed and not priced;
//   - the list-price line, and with --epic a line saying every agent counts, not only the epic's;
//   - the per-rung block: each step-up in the window, with its story's tokens per rung and how its
//     build ended (internal/flowcost), then per rung the builds in the window that reached it.
//
// It reads agents.tsv as open() does, strict UTF-8, so a bad byte fails it with Python's
// UnicodeDecodeError text before it prints, and events.tsv as open(errors="ignore") does. Where the
// Python raises, it fails through in.Fail with Python's text, below what the Python had printed by
// then: a timestamp whose local day leaves years 1..9999, and internal/flowcost's failures. A file it
// cannot read fails with Go's error text. The wrong number of arguments exits 2.
func flowCost(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowCostName+": "+err.Error())
		return 2
	}
	var out strings.Builder
	err = flowCostReport(in, f, &out)
	if _, werr := io.WriteString(in.Stdout, out.String()); werr != nil {
		return 1
	}
	if err != nil {
		return in.Fail(err.Error())
	}
	return 0
}

// flowCostReport writes the section's text to out, and returns the error it fails with after it.
func flowCostReport(in Input, f Flow, out *strings.Builder) error {
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	c := &flowCostRun{in: in, logs: report.Logs{Store: in.Store}, since: arg["since"], until: arg["until"],
		projects: arg["projects"], archive: arg["archive"], own: arg["own"],
		built: map[string][][]string{}, priced: map[string]flowCostPriced{}}
	agents, err := c.agents(arg["agents"], pyFields(arg["roles"]), arg["lead"])
	if err != nil {
		return err
	}
	c.roleTable(out, agents, arg["epic"])
	events, err := flowCostEventLines(in.Store, arg["events"])
	if err != nil {
		return err
	}
	ev, err := flowcost.StepUps(events, c.since, c.until)
	if err != nil {
		return err
	}
	rows := flowCostRows(f.Rows)
	out.WriteString("\n### per rung\n\n")
	if len(ev.Ups) == 0 {
		out.WriteString("none\n")
	} else {
		out.WriteString("| story | trigger | step-up | tokens per rung | outcome |\n|---|---|---|---|---|\n")
	}
	for _, up := range ev.Ups {
		tokens := c.rungTokens(up.Slug)
		if tokens == "" {
			tokens = "-"
		}
		ended, err := ev.Ended(rows, up)
		if err != nil {
			return err
		}
		out.WriteString("| " + up.Slug + " | " + up.Trigger + " | " + up.From + " -> " + up.To + " | " + tokens + " | " + ended + " |\n")
	}
	reach, err := flowcost.Reach(rows, c.since, c.until)
	if err != nil {
		return err
	}
	if len(reach) > 0 {
		out.WriteString("\n| rung | builds | share |\n|---|---|---|\n")
	}
	for _, r := range reach {
		out.WriteString("| " + r.Model + " | " + strconv.Itoa(r.Builds) + " | " + strconv.Itoa(r.Share) + "% |\n")
	}
	return nil
}

// agents is every agent the role table counts, in its order: agents.tsv's lines in the window, the
// calling pane's session lead, then the lead's own sessions in name order. It also keeps every
// builder line, of any day, by agent name, for the per-rung block.
func (c *flowCostRun) agents(path string, roles []string, lead string) ([]flowCostAgent, error) {
	lines, err := flowCostAgentLines(c.in.Store, path)
	if err != nil {
		return nil, err
	}
	var agents []flowCostAgent
	named := map[string]bool{}
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != flowCostColumns {
			continue
		}
		named[f[flowCostColSession]] = true
		if c.since <= f[flowCostColDate] && f[flowCostColDate] <= c.until {
			role := f[flowCostColRole]
			if role == flowCostCritic && f[flowCostColName] == flowCostSplitCritic {
				role = flowCostSplitCritic
			}
			agents = append(agents, flowCostAgent{role: role, kind: f[flowCostColKind], session: f[flowCostColSession]})
		}
		if slices.Contains(roles, f[flowCostColRole]) {
			c.built[f[flowCostColName]] = append(c.built[f[flowCostColName]], f)
		}
	}
	// A conductor's own pane is already its agents.tsv line.
	if lead != "" && !named[lead] {
		in, err := c.inWindow(c.logs.SessionLog(c.projects, lead, c.archive))
		if err != nil {
			return nil, err
		}
		if in {
			agents = append(agents, flowCostAgent{role: flowCostLead, kind: flowCostClaude, session: lead})
			named[lead] = true
		}
	}
	// The lead's own sessions: Claude Code keeps them under the project's path, all but letters and
	// digits turned into -.
	own, err := c.in.Store.Glob(c.own, "*"+flowCostLogSuffix)
	if err != nil {
		return nil, err
	}
	for _, p := range own {
		session := strings.TrimSuffix(filepath.Base(p), flowCostLogSuffix)
		if named[session] {
			continue
		}
		in, err := c.inWindow(p)
		if err != nil {
			return nil, err
		}
		if in {
			agents = append(agents, flowCostAgent{role: flowCostLead, kind: flowCostClaude, session: session, path: p})
		}
	}
	return agents, nil
}

// inWindow is whether a lead session's log counts: by its first timestamp's local day, or, with none
// or no log, only when the window has no since.
func (c *flowCostRun) inWindow(path string) (bool, error) {
	day, err := c.started(path)
	if err != nil {
		return false, err
	}
	if day == "" {
		return c.since == flowCostNoSince, nil
	}
	return c.since <= day && day <= c.until, nil
}

// started is the local day of the first timestamp in path's log that reads, as since and agents.tsv's
// dates are, or "". A line that is no JSON object, a timestamp that is no string or does not read, and
// one Python's astimezone() refuses with a ValueError are skipped; one whose day leaves years 1..9999
// fails, as Python's OverflowError is not caught.
func (c *flowCostRun) started(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	for _, line := range c.logs.LogLines(path) {
		v, err := pyjson.Decode([]byte(line))
		d, ok := v.(pyjson.Object)
		if err != nil || !ok {
			continue
		}
		ts, _ := d.Get(flowCostTimestamp)
		s, ok := ts.(string)
		if !ok {
			continue
		}
		t, ok := pyfmt.FromISO(s)
		if !ok {
			continue
		}
		day, err := pyfmt.LocalDate(t)
		if err == pyfmt.ErrDateRange {
			return "", err
		}
		if err != nil {
			continue
		}
		return day, nil
	}
	return "", nil
}

// roleTable counts the agents by role, keeps each priced session's tokens and dollars for the
// per-rung block, and writes the role table, the list-price line and, with an epic, the epic line.
// A message id counts once across every session.
func (c *flowCostRun) roleTable(out *strings.Builder, agents []flowCostAgent, epic string) {
	var table []*flowCostRole
	seen := report.Seen{}
	for _, a := range agents {
		r := flowCostRoleOf(&table, a.role)
		r.agents++
		path := a.path
		if path == "" {
			path = c.logs.SessionLog(c.projects, a.session, c.archive)
		}
		if a.kind != flowCostClaude || path == "" {
			r.unpriced++
			continue
		}
		tok, usd, models := c.logs.SessionUsage(path, seen)
		c.priced[a.session] = flowCostPriced{flowCostSum(tok), usd}
		for m := range models {
			r.models[m] = true
		}
		for i, x := range tok {
			r.tok[i] += x
		}
		r.usd += usd
	}
	slices.SortStableFunc(table, func(a, b *flowCostRole) int {
		switch {
		case a.usd > b.usd:
			return -1
		case a.usd < b.usd:
			return 1
		}
		return 0
	})
	out.WriteString("| role | agents | model | input | cache write | cache read | output | est. $ |\n|---|---|---|---|---|---|---|---|\n")
	var tot report.Tokens
	usd, count := 0.0, 0
	for _, r := range table {
		for i, x := range r.tok {
			tot[i] += x
		}
		usd += r.usd
		count += r.agents
		note := ""
		if r.unpriced > 0 {
			note = " (" + strconv.Itoa(r.unpriced) + " not in the logs)"
		}
		models := strings.Join(slices.Sorted(maps.Keys(r.models)), ", ")
		if models == "" {
			models = "-"
		}
		out.WriteString("| " + r.name + " | " + strconv.Itoa(r.agents) + note + " | " + models + " | " +
			flowCostTokenCells(r.tok) + " | " + pyfmt.Fixed(r.usd, 2) + " |\n")
	}
	out.WriteString("| **total** | " + strconv.Itoa(count) + " | | " + flowCostTokenCells(tot) + " | " + pyfmt.Fixed(usd, 2) + " |\n")
	out.WriteString("\nList prices; on a subscription this is plan usage, not a bill. Codex agents are not priced.\n")
	if epic != "" {
		out.WriteString("Every agent in the window, not only epic " + epic + "'s.\n")
	}
}

// flowCostRoleOf is role's row in table, added at its end when table has none.
func flowCostRoleOf(table *[]*flowCostRole, role string) *flowCostRole {
	for _, r := range *table {
		if r.name == role {
			return r
		}
	}
	r := &flowCostRole{name: role, models: map[string]bool{}}
	*table = append(*table, r)
	return r
}

// flowCostSum is sum(tok): a session's four token counts, summed as flowCostPySum sums them.
func flowCostSum(tok report.Tokens) float64 { return flowCostPySum(tok[:]) }

// flowCostPySum is Python 3.12 and later's sum() of xs from its start of 0: the first added plainly,
// then each after it with Neumaier's compensation, which is added in at the end when it is finite
// and not zero. A plain loop differs at a rounding edge: 0.044, 0.051 and 0.050 sum to 0.145 here and
// in Python, which prints $0.14, and to 0.14500000000000002 in a loop, which prints $0.15. Counts
// that are whole numbers below 2^53 sum exactly either way, as Python's ints do. Python sums ints
// exactly until the first float, where this sums every count as a float.
func flowCostPySum(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum, comp := 0+xs[0], 0.0 // Python's int 0 plus the first: -0.0 gives 0.0
	for _, x := range xs[1:] {
		t := sum + x
		if math.Abs(sum) >= math.Abs(x) {
			comp += (sum - t) + x
		} else {
			comp += (x - t) + sum
		}
		sum = t
	}
	if comp != 0 && !math.IsInf(comp, 0) && !math.IsNaN(comp) {
		sum += comp
	}
	return sum
}

// flowCostTokenCells is the four token counts as the role table's cells.
func flowCostTokenCells(tok report.Tokens) string {
	cells := make([]string, len(tok))
	for i, x := range tok {
		cells[i] = flowCostTokens(x)
	}
	return strings.Join(cells, " | ")
}

// flowCostTokens is a token count as the tables write it: millions to one place, else whole thousands.
func flowCostTokens(x float64) string {
	if x >= flowCostMillion {
		return pyfmt.Fixed(x/flowCostMillion, 1) + "M"
	}
	return pyfmt.Fixed(x/flowCostThousand, 0) + "k"
}

// rungTokens is "<model> <tokens> $<est.>" per rung of slug's builds, lowest first, or "<model> -" for
// a rung with no session in the logs: its builder lines up to the window's end, a session the role
// table counted as it counted it, and one before the window read alone.
//
// ponytail: agents.tsv cuts names at 32 characters, so two slugs alike that far share their sessions
// here; read each session's worktree, as outcomes' row reader (internal/outcomesrows) does, if such
// slugs ever step up.
func (c *flowCostRun) rungTokens(slug string) string {
	got := map[string][]flowCostPriced{}
	for _, f := range c.built[report.AgentName(slug)] {
		if f[flowCostColDate] > c.until {
			continue
		}
		model, path := f[flowCostColModel], "" // outcome-scan: ok agents.tsv's model column, not events.tsv's outcome
		if f[flowCostColKind] == flowCostClaude {
			path = c.logs.SessionLog(c.projects, f[flowCostColSession], c.archive)
		}
		if p, ok := c.priced[f[flowCostColSession]]; ok {
			got[model] = append(got[model], p)
		} else if path != "" {
			tok, usd, _ := c.logs.SessionUsage(path, report.Seen{})
			got[model] = append(got[model], flowCostPriced{flowCostSum(tok), usd})
		} else if _, ok := got[model]; !ok {
			got[model] = nil // the rung is listed, with nothing priced
		}
	}
	models := make([]string, 0, len(got))
	for m := range got {
		models = append(models, m)
	}
	slices.SortFunc(models, flowCostCompareModels)
	cells := make([]string, 0, len(models))
	for _, m := range models {
		if len(got[m]) == 0 {
			cells = append(cells, m+" -")
			continue
		}
		toks, usds := make([]float64, len(got[m])), make([]float64, len(got[m]))
		for i, p := range got[m] {
			toks[i], usds[i] = p.tok, p.usd
		}
		cells = append(cells, m+" "+flowCostTokens(flowCostPySum(toks))+" $"+pyfmt.Fixed(flowCostPySum(usds), 2))
	}
	return strings.Join(cells, ", ")
}

// flowCostCompareModels orders two models by flowCostRank, any other model after those, then by name.
func flowCostCompareModels(a, b string) int {
	if d := flowCostRankOf(a) - flowCostRankOf(b); d != 0 {
		return d
	}
	return strings.Compare(a, b)
}

// flowCostRankOf is a model's place in flowCostRank, or one past its end for any other model.
func flowCostRankOf(m string) int {
	if i := slices.Index(flowCostRank, m); i >= 0 {
		return i
	}
	return len(flowCostRank)
}

// flowCostRows is outcomes' rows as internal/flowcost reads them, a column's last value winning.
func flowCostRows(rows [][]Field) []flowcost.Row {
	out := make([]flowcost.Row, 0, len(rows))
	for _, row := range rows {
		r := flowcost.Row{}
		for _, c := range row {
			r[c.Key] = c.Value
		}
		out = append(out, r)
	}
	return out
}

// flowCostAgentLines is agents.tsv's lines, as `for line in open(path)` gives them: none when path is
// not there, and Python's UnicodeDecodeError text for a byte that is not UTF-8.
func flowCostAgentLines(st iface.Store, path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	if _, err := st.Stat(path); err != nil {
		return nil, nil
	}
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text, err := pytext.Strict(data)
	if err != nil {
		return nil, flowCostDecodeError(data, err)
	}
	return pytext.Lines(text), nil
}

// flowCostDecodeError is the UnicodeDecodeError Python's text reader raises over data, which is not
// UTF-8, as whole fails it. The reader decodes flowCostChunk bytes at a time, each after the bytes of
// a sequence the read before it cut short, so the error's position counts from the start of those.
// At the end of the file, a sequence still cut short fails on its own.
func flowCostDecodeError(data []byte, whole error) error {
	var pending []byte
	for at := 0; at < len(data); at += flowCostChunk {
		buf := append(slices.Clip(pending), data[at:min(at+flowCostChunk, len(data))]...)
		_, err := pytext.Strict(buf)
		if err == nil {
			pending = nil
			continue
		}
		if !strings.HasSuffix(err.Error(), flowCostEndOfData) {
			return err
		}
		// Strict names the first bad sequence, so all before the cut one is UTF-8, and the cut one
		// starts at the last lead byte: its other bytes are continuation bytes.
		i := len(buf) - 1
		for i > 0 && buf[i]&flowCostTopBits == flowCostContinuation {
			i--
		}
		pending = slices.Clone(buf[i:])
	}
	if _, err := pytext.Strict(pending); err != nil {
		return err
	}
	return whole // not reached: bytes that are not UTF-8 fail one of the reads
}

// flowCostEventLines is events.tsv's lines, as open(path, errors="ignore") gives them: none when path
// is not there.
func flowCostEventLines(st iface.Store, path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	if _, err := st.Stat(path); err != nil {
		return nil, nil
	}
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)), nil
}
