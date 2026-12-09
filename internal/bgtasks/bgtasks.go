// Package bgtasks decides whether an agent's Claude session waits on a background task it started,
// as bin/lib/panes.py's bg_running did, rule for rule. bash's bg_running (bin/lib/agents.sh) asks it
// through the binary's _bg-running entry, and sign_held reads TestRunStalls through `_bg-running --cap`.
// between_turns asks Between (between.go), whether an agent is between turns, through
// `_bg-running --between`.
//
// A task is a background Bash shell (a tool result's backgroundTaskId), an async subagent (an
// async_launched result's agentId) or a Monitor (the taskId of a result to a Monitor call; a task-list
// tool's taskId, such as TaskUpdate's, is none). It lives from its launch entry until a
// <task-notification> with a <status> names its <task-id>; a check-in on a running shell carries no
// <status> and ends nothing. Sidechain entries are skipped.
//
// A value read from JSON is a pyjson value. Where the Python raised on a value of the wrong type, and
// so ended with a traceback and exit 1, Scan gives an error.
package bgtasks

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// TestRunStalls is how many stall_minutes a background task counts as work for (a swarm.sh wait has no
// limit), and how old a builder's own last sign of life may be for an unsignable worktree to hold its
// stall (agents.sh's sign_held). A test run in the pane (agents.sh's test_running) has no such limit.
const TestRunStalls = 3

// TaskBound is how long the check whether a process holds a task's output file may take; past it the
// task is not called ended.
const TaskBound = 10 * time.Second

// secondsPerMinute turns stall_minutes into seconds.
const secondsPerMinute = 60

// The swarm.sh words SwarmWait reads. waitWords wait with an end of their own (a timeout, a verdict,
// a merge's rounds). afterWords are what a brief runs after one (`wait ... && swarm.sh tell ...`),
// which end at once. glueWords are the words a background command may start a part with beside
// them and still be only that wait.
var (
	waitWords  = []string{"wait", "watch", "wait-pr", "merge"}
	afterWords = []string{"tell"}
	glueWords  = []string{"unset", "cd", "export", "echo", "printf", "true", "exit"}
)

// swarmScript is the program a swarm.sh call runs, as os.path.basename gives it.
const swarmScript = "swarm.sh"

// lineKeys are the texts a log line must hold one of to be read at all.
var lineKeys = []string{"backgroundTaskId", "async_launched", "taskId", "<task-notification>", `"Monitor"`, "run_in_background"}

// The patterns SwarmWait splits a command by. redirect is a 2>&1-style redirection, dropped first
// (Python's \d is any Unicode decimal digit); parts are what separate one command from the next;
// assignment is a leading VAR=x word (Python's \w is any Unicode letter, number or _).
var (
	redirect   = regexp.MustCompile(`\p{Nd}*>&\p{Nd}*|&>>?`)
	parts      = regexp.MustCompile(`&&|\|\||[;|&\n]`)
	assignment = regexp.MustCompile(`^[A-Za-z_][\p{L}\p{N}_]*=`)
)

// notification is one <task-notification>, and taskID a task id inside it. Both run over the
// json.dumps text of an entry, which is ASCII with no raw newline, so Go's \w and . read it as
// Python's do.
var (
	notification = regexp.MustCompile(`<task-notification>.*?</task-notification>`)
	taskID       = regexp.MustCompile(`<task-id>([\w-]+)</task-id>`)
)

// statusTag marks a notification that ends its task.
const statusTag = "<status>"

// outputHead and outputTail are the launch result's sentence naming a background Bash task's output
// file, before and after the task's id.
const (
	outputHead = `Output is being written to: (/[^\n]*/tasks/`
	outputTail = `\.output)`
)

// The float() forms ParseFloat reads: a decimal with optional single underscores between digits, or
// inf, infinity or nan in any case, each with an optional sign.
var (
	floatDecimal = regexp.MustCompile(`^[+-]?(?:[0-9](?:_?[0-9])*(?:\.(?:[0-9](?:_?[0-9])*)?)?|\.[0-9](?:_?[0-9])*)(?:[eE][+-]?[0-9](?:_?[0-9])*)?$`)
	floatSpecial = regexp.MustCompile(`^(?i)([+-]?)(inf|infinity|nan)$`)
)

