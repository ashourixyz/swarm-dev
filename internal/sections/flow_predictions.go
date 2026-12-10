package sections

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/dataset"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// flowPredictionsName is the flow section's name, and its marker bin/sections/flow/predictions.
const flowPredictionsName = "predictions"

func init() {
	Register(FlowRunner, flowPredictionsName, Section{Run: flowPredictions})
}

// flowPredictionsFile is swarm.sh dataset's file, under the project.
const flowPredictionsFile = ".swarm/dataset.jsonl"

// The section's fixed lines.
const (
	flowPredictionsMissing = "no .swarm/dataset.jsonl: run swarm.sh dataset to score the planner's easy labels and size estimates\n"
	flowPredictionsHeader  = "planner_model\tstories\teasy_precision\teasy_recall\testimated\test_err_median\test_err_mean\n"
	flowPredictionsNone    = "no story in .swarm/dataset.jsonl merged in the window"
	flowPredictionsNoModel = "-"
	flowPredictionsAll     = "all"
)

// The Python type names a planner_model's error text names.
const (
	flowPredictionsStr   = "str"
	flowPredictionsInt   = "int"
	flowPredictionsFloat = "float"
	flowPredictionsBool  = "bool"
	flowPredictionsList  = "list"
	flowPredictionsDict  = "dict"
)

// flowPredictionsKey is one planner model, as a key of the Python's dict: a str, or a number (an int,
// a float or True), which Python compares by value across the three types. A NaN equals nothing, not
// even another NaN, so each NaN is a key of its own.
type flowPredictionsKey struct {
	typ  string             // the Python type name
	text string             // a str's value
	num  flowPredictionsNum // a finite number's value
	inf  int                // +1 or -1 for an infinity
	nan  bool
}

// flowPredictionsGroup is one planner model's lines, in the file's order.
type flowPredictionsGroup struct {
	key   flowPredictionsKey
	lines []pyjson.Object
}

// flowPredictions is flow's predictions section, which flow_predictions.py was: how well the
// planner's labels held, from swarm.sh dataset's .swarm/dataset.jsonl in the project two folders
// above the findings path.
//   - With no such file it prints one line saying to run swarm.sh dataset, and exits 0.
//   - Each non-blank line is read as UTF-8 with bad bytes replaced, then as JSON. A line that is not
//     JSON, or not an object whose inputs and results are objects, is counted as left out.
//   - A line counts when results.merged_at reads as an aware time (report.MergeTime) whose local day
//     is in the window and, with --epic, when the epic: of the story text in inputs.text is that epic.
//   - One TSV row per planner model (inputs.planner_model, - when it is empty), sorted as Python's
//     sorted() sorts the keys, then all. easy_precision and easy_recall count the lines whose
//     inputs.easy and was_easy are both bools, as hits/of share, - when of is 0. estimated counts the
//     lines whose inputs.estimate_lines and results.diff_lines are both ints, and never bools; the
//     median and mean of |diff_lines - estimate_lines| print at .0f.
//   - With no line in the window it prints the no-story line in place of the table. Last, it counts
//     the lines it left out, when there are any.
//
// Where the Python raises, it fails through in.Fail with Python's text: a planner_model that is a
// list or an object (unhashable), a str and a number sorted together, a number's row (str.join takes
// only strs), a local day out of range and an error too large for a float. A file it cannot read
// fails with Go's error text.
func flowPredictions(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowPredictionsName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	var out strings.Builder
	err = flowPredictionsReport(in, &out, arg)
	if _, werr := io.WriteString(in.Stdout, out.String()); werr != nil {
		return 1
	}
	if err != nil {
		return in.Fail(err.Error())
	}
	return 0
}

// flowPredictionsReport writes the section's text to out, and returns the error it fails with,
// after the text the Python printed before it raised.
func flowPredictionsReport(in Input, out *strings.Builder, arg map[string]string) error {
	path := flowPredictionsJoin(dataset.ProjectOf(arg["findings"]), flowPredictionsFile)
	if _, err := in.Store.Stat(path); err != nil {
		out.WriteString(flowPredictionsMissing)
		return nil
	}
	data, err := in.Store.ReadFile(path)
	if err != nil {
		return err
	}
	since, until, epic := arg["since"], arg["until"], arg["epic"]
	var groups []*flowPredictionsGroup
	lines, skipped := 0, 0
	for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
		if strings.TrimFunc(line, flowHoldsSpace) == "" {
			continue
		}
		lines++
		d, ok, err := flowPredictionsLine(line)
		if err != nil {
			return err
		}
		if !ok {
			skipped++
			continue
		}
		counts, err := flowPredictionsInWindow(d, since, until, epic)
		if err != nil {
			return err
		}
		if !counts {
			continue
		}
		if groups, err = flowPredictionsAdd(groups, d); err != nil {
			return err
		}
	}
	return flowPredictionsTable(out, groups, epic, lines, skipped)
}

