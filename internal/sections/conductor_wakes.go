package sections

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// A conductor wake is one turn of a conductor's session that something outside it started while the
// session sat idle: a background task's end (Claude Code's <task-notification>), a note's prompt, or
// any other prompt. Each wake re-reads the whole session from the prompt cache, so its cost is its
// cache-read tokens. This file reads wakes from a conductor's session log; conductor_wakes_report.go
// finds the logs and prints the wakes as the flow section.

// Wake is one wake of a conductor's session.
type Wake struct {
	Agent   string    // the conductor's agent name, as agents.tsv holds it
	Ordinal int       // 1 for the session's first wake, the brief
	At      time.Time // the entry that woke it
	End     time.Time // the turn's last entry
	Reason  string    // why it woke: wakeStart, wakeNote, wakePrompt, wakeTask or <command>:<line kind>
	Tokens  float64   // the turn's cache-read input tokens, each message id once
	Acted   bool      // the turn ran an action (actionRE) or wrote the report
	ActAt   time.Time // the entry with the turn's first action
	Held    float64   // the seconds a watch held the line that woke it (a wake-held line), 0 for none
}

// Seconds is how long the turn took.
func (w Wake) Seconds() float64 { return w.End.Sub(w.At).Seconds() }

// ToAction is the seconds from the event that woke it to the turn's first action, and false for a
// wake that took no action. The event came Held seconds before the wake when a watch held its line.
func (w Wake) ToAction() (float64, bool) {
	if !w.Acted {
		return 0, false
	}
	return w.ActAt.Sub(w.At).Seconds() + w.Held, true
}

// The reasons that name no background command.
const (
	wakeStart  = "start"  // the session's first prompt, its brief
	wakeNote   = "note"   // the prompt note_wake sends when the lead leaves a note
	wakePrompt = "prompt" // any other prompt: a resume, a tell, the user
	wakeTask   = "task"   // the end of a background task that is no swarm.sh wait, watch or wait-pr
	unreadKind = "unread" // a swarm.sh task's end whose output the turn never read
	otherKind  = "other"  // a line no kind matches
)

// interruptText starts the record Claude Code writes when a turn is cut short.
const interruptText = "[Request interrupted"

// noteWakeText starts the prompt bin/lib/agents.sh's note_wake sends a conductor.
const noteWakeText = "From swarm: the lead left you a note"

// The swarm.sh commands whose end names the wake's reason; wait-pr before wait, as the regexp takes
// the first alternative that matches.
const (
	cmdWatch  = "watch"
	cmdWaitPR = "wait-pr"
	cmdWait   = "wait"
)

var (
	notificationRE = regexp.MustCompile(`(?s)<task-notification>.*?</task-notification>`)
	taskIDRE       = regexp.MustCompile(`<task-id>([\w-]+)</task-id>`)
	commandRE      = regexp.MustCompile(`swarm\.sh["']?\s+(watch|wait-pr|wait)\b`)
	// actionRE is a Bash command that acts: starts or closes an agent, tells one, hands a PR over,
	// answers a dialog, merges, edits or holds a story on the board, or stops a process by its PID. A tell behind a wait
	// (`wait --idle <slug> && tell <slug> nudge`) counts at once: the turn decided and sent it, and the
	// wait only holds its delivery until the builder is idle. Like commandRE, it takes swarm.sh's path
	// quoted too, and a command's whole word: review-yield is no review.
	actionRE = regexp.MustCompile(`swarm\.sh["']?\s+(story|tell|review-agent|review|close|agent|step-up|board-pr|dialog|merge|reset|drop|finish|hold)(\s|$|[;&|)"'])|herdr\s+pane\s+send-keys|(^|[;&|(\n])\s*kill\s+[0-9]`)
	// reportWriteRE is a Bash redirect (> or >>, tee too) into a file whose name ends reportSuffix, its path
	// quoted (spaces and all) or bare.
	reportWriteRE = regexp.MustCompile(`(>>?|\btee\b(\s+-[A-Za-z-]+)*)\s*('[^']*|"[^"]*|\S*)\.report\.md\b`)
	// heredocRE is a heredoc's start, and its delimiter: quoted, any text up to its closing quote, or
	// bare, a word (END-NOTE as well as EOF).
	heredocRE = regexp.MustCompile(`<<-?\s*(?:'([^'\n]+)'|"([^"\n]+)"|([^\s;&|<>()'"]+))`)
	// commentRE is a shell comment: a # that starts a word, to the end of its line.
	commentRE = regexp.MustCompile(`(?m)(^|[ \t;&|(])#[^\n]*`)
	// redirectTargetRE ends the text before a redirect's or a tee's target.
	redirectTargetRE = regexp.MustCompile(`(>>?|\btee(\s+-[A-Za-z-]+)*)\s*$`)
	// substRE is a command substitution's body in a double-quoted string: from $( to its ) or to the
	// string's end (a quote inside it ends the string as quotedRE reads it), or between backticks.
	substRE = regexp.MustCompile("\\$\\([^()]*|`[^`]*`?")
	// quotedRE is a single-quoted shell string, or a double-quoted one with its backslash escapes.
	quotedRE = regexp.MustCompile(`'[^']*'|"(?:[^"\\]|\\.)*"`)
	// lineNumberRE is the line number the Read tool puts before each line of a file it shows, with an
	// arrow or a tab after it.
	lineNumberRE = regexp.MustCompile(`^\s*[0-9]+(\t|→)`)
	firstWordRE  = regexp.MustCompile(`^[a-z][a-z-]*`)
)

