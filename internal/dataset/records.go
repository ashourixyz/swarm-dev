package dataset

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// EasyMaxLines is was_easy's rule 1 bound: a diff under this many lines.
const EasyMaxLines = 100

// easyRule is the rule every record's was_easy_rule names.
const easyRule = 1

// maxIntDigits is sys.int_info.default_max_str_digits: the most digits Python 3.11 and later's int()
// reads.
const maxIntDigits = 4300

// outTmp ends the name of the file Write writes before it renames it over the output.
const outTmp = ".tmp"

// costPlaces is how many decimal places cost_usd is rounded to.
const costPlaces = 2

// The columns of an agents.tsv lead row and of an events.tsv escalate row that the records read.
const (
	agentCols      = 7
	agentRoleCol   = 1
	agentModelCol  = 4
	agentSessCol   = 6
	leadRole       = "lead"
	eventCols      = 5
	eventKindCol   = 1
	eventSlugCol   = 2
	escalateKind   = "escalate"
	escalateOpen   = "ok ("
	escalateClose  = ")"
	stepColon      = ": "
	stepArrow      = " -> "
	keptNote       = " (%d kept from the last run)"
	wroteLine      = "wrote %d stories to %s"
	leadOutputPart = "/lead.json"
	leadOutputDir  = ".swarm/"
	jsonColon      = ": "
	jsonComma      = ", "
)

// Paths are the files dataset.py takes as arguments that a record reads or the write writes.
type Paths struct {
	Agents   string // agents.tsv
	Events   string // events.tsv
	Projects string // Claude Code's folder of session logs
	Archive  string // close's folder of gzipped session logs
	Project  string // the project's root, two folders above findings.tsv, where a touches file is looked for
	Out      string // dataset.jsonl
}

// Records makes dataset.py's story records and writes its file.
type Records struct {
	Store iface.Store
	Paths Paths
	// Zone is the zone a build's agents.tsv day starts in when it has no start time: time.Local, as
	// Python's astimezone reads a naive time; nil means time.Local.
	Zone *time.Location
}

// DiffSize is the size of what a story's PR merged into the default branch, as dataset.py's diff_of
// gives it. Known false is its (None, None): git could not find or diff the commit.
type DiffSize struct {
	Lines, Files int
	Known        bool
}

// Story is what one story's record is made from.
type Story struct {
	Slug     string
	Text     string   // the story as the board PR merged it, as dataset.py's planned gives it
	PR       string   // the newest merged PR's URL
	MergedAt string   // when that PR merged, as gh gave it
	PRs      []string // the URL of every merged PR of the story, the newest among them
	Diff     DiffSize
	Builds   []map[string]string // outcomes' rows of the slug, in their order, each column by name
}