// The errors Scan and Running give where the Python raised.
var (
	ErrTooDeep  = errors.New("bgtasks: a log line nested past the JSON limit, where the Python raised RecursionError")
	ErrNoGet    = errors.New("bgtasks: a value that is set and is no object, where the Python raised AttributeError on its .get")
	ErrHash     = errors.New("bgtasks: a tool_use id that is a list or an object, where the Python raised TypeError: unhashable")
	ErrJoinText = errors.New("bgtasks: a text block whose text is set and is no string, where the Python's join raised TypeError")
	ErrFloat    = errors.New("bgtasks: a now float() does not read, where the Python raised ValueError")
)

// LoggedAt is a transcript entry's UTC timestamp as epoch seconds, as panes.py's logged_at was: its
// first 19 characters as %Y-%m-%dT%H:%M:%S (sessions.LogTime), only when it is a string ending in Z.
// It is 0, long ago, for an entry with no such timestamp.
func LoggedAt(d pyjson.Object) int64 {
	t, ok := get(d, "timestamp").(string)
	if !ok || !strings.HasSuffix(t, "Z") {
		return 0
	}
	at, ok := sessions.LogTime(t)
	if !ok {
		return 0
	}
	return at
}

// SwarmWait reports whether a Bash command is only swarm.sh waits. Its 2>&1-style redirections go,
// then it splits on ;, &&, ||, |, & and newlines. Each part, its leading VAR=x words dropped, must be
// empty, start with a glue word (unset, cd, export, echo, printf, true or exit), or be
// `<path/>swarm.sh <word> ...` with a wait word (wait, watch, wait-pr or merge) or an after word
// (tell). At least one part must be the wait. Any other part (#891's `$=x 2>/dev/null`, a script, a
// loop), a part shlex.split refuses, or a cmd that is no string, is no swarm.sh wait.
func SwarmWait(cmd any) bool {
	s, ok := cmd.(string)
	if !ok {
		return false
	}
	waits := 0
	for _, part := range parts.Split(redirect.ReplaceAllLiteralString(s, " "), -1) {
		words, ok := shlexSplit(part)
		if !ok {
			return false
		}
		for len(words) > 0 && assignment.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 || slices.Contains(glueWords, words[0]) {
			continue
		}
		prog := words[0][strings.LastIndexByte(words[0], '/')+1:]
		if prog != swarmScript || len(words) < 2 || !slices.Contains(waitWords, words[1]) && !slices.Contains(afterWords, words[1]) {
			return false
		}
		if slices.Contains(waitWords, words[1]) {
			waits++
		}
	}
	return waits > 0
}

// The states shlexSplit moves between, beside a quote byte: between words, in one, and after a
// backslash.
const (
	shlexBetween = ' '
	shlexWord    = 'a'
	shlexEscape  = '\\'
)

// shlexSplit is Python's shlex.split(s): POSIX mode, split on white space, no comments. Single quotes
// keep every byte; double quotes keep every byte but a backslash before " or \; outside quotes a
// backslash keeps the next byte. A quoted empty string is a word. False where shlex raises
// ValueError: a quote with no close, or a backslash at the end.
func shlexSplit(s string) ([]string, bool) {
	var words []string
	var tok []byte
	state, back := byte(shlexBetween), byte(shlexWord)
	quoted := false
	emit := func() {
		words = append(words, string(tok))
		tok, quoted = tok[:0], false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch state {
		case shlexBetween, shlexWord:
			switch {
			case strings.IndexByte(" \t\r\n", ch) >= 0:
				if len(tok) > 0 || quoted {
					emit()
				}
				state = shlexBetween
			case ch == '\'' || ch == '"':
				state = ch
			case ch == shlexEscape:
				back, state = shlexWord, shlexEscape
			default:
				tok, state = append(tok, ch), shlexWord
			}
		case shlexEscape:
			if back == '"' && ch != shlexEscape && ch != back {
				tok = append(tok, shlexEscape)
			}
			tok, state = append(tok, ch), back
		default: // in a quote
			quoted = true
			switch {
			case ch == state:
				state = shlexWord
			case ch == shlexEscape && state == '"':
				back, state = state, shlexEscape
			default:
				tok = append(tok, ch)
			}
		}
	}
	if state != shlexBetween && state != shlexWord {
		return nil, false
	}
	if len(tok) > 0 || quoted {
		emit()
	}
	return words, true
}