// syntheticModel is the model of the record Claude Code writes in place of a turn that stopped on an API
// error, a login expired among them; the turn ends there, and the resume after it is a wake of its own.
const syntheticModel = "<synthetic>"

// reportSuffix ends the report file a conductor writes last (bin/lib/build.sh's conductor_report).
const reportSuffix = ".report.md"

// watchKinds are the lines swarm.sh watch returns on (cmd/swarm/watch.go), by a text each holds, in the order
// they are tried.
var watchKinds = []struct{ text, kind string }{
	{"CONFLICTS with its base", "conflict"},
	{"stepped up: ", "stepped-up"},
	{"step-up failed: ", "step-up-failed"},
	{"epic-done: ", "epic-done"},
	{"base-green: ", "base-green"},
	{"agent(s) waiting: ", "agents-waiting"},
	{"queued: ", "queued"},
	{" checks finished on ", "checks-finished"},
	{" has had no checks for ", "no-checks"},
}

// watchOpened ends watch's line for a story PR that opened.
const watchOpened = " opened"

// quietKinds are the watch line kinds that ask the conductor for no action at once: a PR that has had
// no checks yet, and a line no kind matches. Every other watch line wants one (a review agent for an
// opened PR, a queued head or a finished check, a conflict's fix, a step-up's follow-up, a base
// that takes merges again).
var quietKinds = map[string]bool{"no-checks": true, otherKind: true}

// LineReason is the reason a conductor woke on the output of the swarm.sh command cmd: cmd and a
// line's kind. For a watch it is its most pressing line's, one whose kind is not in quietKinds before
// any other, else the first with a kind. A wait or wait-pr ends on its verdict (wait-pr's green: or red:
// after its head and pending lines, with its checks indented under it), so it is its last unindented
// line's with a kind; a line after it with none, such as a chained command's output, is skipped. It is
// otherKind when no line has one, and unreadKind for empty output.
func LineReason(cmd, output string) string {
	first := ""
	for _, l := range strings.Split(output, "\n") {
		l = lineNumberRE.ReplaceAllString(l, "")
		k := lineKind(cmd, strings.TrimSpace(l))
		if k == "" {
			continue
		}
		if cmd != cmdWatch {
			if l == strings.TrimLeft(l, " \t") { // an indented line is a detail under the verdict
				first = k
			}
			continue
		}
		if !quietKinds[k] {
			return cmd + ":" + k
		}
		if first == "" {
			first = k
		}
	}
	if first == "" {
		if strings.TrimSpace(output) == "" {
			return cmd + ":" + unreadKind
		}
		first = otherKind
	}
	return cmd + ":" + first
}