// Record is dataset.py's record of one finished story: its inputs (the story as planned, and the
// planner's model) and its results (its PR, builds, findings, rework, cost and time). It fails where
// dataset.py raises: a build row without a column it reads, a count int() refuses, or agents.tsv or
// events.tsv that cannot be read.
func (r Records) Record(s Story) (*merge.Object, error) {
	fm := map[string]string{}
	for k, v := range touchesrows.FrontText(s.Text) {
		fm[k] = strings.TrimFunc(v, recSpace)
	}
	rounds, err := recSumInts(s.Builds, "tells_findings")
	if err != nil {
		return nil, err
	}
	fixed, err := recSumInts(s.Builds, "findings_fixed")
	if err != nil {
		return nil, err
	}
	rework, err := recRework(s)
	if err != nil {
		return nil, err
	}
	cost, err := recCost(s.Builds)
	if err != nil {
		return nil, err
	}
	minutes, err := r.recBuildMinutes(s)
	if err != nil {
		return nil, err
	}
	models, err := recModels(s.Builds)
	if err != nil {
		return nil, err
	}
	escalations, err := r.Escalations(s.Slug)
	if err != nil {
		return nil, err
	}
	planner, err := r.PlannerModel(fm["epic"])
	if err != nil {
		return nil, err
	}
	estimate, err := recEstimate(fm["estimate_lines"])
	if err != nil {
		return nil, err
	}
	var lines, files any
	if s.Diff.Known {
		lines, files = s.Diff.Lines, s.Diff.Files
	}
	inputs := &merge.Object{}
	inputs.Set("text", s.Text)
	inputs.Set("kind", recGet(fm, "kind"))
	inputs.Set("risk", recGet(fm, "risk"))
	inputs.Set("touches", recTouches(r.Store, fm, r.Paths.Project))
	inputs.Set("depends_on", recDeps(fm))
	inputs.Set("estimate_lines", estimate)
	inputs.Set("easy", recEasy(fm))
	inputs.Set("planner_model", planner)
	results := &merge.Object{}
	results.Set("pr", s.PR)
	results.Set("merged_at", s.MergedAt)
	results.Set("diff_lines", lines)
	results.Set("diff_files", files)
	results.Set("attempts", len(s.Builds))
	results.Set("findings_rounds", rounds)
	results.Set("substantive_findings", fixed)
	results.Set("rework", rework)
	results.Set("cost_usd", cost)
	results.Set("minutes", minutes)
	results.Set("models", models)
	results.Set("escalations", escalations)
	rec := &merge.Object{}
	rec.Set("slug", s.Slug)
	rec.Set("inputs", inputs)
	rec.Set("results", results)
	var diffLines *int
	if s.Diff.Known {
		diffLines = &s.Diff.Lines
	}
	rec.Set("was_easy", WasEasy(len(s.Builds), rounds, rework, diffLines))
	rec.Set("was_easy_rule", easyRule)
	return rec, nil
}

// PlannerModel is planner_model: the model of the last agents.tsv lead whose session log names the
// epic's scope output, .swarm/<epic>/lead.json, which plan-epic's brief gives it; nil for no epic or
// no such lead. agents.tsv is read as Python reads it with errors="ignore", and a read that fails is
// an error, as Python's open raises.
func (r Records) PlannerModel(epic string) (any, error) {
	if epic == "" {
		return nil, nil
	}
	lines, err := r.recLines(r.Paths.Agents, pytext.DecodeIgnore)
	if err != nil {
		return nil, err
	}
	logs, needle := report.Logs{Store: r.Store}, leadOutputDir+epic+leadOutputPart
	var model any
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != agentCols || f[agentRoleCol] != leadRole {
			continue
		}
		path := logs.SessionLog(r.Paths.Projects, f[agentSessCol], r.Paths.Archive)
		if path == "" {
			continue
		}
		for _, l := range logs.LogLines(path) {
			if strings.Contains(l, needle) {
				model = f[agentModelCol] // outcome-scan: ok agents.tsv's model column, not events.tsv's outcome
				break
			}
		}
	}
	return model, nil
}

// Escalations is escalations: each ok escalate line of the slug (or of the name herdr cuts it to),
// as {at, trigger, from, to}: step-up's `ok (<trigger>: <from> -> <to>)` with all four, or any other
// `ok (<text>)` with the text as its trigger and from and to nil. A missing events.tsv has none; one
// that is there but cannot be read is an error, as Python's open raises.
func (r Records) Escalations(slug string) ([]any, error) {
	got := []any{}
	if _, err := r.Store.Stat(r.Paths.Events); err != nil {
		return got, nil
	}
	lines, err := r.recLines(r.Paths.Events, pytext.DecodeIgnore)
	if err != nil {
		return nil, err
	}
	name := report.AgentName(slug)
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != eventCols || f[eventKindCol] != escalateKind || (f[eventSlugCol] != slug && f[eventSlugCol] != name) {
			continue
		}
		o := eventsoutcome.Outcome(f)
		if len(o) < len(escalateOpen)+len(escalateClose) || !strings.HasPrefix(o, escalateOpen) || !strings.HasSuffix(o, escalateClose) {
			continue
		}
		inner := o[len(escalateOpen) : len(o)-len(escalateClose)]
		e := &merge.Object{}
		e.Set("at", f[0])
		if trigger, from, to, ok := recStep(inner); ok {
			e.Set("trigger", trigger)
			e.Set("from", from)
			e.Set("to", to)
		} else {
			e.Set("trigger", inner)
			e.Set("from", nil)
			e.Set("to", nil)
		}
		got = append(got, e)
	}
	return got, nil
}

