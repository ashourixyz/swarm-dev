// Package stall holds the one stall rule and the agent-to-story mapping that `swarm.sh wait --stall`
// and its readers share. herdr gives no time an agent entered its state, so a builder's last sign of
// life stands in for it. It was bin/lib/stall.py, and keeps that file's rules one for one:
//   - StoryFor is story_for: the story an agent name builds.
//   - Epoch is epoch: a time as epoch seconds, from a number or an ISO time.
//   - SignTime is sign_time: an events.tsv row's time when the row is a sign of life.
//   - LastSeen is last_seen: each target's newest sign of life in events.tsv.
//   - Age is stall_age: the minutes since the newest sign.
//
// A working builder whose Age reaches stall_minutes is stalled?.
package stall

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// doneStatus is the status of a story already done, which StoryFor ranks last.
const doneStatus = "done"

// doneSuffix is what a builder's name gains, with any decimal digits after it, once a story's first
// builder is done and another starts.
const doneSuffix = "-done"

// The columns of a story row (story_rows in bin/lib/agents.sh): slug, agent name and status. A row
// needs at least storyRowTabs tabs to count.
const (
	storySlug = iota
	storyAgent
	storyStatus
	storyRowTabs = 2
)

// The columns of an events.tsv row that SignTime reads, and how many columns a full row has.
const (
	eventTime   = 0
	eventKind   = 1
	eventTarget = 2
	eventCols   = 5
)

// kindSep splits an events.tsv kind such as tell:nudge or board-pr:merge into its word and its step.
const kindSep = ":"

// The kind words whose rows are never a sign of life, whatever their step.
const (
	tellKind    = "tell"
	boardPRKind = "board-pr"
)

// tellOK is the outcome of a tell that reached its builder.
const tellOK = "ok"

// skippedKinds are the events.tsv kinds that are no sign of life, as SignTime says why.
var skippedKinds = map[string]bool{
	"nudge": true, "resume": true, "resend": true, "incident": true, "pane-closed": true,
	"usage-limit": true, "pr-opened": true, "first-green": true, "tell:nudge": true, "tell:note": true,
}

// secondsPerMinute is how many seconds Age counts as a minute.
const secondsPerMinute = 60

// ErrNoInteger is Age's error when the minutes are an infinity or NaN, where Python's int() raised.
var ErrNoInteger = errors.New("the newest sign of life is no finite time")

// StoryFor is the slug of the story whose builder is name, or "" with none. stories are story rows:
// slug, agent name and status first. A name's -done<digits> end is dropped first, as a re.sub of
// -done\d*$ drops it: the digits are any decimal digits, and the end may sit before one final
// newline. Of the stories built under that name, one not done comes first, and among equals the
// earlier row wins.
func StoryFor(name string, stories [][]string) string {
	base := baseName(name)
	hit, hitDone := "", false
	found := false
	for _, s := range stories {
		if len(s) <= storyStatus || s[storyAgent] != base {
			continue
		}
		done := s[storyStatus] == doneStatus
		if !found || (hitDone && !done) {
			hit, hitDone, found = s[storySlug], done, true
		}
	}
	return hit
}

// baseName is name without its -done<digits> end, as re.sub(r"-done\d*$", "", name) gives it. $
// matches at the end, or before a newline that ends the string.
func baseName(name string) string {
	s, nl := name, ""
	if strings.HasSuffix(s, "\n") {
		s, nl = s[:len(s)-1], "\n"
	}
	t := strings.TrimRightFunc(s, func(r rune) bool { return unicode.Is(unicode.Nd, r) })
	if !strings.HasSuffix(t, doneSuffix) {
		return name
	}
	return strings.TrimSuffix(t, doneSuffix) + nl
}

// StoryRows are the story rows in text, as bin/lib/stall_py.py read them from its environment: split at
// Python's line breaks (str.splitlines), each line with at least two tabs split at its tabs, the
// others dropped.
func StoryRows(text string) [][]string {
	var rows [][]string
	for _, l := range splitLines(text) {
		if strings.Count(l, "\t") >= storyRowTabs {
			rows = append(rows, strings.Split(l, "\t"))
		}
	}
	return rows
}