// flowPredictionsLine reads one line as json.loads does: ok is false when it is not JSON or not an
// object whose inputs and results are objects. A line nested past pyjson's depth fails the section
// with pyjson's text: python3 3.14 reads such a line, to its stack's limit, so no answer of the Go's
// matches it there.
func flowPredictionsLine(line string) (pyjson.Object, bool, error) {
	v, err := pyjson.Decode([]byte(line))
	switch {
	case errors.Is(err, pyjson.ErrTooDeep):
		return nil, false, err
	case err != nil:
		return nil, false, nil
	}
	d, ok := v.(pyjson.Object)
	if !ok {
		return nil, false, nil
	}
	inputs, _ := d.Get("inputs")
	results, _ := d.Get("results")
	_, okIn := inputs.(pyjson.Object)
	_, okRes := results.(pyjson.Object)
	return d, okIn && okRes, nil
}

// flowPredictionsInWindow reports whether line d counts: merged on a local day in since..until and,
// when epic is given, in that epic. A local day out of range fails with Python's OverflowError text.
func flowPredictionsInWindow(d pyjson.Object, since, until, epic string) (bool, error) {
	at, _ := flowPredictionsField(d, "results").Get("merged_at")
	s, ok := at.(string)
	if !ok {
		return false, nil // merge_time's t.replace raises AttributeError, which it catches
	}
	t, ok := report.MergeTime(s)
	if !ok {
		return false, nil
	}
	day, err := pyfmt.LocalDate(pyfmt.FromUTC(t))
	if err != nil {
		return false, err
	}
	return since <= day && day <= until && (epic == "" || flowPredictionsEpic(d) == epic), nil
}

// flowPredictionsEpic is the epic: of the story text in d's inputs.text, stripped, or "".
func flowPredictionsEpic(d pyjson.Object) string {
	text, _ := flowPredictionsField(d, "inputs").Get("text")
	s, ok := text.(string)
	if !ok {
		return ""
	}
	return strings.TrimFunc(touchesrows.FrontText(s)["epic"], flowHoldsSpace)
}

// flowPredictionsField is d's key, an object flowPredictionsLine has checked.
func flowPredictionsField(d pyjson.Object, key string) pyjson.Object {
	v, _ := d.Get(key)
	o, _ := v.(pyjson.Object)
	return o
}

// flowPredictionsAdd adds d to its planner model's group, a new group at the end when no key so far
// equals its key, as a defaultdict does. A list or an object fails as unhashable, in python3 3.14's
// text (3.9.6 says only unhashable type: 'dict').
func flowPredictionsAdd(groups []*flowPredictionsGroup, d pyjson.Object) ([]*flowPredictionsGroup, error) {
	v, _ := flowPredictionsField(d, "inputs").Get("planner_model")
	if !flowPredictionsTruthy(v) {
		v = flowPredictionsNoModel
	}
	k, err := flowPredictionsKeyOf(v)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		if flowPredictionsEqual(g.key, k) {
			g.lines = append(g.lines, d)
			return groups, nil
		}
	}
	return append(groups, &flowPredictionsGroup{key: k, lines: []pyjson.Object{d}}), nil
}

// flowPredictionsTruthy is Python's bool(v) for a decoded JSON value.
func flowPredictionsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0 // a NaN is truthy
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt, which is never zero
}