// recStep is re.fullmatch(r"([^:]+): (\S+) -> (\S+)", inner): a trigger with no colon before ": ",
// then a from and a to with no space between them but " -> ". \S is Python's: no character
// str.isspace calls space.
func recStep(inner string) (trigger, from, to string, ok bool) {
	at := strings.IndexByte(inner, ':')
	if at <= 0 || !strings.HasPrefix(inner[at:], stepColon) {
		return "", "", "", false
	}
	trigger, rest := inner[:at], inner[at+len(stepColon):]
	end := strings.IndexFunc(rest, recSpace)
	if end <= 0 || !strings.HasPrefix(rest[end:], stepArrow) {
		return "", "", "", false
	}
	from, to = rest[:end], rest[end+len(stepArrow):]
	if to == "" || strings.IndexFunc(to, recSpace) >= 0 {
		return "", "", "", false
	}
	return trigger, from, to, true
}

// WasEasy is was_easy, rule 1: one build, at most one findings round, no rework and a diff under
// EasyMaxLines lines. False once any known part fails it; nil (unknown) when the rest pass but rework
// (nil) or the diff (lines nil) is unknown.
func WasEasy(builds, rounds int, rework any, lines *int) any {
	if builds != 1 || rounds > 1 || rework == true || (lines != nil && *lines >= EasyMaxLines) {
		return false
	}
	if rework == nil || lines == nil {
		return nil
	}
	return true
}

// Started is started: when a build started, as outcomes has it: its started column, or with none
// 00:00 in zone on its agents.tsv day, as Python's astimezone places it (recMktime) and its
// isoformat writes it; "" for a day strptime's
// %Y-%m-%d refuses. A row without either column is an error, as Python's KeyError.
func Started(build map[string]string, zone *time.Location) (string, error) {
	start, err := recCol(build, "started")
	if err != nil || start != "" {
		return start, err
	}
	day, err := recCol(build, "date")
	if err != nil {
		return "", err
	}
	y, m, d, ok := recDay(day)
	if !ok {
		return "", nil
	}
	if zone == nil {
		zone = time.Local
	}
	naive := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Unix()
	return recISO(time.Unix(recMktime(naive, zone), 0).In(zone)), nil
}

// foldSeconds is how far Python's _mktime looks for a second answer: a day.
const foldSeconds = 24 * secsPerHour

// recMktime is the epoch second Python's astimezone gives a naive time with fold 0, t its wall clock
// read as UTC seconds: datetime's _mktime. A wall clock that happens twice takes the earlier, and
// one a gap skips takes the later of the two offsets' answers, which time.Date does not promise.
func recMktime(t int64, zone *time.Location) int64 {
	local := func(u int64) int64 {
		w := time.Unix(u, 0).In(zone)
		return time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, time.UTC).Unix()
	}
	a := local(t) - t
	u1 := t - a
	t1 := local(u1)
	var b int64
	if t1 == t {
		u2 := u1 - foldSeconds
		if b = local(u2) - u2; a == b {
			return u1
		}
	} else {
		b = t1 - u1
	}
	u2 := t - b
	if local(u2) == t {
		return u2
	}
	if t1 == t {
		return u1
	}
	return max(u1, u2)
}

// recDayForm is the regular expression Python's strptime builds for %Y-%m-%d, matched from the start
// with what is left over checked after: %m and %d take one digit or two, and %d a space before one.
// Python's \d takes any Unicode digit, where this takes only ASCII ones, which agents.tsv's dates hold.
var recDayForm = regexp.MustCompile(`^(\d\d\d\d)-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12]\d|0[1-9]|[1-9]| [1-9])`)