// TaskText is a tool_result's content as text: a string as it is, a list's text blocks (objects;
// each one's text, or "" when it is unset or empty) joined by newlines, and "" for anything else.
// Its error is ErrJoinText's, for a block whose text is set and is no string.
func TaskText(content any) (string, error) {
	switch c := content.(type) {
	case string:
		return c, nil
	case []any:
		var texts []string
		for _, x := range c {
			o, ok := x.(pyjson.Object)
			if !ok {
				continue
			}
			t := get(o, "text")
			if !truthy(t) {
				texts = append(texts, "")
				continue
			}
			s, ok := t.(string)
			if !ok {
				return "", ErrJoinText
			}
			texts = append(texts, s)
		}
		return strings.Join(texts, "\n"), nil
	}
	return "", nil
}

// Tasks is what Scan read from a transcript: the tasks still live in launch order, each with when its
// launch was logged; the output file each background Bash task's launch named; which tasks are
// swarm.sh waits; and each such wait's command, for Between.
type Tasks struct {
	order    []string
	at       map[string]int64
	outs     map[string]string
	waits    map[string]bool
	waitCmds map[string]string
}

// Live is the ids of the tasks no notification has ended, in launch order.
func (t *Tasks) Live() []string { return slices.Clone(t.order) }

// launch records task id launched at at. A task launched again keeps its place in the order, as a
// Python dict keeps a key's.
func (t *Tasks) launch(id string, at int64) {
	if _, ok := t.at[id]; !ok {
		t.order = append(t.order, id)
	}
	t.at[id] = at
}

// end drops task id, once a notification with a status names it.
func (t *Tasks) end(id string) {
	if _, ok := t.at[id]; !ok {
		return
	}
	delete(t.at, id)
	t.order = slices.DeleteFunc(t.order, func(k string) bool { return k == id })
}

// scan is one read of a transcript: the Monitor calls' ids, and each background Bash call's command
// by its tool_use id, both keyed as Python's set and dict match a value (hashKey).
type scan struct {
	tasks    *Tasks
	monitors map[string]bool
	bash     map[string]any
}

// Scan reads the lines of a session's log for the background tasks it launched and has not been
// told the end of. A line that holds none of lineKeys, is no JSON, is no object or is a sidechain
// entry is skipped. Its error is one of the package's, where the Python raised.
func Scan(lines []string) (*Tasks, error) {
	s := scan{
		tasks:    &Tasks{at: map[string]int64{}, outs: map[string]string{}, waits: map[string]bool{}, waitCmds: map[string]string{}},
		monitors: map[string]bool{},
		bash:     map[string]any{},
	}
	for _, l := range lines {
		if err := s.line(l); err != nil {
			return nil, err
		}
	}
	return s.tasks, nil
}

// line reads one log line.
func (s scan) line(l string) error {
	if !slices.ContainsFunc(lineKeys, func(k string) bool { return strings.Contains(l, k) }) {
		return nil
	}
	v, err := pyjson.Decode([]byte(l))
	if errors.Is(err, pyjson.ErrTooDeep) {
		return ErrTooDeep
	}
	d, ok := v.(pyjson.Object)
	if err != nil || !ok || truthy(get(d, "isSidechain")) {
		return nil
	}
	content, err := orEmptyGet(d, "message", "content")
	if err != nil {
		return err
	}
	var items []pyjson.Object
	if list, ok := content.([]any); ok {
		for _, c := range list {
			if o, ok := c.(pyjson.Object); ok {
				items = append(items, o)
			}
		}
	}
	if isText(get(d, "type"), "assistant") {
		return s.uses(items)
	}
	if r, ok := get(d, "toolUseResult").(pyjson.Object); ok {
		return s.result(d, r, items)
	}
	prompt, err := orEmptyGet(d, "attachment", "prompt")
	if err != nil {
		return err
	}
	s.notified(merge.Dumps([]any{toMerge(content), toMerge(prompt)}))
	return nil
}

