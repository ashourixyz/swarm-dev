package sections

import (
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowEpicTotalsName is the epic_totals section's name: its marker is bin/sections/flow/epic_totals.
const flowEpicTotalsName = "epic_totals"

func init() {
	Register(FlowRunner, flowEpicTotalsName, Section{Run: flowEpicTotals})
}

// flowEpicTotalsAll is the name of the row over the whole window.
const flowEpicTotalsAll = "all"

// flowEpicTotalsMerged is gh's state of a merged PR.
const flowEpicTotalsMerged = "MERGED"

// The decimal places cost_usd and the minutes sums print with.
const (
	flowEpicTotalsCostPlaces = 2
	flowEpicTotalsMinPlaces  = 0
)

// flowEpicTotalsPercent turns main_merged's share of merged_prs into a percentage.
const flowEpicTotalsPercent = 100

// flowEpicTotalsHeader is the table's header line.
const flowEpicTotalsHeader = "epic\tbuilds\tcost_usd\tstart_to_pr_min\tpr_to_merge_min\tmerged_prs\tmain_merged\tmain_merged_share\n"

// flowEpicTotalsFooter is the baseline line after the table: leaner-faster-swarm counted 55% of
// merged story PRs that needed main merged in.
const flowEpicTotalsFooter = "\nmain_merged_share against leaner-faster-swarm's baseline: 55% of story PRs needed main merged in.\n"

// flowEpicTotals is flow's epic_totals section, which flow_epic_totals.py was. Over outcomes' rows
// dated in the window, it prints one TSV row per epic in name order, then all over every row in the
// window. With --epic it prints that epic's row alone, its counts 0 when the epic has no rows.
//   - builds counts the rows, and cost_usd and start_to_pr_min sum them.
//   - pr_to_merge_min sums each PR once, at its last row by report.PRKey, as a retried PR repeats it.
//   - merged_prs counts those PRs that merged and whose main_merges reads as a number, and main_merged
//     those of them above 0. main_merged_share is main_merged's share of merged_prs, empty with none.
//   - cost_usd ends `(N not in the logs)` for the N costs that do not read as a number. The minutes
//     skip such a cell with no note.
//
// A cell reads as Python's float() reads it, so 'nan' and ' 1 ' are numbers. The sums are Python's
// sum() over floats, and print as f"{x:.2f}" and f"{x:.0f}" do.
//
// A row with no column the section reads fails through Fail with Python's KeyError text, the quoted
// name, at the point the Python raised: the rows printed before it stay printed. It reads no file and
// runs no git. The wrong number of arguments exits 2.
func flowEpicTotals(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowEpicTotalsName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	groups, err := flowEpicTotalsGroups(f.Rows, arg["since"], arg["until"], arg["epic"])
	if err != nil {
		return in.Fail(err.Error())
	}
	if _, err := io.WriteString(in.Stdout, flowEpicTotalsHeader); err != nil {
		return 1
	}
	for _, g := range groups {
		cells, err := flowEpicTotalsRow(g.rows)
		if err != nil {
			return in.Fail(err.Error())
		}
		if _, err := io.WriteString(in.Stdout, g.name+"\t"+strings.Join(cells, "\t")+"\n"); err != nil {
			return 1
		}
	}
	if _, err := io.WriteString(in.Stdout, flowEpicTotalsFooter); err != nil {
		return 1
	}
	return 0
}

// flowEpicTotalsGroup is one row of the table: its name and the outcomes rows it counts.
type flowEpicTotalsGroup struct {
	name string
	rows [][]Field
}

// flowEpicTotalsGroups is the table's groups: epic's alone when it is given, else every epic of the
// rows dated in [since, until] in name order, then all. A row with no date, or a dated row with no
// epic, fails with Python's KeyError text.
func flowEpicTotalsGroups(rows [][]Field, since, until, epic string) ([]flowEpicTotalsGroup, error) {
	var window [][]Field
	for _, r := range rows {
		d, err := flowEpicTotalsCol(r, "date")
		if err != nil {
			return nil, err
		}
		if since <= d && d <= until {
			window = append(window, r)
		}
	}
	byEpic := map[string][][]Field{}
	for _, r := range window {
		e, err := flowEpicTotalsCol(r, "epic")
		if err != nil {
			return nil, err
		}
		if e != "" {
			byEpic[e] = append(byEpic[e], r)
		}
	}
	if epic != "" {
		return []flowEpicTotalsGroup{{name: epic, rows: byEpic[epic]}}, nil
	}
	names := make([]string, 0, len(byEpic))
	for e := range byEpic {
		names = append(names, e)
	}
	sort.Strings(names)
	groups := make([]flowEpicTotalsGroup, 0, len(names)+1)
	for _, e := range names {
		groups = append(groups, flowEpicTotalsGroup{name: e, rows: byEpic[e]})
	}
	return append(groups, flowEpicTotalsGroup{name: flowEpicTotalsAll, rows: window}), nil
}

// flowEpicTotalsRow is one group's cells after its name, from builds to main_merged_share. It reads
// the columns in the Python's order, so a missing one fails with the same KeyError text.
func flowEpicTotalsRow(rs [][]Field) ([]string, error) {
	prs, err := flowEpicTotalsPRs(rs)
	if err != nil {
		return nil, err
	}
	var known []float64
	for _, r := range prs {
		m, err := flowEpicTotalsCol(r, "main_merges")
		if err != nil {
			return nil, err
		}
		if n, ok := pyfmt.Float(m); ok {
			known = append(known, n)
		}
	}
	merged := 0
	for _, n := range known {
		if n > 0 {
			merged++
		}
	}
	share := ""
	if len(known) > 0 {
		share = pyfmt.Fixed(float64(flowEpicTotalsPercent*merged)/float64(len(known)), flowEpicTotalsMinPlaces) + "%"
	}
	cost, err := flowEpicTotalsTotal(rs, "cost_usd", flowEpicTotalsCostPlaces, true)
	if err != nil {
		return nil, err
	}
	start, err := flowEpicTotalsTotal(rs, "start_to_pr_min", flowEpicTotalsMinPlaces, false)
	if err != nil {
		return nil, err
	}
	merge, err := flowEpicTotalsTotal(prs, "pr_to_merge_min", flowEpicTotalsMinPlaces, false)
	if err != nil {
		return nil, err
	}
	return []string{strconv.Itoa(len(rs)), cost, start, merge, strconv.Itoa(len(known)), strconv.Itoa(merged), share}, nil
}

// flowEpicTotalsPRs is the merged PRs of rs, each once: the rows with a pr, keyed by report.PRKey,
// each key at its first row's place with its last row, kept when that row's pr_state is MERGED or
// its merged_at is set.
func flowEpicTotalsPRs(rs [][]Field) ([][]Field, error) {
	var keys []string
	last := map[string][]Field{}
	for _, r := range rs {
		pr, err := flowEpicTotalsCol(r, "pr")
		if err != nil {
			return nil, err
		}
		if pr == "" {
			continue
		}
		k := report.PRKey(pr)
		if _, seen := last[k]; !seen {
			keys = append(keys, k)
		}
		last[k] = r
	}
	var prs [][]Field
	for _, k := range keys {
		r := last[k]
		state, err := flowEpicTotalsCol(r, "pr_state")
		if err != nil {
			return nil, err
		}
		if state != flowEpicTotalsMerged {
			at, err := flowEpicTotalsCol(r, "merged_at")
			if err != nil {
				return nil, err
			}
			if at == "" {
				continue
			}
		}
		prs = append(prs, r)
	}
	return prs, nil
}

// flowEpicTotalsTotal is col summed over rs at places decimals, the cells that do not read as a
// number skipped. With note, it ends ` (N not in the logs)` when N of them did not read.
func flowEpicTotalsTotal(rs [][]Field, col string, places int, note bool) (string, error) {
	var vals []float64
	missing := 0
	for _, r := range rs {
		c, err := flowEpicTotalsCol(r, col)
		if err != nil {
			return "", err
		}
		if v, ok := pyfmt.Float(c); ok {
			vals = append(vals, v)
		} else {
			missing++
		}
	}
	s := pyfmt.Fixed(flowEpicTotalsSum(vals), places)
	if note && missing > 0 {
		s += " (" + strconv.Itoa(missing) + " not in the logs)"
	}
	return s, nil
}

// flowEpicTotalsSum is Python's sum() of floats from its start of int 0, as Python 3.12 and later sum
// them: the first added plainly, so -0.0 gives 0.0, and each after it with Neumaier's compensation,
// which is added at the end only when it is finite and not 0. With no values it is 0.
func flowEpicTotalsSum(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum, comp := xs[0], 0.0
	if sum == 0 {
		sum = 0 // int 0 plus -0.0 is 0.0
	}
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

// flowEpicTotalsCol is row's value for key, or Python's KeyError text, the quoted key, when the row
// has no such column.
func flowEpicTotalsCol(row []Field, key string) (string, error) {
	for _, c := range row {
		if c.Key == key {
			return c.Value, nil
		}
	}
	return "", errors.New("'" + key + "'")
}
