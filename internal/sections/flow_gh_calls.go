package sections

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// flowGHCallsName is the flow section's name, and its marker bin/sections/flow/gh_calls.
const flowGHCallsName = "gh_calls"

func init() {
	Register(FlowRunner, flowGHCallsName, Section{Run: flowGHCalls})
}

// The parts of the section's inputs and output it reads and prints.
const (
	flowGHCallsBudget   = 5000 // each budget's runs an hour, graphql's and rest's
	flowGHCallsAll      = "(all)"
	flowGHCallsLog      = "gh-calls.tsv" // bin/gh-shim's log, beside events.tsv
	flowGHCallsFields   = 7              // a log line of any other count is skipped
	flowGHCallsRoleMin  = 3              // an agents.tsv line with fewer fields names no role
	flowGHCallsNoSince  = "0000-00-00"   // flow's since when --since is not given: no stop
	flowGHCallsSlack    = 2              // days before since at which the walk stops
	flowGHCallsDayChars = 10             // the stop compares a line's first 10 characters
	flowGHCallsHour     = "2006-01-02 15:00"
	flowGHCallsNone     = "-" // the log's many field for a run of one request, and the via of a direct call
	flowGHCallsHeading  = "# gh runs, not API requests: a run with many > 0 (--paginate, --watch) spends several," +
		" and GraphQL counts points; role - is a call outside any agent, and share - a none or 304 run," +
		" which spends neither budget"
)

// flowGHCallsFree are the budget values that spend neither budget, so a row of one shows no share.
var flowGHCallsFree = []string{"none", "304"}

// flowGHCallsKeys are the two tables, in the order they print: by role, then by subcommand.
var flowGHCallsKeys = []string{"role", "subcommand"}

// flowGHCallsRow is one table row's key: its local hour, its budget and its role or subcommand.
type flowGHCallsRow struct{ hour, api, name string }

// flowGHCallsCount is one row's runs, and how many of them were many-request runs.
type flowGHCallsCount struct{ runs, many int }

// flowGHCalls is flow's gh_calls section, which flow_gh_calls.py was: bin/gh-shim's log,
// gh-calls.tsv beside events.tsv, counted per local hour and budget (graphql or rest, 5000 runs an
// hour each), once by role and once by subcommand. A row counts gh runs, not API requests: a run
// marked many (--paginate, --watch, run watch) spends many requests, and GraphQL counts points, so the
// share of 5000 is a floor. --epic does not narrow it.
//   - An agent's role is the second field of the last agents.tsv line naming it third. agents.tsv is
//     read as open(path, errors="ignore") reads it: bad UTF-8 dropped, and \r\n, \r and \n each end a
//     line. An agent agents.tsv does not name stands as itself, and - is a call outside any agent.
//   - The log is read whole and walked from its end, a line at a time: it is split at each \n byte,
//     with no other line break, and each line decoded with bad UTF-8 dropped. bin/gh-shim trims it to
//     its newest lines, so the whole read is bounded. A line of other than 7 tab-separated fields, or
//     whose time pyfmt.FromISO cannot read or a naive time pyfmt.Astimezone cannot read in time.Local,
//     is skipped. A line whose first 10 characters sort before the day two days before since ends the
//     walk, as the log only grows; with no --since nothing ends it. A line counts when its local day is
//     in the window.
//   - Each table prints its header, then a row per hour, budget and name: each hour and budget's (all)
//     row first, then most runs, then by name. A subcommand swarm.sh ran shows as `<sub> via <via>`. A
//     share under 0.1% shows as <0.1%, and a none or 304 run, which spends neither budget, as -.
//   - With no log it says so, and with no line in the window it says that.
//
// Where the Python raises, it fails through in.Fail with Python's message: a since that is no date,
// a since within two days of year 1, and a log time whose local or UTC year leaves 1..9999. A file it
// cannot read fails with Go's error text, where Python prints its OSError.
func flowGHCalls(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowGHCallsName+": "+err.Error())
		return 2
	}
	since, until := flowGHCallsArg(f, "since"), flowGHCallsArg(f, "until")
	roles, err := flowGHCallsRoles(in, flowGHCallsArg(f, "agents"))
	if err != nil {
		return in.Fail(err.Error())
	}
	stop, err := flowGHCallsStop(since)
	if err != nil {
		return in.Fail(err.Error())
	}
	log := flowGHCallsJoin(flowGHCallsDirname(flowGHCallsArg(f, "events")), flowGHCallsLog)
	if _, err := in.Store.Stat(log); err != nil {
		return flowGHCallsWrite(in.Stdout, "no gh calls logged: no "+log+
			" yet (bin/gh-shim writes it once swarm.sh or an agent it started runs gh)\n")
	}
	data, err := in.Store.ReadFile(log)
	if err != nil {
		return in.Fail(err.Error())
	}
	tables, err := flowGHCallsWalk(data, roles, stop, since, until)
	if err != nil {
		return in.Fail(err.Error())
	}
	if len(tables[0]) == 0 {
		return flowGHCallsWrite(in.Stdout, "no gh calls logged in the window ("+since+" to "+until+")\n")
	}
	var b strings.Builder
	b.WriteString(flowGHCallsHeading + "\n")
	for i, key := range flowGHCallsKeys {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("hour\tapi\t" + key + "\truns\tmany\tshare\n")
		for _, r := range flowGHCallsSorted(tables[i]) {
			c := tables[i][r]
			b.WriteString(strings.Join([]string{r.hour, r.api, r.name, strconv.Itoa(c.runs), strconv.Itoa(c.many),
				flowGHCallsShare(r.api, c.runs)}, "\t") + "\n")
		}
	}
	return flowGHCallsWrite(in.Stdout, b.String())
}