// uses records an assistant entry's Monitor calls and background Bash calls.
func (s scan) uses(items []pyjson.Object) error {
	var uses []pyjson.Object
	for _, c := range items {
		if isText(get(c, "type"), "tool_use") {
			uses = append(uses, c)
		}
	}
	for _, c := range uses {
		if !isText(get(c, "name"), "Monitor") {
			continue
		}
		k, ok, err := hashKey(get(c, "id"))
		if err != nil {
			return err
		}
		if ok {
			s.monitors[k] = true
		}
	}
	for _, c := range uses {
		in, isObj := get(c, "input").(pyjson.Object)
		if !isText(get(c, "name"), "Bash") || !isObj || !truthy(get(in, "run_in_background")) {
			continue
		}
		k, ok, err := hashKey(get(c, "id"))
		if err != nil {
			return err
		}
		if ok {
			s.bash[k] = get(in, "command")
		}
	}
	return nil
}

// result records the tasks a tool result entry launched: a background Bash task (with the output
// file its result text names, and whether its call was a swarm.sh wait), an async subagent, and a
// Monitor's task.
func (s scan) result(d, r pyjson.Object, items []pyjson.Object) error {
	if id, ok := get(r, "backgroundTaskId").(string); ok {
		s.tasks.launch(id, LoggedAt(d))
		texts := make([]string, 0, len(items))
		for _, c := range items {
			t, err := TaskText(get(c, "content"))
			if err != nil {
				return err
			}
			texts = append(texts, t)
		}
		// Go refuses a pattern that is not UTF-8, so an id holding a lone surrogate names no file.
		if out, err := regexp.Compile(outputHead + regexp.QuoteMeta(id) + outputTail); err == nil {
			if m := out.FindStringSubmatch(strings.Join(texts, "\n")); m != nil {
				s.tasks.outs[id] = m[1]
			}
		}
		wait, err := s.anyCall(items, func(k string) bool {
			cmd, ok := s.bash[k]
			if !ok || !SwarmWait(cmd) {
				return false
			}
			s.tasks.waitCmds[id], _ = cmd.(string) // SwarmWait holds only for a string
			return true
		})
		if err != nil {
			return err
		}
		if wait {
			s.tasks.waits[id] = true
		}
	}
	if isText(get(r, "status"), "async_launched") {
		if id, ok := get(r, "agentId").(string); ok {
			s.tasks.launch(id, LoggedAt(d))
		}
	}
	if id, ok := get(r, "taskId").(string); ok {
		monitor, err := s.anyCall(items, func(k string) bool { return s.monitors[k] })
		if err != nil {
			return err
		}
		if monitor {
			s.tasks.launch(id, LoggedAt(d))
		}
	}
	return nil
}

// anyCall reports whether match holds for the key of any item's tool_use_id, item by item, stopping
// at the first that does, as Python's any() does: an unhashable id after it raises nothing. An id
// that matches no key (NaN) is false.
func (s scan) anyCall(items []pyjson.Object, match func(string) bool) (bool, error) {
	for _, c := range items {
		k, ok, err := hashKey(get(c, "tool_use_id"))
		if err != nil {
			return false, err
		}
		if ok && match(k) {
			return true, nil
		}
	}
	return false, nil
}

// notified ends each task a notification with a status names, in text, the json.dumps of an
// entry's content and its attachment's prompt.
func (s scan) notified(text string) {
	for _, n := range notification.FindAllString(text, -1) {
		if !strings.Contains(n, statusTag) {
			continue
		}
		for _, m := range taskID.FindAllStringSubmatch(n, -1) {
			s.tasks.end(m[1])
		}
	}
}

