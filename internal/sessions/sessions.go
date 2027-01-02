// Package sessions holds the session readers that were bin/lib/panes.py's, rule for rule: session_id,
// session_state, is_prompt, login_expired and turn_since. panes.py is gone, and cmd/swarm
// calls them in its place.
// sessions_test.go pins each reader over agents.tsv files, listings and logs, with the answers
// panes.py gave for them.
//
// panes.py looked the session id up from agents.tsv and a name inside each reader. Here SessionID
// does that once, and SessionState, LoginExpired and TurnSince take the id it gives, "" for none.
//
// A value read from JSON is a pyjson value. Where panes.py took str() of one that is no string,
// the Go writes it as Python's str() does (merge.Str).
package sessions

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// WhyMax is panes.py's WHY_MAX: the most characters a waiting session's waitingFor keeps.
const WhyMax = 60

// ellipsis ends a waitingFor cut to WhyMax.
const ellipsis = "…"

// agents.tsv's line: date, role, name, kind, model, effort, session.
const (
	agentFields  = 7
	roleField    = 1
	nameField    = 2
	kindField    = 3
	sessionField = 6
	claudeKind   = "claude"
	noSession    = "-"
)

// liveSuffix ends a session's log under the projects folder.
const liveSuffix = ".jsonl"

// The states SessionState gives.
const (
	StateBusy    = "busy"
	StateIdle    = "idle"
	StateWaiting = "waiting"
	StateUnknown = "unknown"
	StateGone    = "gone"
)

// AutomatedPrompts is panes.py's AUTOMATED_PROMPTS: the starts of the user entries Claude Code
// writes itself, which IsPrompt counts as no prompt.
var AutomatedPrompts = []string{"<task-notification>", "[Request interrupted", "<command-name>", "<local-command"}

// ErrMessageNotObject is an entry whose message is set and is no object, where panes.py's is_prompt
// raises AttributeError, which no caller catches.
var ErrMessageNotObject = errors.New("sessions: a message that is no object, where panes.py raises AttributeError")

// Sessions reads agents.tsv and Claude Code's session logs under Projects (CLAUDE_PROJECTS)
// through Store.
type Sessions struct {
	Store    iface.Store
	Projects string
}

// SessionID is panes.py's session_id: the session of the last 7-field line of the agents.tsv at log
// whose name field is name, or "" when that line's kind is not claude, its session is "" or "-", no
// line names name, or log cannot be read. log is read as Python's text mode reads it: bad bytes as
// U+FFFD, and "\r\n" and a lone "\r" end a line as "\n" does.
func (s Sessions) SessionID(log, name string) string {
	lines := s.agentLines(log, name)
	if len(lines) == 0 {
		return ""
	}
	return lineSession(lines[len(lines)-1])
}