// flowPredictionsKeyOf is v as a dict key, or Python's unhashable error for a list or an object.
func flowPredictionsKeyOf(v any) (flowPredictionsKey, error) {
	switch x := v.(type) {
	case string:
		return flowPredictionsKey{typ: flowPredictionsStr, text: x}, nil
	case bool:
		return flowPredictionsKey{typ: flowPredictionsBool, num: flowPredictionsDecimal("1")}, nil // only True is truthy
	case int64, pyjson.BigInt:
		n, _ := flowPredictionsIntOf(x)
		return flowPredictionsKey{typ: flowPredictionsInt, num: n}, nil
	case float64:
		k := flowPredictionsKey{typ: flowPredictionsFloat}
		switch {
		case math.IsNaN(x):
			k.nan = true
		case math.IsInf(x, 0):
			k.inf = 1
			if x < 0 {
				k.inf = -1
			}
		default:
			k.num = flowPredictionsDecimal(strconv.FormatFloat(x, 'f', flowPredictionsFloatDigits, 64))
		}
		return k, nil
	case []any:
		return flowPredictionsKey{}, flowPredictionsUnhashable(flowPredictionsList)
	}
	return flowPredictionsKey{}, flowPredictionsUnhashable(flowPredictionsDict)
}

// flowPredictionsUnhashable is python3 3.14's TypeError text for a key of type typ.
func flowPredictionsUnhashable(typ string) error {
	return fmt.Errorf("cannot use '%s' as a dict key (unhashable type: '%s')", typ, typ)
}

// flowPredictionsEqual reports whether two keys are one dict key: two strs of the same text, or two
// numbers of the same value, a NaN never.
func flowPredictionsEqual(a, b flowPredictionsKey) bool {
	aStr, bStr := a.typ == flowPredictionsStr, b.typ == flowPredictionsStr
	switch {
	case aStr || bStr:
		return aStr && bStr && a.text == b.text
	case a.nan || b.nan:
		return false
	case a.inf != 0 || b.inf != 0:
		return a.inf == b.inf
	}
	return flowPredictionsCmp(a.num, b.num) == 0
}

// flowPredictionsLess is Python's a < b over two keys: strs by code point, which UTF-8's byte order
// is; numbers by exact value, false where either is a NaN; a str and a number fail with Python's
// TypeError text, a's type first.
func flowPredictionsLess(a, b flowPredictionsKey) (bool, error) {
	aStr, bStr := a.typ == flowPredictionsStr, b.typ == flowPredictionsStr
	switch {
	case aStr && bStr:
		return a.text < b.text, nil
	case aStr || bStr:
		return false, fmt.Errorf("'<' not supported between instances of '%s' and '%s'", a.typ, b.typ)
	case a.nan || b.nan:
		return false, nil
	case a.inf != 0 || b.inf != 0:
		return a.inf < b.inf, nil // -1 for -inf, 0 for a finite value, +1 for inf
	}
	return flowPredictionsCmp(a.num, b.num) < 0, nil
}

// flowPredictionsSort sorts groups in place by their keys, as python3 3.14's list.sort sorts a list
// under 64 long: count_run finds the run at its start, then binary insertion sorts the rest. It
// makes the same compares in the same order, so where a str meets a number it fails with the same
// TypeError, and NaNs land where Python's sort leaves them; checked against python3 3.14.7 on
// 2026-12-10 over random lists of 1 to 63 mixed keys. A list of 64 or more keys is sorted the
// same way, where CPython would merge runs; only its error text and NaNs' places can differ there.
func flowPredictionsSort(groups []*flowPredictionsGroup) error {
	if len(groups) < 2 {
		return nil
	}
	ok, err := flowPredictionsCountRun(groups)
	if err != nil {
		return err
	}
	return flowPredictionsBinarySort(groups, ok)
}

// flowPredictionsLessAt is flowPredictionsLess over the keys of a[i] and a[j].
func flowPredictionsLessAt(a []*flowPredictionsGroup, i, j int) (bool, error) {
	return flowPredictionsLess(a[i].key, a[j].key)
}