// recDay is s read as strptime(s, "%Y-%m-%d") reads it, false where it raises: text left over, year
// 0, or a day its month lacks.
func recDay(s string) (year, month, day int, ok bool) {
	m := recDayForm.FindStringSubmatch(s)
	if m == nil || len(m[0]) != len(s) {
		return 0, 0, 0, false
	}
	year, _ = strconv.Atoi(m[1])
	month, _ = strconv.Atoi(m[2])
	day, _ = strconv.Atoi(strings.TrimLeft(m[3], " "))
	if year < 1 || day > time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return 0, 0, 0, false
	}
	return year, month, day, true
}

// The parts of Python's isoformat: the date and time, and an offset's seconds.
const (
	isoLayout     = "2006-01-02T15:04:05"
	secsPerMinute = 60
	secsPerHour   = 3600
)

// recISO is t.isoformat() of a whole-second aware time: its date and time, then its offset as
// +HH:MM, with :SS when the offset has seconds.
func recISO(t time.Time) string {
	_, off := t.Zone()
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	s := fmt.Sprintf("%s%s%02d:%02d", t.Format(isoLayout), sign, off/secsPerHour, off%secsPerHour/secsPerMinute)
	if sec := off % secsPerMinute; sec != 0 {
		s += fmt.Sprintf(":%02d", sec)
	}
	return s
}

// Minutes is minutes: whole minutes from start to end, rounded as Python's round does; nil when
// either does not parse as merge_time reads it, or end comes first.
func Minutes(start, end string) (any, error) {
	s, okS := report.MergeTime(start)
	e, okE := report.MergeTime(end)
	if !okS || !okE || e.Before(s) {
		return nil, nil
	}
	const microsPerSec = 1e6
	micros := (e.Unix()-s.Unix())*microsPerSec + int64(e.Nanosecond()/1000-s.Nanosecond()/1000)
	// timedelta.total_seconds() divides the microseconds exactly; float64 holds them exactly below 2^53.
	n, err := pyfmt.Round(float64(micros) / microsPerSec / secsPerMinute)
	if err != nil {
		return nil, err
	}
	return n, nil
}

// recBuildMinutes is the record's minutes: from its first build's start to the merge, nil with no builds.
func (r Records) recBuildMinutes(s Story) (any, error) {
	if len(s.Builds) == 0 {
		return nil, nil
	}
	start, err := Started(s.Builds[0], r.Zone)
	if err != nil {
		return nil, err
	}
	return Minutes(start, s.MergedAt)
}

// Num is num: Python's float(s), or 0.0 where float raises ValueError. Python reads s's characters
// below U+007F as they are, any other whitespace as a space and any other decimal digit as its ASCII
// digit; it then trims ASCII whitespace, takes an underscore only between two digits, and reads a
// sign, digits with a point or an exponent or both, or inf, infinity or nan in any case. Past the
// largest float is an infinity.
func Num(s string) float64 {
	var ascii strings.Builder
	for _, r := range s {
		switch d, digit := recDigit(r); {
		case r < 0x7f:
			ascii.WriteRune(r)
		case recSpace(r):
			ascii.WriteByte(' ')
		case digit:
			ascii.WriteByte(byte('0' + d))
		default:
			return 0
		}
	}
	t := strings.Trim(ascii.String(), " \t\n\v\f\r")
	for i := 0; i < len(t); i++ {
		if t[i] == '_' && (i == 0 || i+1 == len(t) || !recASCIIDigit(t[i-1]) || !recASCIIDigit(t[i+1])) {
			return 0
		}
	}
	t = strings.ReplaceAll(t, "_", "")
	if !recFloatForm.MatchString(t) {
		return 0
	}
	if strings.EqualFold(strings.TrimLeft(t, "+-"), "nan") { // Go's ParseFloat takes no sign on a NaN
		return math.NaN()
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0
	}
	return f
}

// recFloatForm is what Python's float() reads once its text is ASCII, trimmed and without underscores.
var recFloatForm = regexp.MustCompile(`(?i)^[+-]?(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|inf|infinity|nan)$`)

