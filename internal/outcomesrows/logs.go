package outcomesrows

// This file holds outcomes_rows.py's per-build session log readers: the slug a build worked on, the
// PRs its log names, when it started and what it spent. Each reads the log through report.Logs, so a
// .gz copy and a log damaged midway read as report.py's log_lines reads them.

import (
	"errors"
	"iter"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// ErrCwdNotText is SlugOf's error for a log whose first cwd that is set is no string, where
// outcomes_rows.py's slug_of raises AttributeError outside its try, and the script stops.
var ErrCwdNotText = errors.New("outcomesrows: a session log's cwd is no string")

// noPulls is what Pulls gives for a log that reads as nothing: gone, or damaged from its start.
const noPulls = "-"

// worktreeParent is the end of the folder a builder's worktree sits in: <repo>-wt/<slug>.
const worktreeParent = "-wt"

// otherModel is the subagent model key for a model no report.Prices family matches, so a raw log
// string never reaches the row.
const otherModel = "other"

// The log fields the readers take.
const (
	cwdKey       = "cwd"
	timestampKey = "timestamp"
	parentKey    = "parent_tool_use_id"
	sidechainKey = "isSidechain"
	messageKey   = "message"
	usageKey     = "usage"
)

// tokenKeys are the usage fields of a turn, in report.Tokens' order, as report.py's turns reads them.
var tokenKeys = [4]string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "output_tokens"}

// The suffixes of a session's live log and of close's copy, which the subagents folder beside the
// log is named without.
const (
	liveSuffix    = ".jsonl"
	archiveSuffix = ".jsonl.gz"
)

// subagentsPattern is where a builder's subagents' logs sit, under the folder named after its log.
const subagentsPattern = "subagents/*.jsonl"

// pullPattern is outcomes_rows.py's PULL. Python's \s in a str pattern is every character
// str.isspace() takes, and its \d every Unicode decimal digit, so both are spelt out here.
const pullPattern = `https://github\.com/[^/` + pySpace + `"\\]+/[^/` + pySpace + `"\\]+/pull/\p{Nd}+`