// flowGHCallsArg is the value of flow context key k.
func flowGHCallsArg(f Flow, k string) string {
	for _, a := range f.Args {
		if a.Key == k {
			return a.Value
		}
	}
	return ""
}

// flowGHCallsRoles maps each agent agents.tsv names to its role, the last line's for an agent named
// twice. A missing path names none; one it cannot read fails.
func flowGHCallsRoles(in Input, path string) (map[string]string, error) {
	roles := map[string]string{}
	if _, err := in.Store.Stat(path); err != nil {
		return roles, nil
	}
	data, err := in.Store.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) >= flowGHCallsRoleMin {
			roles[f[2]] = f[1]
		}
	}
	return roles, nil
}

// flowGHCallsStop is the day two days before since, as YYYY-MM-DD, or "" with no --since, which
// stops nothing. It fails as date.fromisoformat(since) - timedelta(days=2) does.
func flowGHCallsStop(since string) (string, error) {
	if since == flowGHCallsNoSince {
		return "", nil
	}
	day, err := flowGHCallsDate(since)
	if err != nil {
		return "", err
	}
	stop, err := pyfmt.AddDays(day, -flowGHCallsSlack)
	if err != nil {
		return "", err
	}
	return pyfmt.Date(stop), nil
}

// flowGHCallsBadISO starts the ValueError date.fromisoformat raises for a string of no form it reads.
const flowGHCallsBadISO = "Invalid isoformat string: "

// flowGHCallsDate is date.fromisoformat(s) for the YYYY-MM-DD form swarm.sh's --since takes, with
// Python's ValueError text for a day no calendar has, checked year, then month, then day. Any other
// form fails as an isoformat string Python does not read.
func flowGHCallsDate(s string) (pyfmt.Datetime, error) {
	bad := errors.New(flowGHCallsBadISO + pyfmt.Repr(s))
	if len(s) != len(time.DateOnly) {
		return pyfmt.Datetime{}, bad
	}
	for i := range len(s) {
		if dash := i == 4 || i == 7; dash != (s[i] == '-') || !dash && (s[i] < '0' || s[i] > '9') {
			return pyfmt.Datetime{}, bad
		}
	}
	y, _ := strconv.Atoi(s[:4])
	m, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:])
	switch last := time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day(); {
	case y < 1:
		return pyfmt.Datetime{}, fmt.Errorf("year must be in 1..9999, not %d", y)
	case m < 1 || m > 12:
		return pyfmt.Datetime{}, fmt.Errorf("month must be in 1..12, not %d", m)
	case d < 1 || d > last:
		return pyfmt.Datetime{}, fmt.Errorf("day %d must be in range 1..%d for month %d in year %d", d, last, m, y)
	}
	day, ok := pyfmt.FromISO(s)
	if !ok {
		return pyfmt.Datetime{}, bad
	}
	return day, nil
}