func recASCIIDigit(c byte) bool { return '0' <= c && c <= '9' }

// recDigit is r's value as a decimal digit, and whether it is one: Unicode's category Nd, which
// Python's float() and int() read. Unicode assigns those in runs of ten from a zero.
func recDigit(r rune) (int, bool) {
	if !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	start := r
	for unicode.Is(unicode.Nd, start-1) {
		start--
	}
	return int(r-start) % 10, true
}

// recDigitOnly is what Python's str.isdigit takes and str.isdecimal does not: Unicode's
// Numeric_Type=Digit, which Go's unicode tables do not hold, as python3 3.14.7 (Unicode 16.0.0)
// lists it.
var recDigitOnly = &unicode.RangeTable{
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

// recSpace is what Python's str.isspace, str.strip and \s call space: Go's unicode.IsSpace, and the
// four separators U+001C to U+001F.
func recSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// Touch is touch: a touches entry as repo: file:part, without the repo or the part where it has none.
func Touch(e touchesrows.Entry) string {
	s := e.File
	if e.Repo != "" {
		s = e.Repo + ": " + s
	}
	if e.Part != "" {
		s += ":" + e.Part
	}
	return s
}

// recTouches is the record's touches: each entry of fm's touches as Touch writes it.
func recTouches(st iface.Store, fm map[string]string, project string) []string {
	out := []string{}
	for _, e := range touchesrows.Entries(st, fm, project, "") {
		out = append(out, Touch(e))
	}
	return out
}

// recDeps is sorted(deps(fm) - {""}).
func recDeps(fm map[string]string) []string {
	out := []string{}
	for d := range touchesrows.Deps(fm) {
		if d != "" {
			out = append(out, d)
		}
	}
	sort.Strings(out) // UTF-8's byte order is Python's code point order
	return out
}

// recGet is fm.get(key): its value, or nil where fm has no key.
func recGet(fm map[string]string, key string) any {
	if v, ok := fm[key]; ok {
		return v
	}
	return nil
}

// recEasy is {"true": True, "false": False}.get(fm.get("easy")).
func recEasy(fm map[string]string) any {
	switch v, ok := fm["easy"]; {
	case ok && v == "true":
		return true
	case ok && v == "false":
		return false
	}
	return nil
}

// recEstimate is int(est) if est.isdigit() else None: nil unless every character is a digit, and
// the value, of any size, as merge.Int holds it, for decimal digits. A digit int() refuses, such as a
// superscript or a circled one (recDigitOnly), is an error, as int() raises there, and so is more
// than maxIntDigits digits.
func recEstimate(est string) (any, error) {
	if est == "" {
		return nil, nil
	}
	var b strings.Builder
	refused := false
	for _, r := range est {
		d, ok := recDigit(r)
		switch {
		case ok:
			b.WriteByte(byte('0' + d))
		case unicode.Is(recDigitOnly, r):
			refused = true
		default:
			return nil, nil
		}
	}
	if refused {
		return nil, fmt.Errorf("estimate_lines %s is digits int() refuses", merge.Repr(est))
	}
	if b.Len() > maxIntDigits {
		return nil, fmt.Errorf("estimate_lines has %d digits, past the %d int() reads", b.Len(), maxIntDigits)
	}
	digits := strings.TrimLeft(b.String(), "0")
	if digits == "" {
		digits = "0"
	}
	return merge.Int(digits), nil
}

// recCol is row[col], or Python's KeyError where the row lacks the column.
func recCol(row map[string]string, col string) (string, error) {
	v, ok := row[col]
	if !ok {
		return "", fmt.Errorf("an outcomes row has no %s column", col)
	}
	return v, nil
}

// recSumInts is sum(int(r[col] or 0) for r in builds), failing where int() raises.
func recSumInts(builds []map[string]string, col string) (int, error) {
	total := 0
	for _, b := range builds {
		v, err := recCol(b, col)
		if err != nil || v == "" {
			if err != nil {
				return 0, err
			}
			continue
		}
		n, err := pyfmt.Int(v)
		if err != nil {
			return 0, fmt.Errorf("an outcomes row's %s: %w", col, err)
		}
		total += n
	}
	return total, nil
}

// recRework is outcomes' rework column over the story: true when any PR's last judged build says
// 1, false when every merged PR of the story has a judged build and none says 1, else nil. A build is
// judged when its rework is 0 or 1, and a later build of the same PR overrides an earlier one, as
// Python's dict keeps the last value.
func recRework(s Story) (any, error) {
	judged := map[string]string{}
	for _, b := range s.Builds {
		if v := b["rework"]; v == "0" || v == "1" {
			pr, err := recCol(b, "pr")
			if err != nil {
				return nil, err
			}
			judged[report.PRKey(pr)] = v
		}
	}
	for _, v := range judged {
		if v == "1" {
			return true, nil
		}
	}
	for _, p := range s.PRs {
		if _, ok := judged[report.PRKey(p)]; !ok {
			return nil, nil
		}
	}
	return false, nil
}

// recCost is cost_usd: round(sum(num(cost_usd) + num(subagent_cost_usd)), 2). With no builds the
// sum is Python's int 0. Otherwise it is summed as Python 3.12 and later sum floats, Neumaier's
// compensated sum after a plain first add, and rounded as Python's round rounds: correctly, on the
// float's exact value, never as math.Round(x*100)/100.
func recCost(builds []map[string]string) (any, error) {
	if len(builds) == 0 {
		return 0, nil
	}
	terms := make([]float64, len(builds))
	for i, b := range builds {
		c, err := recCol(b, "cost_usd")
		if err != nil {
			return nil, err
		}
		terms[i] = float64(Num(c) + Num(b["subagent_cost_usd"]))
	}
	sum, comp := 0+terms[0], 0.0 // Python's int 0 plus the first: -0.0 gives 0.0
	for _, x := range terms[1:] {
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
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(sum, 'f', costPlaces, 64), 64)
	return rounded, nil
}

// recModels is list(dict.fromkeys(r["model"] for r in builds)): each build's model once, in order.
func recModels(builds []map[string]string) ([]string, error) {
	out, seen := []string{}, map[string]bool{}
	for _, b := range builds {
		m, err := recCol(b, "model")
		if err != nil {
			return nil, err
		}
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out, nil
}

// recLines is path's lines as Python's text mode reads them with decode's errors, each with its
// "\n"; the read's error where it fails.
func (r Records) recLines(path string, decode func([]byte) string) ([]string, error) {
	data, err := r.Store.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return pytext.Lines(pytext.Text(data, decode)), nil
}

// Write writes the file: records, then each story of the last run's file that this run has no
// record of, its line kept as json.loads reads it, so the file never shrinks. A line that is no
// JSON object with a string slug is dropped, and of two lines for one slug the first stays. The
// stories are sorted by str() of results' merged_at, stably, a falsey results read as {}, and each
// written as json.dumps(s, sort_keys=True), to <out>.tmp, which is then renamed over <out>, as
// dataset.py's open and os.replace do, so the file gets the mode a new file gets (0666 before the
// umask). It returns the line dataset.py prints. A kept line whose results is a truthy non-object
// fails the write and leaves the file as it was, as Python's .get raises; Python also leaves an
// empty <out>.tmp, which this does not. A write or rename that fails leaves <out>.tmp, as Python's does.
func (r Records) Write(records []*merge.Object) (string, error) {
	var stories []*merge.Object
	have := map[string]bool{}
	for _, rec := range records {
		slug, _ := rec.Get("slug")
		s, _ := slug.(string)
		have[s] = true
		stories = append(stories, rec)
	}
	kept, err := r.recKeep(have)
	if err != nil {
		return "", err
	}
	stories = append(stories, kept...)
	keys := make([]string, len(stories))
	for i, s := range stories {
		if keys[i], err = recSortKey(s); err != nil {
			return "", fmt.Errorf("%s: %w", r.Paths.Out, err)
		}
	}
	order := make([]int, len(stories))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return keys[order[a]] < keys[order[b]] })
	var b strings.Builder
	for _, i := range order {
		b.WriteString(merge.Dumps(recSorted(stories[i])))
		b.WriteByte('\n')
	}
	tmp := r.Paths.Out + outTmp
	if err := r.Store.WriteFile(tmp, []byte(b.String())); err != nil {
		return "", err
	}
	if err := r.Store.Rename(tmp, r.Paths.Out); err != nil {
		return "", err
	}
	line := fmt.Sprintf(wroteLine, len(stories), r.Paths.Out)
	if len(kept) > 0 {
		line += fmt.Sprintf(keptNote, len(kept))
	}
	return line, nil
}