// verdictWords are, per command, the first words of the lines a wait or wait-pr ends on: wait's
// states (bin/lib/agents.sh's wait_agent, wait_conductor and settle, herdr's words, wait --past's
// pushed, and the ladder's step-up lines), and wait-pr's green: and red: (internal/waitpr's
// Loop), with the step-up lines a red head can bring after red:. A line with any other first word is
// no verdict: wait-pr's head, pending: and retrying lines, the longest-running: line after a step-up,
// and the output of a command chained after the wait (a tell's, a git sha, a URL).
var verdictWords = map[string]map[string]bool{
	cmdWait: setOf("idle", "waiting", "gone", "busy", "unknown", "blocked", "done", "working", "pushed",
		"stalled", "stuck", "auth", "usage-limit", "stepped", "step-up", "stepping"),
	cmdWaitPR: setOf("green", "red", "stepped", "step-up"),
}

func setOf(words ...string) map[string]bool {
	m := map[string]bool{}
	for _, w := range words {
		m[w] = true
	}
	return m
}

// lineKind is one output line's kind, or "" for a line with none. A watch line is one of watchKinds or
// opened, else otherKind; a wait or wait-pr line's kind is its first word when that is one of the
// command's verdictWords, and "" otherwise, so the line is skipped.
func lineKind(cmd, l string) string {
	if l == "" {
		return ""
	}
	if cmd != cmdWatch {
		if w := firstWordRE.FindString(l); verdictWords[cmd][w] {
			return w
		}
		return ""
	}
	for _, k := range watchKinds {
		if strings.Contains(l, k.text) {
			return k.kind
		}
	}
	if strings.HasSuffix(l, watchOpened) {
		return "opened"
	}
	return otherKind
}

// logEntry is the part of a session log line wakes read.
type logEntry struct {
	Type          string          `json:"type"`
	Timestamp     string          `json:"timestamp"`
	IsSidechain   bool            `json:"isSidechain"`
	IsCompact     bool            `json:"isCompactSummary"`
	Parent        string          `json:"parent_tool_use_id"`
	Message       *logMessage     `json:"message"`
	ToolUseResult json.RawMessage `json:"toolUseResult"`
	Attachment    *struct {
		Prompt json.RawMessage `json:"prompt"`
	} `json:"attachment"`
}