// pySpace is the characters Python's re takes as \s in a str pattern.
const pySpace = `\t\n\v\f\r\x1c-\x1f \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// startedPattern is the timestamp form StartedOf takes, as outcomes_rows.py's started_of fullmatches it.
const startedPattern = `^\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}T\p{Nd}{2}:\p{Nd}{2}:\p{Nd}{2}(\.\p{Nd}+)?Z$`

// startedChars is how many characters of a timestamp StartedOf keeps: to the second, before its Z.
const startedChars = len("YYYY-MM-DDTHH:MM:SS")

var (
	pullRe    = regexp.MustCompile(pullPattern)
	startedRe = regexp.MustCompile(startedPattern)
)

// Logs reads a build's session log, as outcomes_rows.py's slug_of, pulls, started_of and usage do.
// path is the log report.Logs.SessionLog found, "" for none.
type Logs struct {
	report.Logs
}

// SlugOf is outcomes_rows.py's slug_of: the last part of the first cwd the log sets, when the folder
// it sits in ends -wt, as a builder runs in <repo>-wt/<slug>; else, and for no cwd or no log, name.
// A line that is no JSON object is skipped, and so is a cwd Python takes as false. A cwd that is set
// and no string is ErrCwdNotText.
func (l Logs) SlugOf(path, name string) (string, error) {
	for d := range l.objects(path) {
		cwd, _ := d.Get(cwdKey)
		if !truthy(cwd) {
			continue
		}
		s, isText := cwd.(string)
		if !isText {
			return "", ErrCwdNotText
		}
		dir, base := splitPath(strings.TrimRight(s, "/"))
		if strings.HasSuffix(dir, worktreeParent) {
			return base, nil
		}
		return name, nil
	}
	return name, nil
}

// splitPath is Python's posixpath.split: the part before the last / with its trailing slashes cut,
// unless it is all slashes, and the part after it.
func splitPath(p string) (dir, base string) {
	i := strings.LastIndexByte(p, '/') + 1
	dir, base = p[:i], p[i:]
	if strings.Trim(dir, "/") != "" {
		dir = strings.TrimRight(dir, "/")
	}
	return dir, base
}

// Pulls is outcomes_rows.py's pulls: each PR URL the log names, once, in the order of its last
// mention, joined by spaces, so a log that names one PR hundreds of times keeps the row small. A log
// that reads as nothing (none, gone, or damaged from its start) gives "-".
func (l Logs) Pulls(path string) string {
	lines := l.lines(path)
	if len(lines) == 0 {
		return noPulls
	}
	last := map[string]int{}
	n := 0
	for _, line := range lines {
		for _, u := range pullRe.FindAllString(line, -1) {
			last[u] = n
			n++
		}
	}
	urls := make([]string, 0, len(last))
	for u := range last {
		urls = append(urls, u)
	}
	slices.SortFunc(urls, func(a, b string) int { return last[a] - last[b] })
	return strings.Join(urls, " ")
}

// StartedOf is outcomes_rows.py's started_of: the first timestamp the log sets in the form
// YYYY-MM-DDTHH:MM:SS[.fraction]Z, any Unicode decimal digit a digit, cut to the second with its Z,
// as events.tsv writes times. "" for none. A line that is no JSON object is skipped.
func (l Logs) StartedOf(path string) string {
	for d := range l.objects(path) {
		ts, _ := d.Get(timestampKey)
		if s, isText := ts.(string); isText && startedRe.MatchString(s) {
			return string([]rune(s)[:startedChars]) + "Z"
		}
	}
	return ""
}

// lines are path's lines as report.py's log_lines gives them, none for no path.
func (l Logs) lines(path string) []string {
	if path == "" {
		return nil
	}
	return l.LogLines(path)
}

// objects yields the lines of path's log that are JSON objects, as json.loads reads them, decoding
// each only as the caller asks for it, so an early return stops the decoding. outcomes_rows.py skips
// the rest, on json.loads' ValueError or the AttributeError of .get on no dict.
func (l Logs) objects(path string) iter.Seq[pyjson.Object] {
	return func(yield func(pyjson.Object) bool) {
		for _, line := range l.lines(path) {
			v, err := pyjson.Decode([]byte(line))
			if d, isObject := v.(pyjson.Object); err == nil && isObject && !yield(d) {
				return
			}
		}
	}
}

// Count is a token count as Python sums it: its value, and whether the sum is a float, which Python
// prints as 2.0 where it prints an int as 2. The value is a float64, so it prints as Python's while
// every count stays below 2^53.
type Count struct {
	N     float64
	Float bool
}

// add is c + x, as Python adds an int or a float to it.
func (c Count) add(x Count) Count {
	return Count{N: c.N + x.N, Float: c.Float || x.Float}
}

// String is the count as Python's str() prints it.
func (c Count) String() string {
	if c.Float {
		return pyFloat(c.N)
	}
	return strconv.FormatFloat(c.N, 'f', 0, 64)
}

// The exponents between which Python's repr of a float writes it without an exponent.
const (
	minFixedExp = -4
	maxFixedExp = 16
)

// pyFloat is Python's repr of a float: the shortest digits that read back as x, without an exponent
// from 1e-4 up to 1e16, and with .0 when that leaves no point.
func pyFloat(x float64) string {
	switch {
	case math.IsNaN(x):
		return "nan"
	case math.IsInf(x, 1):
		return "inf"
	case math.IsInf(x, -1):
		return "-inf"
	}
	e := strconv.FormatFloat(x, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:]) // FormatFloat's 'e' always writes a whole exponent
	if exp < minFixedExp || exp >= maxFixedExp {
		return e
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// ModelCost is one subagent model key's estimated USD.
type ModelCost struct {
	Model string
	USD   float64
}

// Use is what Usage reads from a build's logs: the builder's own token counts (report.Tokens' order)
// and estimated USD, its subagents' estimated USD by model key in the order each key first appears,
// and their tokens.
type Use struct {
	Own       [4]Count
	USD       float64
	Sub       []ModelCost
	SubTokens Count
}

// Usage is outcomes_rows.py's usage over the log at path. A turn is the builder's own unless its
// record sets parent_tool_use_id or isSidechain to a value Python takes as true; a turn in
// <log without .jsonl or .jsonl.gz>/subagents/*.jsonl, read in sorted order after the log, is a
// subagent's too. One seen set spans every file, so a message id counts once. A subagent's cost goes
// to the first report.Prices family its model contains, else to other.
func (l Logs) Usage(path string) Use {
	var u Use
	seen := report.Seen{}
	for _, p := range append([]string{path}, l.subagentLogs(path)...) {
		for _, t := range l.Turns(p, seen) {
			counts := countsOf(t)
			if p == path && !subagentTurn(t.Record) {
				for i, c := range counts {
					u.Own[i] = u.Own[i].add(c)
				}
				u.USD += t.USD
				continue
			}
			u.addSub(modelKey(t.Model), t.USD)
			sum := Count{}
			for _, c := range counts {
				sum = sum.add(c)
			}
			u.SubTokens = u.SubTokens.add(sum)
		}
	}
	return u
}

// subagentLogs are the logs in the subagents folder beside path's log, sorted; none when the folder
// is missing.
func (l Logs) subagentLogs(path string) []string {
	base := strings.TrimSuffix(path, archiveSuffix)
	if base == path {
		base = strings.TrimSuffix(path, liveSuffix)
	}
	paths, err := l.Store.Glob(base, subagentsPattern)
	if err != nil {
		return nil
	}
	return paths
}

// subagentTurn reports whether a turn's record sets parent_tool_use_id or isSidechain to a value
// Python takes as true.
func subagentTurn(d pyjson.Object) bool {
	parent, _ := d.Get(parentKey)
	side, _ := d.Get(sidechainKey)
	return truthy(parent) || truthy(side)
}

// countsOf are a turn's token counts, each a float where its log wrote one. report.Turns keeps the
// turn only when its message and usage are objects and every count it has is a number.
func countsOf(t report.Turn) [4]Count {
	var out [4]Count
	m, _ := t.Record.Get(messageKey)
	msg, _ := m.(pyjson.Object)
	u, _ := msg.Get(usageKey)
	usage, _ := u.(pyjson.Object)
	for i, k := range tokenKeys {
		v, _ := usage.Get(k)
		_, isFloat := v.(float64)
		out[i] = Count{N: t.Tokens[i], Float: isFloat}
	}
	return out
}

// modelKey is the first report.Prices family model contains, else other.
func modelKey(model string) string {
	for _, fp := range report.Prices {
		if strings.Contains(model, fp.Family) {
			return fp.Family
		}
	}
	return otherModel
}

// addSub adds usd to key's subagent cost, keeping each key where it first appeared.
func (u *Use) addSub(key string, usd float64) {
	for i := range u.Sub {
		if u.Sub[i].Model == key {
			u.Sub[i].USD += usd
			return
		}
	}
	u.Sub = append(u.Sub, ModelCost{Model: key, USD: usd})
}

// dollars is a USD amount as outcomes_rows.py's :.2f prints it: two places, and nan, inf or -inf for
// a cost a NaN or Infinity token count made.
func dollars(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return pyFloat(x)
	}
	return strconv.FormatFloat(x, 'f', 2, 64)
}

// Cost is the builder's own estimated USD, as the row's cost_usd column prints it.
func (u Use) Cost() string {
	return dollars(u.USD)
}

// Tokens is the sum of the builder's own counts, as the row's tokens column prints it.
func (u Use) Tokens() string {
	sum := Count{}
	for _, c := range u.Own {
		sum = sum.add(c)
	}
	return sum.String()
}

// OwnTokens are the builder's own four counts, as the row's token columns print them.
func (u Use) OwnTokens() []string {
	out := make([]string, 0, len(u.Own))
	for _, c := range u.Own {
		out = append(out, c.String())
	}
	return out
}

// SubCost is the subagents' estimated USD, summed in the order each key first appeared, as the row's
// subagent_cost_usd column prints it.
func (u Use) SubCost() string {
	sum := 0.0
	for _, mc := range u.Sub {
		sum += mc.USD
	}
	return dollars(sum)
}

// SubModels is each subagent model key and its USD, as <key>:<USD>, sorted by key and joined by
// commas, as the row's subagent_cost_by_model column prints it; "" for no subagent turn.
func (u Use) SubModels() string {
	sorted := slices.Clone(u.Sub)
	slices.SortFunc(sorted, func(a, b ModelCost) int { return strings.Compare(a.Model, b.Model) })
	parts := make([]string, 0, len(sorted))
	for _, mc := range sorted {
		parts = append(parts, mc.Model+":"+dollars(mc.USD))
	}
	return strings.Join(parts, ",")
}

// truthy is Python's bool(v) for a decoded JSON value.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true // a BigInt is past int64, so never 0
}
