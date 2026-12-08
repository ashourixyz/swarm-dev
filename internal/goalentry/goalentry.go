// Package goalentry holds what bin/lib/goal_entry.py decided, as Go: the kind of the newest goal
// entry in a builder's session log, which build.sh's send_goal waits on after it types a /goal.
// cmd/swarm/goal_entry.go's _goal-entry entry runs it in place of the Python.
//
// The kinds, as the goal spike (Claude Code 2.1.299) found them: set (a goal_status with sentinel
// true), continuing (the judge's met false), met (the judge's met true, which is also how a turn bound
// and an IMPOSSIBLE escape are written), and "refused: <Claude Code's reason>" (a system
// local_command whose stdout is a /goal refusal; no goal_status follows). With a goal file, a
// goal_status for another condition is skipped, and with no goal entry the answer is pasted when a
// queued_command's prompt, its pasted_content tags aside, starts with that /goal: Claude Code
// collapsed the paste and queued it as a prompt.
package goalentry

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// The kinds Kind gives, and "" for none.
const (
	KindSet        = "set"
	KindContinuing = "continuing"
	KindMet        = "met"
	KindPasted     = "pasted"
	refusedPrefix  = "refused: "
)

// The words a goal line holds, which goal_entry.py read without decoding a line that has none.
var lineWords = []string{"goal_status", "local_command", "queued_command"}

// The keys and values of the entries Kind reads.
const (
	keyType        = "type"
	keySubtype     = "subtype"
	keyTimestamp   = "timestamp"
	keyAttachment  = "attachment"
	keyCondition   = "condition"
	keySentinel    = "sentinel"
	keyMet         = "met"
	keyContent     = "content"
	keyPrompt      = "prompt"
	keyText        = "text"
	typeAttachment = "attachment"
	typeSystem     = "system"
	typeGoalStatus = "goal_status"
	typeQueued     = "queued_command"
	subtypeLocal   = "local_command"
	stdoutOpen     = "<local-command-stdout>"
	goalCommand    = "/goal "
)

// pastedTag is a pasted_content tag, opening or closing, which a queued prompt is read without.
var pastedTag = regexp.MustCompile(`</?pasted_content[^>]*>`)

// sinceSyntax is a decimal float() reads once spaces are trimmed and underscores dropped.
var sinceSyntax = regexp.MustCompile(`(?i)^[+-]?(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|inf|infinity|nan)$`)

var (
	// ErrSince is a since that float() refuses, which goal_entry.py raised on at the first entry it
	// compared.
	ErrSince = errors.New("goalentry: since is no number")
	// ErrPromptText is a queued prompt's list holding a text that is set and no string, where
	// goal_entry.py's join raised TypeError.
	ErrPromptText = errors.New("goalentry: a queued prompt's text that is no string")
	// ErrTooDeep is a log line nested past pyjson's limit, where goal_entry.py raised RecursionError.
	ErrTooDeep = errors.New("goalentry: a log line nested past the limit")
)

// Goal is what Entry reads besides the store: agents.tsv's path, the builder's name, the Claude
// projects folder, the since epoch as bash passed it, and the goal file, "" for none.
type Goal struct {
	AgentsLog, Name, Projects, Since, GoalFile string
}

// Entry is goal_entry.py: Kind over the session log of g.Name's agents.tsv session (sessions'
// SessionID), found under g.Projects as report's SessionLog finds it, for the goal file's condition.
// The goal file is read first, as strict UTF-8; a file that cannot be read fails, as Python raised.
// No session, or no log, gives "". A log is read with bad bytes as U+FFFD; one that cannot be read
// fails.
func Entry(store iface.Store, g Goal) (string, error) {
	want, hasWant := "", g.GoalFile != ""
	if hasWant {
		data, err := store.ReadFile(g.GoalFile)
		if err != nil {
			return "", fmt.Errorf("goalentry: the goal file: %w", err)
		}
		text, err := pytext.Strict(data)
		if err != nil {
			return "", fmt.Errorf("goalentry: the goal file: %w", err)
		}
		want = words(text)
	}
	sid := sessions.Sessions{Store: store, Projects: g.Projects}.SessionID(g.AgentsLog, g.Name)
	path := ""
	if sid != "" {
		path = report.Logs{Store: store}.SessionLog(g.Projects, sid, "")
	}
	if path == "" {
		return "", nil
	}
	data, err := store.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("goalentry: the session log: %w", err)
	}
	return Kind(pytext.Lines(pytext.Text(data, pytext.DecodeReplace)), g.Since, want, hasWant)
}