type logMessage struct {
	ID         string `json:"id"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Usage      *struct {
		CacheRead float64 `json:"cache_read_input_tokens"`
	} `json:"usage"`
	Content json.RawMessage `json:"content"`
}

type logItem struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

type toolInput struct {
	Command         string `json:"command"`
	RunInBackground bool   `json:"run_in_background"`
	FilePath        string `json:"file_path"`
}

// items is content's list of items, or nil when it is a string or no list.
func items(content json.RawMessage) []logItem {
	var list []logItem
	if json.Unmarshal(content, &list) != nil {
		return nil
	}
	return list
}

// text is content's text: the string itself, or its items' text joined by lines.
func text(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var parts []string
	for _, it := range items(content) {
		if it.Text != "" {
			parts = append(parts, it.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// wakeParser reads one session's log line by line.
type wakeParser struct {
	agent    string
	wakes    []Wake
	cur      *Wake
	seen     map[string]bool   // the message ids counted
	bash     map[string]string // a Bash call's tool_use id -> its command
	tasks    map[string]string // a background task's id -> its command
	inputs   map[string]string // a tool_use id -> its input, as logged
	waitTask string            // the task whose output the current wake's reason waits for
	waitCmd  string
	answered bool   // an assistant entry has come in the current wake
	closedBy string // the message id that ended the last turn, whose later records still belong to it
}

// ParseWakes is the wakes of agent's session, from its log's lines. A line that is no JSON object of
// the shape above, a Task subagent's (isSidechain, or inline with a parent_tool_use_id) or a
// compaction's summary (isCompactSummary) is skipped. An interrupt ("[Request interrupted") ends the
// turn it cut short, and starts none. A prompt no assistant entry answered is no wake: it re-read nothing. A scheduled prompt,
// logged with isMeta, is a wake once something answers it.
func ParseWakes(agent string, lines []string) []Wake {
	p := &wakeParser{agent: agent, seen: map[string]bool{}, bash: map[string]string{}, tasks: map[string]string{},
		inputs: map[string]string{}}
	for _, l := range lines {
		var e logEntry
		if json.Unmarshal([]byte(l), &e) != nil || e.IsSidechain || e.Parent != "" || e.IsCompact {
			continue // a subagent's (in its own records or inline), or a compaction's summary, which no one sent
		}
		at, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
		if e.Type == "assistant" && e.Message != nil {
			p.assistant(e.Message, at)
			continue
		}
		p.other(e, at)
	}
	p.close()
	return p.wakes
}

// assistant counts an assistant entry into the current turn: its tokens, its tool calls, and the
// turn's end on end_turn.
func (p *wakeParser) assistant(m *logMessage, at time.Time) {
	for _, it := range items(m.Content) {
		if it.Type != "tool_use" {
			continue
		}
		p.inputs[it.ID] = string(it.Input)
		var in toolInput
		_ = json.Unmarshal(it.Input, &in)
		if it.Name == "Bash" { // run_in_background or not: a long call can be moved to the background
			p.bash[it.ID] = in.Command
		}
		if p.cur != nil && !p.cur.Acted && acts(it.Name, in) {
			p.cur.Acted, p.cur.ActAt = true, at
		}
	}
	if p.cur == nil {
		// Claude Code logs a message's blocks as records of their own, each with its stop_reason, so the
		// message that ended a turn can have records after the first.
		if m.ID != "" && m.ID == p.closedBy && len(p.wakes) > 0 && !at.IsZero() {
			p.wakes[len(p.wakes)-1].End = at
		}
		return
	}
	p.answered = true
	if m.Usage != nil && m.ID != "" && !p.seen[m.ID] {
		p.seen[m.ID] = true
		p.cur.Tokens += m.Usage.CacheRead
	}
	p.touch(at)
	if m.StopReason == "end_turn" || m.StopReason == "stop_sequence" || m.Model == syntheticModel {
		p.close()
		p.closedBy = m.ID
	}
}

// acts reports whether a tool call is an action: a Bash command actionRE matches, or a write of the
// report, by the Write or Edit tool or by a Bash redirect into it.
func acts(name string, in toolInput) bool {
	switch name {
	case "Bash":
		body := noHeredocs(in.Command)
		return actionRE.MatchString(noComments(unquoted(body))) || reportWriteRE.MatchString(noComments(redirectsOnly(body)))
	case "Write", "Edit":
		return strings.HasSuffix(in.FilePath, reportSuffix)
	}
	return false
}

// unquoted is a Bash command without its quoted strings, single or double, but swarm.sh's own quoted
// path and the command substitutions, $( or a backtick, in a double-quoted string
// (out="$(swarm.sh story s1)"), so a nudge whose text names swarm.sh story, even with a $slug or a
// $(date) in it, is no action.
func unquoted(cmd string) string {
	return quotedRE.ReplaceAllStringFunc(cmd, func(q string) string {
		if strings.HasSuffix(q[:len(q)-1], "swarm.sh") {
			return q // swarm.sh's own path, quoted
		}
		if q[0] == '"' {
			if subs := substRE.FindAllString(q, -1); subs != nil {
				return " " + strings.Join(subs, " ; ") + " " // the commands it runs, without its text
			}
		}
		return "''"
	})
}

// redirectsOnly is a Bash command without its quoted strings but those a redirect or a tee writes to,
// so `> '<dir>/x.report.md'` is still a report write and `echo 'cat > x.report.md'` is none.
func redirectsOnly(cmd string) string {
	var b strings.Builder
	last := 0
	for _, m := range quotedRE.FindAllStringIndex(cmd, -1) {
		b.WriteString(cmd[last:m[0]])
		if redirectTargetRE.MatchString(cmd[:m[0]]) {
			b.WriteString(cmd[m[0]:m[1]])
		} else {
			b.WriteString("''")
		}
		last = m[1]
	}
	b.WriteString(cmd[last:])
	return b.String()
}

// noComments is a Bash command without its comments, which run nothing.
func noComments(cmd string) string { return commentRE.ReplaceAllString(cmd, "$1") }

// noHeredocs is a Bash command without each heredoc's body, the text it only writes.
func noHeredocs(cmd string) string {
	var keep []string
	delim := ""
	for _, l := range strings.Split(cmd, "\n") {
		if delim != "" {
			if strings.TrimSpace(l) == delim {
				delim = ""
			}
			continue
		}
		// A here-string (<<<) is no heredoc: blank it out, so its << is not read as one.
		if m := heredocRE.FindStringSubmatch(strings.ReplaceAll(l, "<<<", "   ")); m != nil {
			delim = m[1] + m[2] + m[3]
		}
		keep = append(keep, l)
	}
	return strings.Join(keep, "\n")
}

// other reads a user or attachment entry: a tool result, a prompt mid-turn, or a wake.
func (p *wakeParser) other(e logEntry, at time.Time) {
	var content json.RawMessage
	if e.Message != nil {
		content = e.Message.Content
	}
	results := false
	for _, it := range items(content) {
		if it.Type != "tool_result" {
			continue
		}
		results = true
		p.result(it, e.ToolUseResult)
	}
	if results {
		p.touch(at)
		return
	}
	body := text(content)
	if e.Attachment != nil {
		body += "\n" + text(e.Attachment.Prompt)
	}
	if strings.TrimSpace(body) == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(body), interruptText) {
		p.touch(at) // the turn ran until it was cut short
		p.close()
		return
	}
	if p.cur != nil && (p.answered || p.cur.Reason != wakePrompt) {
		p.touch(at) // a prompt that came while the turn ran is part of it
		return
	}
	if p.cur != nil { // a bare prompt nothing answered yet: this one is what the turn answers
		p.cur.At, p.cur.End = at, at
		p.classify(body)
		return
	}
	p.wake(body, at)
}

// result reads a tool result: a background task's launch, or the read of the output the current
// wake's reason waits for. A read with no line of a kind (an empty one, or only wait-pr's head and
// pending: lines) leaves the wait open, so a later read of the rest of the output still names it.
func (p *wakeParser) result(it logItem, raw json.RawMessage) {
	var r struct {
		BackgroundTaskID string `json:"backgroundTaskId"`
	}
	if json.Unmarshal(raw, &r) == nil && r.BackgroundTaskID != "" {
		p.tasks[r.BackgroundTaskID] = p.bash[it.ToolUseID]
	}
	if p.cur == nil || p.waitTask == "" || !strings.Contains(p.inputs[it.ToolUseID], p.waitTask) {
		return
	}
	reason := LineReason(p.waitCmd, text(it.Content))
	switch strings.TrimPrefix(reason, p.waitCmd+":") {
	case unreadKind:
		return
	case otherKind:
		p.cur.Reason = reason
		return
	}
	p.cur.Reason, p.waitTask = reason, ""
}

// wake starts a wake at the prompt body.
func (p *wakeParser) wake(body string, at time.Time) {
	p.cur, p.answered = &Wake{Agent: p.agent, Ordinal: len(p.wakes) + 1, At: at, End: at}, false
	p.classify(body)
}

// classify sets the current wake's reason from its prompt body.
func (p *wakeParser) classify(body string) {
	p.cur.Reason = wakePrompt
	switch {
	case len(p.wakes) == 0:
		p.cur.Reason = wakeStart
	case strings.HasPrefix(strings.TrimSpace(body), noteWakeText):
		p.cur.Reason = wakeNote
	}
	for _, n := range notificationRE.FindAllString(body, -1) {
		id := taskIDRE.FindStringSubmatch(n)
		if !strings.Contains(n, "<status>") || id == nil {
			continue // a check-in on a running task carries no status
		}
		m := commandRE.FindStringSubmatch(p.tasks[id[1]])
		if m == nil {
			p.cur.Reason = wakeTask
			return
		}
		p.cur.Reason, p.waitTask, p.waitCmd = m[1]+":"+unreadKind, id[1], m[1]
		return
	}
}

// touch moves the current turn's end to at.
func (p *wakeParser) touch(at time.Time) {
	if p.cur != nil && !at.IsZero() {
		p.cur.End = at
	}
}

// close ends the current turn, keeping it only when something answered it.
func (p *wakeParser) close() {
	if p.cur != nil && p.answered {
		p.wakes = append(p.wakes, *p.cur)
	}
	p.cur, p.waitTask = nil, ""
}