// Running reports whether any live task counts as work. A task whose output file no process holds
// has ended, notified or not (runner.FileHeld within TaskBound; a file that is no regular file, or a
// check that fails, leaves it counting); that is asked last, and only for a task that would count.
// With stallMinutes "" every live task counts. Otherwise a swarm.sh wait counts at any age, and any
// other task only when its launch was logged less than TestRunStalls times stallMinutes (read as
// int() reads it) before now: now read as float() reads it, or clockNow, epoch seconds, when now is
// "". Its error is for a stallMinutes or now the Python could not read.
func (t *Tasks) Running(stallMinutes, now string, clockNow float64, runner iface.AgentRunner) (bool, error) {
	gone := func(id string) bool {
		out, ok := t.outs[id]
		if !ok {
			return false
		}
		held, err := runner.FileHeld(out, TaskBound)
		return err == nil && !held
	}
	if stallMinutes == "" {
		return slices.ContainsFunc(t.order, func(id string) bool { return !gone(id) }), nil
	}
	n, err := pyfmt.Int(stallMinutes)
	if err != nil {
		return false, fmt.Errorf("bgtasks: stall_minutes: %w", err)
	}
	limit := float64(TestRunStalls) * float64(n) * secondsPerMinute
	at := clockNow
	if now != "" {
		if at, err = ParseFloat(now); err != nil {
			return false, err
		}
	}
	return slices.ContainsFunc(t.order, func(id string) bool {
		return (t.waits[id] || at-float64(t.at[id]) < limit) && !gone(id)
	}), nil
}

// ParseFloat is Python's float() of a str in its ASCII forms: white space either side, then a
// decimal (digits with single underscores between them, a fraction, an exponent) or inf, infinity or
// nan in any case, each with an optional sign. A value past float64's range is an infinity, as
// Python's is. Python also reads other Unicode digits, which this refuses with ErrFloat.
func ParseFloat(s string) (float64, error) {
	t := strings.TrimFunc(s, pySpace)
	if m := floatSpecial.FindStringSubmatch(t); m != nil {
		if strings.EqualFold(m[2], "nan") {
			return math.NaN(), nil
		}
		if m[1] == "-" {
			return math.Inf(-1), nil
		}
		return math.Inf(1), nil
	}
	if !floatDecimal.MatchString(t) {
		return 0, ErrFloat
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(t, "_", ""), 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, ErrFloat
	}
	return f, nil
}

// pySpace is the white space Python's str.strip() drops: Go's unicode.IsSpace set and ASCII's \x1c
// to \x1f.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// hashKey is the key a Python set or dict finds v by, so that values Python calls equal share one:
// a bool, an int and a whole float of the same value, and equal strings. ok is false for NaN, which
// a fresh json.loads never finds again. Its error is ErrHash's, for a list or an object.
func hashKey(v any) (key string, ok bool, err error) {
	switch v := v.(type) {
	case nil:
		return "none", true, nil
	case bool:
		if v {
			return "int:1", true, nil
		}
		return "int:0", true, nil
	case int64:
		return "int:" + strconv.FormatInt(v, 10), true, nil
	case pyjson.BigInt:
		return "int:" + string(v), true, nil
	case float64:
		switch {
		case math.IsNaN(v):
			return "", false, nil
		case v == 0:
			return "int:0", true, nil
		case !math.IsInf(v, 0) && v == math.Trunc(v):
			return "int:" + strconv.FormatFloat(v, 'f', 0, 64), true, nil
		}
		return "float:" + strconv.FormatFloat(v, 'g', -1, 64), true, nil
	case string:
		return "str:" + v, true, nil
	}
	return "", false, ErrHash
}

// orEmptyGet is Python's (d.get(key) or {}).get(sub): a value that is unset or falsy reads as {}, and
// so gives nil, an object gives its sub's value, and any other value is ErrNoGet.
func orEmptyGet(d pyjson.Object, key, sub string) (any, error) {
	v := get(d, key)
	if !truthy(v) {
		return nil, nil
	}
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoGet, key)
	}
	return get(o, sub), nil
}

// get is o's value at key, nil when o has none.
func get(o pyjson.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// isText reports whether v is the string s, as Python's v == s does.
func isText(v any, s string) bool {
	t, ok := v.(string)
	return ok && t == s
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

// toMerge is v as merge.Dumps takes it: an int as a merge.Int and an object as a *merge.Object, its
// keys in order.
func toMerge(v any) any {
	switch v := v.(type) {
	case int64:
		return merge.Int(strconv.FormatInt(v, 10))
	case pyjson.BigInt:
		return merge.Int(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = toMerge(x)
		}
		return out
	case pyjson.Object:
		o := &merge.Object{}
		for _, m := range v {
			o.Set(m.Key, toMerge(m.Value))
		}
		return o
	}
	return v
}