// Kind is the kind of the last goal entry among lines whose timestamp is at or after since, or, with
// a want and no such entry, pasted when a queued_command at or after since starts with `/goal want`,
// or "". A goal_status for a condition other than want, whitespace aside, is skipped when hasWant. A
// timestamp is read as datetime.fromisoformat reads it once each Z is +00:00 (pyfmt's FromISO), a
// naive one in time.Local, and a line whose timestamp does not read is skipped, as is one that is no
// JSON object. since is read as float() reads it at the first entry compared, and fails there when it
// does not read.
func Kind(lines []string, since string, want string, hasWant bool) (string, error) {
	kind, queued := "", false
	s := sinceValue{text: since}
	for _, l := range lines {
		if !hasLineWord(l) {
			continue
		}
		d, t, ok, err := timedEntry(l)
		if err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		k, compared, err := entryKind(d, want, hasWant)
		if err != nil {
			return "", err
		}
		if !compared {
			continue
		}
		at, err := s.value()
		if err != nil {
			return "", err
		}
		switch {
		case !(t >= at) || k == "": // a NaN since compares false, as Python's t >= float(since) does
		case k == KindPasted:
			queued = true
		default:
			kind = k
		}
	}
	if kind == "" && queued {
		return KindPasted, nil
	}
	return kind, nil
}