// recKeep is the last run's lines for the slugs not in have, in file order, read as Python reads
// the file with errors="replace". A missing file keeps none; one that is there but cannot be read,
// or a line nested past what json.loads reads, is an error, as Python raises there.
func (r Records) recKeep(have map[string]bool) ([]*merge.Object, error) {
	if _, err := r.Store.Stat(r.Paths.Out); err != nil {
		return nil, nil
	}
	lines, err := r.recLines(r.Paths.Out, pytext.DecodeReplace)
	if err != nil {
		return nil, err
	}
	var kept []*merge.Object
	for _, line := range lines {
		v, err := merge.Loads(line)
		if errors.Is(err, merge.ErrNotJSON) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.Paths.Out, err)
		}
		old, ok := v.(*merge.Object)
		if !ok {
			continue
		}
		slug, _ := old.Get("slug")
		if s, ok := slug.(string); ok && !have[s] {
			have[s] = true
			kept = append(kept, old)
		}
	}
	return kept, nil
}

// recSortKey is str((s.get("results") or {}).get("merged_at")): "None" where results is falsey or
// has no merged_at, and an error where results is truthy but no object.
func recSortKey(s *merge.Object) (string, error) {
	results, _ := s.Get("results")
	if !recTruthy(results) {
		return merge.Str(nil), nil
	}
	o, ok := results.(*merge.Object)
	if !ok {
		return "", fmt.Errorf("a story's results is %s, which has no .get as an object's", merge.Repr(results))
	}
	at, _ := o.Get("merged_at")
	return merge.Str(at), nil
}