// SessionIDs is each session, once and the oldest first, that a line of the agents.tsv at log records
// for name in one of roles. It reads log as SessionID does, and a line that gives SessionID none gives
// none here.
func (s Sessions) SessionIDs(log, name string, roles []string) []string {
	var ids []string
	for _, f := range s.agentLines(log, name) {
		if id := lineSession(f); id != "" && slices.Contains(roles, f[roleField]) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// agentLines is the fields of each 7-field line of the agents.tsv at log whose name field is name.
func (s Sessions) agentLines(log, name string) [][]string {
	data, err := s.Store.ReadFile(log)
	if err != nil {
		return nil
	}
	var lines [][]string
	for _, l := range textLines(data) {
		if f := strings.Split(strings.TrimRight(l, "\n"), "\t"); len(f) == agentFields && f[nameField] == name {
			lines = append(lines, f)
		}
	}
	return lines
}

// lineSession is the session in an agents.tsv line's fields, "" for a kind but claude or a session of "-".
func lineSession(f []string) string {
	if f[kindField] != claudeKind || f[sessionField] == noSession {
		return ""
	}
	return f[sessionField]
}

// textLines is data's lines as Python's text mode yields them with errors="replace": each with its
// "\n" but a last one without.
func textLines(data []byte) []string {
	text := pytext.DecodeReplace(data)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// State is what SessionState gives: a state and, for a waiting session, what it waits for.
type State struct {
	Status string
	Why    string
}

// SessionState is panes.py's session_state for session sid, over listing, the text of
// `claude agents --json`, "" when that call failed (panes.py's None, which reads as text that is no
// JSON does). It is false for a sid of "" (panes.py's None). The state is unknown for a listing
// that is no JSON list, gone for a session the list does not hold or holds with no status, and busy,
// idle or waiting from its status, unknown for any other. A waiting session's waitingFor is on one
// line, split and joined as Python's str.split does, and cut to WhyMax characters.
func SessionState(sid, listing string) (State, bool) {
	if sid == "" {
		return State{}, false
	}
	v, err := pyjson.Decode([]byte(listing))
	entries, isList := v.([]any)
	if err != nil || !isList {
		return State{Status: StateUnknown}, true
	}
	var e pyjson.Object
	found := false
	for _, x := range entries {
		if o, ok := x.(pyjson.Object); ok && isText(get(o, "sessionId"), sid) {
			e, found = o, true
			break
		}
	}
	st := get(e, "status")
	if !found || st == nil {
		return State{Status: StateGone}, true
	}
	if isText(st, StateWaiting) {
		return State{Status: StateWaiting, Why: oneLine(get(e, "waitingFor"))}, true
	}
	if isText(st, StateBusy) || isText(st, StateIdle) {
		return State{Status: st.(string)}, true
	}
	return State{Status: StateUnknown}, true
}

// oneLine is panes.py's " ".join(str(why or "").split()), cut to WhyMax characters with an ellipsis
// in the last place.
func oneLine(why any) string {
	text := ""
	if truthy(why) {
		text = pyStr(why)
	}
	text = strings.Join(strings.FieldsFunc(text, pySpace), " ")
	if starts := codePoints(text); len(starts) > WhyMax {
		return text[:starts[WhyMax-1]] + ellipsis
	}
	return text
}

// pySpace is Python's str.isspace for one character: Go's unicode.IsSpace and the four separators
// U+001C to U+001F, which Python counts as space and Go does not.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || '\x1c' <= r && r <= '\x1f'
}

// codePoints gives the byte offset where each of s's characters starts, as Python counts a str's.
// pyjson holds a lone surrogate in the three bytes UTF-8 would give it, one character.
func codePoints(s string) []int {
	var out []int
	for i := 0; i < len(s); {
		out = append(out, i)
		if s[i] == surrogateLead && i+2 < len(s) && s[i+1] >= surrogateSecond {
			i += 3
			continue
		}
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
	}
	return out
}

// A surrogate's three bytes start ED A0 to ED BF, which UTF-8 leaves out.
const (
	surrogateLead   = 0xED
	surrogateSecond = 0xA0
)

// firstChars is s's first n characters, as Python's s[:n] gives them.
func firstChars(s string, n int) string {
	if starts := codePoints(s); len(starts) > n {
		return s[:starts[n]]
	}
	return s
}

// IsPrompt is panes.py's is_prompt for the log entry d: false for an entry with isMeta set, and for
// one whose message's text (its content, or the first text block's text when content is a list)
// starts with one of AutomatedPrompts. Its error is ErrMessageNotObject, for a message that is set
// and is no object.
func IsPrompt(d pyjson.Object) (bool, error) {
	var c any
	if m := get(d, "message"); truthy(m) {
		o, ok := m.(pyjson.Object)
		if !ok {
			return false, ErrMessageNotObject
		}
		c = get(o, "content")
	}
	if list, ok := c.([]any); ok {
		c = ""
		for _, x := range list {
			if o, ok := x.(pyjson.Object); ok && isText(get(o, "type"), "text") {
				c = get(o, "text")
				break
			}
		}
	}
	if truthy(get(d, "isMeta")) {
		return false, nil
	}
	text := ""
	if truthy(c) {
		text = pyStr(c)
	}
	for _, p := range AutomatedPrompts {
		if strings.HasPrefix(text, p) {
			return false, nil
		}
	}
	return true, nil
}

// LoginExpired is panes.py's login_expired for session sid: true when the last assistant entry or
// prompt (IsPrompt) in its log, sidechain entries left out, is an assistant entry whose error is
// authentication_failed. Only a line holding "type":"assistant" or "type":"user" with no space is
// read. The log is the first path glob finds for Projects/*/<sid>.jsonl with Projects and sid taken
// as patterns, as panes.py does not escape them: a folder named with [, * or ? can hide the log.
// False for a sid of "", no log, or a log that cannot be read. Its error is IsPrompt's, or
// pyjson.ErrTooDeep's for a line nested past pyjson's limit, where panes.py raises too.
func (s Sessions) LoginExpired(sid string) (bool, error) {
	_, expired, err := s.LoginExpiredAt(sid)
	return expired, err
}

// LoginExpiredAt is LoginExpired with the time of the entry that failed, its timestamp: the zero time
// for an entry with none that reads as RFC 3339, and when LoginExpired is false.
func (s Sessions) LoginExpiredAt(sid string) (time.Time, bool, error) {
	if sid == "" {
		return time.Time{}, false, nil
	}
	lines, ok := s.firstLog(pyJoin(s.Projects, "*", sid+liveSuffix))
	if !ok {
		return time.Time{}, false, nil
	}
	var last pyjson.Object
	for _, l := range lines {
		if !strings.Contains(l, `"type":"assistant"`) && !strings.Contains(l, `"type":"user"`) {
			continue
		}
		d, err := entry(l)
		if err != nil {
			return time.Time{}, false, err
		}
		if d == nil || truthy(get(d, "isSidechain")) {
			continue
		}
		switch typ := get(d, "type"); {
		case isText(typ, "assistant"):
			last = d
		case isText(typ, "user"):
			p, err := IsPrompt(d)
			if err != nil {
				return time.Time{}, false, err
			}
			if p {
				last = d
			}
		}
	}
	if last == nil || !isText(get(last, "type"), "assistant") || !isText(get(last, "error"), "authentication_failed") {
		return time.Time{}, false, nil
	}
	stamp, _ := get(last, "timestamp").(string)
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		at = time.Time{} // an entry with no time it can give still failed
	}
	return at, true, nil
}

// entry is line's JSON object, nil for a line that is no JSON or holds no object, or the error for
// one nested past pyjson's limit.
func entry(line string) (pyjson.Object, error) {
	v, err := pyjson.Decode([]byte(line))
	if errors.Is(err, pyjson.ErrTooDeep) {
		return nil, fmt.Errorf("sessions: a log line nested past the limit, where panes.py raises: %w", err)
	}
	d, _ := v.(pyjson.Object)
	if err != nil || d == nil {
		return nil, nil
	}
	return d, nil
}

// firstLog is the lines of the first path glob gives for pattern, and false for no path or one that
// cannot be read.
func (s Sessions) firstLog(pattern string) ([]string, bool) {
	paths := s.glob(pattern)
	if len(paths) == 0 {
		return nil, false
	}
	data, err := s.Store.ReadFile(paths[0])
	if err != nil {
		return nil, false
	}
	return textLines(data), true
}

// Turn is TurnSince's answer.
type Turn int

const (
	// TurnUnknown is panes.py's None: no session on record, or no readable log of it.
	TurnUnknown Turn = iota
	// NoTurn is panes.py's False: the log holds no turn start late enough.
	NoTurn
	// Turned is panes.py's True: a turn started late enough, or since cannot be read.
	Turned
)

// sinceLength is how much of since panes.py reads as a time.
const sinceLength = 19

// TurnSince is panes.py's turn_since for session sid. Turned when its log (Projects/*/<sid>.jsonl,
// both taken literally) has a turn start, a user entry that is no sidechain, whose content is a
// string or holds a text block, and that IsPrompt counts, stamped later than slack seconds before
// since. A since of "-" counts any turn start, and a since that cannot be read as
// YYYY-MM-DDTHH:MM:SS is Turned whatever the log holds. TurnUnknown for a sid of "", or no
// readable log. Its error is pyjson.ErrTooDeep's, as LoginExpired's.
func (s Sessions) TurnSince(sid, since string, slack int) (Turn, error) {
	cut := ""
	if since != noSession {
		c, ok := cutTime(since, slack)
		if !ok {
			return Turned, nil
		}
		cut = c
	}
	if sid == "" {
		return TurnUnknown, nil
	}
	lines, ok := s.firstLog(pyJoin(globEscape(s.Projects), "*", globEscape(sid)+liveSuffix))
	if !ok {
		return TurnUnknown, nil
	}
	for _, l := range lines {
		if !strings.Contains(l, `"timestamp"`) {
			continue
		}
		d, err := entry(l)
		if err != nil {
			return TurnUnknown, err
		}
		if !typed(d) || !isText(get(d, "type"), "user") || truthy(get(d, "isSidechain")) {
			continue
		}
		// typed holds only for a message that is an object, so IsPrompt has no error here.
		if p, _ := IsPrompt(d); !p {
			continue
		}
		ts := ""
		if t := get(d, "timestamp"); truthy(t) {
			ts = pyStr(t)
		}
		if firstChars(ts, sinceLength) > cut {
			return Turned, nil
		}
	}
	return NoTurn, nil
}

// typed reports whether d's message is an object whose content is a string or a list holding a text
// block: a prompt typed or pasted in, not a tool result.
func typed(d pyjson.Object) bool {
	m, _ := get(d, "message").(pyjson.Object)
	switch c := get(m, "content").(type) {
	case string:
		return true
	case []any:
		for _, x := range c {
			if o, ok := x.(pyjson.Object); ok && isText(get(o, "type"), "text") {
				return true
			}
		}
	}
	return false
}

// cutTime is turn_since's cut: since's first 19 characters read as time.strptime's
// %Y-%m-%dT%H:%M:%S reads them, as UTC, less slack seconds, written back in that form. False where
// strptime raises: a field out of its range, a day the month lacks, or text left over. Python's \d
// takes any Unicode digit, where this takes only ASCII ones, which every events.tsv time holds.
func cutTime(since string, slack int) (string, bool) {
	t, ok := readTime(firstChars(since, sinceLength))
	if !ok {
		return "", false
	}
	return time.Unix(t-int64(slack), 0).UTC().Format(cutLayout), true
}

// cutLayout is strftime's %Y-%m-%dT%H:%M:%S as Go writes a time.
const cutLayout = "2006-01-02T15:04:05"

// timeField is one field of strptime's form: its range, the byte that ends it ("" for the end of
// the text), and whether a space may stand for its leading zero (%d's " [1-9]").
type timeField struct {
	lo, hi   int
	ends     string
	spaceOne bool
}

// timeFields are %m, %d, %H, %M and %S after %Y-, in order, as _strptime's regexes take them: one
// or two digits, with %m and %d from 1, and %S to 61. 'T' is read with IGNORECASE, so 't' ends %d.
var timeFields = []timeField{
	{lo: 1, hi: 12, ends: "-"},
	{lo: 1, hi: 31, ends: "Tt", spaceOne: true},
	{lo: 0, hi: 23, ends: ":"},
	{lo: 0, hi: 59, ends: ":"},
	{lo: 0, hi: 61, ends: ""},
}

// yearDigits is %Y's width: exactly four digits.
const yearDigits = 4

// secondsPer is the seconds in a minute and the minutes in an hour.
const secondsPer = 60

// readTime is text as epoch seconds, read as time.strptime(text, "%Y-%m-%dT%H:%M:%S") and
// calendar.timegm read it, or false where they raise.
func readTime(text string) (int64, bool) {
	if len(text) <= yearDigits || text[yearDigits] != '-' {
		return 0, false
	}
	year, ok := digitsValue(text[:yearDigits])
	if !ok || year < 1 {
		return 0, false
	}
	rest, v := text[yearDigits+1:], make([]int, len(timeFields))
	for i, f := range timeFields {
		end := len(rest)
		if f.ends != "" {
			if end = strings.IndexAny(rest, f.ends); end < 0 {
				return 0, false
			}
		}
		if v[i], ok = fieldValue(rest[:end], f); !ok {
			return 0, false
		}
		if end < len(rest) {
			end++
		}
		rest = rest[end:]
	}
	month, day := v[0], v[1]
	if day > monthDays(year, month) {
		return 0, false
	}
	secs := 0
	for _, x := range v[2:] { // the hour, minute and second
		secs = secs*secondsPer + x
	}
	// time.Date carries a second of 60 or 61 into the next minute, as calendar.timegm adds it.
	return time.Date(year, time.Month(month), day, 0, 0, secs, 0, time.UTC).Unix(), true
}

// fieldValue is the value of a field's text, one or two ASCII digits in f's range (two digits for
// a value of ten or more, and no lone 0 where the range starts at 1), or a space and a digit where f
// takes that.
func fieldValue(text string, f timeField) (int, bool) {
	if f.spaceOne && len(text) == 2 && text[0] == ' ' {
		text = text[1:]
	}
	n, ok := digitsValue(text)
	if !ok || len(text) > 2 || n < f.lo || n > f.hi {
		return 0, false
	}
	return n, true
}

// digitsValue is text's value when it is one or more ASCII digits.
func digitsValue(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(text)
	return n, err == nil
}

// monthDays is how many days month has in year, in the proleptic Gregorian calendar Python's
// datetime uses.
func monthDays(year, month int) int {
	switch month {
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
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

// pyStr is Python's str(v) for a decoded JSON value.
func pyStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return merge.Str(mergeValue(v))
}

// mergeValue is v as merge's writers take it: an int as a merge.Int and an object as a
// *merge.Object, its keys in order.
func mergeValue(v any) any {
	switch v := v.(type) {
	case int64:
		return merge.Int(strconv.FormatInt(v, 10))
	case pyjson.BigInt:
		return merge.Int(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = mergeValue(x)
		}
		return out
	case pyjson.Object:
		o := &merge.Object{}
		for _, m := range v {
			o.Set(m.Key, mergeValue(m.Value))
		}
		return o
	}
	return v
}

// globMagic holds the characters that make a path level a pattern for Python's glob.
const globMagic = "*?["

// globEscape is Python's glob.escape on POSIX: each of *, ? and [ in its own [ ] class, and every
// other byte kept, one that is not UTF-8 too, as Python keeps it through surrogateescape.
func globEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(globMagic, s[i]) >= 0 {
			b.WriteString("[" + s[i:i+1] + "]")
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// pyJoin is Python's os.path.join on POSIX: a part that starts with / starts the path again.
func pyJoin(first string, parts ...string) string {
	path := first
	for _, p := range parts {
		switch {
		case strings.HasPrefix(p, "/"):
			path = p
		case path == "" || strings.HasSuffix(path, "/"):
			path += p
		default:
			path += "/" + p
		}
	}
	return path
}

// glob is Python's glob.glob(pattern) on POSIX, for a pattern that does not end in /, through Store.
// The levels before the first that holds *, ? or [ are taken as they are. Each later level that
// holds one is matched as fnmatch matches a name, over the folder's names, where a level that does
// not start with a dot matches no dot name. Each other later level is a name that must exist, as
// os.path.lexists says. Where Python gives the names in the folder's own order, this gives each
// folder's in sorted order. A literal level is looked up as the file system does, so a file system
// that ignores case (macOS's, by default) finds it in another case, as Python does.
func (s Sessions) glob(pattern string) []string {
	levels := strings.Split(pattern, "/")
	first, at := -1, 0
	for i, l := range levels {
		if strings.ContainsAny(l, globMagic) {
			first = i
			break
		}
		at += len(l) + 1
	}
	if first < 0 {
		if _, err := s.Store.Lstat(pattern); err != nil {
			return nil
		}
		return []string{pattern}
	}
	paths := []string{pyHead(pattern[:at])}
	for _, level := range levels[first:] {
		if level == "" {
			continue // os.path.split takes a run of slashes as one
		}
		var next []string
		for _, base := range paths {
			next = append(next, s.globLevel(base, level)...)
		}
		paths = next
	}
	return paths
}

// pyHead is the folder os.path.split gives for text ending in a slash: its trailing slashes dropped,
// unless it is nothing but slashes.
func pyHead(text string) string {
	if trimmed := strings.TrimRight(text, "/"); trimmed != "" {
		return trimmed
	}
	return text
}

// globLevel is the paths in base that level matches, as glob's _glob1 or _glob0 gives them.
func (s Sessions) globLevel(base, level string) []string {
	if !strings.ContainsAny(level, globMagic) {
		path := pyJoin(base, level)
		if _, err := s.Store.Lstat(path); err != nil {
			return nil
		}
		return []string{path}
	}
	every := "*"
	if strings.HasPrefix(level, ".") {
		every = ".*"
	}
	names, err := s.Store.Glob(base, every)
	if err != nil {
		return nil
	}
	pat := compileMatch(level)
	var out []string
	for _, p := range names {
		if pat.match(p[strings.LastIndexByte(p, '/')+1:]) {
			out = append(out, p)
		}
	}
	return out
}

// matchPattern is a name pattern as Python's fnmatch reads it: a token for each *, ?, [ ] class and
// other character.
type matchPattern []matchToken

// matchToken is one token of a matchPattern: a star, any one character, a class, or a literal.
type matchToken struct {
	star, any bool
	class     *charClass
	lit       rune
}

// charClass is a [ ] class: its characters and ranges, negated after a leading !.
type charClass struct {
	negated bool
	chars   []rune
	ranges  [][2]rune
}

// compileMatch reads pat as fnmatch._translate does in Python 3.14: a [ with no ] after it is a
// literal, a ] right after [ or [! is a member, and a backslash is a literal.
func compileMatch(pat string) matchPattern {
	p := pyRunes(pat)
	var out matchPattern
	for i, n := 0, len(p); i < n; {
		c := p[i]
		i++
		switch c {
		case '*':
			if len(out) == 0 || !out[len(out)-1].star {
				out = append(out, matchToken{star: true})
			}
		case '?':
			out = append(out, matchToken{any: true})
		case '[':
			j := i
			if j < n && p[j] == '!' {
				j++
			}
			if j < n && p[j] == ']' {
				j++
			}
			for j < n && p[j] != ']' {
				j++
			}
			if j >= n {
				out = append(out, matchToken{lit: '['})
				continue
			}
			out = append(out, matchToken{class: classOf(p, i, j)})
			i = j + 1
		default:
			out = append(out, matchToken{lit: c})
		}
	}
	return out
}

// classOf is the class p[i:j] spells, read as _translate reads it in Python 3.14. The text is cut
// into chunks at each - that makes a range: not a - first (after any !), and not one right after a
// range's end, and a - left last is a member. Then each range whose end is below its start goes
// with both its ends, and readClass reads what is left. Python 3.9 raises on such a range instead.
func classOf(p []rune, i, j int) *charClass {
	chunks := [][]rune{p[i:j]}
	if containsRune(p[i:j], '-') {
		chunks = nil
		k := i + 1
		if p[i] == '!' {
			k = i + 2
		}
		for {
			if k = indexRune(p, '-', k, j); k < 0 {
				break
			}
			chunks = append(chunks, p[i:k])
			i, k = k+1, k+3
		}
		if chunk := p[i:j]; len(chunk) > 0 {
			chunks = append(chunks, chunk)
		} else {
			last := len(chunks) - 1
			chunks[last] = append(slices.Clone(chunks[last]), '-')
		}
		for k := len(chunks) - 1; k > 0; k-- {
			prev, cur := chunks[k-1], chunks[k]
			if len(prev) > 0 && len(cur) > 0 && prev[len(prev)-1] > cur[0] {
				chunks[k-1] = append(slices.Clone(prev[:len(prev)-1]), cur[1:]...)
				chunks = slices.Delete(chunks, k, k+1)
			}
		}
	}
	var text []classAtom
	for k, chunk := range chunks {
		if k > 0 {
			text = append(text, classAtom{r: '-', op: true})
		}
		for _, r := range chunk {
			text = append(text, classAtom{r: r})
		}
	}
	return readClass(text)
}

// classAtom is one character of the class text _translate writes: a character, or (op) a - that
// makes a range.
type classAtom struct {
	r  rune
	op bool
}

// readClass is text read as Python's re reads [text] once _translate has written it. A leading !
// negates the rest, so an empty text matches nothing and a lone ! any character. A - between two
// characters makes a range, and a - anywhere else is a member.
func readClass(text []classAtom) *charClass {
	cl := &charClass{}
	if len(text) > 0 && text[0] == (classAtom{r: '!'}) {
		cl.negated, text = true, text[1:]
	}
	for x := 0; x < len(text); x++ {
		if x+2 < len(text) && text[x+1].op {
			cl.ranges = append(cl.ranges, [2]rune{text[x].r, text[x+2].r})
			x += 2
			continue
		}
		cl.chars = append(cl.chars, text[x].r)
	}
	return cl
}

// has reports whether the class matches r.
func (cl *charClass) has(r rune) bool {
	in := containsRune(cl.chars, r)
	for _, rg := range cl.ranges {
		in = in || rg[0] <= r && r <= rg[1]
	}
	return in != cl.negated
}

// match reports whether the pattern matches all of name, as fnmatch.fnmatchcase does.
func (pat matchPattern) match(name string) bool {
	s := pyRunes(name)
	pi, si, starP, starS := 0, 0, -1, 0
	for si < len(s) {
		if pi < len(pat) && pat[pi].star {
			starP, starS = pi, si
			pi++
			continue
		}
		if pi < len(pat) && pat[pi].one(s[si]) {
			pi, si = pi+1, si+1
			continue
		}
		if starP < 0 {
			return false
		}
		starS++
		pi, si = starP+1, starS
	}
	for pi < len(pat) && pat[pi].star {
		pi++
	}
	return pi == len(pat)
}

// one reports whether a token that is no star matches the character r.
func (t matchToken) one(r rune) bool {
	switch {
	case t.any:
		return true
	case t.class != nil:
		return t.class.has(r)
	}
	return t.lit == r
}

// surrogateEscape is where Python's surrogateescape puts a byte that is not UTF-8: U+DC00 plus it.
const surrogateEscape = 0xDC00

// pyRunes is s's characters as Python reads a file name or an argument: UTF-8, with each byte that
// is not UTF-8 as U+DC00 plus the byte.
func pyRunes(s string) []rune {
	var out []rune
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && w == 1 {
			r = surrogateEscape + rune(s[i])
		}
		out = append(out, r)
		i += w
	}
	return out
}

// containsRune reports whether rs holds r.
func containsRune(rs []rune, r rune) bool {
	for _, x := range rs {
		if x == r {
			return true
		}
	}
	return false
}

// indexRune is the first index of r in p[from:to], or -1, as Python's str.find(r, from, to) gives.
func indexRune(p []rune, r rune, from, to int) int {
	for k := from; k < to && k < len(p); k++ {
		if p[k] == r {
			return k
		}
	}
	return -1
}