// flowPredictionsCountRun is CPython's count_run: the length of the run at a's start, a descending
// one reversed in place, with each stretch of equal keys in it kept in order.
func flowPredictionsCountRun(a []*flowPredictionsGroup) (int, error) {
	n := 1
	for ; n < len(a); n++ {
		smaller, err := flowPredictionsLessAt(a, n, n-1)
		if err != nil {
			return 0, err
		}
		if smaller {
			break
		}
	}
	if n == len(a) {
		return n, nil
	}
	if n > 1 {
		lt, err := flowPredictionsLessAt(a, 0, n-1)
		if err != nil || lt {
			return n, err
		}
		flowPredictionsReverse(a[:n]) // all equal: reversed now, and back in order at the end
	}
	n++
	neq := 0
	for ; n < len(a); n++ {
		smaller, err := flowPredictionsLessAt(a, n, n-1)
		if err != nil {
			return 0, err
		}
		if smaller {
			neq = flowPredictionsReverseEqual(a, n, neq)
			continue
		}
		larger, err := flowPredictionsLessAt(a, n-1, n)
		if err != nil {
			return 0, err
		}
		if larger {
			break
		}
		neq++
	}
	flowPredictionsReverseEqual(a, n, neq)
	flowPredictionsReverse(a[:n])
	for ; n < len(a); n++ {
		smaller, err := flowPredictionsLessAt(a, n, n-1)
		if err != nil || smaller {
			return n, err
		}
	}
	return n, nil
}

// flowPredictionsReverseEqual is count_run's REVERSE_LAST_NEQ: it reverses the last neq+1 keys
// before n, a stretch of equal keys, when neq is not 0, and returns the count reset to 0.
func flowPredictionsReverseEqual(a []*flowPredictionsGroup, n, neq int) int {
	if neq > 0 {
		flowPredictionsReverse(a[n-neq-1 : n])
	}
	return 0
}

// flowPredictionsReverse reverses a in place.
func flowPredictionsReverse(a []*flowPredictionsGroup) {
	for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
		a[i], a[j] = a[j], a[i]
	}
}