// recTruthy is Python's bool(v) for a value json.loads gives.
func recTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case merge.Int:
		return v != "0"
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *merge.Object:
		return len(recKeys(v)) > 0
	}
	return true
}

// recSorted is v with each object's keys sorted by code point, as json.dumps(sort_keys=True) writes
// them, at every depth. merge.Dumps keeps an object's own order.
func recSorted(v any) any {
	switch v := v.(type) {
	case *merge.Object:
		keys := recKeys(v)
		sort.Strings(keys) // UTF-8's byte order is Python's code point order, a lone surrogate's too
		out := &merge.Object{}
		for _, k := range keys {
			x, _ := v.Get(k)
			out.Set(k, recSorted(x))
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = recSorted(x)
		}
		return out
	}
	return v
}

// recKeys is o's keys in its order. merge.Object has no way to list them, so they are read back from
// the JSON merge.Dumps writes for it, which merge.RawDecode reads key by key; json.dumps with
// sort_keys, which py-exports-go adds to internal/merge, would replace it.
func recKeys(o *merge.Object) []string {
	text := merge.Dumps(o)
	var keys []string
	for at := 1; text[at] != '}'; {
		k, end, err := merge.RawDecode(text, at)
		if err != nil {
			panic("dataset: merge.Dumps wrote a key merge.RawDecode cannot read: " + err.Error())
		}
		keys = append(keys, k.(string))
		if _, end, err = merge.RawDecode(text, end+len(jsonColon)); err != nil {
			panic("dataset: merge.Dumps wrote a value merge.RawDecode cannot read: " + err.Error())
		}
		at = end
		if text[at] == ',' {
			at += len(jsonComma)
		}
	}
	return keys
}