// splitLines is Python's str.splitlines(): text cut at each line break, \r\n as one, with no empty
// line after a final break. A byte that is not UTF-8 is no break.
func splitLines(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && n == 1 || !lineBreak(r) {
			i += n
			continue
		}
		lines = append(lines, text[start:i])
		i += n
		if r == '\r' && i < len(text) && text[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// lineBreak reports whether r ends a line as Python's str.splitlines has it.
func lineBreak(r rune) bool {
	switch r {
	case '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// Epoch is x as epoch seconds, and true: Python's float(x) where that reads it, else the instant of
// datetime.fromisoformat with each Z read as +00:00 (a naive time in time.Local). False where both
// raise ValueError. A float may be an infinity or NaN, as Python's is.
func Epoch(x string) (float64, bool) {
	if f, ok := pyFloat(x); ok {
		return f, true
	}
	t, ok := pyfmt.FromISO(x)
	if !ok {
		return 0, false
	}
	ts, err := pyfmt.Timestamp(t)
	if err != nil {
		return 0, false
	}
	return ts, true
}

// SignTime is an events.tsv row's time (Epoch of its first column), and true, when the row is a sign
// of life. A row is none when it has other than five columns or a time Epoch cannot read. Nor is a
// nudge: wait's nudge and resume lines, wait --lead's resend (Enter on a brief left in an idle pane's
// input box) and the lead's tell:nudge. Nor is a tell:note, a note the lead left a conductor, which says
// nothing about whether it works, or any other tell whose outcome is not ok: it never reached the
// builder. A board-pr:<step> line is the lead's board edit, whose target may be a story's slug, so it
// is none either. Nor are the lines written about the agent and not by it: usage-limit (wait's),
// incident (wait's and close's), pane-closed, pr-opened (watch's) and first-green (wait-pr's).
func SignTime(row []string) (float64, bool) {
	if len(row) != eventCols {
		return 0, false
	}
	t, ok := Epoch(row[eventTime])
	if !ok {
		return 0, false
	}
	kind := row[eventKind]
	word, _, _ := strings.Cut(kind, kindSep)
	if skippedKinds[kind] || word == boardPRKind || (word == tellKind && eventsoutcome.Outcome(row) != tellOK) {
		return 0, false
	}
	return t, true
}

// LastSeen is each target's newest SignTime in the events.tsv at path, read once, as UTF-8 with each
// bad sequence replaced and each \r\n or lone \r read as \n. A time only counts above 0, and a NaN
// never. A file that cannot be read gives none.
func LastSeen(store iface.Store, path string) map[string]float64 {
	seen := map[string]float64{}
	b, err := store.ReadFile(path)
	if err != nil {
		return seen
	}
	for _, l := range pytext.Lines(pytext.Text(b, pytext.DecodeReplace)) {
		row := strings.Split(strings.TrimRight(l, "\n"), "\t")
		t, ok := SignTime(row)
		if ok && t > seen[row[eventTarget]] {
			seen[row[eventTarget]] = t
		}
	}
	return seen
}

// Age is how many whole minutes before now the newest sign of life was, as a decimal integer, and
// true; false when there is no sign at all. The signs are seen[slug] and seen[name] (started,
// findings sent ...) and each non-empty sign Epoch reads: epoch seconds (a worktree's last commit or
// edit, an agent's newest own work in its session log or its subagents' logs, the time a wait began)
// or ISO times (a PR's updatedAt). The newest is Python's max(): a NaN that comes first wins, and a
// later one is passed over. The minutes are (now - newest) // 60 on floats, cut to an integer and
// raised to 0. When they are an infinity or NaN it fails with ErrNoInteger, as Python's int() did.
func Age(seen map[string]float64, slug, name string, signs []string, now time.Time) (string, bool, error) {
	var ts []float64
	for _, k := range []string{slug, name} {
		if t, ok := seen[k]; ok {
			ts = append(ts, t)
		}
	}
	for _, x := range signs {
		if x == "" {
			continue
		}
		if t, ok := Epoch(x); ok {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		return "", false, nil
	}
	newest := ts[0]
	for _, t := range ts[1:] {
		if t > newest {
			newest = t
		}
	}
	nowSeconds := float64(now.UnixNano()) / float64(time.Second)
	minutes := floorDiv(nowSeconds-newest, secondsPerMinute)
	if math.IsInf(minutes, 0) || math.IsNaN(minutes) {
		return "", false, ErrNoInteger
	}
	if minutes <= 0 {
		return "0", true, nil
	}
	// minutes is a whole number, and FormatFloat writes its exact digits, as Python's int() keeps them.
	return strconv.FormatFloat(minutes, 'f', 0, 64), true, nil
}

// floorDiv is Python's float floor division vx // wx, for a wx that is not 0, as CPython's
// float_floor_div gives it: the quotient from fmod's remainder, floored and rounded back where the
// division was inexact, and a zero with the quotient's sign.
func floorDiv(vx, wx float64) float64 {
	mod := math.Mod(vx, wx)
	div := (vx - mod) / wx
	if mod != 0 && (wx < 0) != (mod < 0) {
		div -= 1.0
	}
	if div == 0 {
		return math.Copysign(0, vx/wx)
	}
	floor := math.Floor(div)
	if div-floor > 0.5 {
		floor += 1.0
	}
	return floor
}

// floatForm is what Python's float() reads once its text is ASCII, trimmed and without underscores:
// a sign, then digits with a point or an exponent or both, or inf, infinity or nan, in any case.
var floatForm = regexp.MustCompile(`(?i)^[+-]?(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|inf|infinity|nan)$`)

// floatTrim is the whitespace Python's float() strips from each end, once it has read each
// whitespace character past ASCII as a space.
const floatTrim = " \t\n\v\f\r"

// asciiEnd is the first character Python's float() does not read as it is: DEL and above.
const asciiEnd = 0x7f

// pyFloat is Python's float(s) on a str, and true; false where Python raises ValueError. Python reads
// s's characters below U+007F as they are, any other whitespace as a space and any other decimal
// digit as its ASCII digit, and refuses any other character (a byte that is not UTF-8 among them). It
// then trims ASCII whitespace from each end, takes an underscore only between two digits, and reads
// the rest as floatForm has it. A value past the largest float is an infinity, as Python has it.
func pyFloat(s string) (float64, bool) {
	var ascii strings.Builder
	for _, r := range s {
		d, digit := decimalValue(r)
		switch {
		case r < asciiEnd:
			ascii.WriteRune(r)
		case pySpace(r):
			ascii.WriteByte(' ')
		case digit:
			ascii.WriteByte(byte('0' + d))
		default:
			return 0, false
		}
	}
	t := strings.Trim(ascii.String(), floatTrim)
	for i := 0; i < len(t); i++ {
		if t[i] == '_' && (i == 0 || i+1 == len(t) || !asciiDigit(t[i-1]) || !asciiDigit(t[i+1])) {
			return 0, false
		}
	}
	t = strings.ReplaceAll(t, "_", "")
	if !floatForm.MatchString(t) {
		return 0, false
	}
	if strings.EqualFold(strings.TrimLeft(t, "+-"), "nan") { // Go's ParseFloat takes no sign on a NaN
		return math.NaN(), true
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return f, true
}

func asciiDigit(c byte) bool { return '0' <= c && c <= '9' }

// decimalValue is r's value as a decimal digit, and whether it is one: Unicode's category Nd, which
// Python's float() reads. Unicode assigns those in runs of ten from a zero.
func decimalValue(r rune) (int, bool) {
	if !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	start := r
	for unicode.Is(unicode.Nd, start-1) {
		start--
	}
	return int(r-start) % 10, true
}

// pySpace reports whether Python's str.isspace calls r space.
func pySpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, ' ',
		0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}