// flowPredictionsBinarySort is CPython's binarysort: a[:ok] is sorted, and each key after it goes in
// after every key it is not less than.
func flowPredictionsBinarySort(a []*flowPredictionsGroup, ok int) error {
	for ; ok < len(a); ok++ {
		pivot, lo, hi := a[ok], 0, ok
		for lo < hi {
			mid := (lo + hi) >> 1
			lt, err := flowPredictionsLess(pivot.key, a[mid].key)
			if err != nil {
				return err
			}
			if lt {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		copy(a[lo+1:ok+1], a[lo:ok])
		a[lo] = pivot
	}
	return nil
}

// flowPredictionsTable writes the table over groups, or the no-story line, then the left-out line.
func flowPredictionsTable(out *strings.Builder, groups []*flowPredictionsGroup, epic string, lines, skipped int) error {
	if len(groups) == 0 {
		out.WriteString(flowPredictionsNone)
		if epic != "" {
			out.WriteString(" in epic " + epic)
		}
		out.WriteString("\n")
		flowPredictionsSkipped(out, lines, skipped)
		return nil
	}
	var all []pyjson.Object
	for _, g := range groups {
		all = append(all, g.lines...) // the dict's order, before the sort
	}
	out.WriteString(flowPredictionsHeader) // before the sort, which can fail
	sorted := append([]*flowPredictionsGroup(nil), groups...)
	if err := flowPredictionsSort(sorted); err != nil {
		return err
	}
	for _, g := range sorted {
		if err := flowPredictionsRow(out, g.key, g.lines); err != nil {
			return err
		}
	}
	if err := flowPredictionsRow(out, flowPredictionsKey{typ: flowPredictionsStr, text: flowPredictionsAll}, all); err != nil {
		return err
	}
	flowPredictionsSkipped(out, lines, skipped)
	return nil
}

// flowPredictionsSkipped writes the left-out line, when a line was left out.
func flowPredictionsSkipped(out *strings.Builder, lines, skipped int) {
	if skipped > 0 {
		fmt.Fprintf(out, "%d of %d lines in .swarm/dataset.jsonl left out: not JSON, or no inputs and results\n", skipped, lines)
	}
}

// flowPredictionsRow writes one row: the model, its stories, easy's precision and recall, the lines
// with both line counts and the median and mean of their errors. Its cells are worked out before
// the join, as the Python's list is, so an error too large for a float fails before a number's
// model does.
func flowPredictionsRow(out *strings.Builder, k flowPredictionsKey, ds []pyjson.Object) error {
	var labelHits, labelled, wasEasy int
	var errs []flowPredictionsNum
	for _, d := range ds {
		inputs, results := flowPredictionsField(d, "inputs"), flowPredictionsField(d, "results")
		e, _ := inputs.Get("easy")
		w, _ := d.Get("was_easy")
		eb, okE := e.(bool)
		wb, okW := w.(bool)
		if okE && okW {
			if eb && wb {
				labelHits++
			}
			if eb {
				labelled++
			}
			if wb {
				wasEasy++
			}
		}
		est, okEst := flowPredictionsCount(inputs, "estimate_lines")
		diff, okDiff := flowPredictionsCount(results, "diff_lines")
		if okEst && okDiff {
			d := flowPredictionsSum(diff, flowPredictionsNeg(est))
			d.neg = false
			errs = append(errs, d)
		}
	}
	median, mean := "-", "-"
	if len(errs) > 0 {
		m, err := flowPredictionsMedian(errs)
		if err != nil {
			return err
		}
		mn, err := flowPredictionsMean(errs)
		if err != nil {
			return err
		}
		median, mean = pyfmt.Fixed(m, 0), pyfmt.Fixed(mn, 0)
	}
	if k.typ != flowPredictionsStr {
		return fmt.Errorf("sequence item 0: expected str instance, %s found", k.typ)
	}
	cells := []string{k.text, strconv.Itoa(len(ds)), flowPredictionsShare(labelHits, labelled),
		flowPredictionsShare(labelHits, wasEasy), strconv.Itoa(len(errs)), median, mean}
	out.WriteString(strings.Join(cells, "\t") + "\n")
	return nil
}

// flowPredictionsCount is o's key as a line count: an int, never a bool, as dataset writes one.
func flowPredictionsCount(o pyjson.Object, key string) (flowPredictionsNum, bool) {
	v, _ := o.Get(key)
	return flowPredictionsIntOf(v)
}

// flowPredictionsShare is hits of of as hits/of and its share at .0f, or - when of is 0.
func flowPredictionsShare(hits, of int) string {
	if of == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d %s%%", hits, of, pyfmt.Fixed(float64(100*hits)/float64(of), 0))
}

// flowPredictionsMedian is f"{statistics.median(errs):.0f}"'s float, errs being ints of 0 or more:
// the middle int as float() gives it, or the two middles' exact sum over 2 as int / int gives it,
// rounded once. A value too large for a float fails with Python's OverflowError text.
func flowPredictionsMedian(errs []flowPredictionsNum) (float64, error) {
	s := slices.SortedFunc(slices.Values(errs), flowPredictionsCmp)
	n := len(s)
	if n%2 == 1 {
		return flowPredictionsToFloat(s[n/2].whole, "int too large to convert to float")
	}
	return flowPredictionsToFloat(flowPredictionsHalf(flowPredictionsAddDigits(s[n/2-1].whole, s[n/2].whole)),
		"integer division result too large for a float")
}

// flowPredictionsToFloat is the decimal d rounded to the nearest float64, a half to even, as
// strconv reads it, or tooBig when it is past every float.
func flowPredictionsToFloat(d, tooBig string) (float64, error) {
	f, err := strconv.ParseFloat(d, 64)
	if errors.Is(err, strconv.ErrRange) {
		return 0, errors.New(tooBig)
	}
	return f, err
}

// flowPredictionsMean is float(statistics.mean(errs)), through pyfmt.Mean.
func flowPredictionsMean(errs []flowPredictionsNum) (float64, error) {
	xs := make([]any, len(errs))
	for i, e := range errs {
		if n, err := strconv.ParseInt(e.whole, 10, 64); err == nil {
			xs[i] = n
		} else {
			xs[i] = pyjson.BigInt(e.whole)
		}
	}
	return pyfmt.Mean(xs)
}

// flowPredictionsFloatDigits is how many decimals strconv needs to write any float64 exactly: the
// smallest, 2^-1074, has 1074.
const flowPredictionsFloatDigits = 1074

// flowPredictionsNum is an exact decimal number, as Python compares ints and floats: its sign, its
// whole part's digits with no leading zero ("0" for none) and its fraction's with no trailing zero.
// Zero is never negative.
type flowPredictionsNum struct {
	neg   bool
	whole string
	frac  string
}

// flowPredictionsDecimal reads a decimal strconv or pyjson wrote: an optional -, digits, then an
// optional . and digits.
func flowPredictionsDecimal(s string) flowPredictionsNum {
	digits, neg := strings.CutPrefix(s, "-")
	whole, frac, _ := strings.Cut(digits, ".")
	n := flowPredictionsNum{neg: neg, whole: strings.TrimLeft(whole, "0"), frac: strings.TrimRight(frac, "0")}
	if n.whole == "" {
		n.whole = "0"
	}
	if n.whole == "0" && n.frac == "" {
		n.neg = false
	}
	return n
}

// flowPredictionsIntOf is v as an int when it is one, an int64 or a pyjson.BigInt, and never a bool.
func flowPredictionsIntOf(v any) (flowPredictionsNum, bool) {
	switch x := v.(type) {
	case int64:
		return flowPredictionsDecimal(strconv.FormatInt(x, 10)), true
	case pyjson.BigInt:
		return flowPredictionsDecimal(string(x)), true
	}
	return flowPredictionsNum{}, false
}

// flowPredictionsCmp compares two decimals by value: -1, 0 or +1.
func flowPredictionsCmp(a, b flowPredictionsNum) int {
	if a.neg != b.neg {
		if a.neg {
			return -1
		}
		return 1
	}
	c := flowPredictionsCmpSize(a, b)
	if a.neg {
		return -c
	}
	return c
}

// flowPredictionsCmpSize compares two decimals' sizes, their signs left out.
func flowPredictionsCmpSize(a, b flowPredictionsNum) int {
	if c := cmp.Compare(len(a.whole), len(b.whole)); c != 0 {
		return c
	}
	if c := strings.Compare(a.whole, b.whole); c != 0 {
		return c
	}
	return strings.Compare(a.frac, b.frac) // with no trailing zero, a longer fraction that starts alike is larger
}

// flowPredictionsNeg is -n.
func flowPredictionsNeg(n flowPredictionsNum) flowPredictionsNum {
	n.neg = !n.neg && (n.whole != "0" || n.frac != "")
	return n
}

// flowPredictionsSum is a + b for two ints.
func flowPredictionsSum(a, b flowPredictionsNum) flowPredictionsNum {
	if a.neg == b.neg {
		return flowPredictionsNum{neg: a.neg, whole: flowPredictionsAddDigits(a.whole, b.whole)}
	}
	switch flowPredictionsCmpSize(a, b) {
	case 0:
		return flowPredictionsDecimal("0")
	case 1:
		return flowPredictionsNum{neg: a.neg, whole: flowPredictionsSubDigits(a.whole, b.whole)}
	}
	return flowPredictionsNum{neg: b.neg, whole: flowPredictionsSubDigits(b.whole, a.whole)}
}

// flowPredictionsAddDigits is x + y for two whole numbers' digits.
func flowPredictionsAddDigits(x, y string) string {
	out := make([]byte, max(len(x), len(y))+1)
	carry := 0
	for i := 0; i < len(out); i++ {
		d := carry + flowPredictionsDigit(x, i) + flowPredictionsDigit(y, i)
		out[len(out)-1-i], carry = byte('0'+d%10), d/10
	}
	return flowPredictionsDecimal(string(out)).whole
}

// flowPredictionsSubDigits is x - y for two whole numbers' digits, x not less than y.
func flowPredictionsSubDigits(x, y string) string {
	out := make([]byte, len(x))
	borrow := 0
	for i := 0; i < len(x); i++ {
		d := flowPredictionsDigit(x, i) - flowPredictionsDigit(y, i) - borrow
		borrow = 0
		if d < 0 {
			d, borrow = d+10, 1
		}
		out[len(x)-1-i] = byte('0' + d)
	}
	return flowPredictionsDecimal(string(out)).whole
}

// flowPredictionsDigit is the digit i places from the right of the digits s, 0 past its left end.
func flowPredictionsDigit(s string, i int) int {
	if i >= len(s) {
		return 0
	}
	return int(s[len(s)-1-i] - '0')
}

// flowPredictionsHalf is the whole number's digits s over 2, exactly: a decimal that ends in .5
// when s is odd.
func flowPredictionsHalf(s string) string {
	out := make([]byte, len(s))
	rem := 0
	for i := 0; i < len(s); i++ {
		d := rem*10 + int(s[i]-'0')
		out[i], rem = byte('0'+d/2), d%2
	}
	if rem == 1 {
		return string(out) + ".5"
	}
	return string(out)
}

// flowPredictionsJoin is os.path.join(dir, name) for a name that does not start with a slash.
func flowPredictionsJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}