// hasLineWord reports whether l holds one of lineWords.
func hasLineWord(l string) bool {
	for _, w := range lineWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// timedEntry is l's JSON object and its timestamp in epoch seconds, false for a line that is no
// object or whose timestamp does not read, or ErrTooDeep.
func timedEntry(l string) (pyjson.Object, float64, bool, error) {
	v, err := pyjson.Decode([]byte(l))
	if errors.Is(err, pyjson.ErrTooDeep) {
		return nil, 0, false, fmt.Errorf("%w: %w", ErrTooDeep, err)
	}
	d, isObject := v.(pyjson.Object)
	if err != nil || !isObject {
		return nil, 0, false, nil
	}
	at, ok := pyfmt.FromISO(goalStr(goalGet(d, keyTimestamp)))
	if !ok {
		return nil, 0, false, nil
	}
	t, err := pyfmt.Timestamp(at)
	if err != nil {
		return nil, 0, false, nil // Python's ValueError, which goal_entry.py caught
	}
	return d, t, true, nil
}

// entryKind is the kind d gives, and whether Kind compares its time with since, as goal_entry.py
// did for a goal_status of want, a /goal refusal and every queued_command, the ones that start with
// no /goal of want too. A queued /goal of want gives KindPasted, which Kind counts only when no other
// kind is found, and any other queued_command "".
func entryKind(d pyjson.Object, want string, hasWant bool) (string, bool, error) {
	a, isObject := goalGet(d, keyAttachment).(pyjson.Object)
	attached := isText(goalGet(d, keyType), typeAttachment) && isObject
	switch {
	case attached && isText(goalGet(a, keyType), typeGoalStatus):
		if hasWant && words(orEmpty(goalGet(a, keyCondition))) != want {
			return "", false, nil
		}
		switch {
		case goalTruthy(goalGet(a, keySentinel)):
			return KindSet, true, nil
		case goalTruthy(goalGet(a, keyMet)):
			return KindMet, true, nil
		}
		return KindContinuing, true, nil
	case isText(goalGet(d, keyType), typeSystem) && isText(goalGet(d, keySubtype), subtypeLocal):
		rest, ok := strings.CutPrefix(orEmpty(goalGet(d, keyContent)), stdoutOpen+goalCommand)
		if !ok {
			return "", false, nil
		}
		if i := strings.IndexByte(rest, '<'); i >= 0 {
			rest = rest[:i]
		}
		return refusedPrefix + words(goalCommand+rest), true, nil
	case hasWant && attached && isText(goalGet(a, keyType), typeQueued):
		p, err := promptText(goalGet(a, keyPrompt))
		if err != nil {
			return "", false, err
		}
		if !strings.HasPrefix(words(pastedTag.ReplaceAllString(p, " ")), goalCommand+want) {
			return "", true, nil
		}
		return KindPasted, true, nil
	}
	return "", false, nil
}

// promptText is a queued prompt as text: a list's objects' texts joined, or str(p or "").
func promptText(p any) (string, error) {
	blocks, isList := p.([]any)
	if !isList {
		return orEmpty(p), nil
	}
	var b strings.Builder
	for _, x := range blocks {
		o, isObject := x.(pyjson.Object)
		if !isObject {
			continue
		}
		v := goalGet(o, keyText)
		if !goalTruthy(v) {
			continue
		}
		s, isString := v.(string)
		if !isString {
			return "", ErrPromptText
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

// sinceValue is since read once, at its first use.
type sinceValue struct {
	text string
	read bool
	at   float64
	err  error
}

// value is since as float() reads it, or ErrSince.
func (s *sinceValue) value() (float64, error) {
	if !s.read {
		s.read = true
		s.at, s.err = pyFloat(s.text)
	}
	return s.at, s.err
}

// pyFloat is float(s) on the forms bash's since takes: ASCII digits, a sign, a point, an exponent,
// inf or nan, with what str.isspace calls space around them and an underscore between two digits. It
// refuses a non-ASCII digit, which float() reads, and fails closed, as float()'s ValueError did.
func pyFloat(text string) (float64, error) {
	t := strings.TrimFunc(text, pySpace)
	for i := 0; i < len(t); i++ {
		if t[i] == '_' && (i == 0 || i+1 == len(t) || !isDigit(t[i-1]) || !isDigit(t[i+1])) {
			return 0, fmt.Errorf("%w: %q", ErrSince, text)
		}
	}
	t = strings.ReplaceAll(t, "_", "")
	if !sinceSyntax.MatchString(t) {
		return 0, fmt.Errorf("%w: %q", ErrSince, text)
	}
	if strings.EqualFold(strings.TrimLeft(t, "+-"), "nan") { // Go's ParseFloat takes no sign on a NaN
		return math.NaN(), nil
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, fmt.Errorf("%w: %q", ErrSince, text)
	}
	return f, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// words is Python's " ".join(s.split()): s's words, split at runs of what str.isspace calls space.
func words(s string) string { return strings.Join(strings.FieldsFunc(s, pySpace), " ") }

// pySpace is str.isspace for one character: Unicode's spaces and the four separators \x1c to \x1f.
func pySpace(r rune) bool { return unicode.IsSpace(r) || '\x1c' <= r && r <= '\x1f' }

// orEmpty is Python's str(v or "").
func orEmpty(v any) string {
	if !goalTruthy(v) {
		return ""
	}
	return goalStr(v)
}

// goalGet is o's value at key, nil when o has none.
func goalGet(o pyjson.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// isText reports whether v is the string s, as Python's v == s does.
func isText(v any, s string) bool {
	t, ok := v.(string)
	return ok && t == s
}

// goalTruthy is Python's bool(v) for a decoded JSON value.
func goalTruthy(v any) bool {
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

// goalStr is Python's str(v) for a decoded JSON value.
func goalStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return merge.Str(goalMergeValue(v))
}

// goalMergeValue is v in the types merge.Str writes.
func goalMergeValue(v any) any {
	switch v := v.(type) {
	case int64:
		return merge.Int(strconv.FormatInt(v, 10))
	case pyjson.BigInt:
		return merge.Int(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = goalMergeValue(x)
		}
		return out
	case pyjson.Object:
		o := &merge.Object{}
		for _, m := range v {
			o.Set(m.Key, goalMergeValue(m.Value))
		}
		return o
	}
	return v
}