// flowGHCallsWalk counts data's lines, walked from the end until one sorts before stop, into the
// two tables, by role and by subcommand. It fails where a time's year in UTC or in time.Local leaves
// 1..9999, as astimezone() raises OverflowError there.
func flowGHCallsWalk(data []byte, roles map[string]string, stop, since, until string) ([2]map[flowGHCallsRow]flowGHCallsCount, error) {
	tables := [2]map[flowGHCallsRow]flowGHCallsCount{{}, {}}
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		f := strings.Split(pytext.DecodeIgnore(lines[i]), "\t")
		if len(f) != flowGHCallsFields {
			continue
		}
		parsed, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		t, err := pyfmt.Astimezone(parsed)
		if errors.Is(err, pyfmt.ErrDateRange) {
			return tables, err
		}
		if err != nil {
			continue // a ValueError, skipped as a line fromisoformat refuses is
		}
		if flowGHCallsPrefix(f[0]) < stop {
			break
		}
		if day := t.Format(time.DateOnly); day < since || day > until {
			continue
		}
		hour, agent, via, sub, api := t.Format(flowGHCallsHour), f[1], f[2], f[3], f[4] // outcome-scan: ok gh-calls.tsv, whose fifth field is the budget
		role, ok := roles[agent]
		if !ok {
			role = agent
		}
		if via != flowGHCallsNone {
			sub += " via " + via
		}
		many := 0
		if f[5] != flowGHCallsNone {
			many = 1
		}
		for k, name := range []string{role, sub} {
			for _, r := range []flowGHCallsRow{{hour, api, flowGHCallsAll}, {hour, api, name}} {
				c := tables[k][r]
				tables[k][r] = flowGHCallsCount{c.runs + 1, c.many + many}
			}
		}
	}
	return tables, nil
}

// flowGHCallsPrefix is s's first flowGHCallsDayChars characters, as s[:10] cuts a Python str.
func flowGHCallsPrefix(s string) string {
	n := 0
	for i := range s {
		if n == flowGHCallsDayChars {
			return s[:i]
		}
		n++
	}
	return s
}

// flowGHCallsSorted is t's rows in print order: by hour and budget, each one's (all) row first, then
// most runs, then by name.
func flowGHCallsSorted(t map[flowGHCallsRow]flowGHCallsCount) []flowGHCallsRow {
	return slices.SortedFunc(maps.Keys(t), func(a, b flowGHCallsRow) int {
		return cmp.Or(cmp.Compare(a.hour, b.hour), cmp.Compare(a.api, b.api),
			flowGHCallsBool(a.name != flowGHCallsAll, b.name != flowGHCallsAll),
			cmp.Compare(t[b].runs, t[a].runs), cmp.Compare(a.name, b.name))
	})
}

// flowGHCallsBool orders false before true, as Python sorts bools.
func flowGHCallsBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// flowGHCallsShare is a row's share of its hour's budget: - for a run that spends neither, <0.1%
// under 0.05%, else to one place.
func flowGHCallsShare(api string, runs int) string {
	pct := 100 * float64(runs) / flowGHCallsBudget
	switch {
	case slices.Contains(flowGHCallsFree, api):
		return "-"
	case pct < 0.05:
		return "<0.1%"
	}
	return pyfmt.Fixed(pct, 1) + "%"
}

// flowGHCallsDirname is os.path.dirname(p): p up to its last slash, with the slashes it ends with
// dropped unless it is all slashes.
func flowGHCallsDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}

// flowGHCallsJoin is os.path.join(dir, name) for a name with no slash.
func flowGHCallsJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// flowGHCallsWrite writes text to w: 0, or 1 when the write fails.
func flowGHCallsWrite(w io.Writer, text string) int {
	if _, err := io.WriteString(w, text); err != nil {
		return 1
	}
	return 0
}
