package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// pythonSeconds bounds one python3 run.
const pythonSeconds = 60

// compareDriver runs panes.py's session readers over compareInput (JSON on stdin) and prints what
// each gives, a line per call, in the form compareGo prints: json.dumps of the result, or "raises"
// and the exception's name. argv[1] is bin/lib and argv[2] the fixture's root, which each path
// prints without.
const compareDriver = `
import json, sys
sys.path.insert(0, sys.argv[1])
import fnmatch, panes
root = sys.argv[2]
c = json.load(sys.stdin)
def rel(p):
    return p[len(root) + 1:] if p.startswith(root + "/") else p
def show(f, *a):
    try:
        return json.dumps(f(*a))
    except Exception as e:
        return "raises " + type(e).__name__
print("whymax: %d" % panes.WHY_MAX)
print("automated: " + json.dumps(list(panes.AUTOMATED_PROMPTS)))
print("spaces: " + json.dumps([i for i in range(0x110000) if chr(i).isspace()]))
for q in c["ids"]:
    print("id %s %s: %s" % (rel(q["log"]), q["name"], show(panes.session_id, q["log"], q["name"])))
for q in c["states"]:
    for i, l in enumerate(c["listings"]):
        print("state %s %d: %s" % (q["name"], i, show(panes.session_state, q["log"], q["name"], l)))
for i, e in enumerate(c["prompts"]):
    print("prompt %d: %s" % (i, show(panes.is_prompt, json.loads(e))))
for q in c["logins"]:
    print("login %s %s: %s" % (q["name"], rel(q["projects"]), show(panes.login_expired, q["log"], q["name"], q["projects"])))
for q in c["turns"]:
    print("turn %s %s %s %d: %s" % (q["name"], rel(q["projects"]), q["since"], q["slack"],
        show(panes.turn_since, q["log"], q["name"], q["projects"], q["since"], str(q["slack"]))))
for q in c["matches"]:
    print("match %s %s: %s" % (json.dumps(q["pattern"]), json.dumps(q["name"]), json.dumps(fnmatch.fnmatchcase(q["name"], q["pattern"]))))
`

// lookup is one agents.tsv and a name in it.
type lookup struct {
	Log  string `json:"log"`
	Name string `json:"name"`
}

// logQuery is a lookup and the projects folder its session's log is found under.
type logQuery struct {
	Log      string `json:"log"`
	Name     string `json:"name"`
	Projects string `json:"projects"`
}

// turnQuery is a logQuery and turn_since's since and slack.
type turnQuery struct {
	Log      string `json:"log"`
	Name     string `json:"name"`
	Projects string `json:"projects"`
	Since    string `json:"since"`
	Slack    int    `json:"slack"`
}

// matchQuery is a name and an fnmatch pattern.
type matchQuery struct {
	Pattern string `json:"pattern"`
	Name    string `json:"name"`
}

// compareInput is what both sides read. A listing of nil is panes.py's None, which the Go reads as
// "".
type compareInput struct {
	IDs      []lookup     `json:"ids"`
	States   []lookup     `json:"states"`
	Listings []*string    `json:"listings"`
	Prompts  []string     `json:"prompts"`
	Logins   []logQuery   `json:"logins"`
	Turns    []turnQuery  `json:"turns"`
	Matches  []matchQuery `json:"matches"`
}

// agentLine is an agents.tsv line for name, of kind, with session sid, and no line end.
func agentLine(name, kind, sid string) string {
	return strings.Join([]string{"2026-01-01", "build", name, kind, "opus", "high", sid}, "\t")
}

// agentsTSV is the fixture's agents.tsv: a name with two lines (the last wins), codex lines, a
// session of "-" and of "", lines of 6 and 8 fields, a line ended by "\r\n" and one by a lone "\r",
// and a bad byte; then one claude line for each session the logs hold.
func agentsTSV() string {
	lines := []string{
		agentLine("a", "claude", "sid-old"),
		agentLine("b", "claude", "sid-busy"),
		agentLine("a", "claude", "sid-wait"),
		agentLine("cx", "codex", "-"),
		agentLine("cx2", "codex", "sid-busy"),
		agentLine("dash", "claude", "-"),
		agentLine("empty", "claude", ""),
		strings.Join([]string{"2026-01-01", "build", "six", "claude", "opus", "sid-busy"}, "\t"),
		agentLine("eight", "claude", "sid-busy") + "\textra",
		agentLine("crlf", "claude", "sid-idle") + "\r",
		agentLine("cr", "claude", "sid-gone") + "\r" + agentLine("bad", "claude", "sid-\xffx"),
	}
	for _, sid := range []string{
		"sid-odd", "sid-null", "sid-num", "sid-list", "sid-sixty", "sid-sixtyone", "sid-zero", "sid-sur",
		"sid-auth", "sid-resumed", "sid-side", "sid-meta", "sid-interrupt", "sid-command", "sid-spaced",
		"sid-raise", "sid-ok", "s[1]", "sid-hid", "sid-nolog", "sid-turns", "sid-turn-old", "sid-turn-auto",
		"sid-turn-side", "sid-turn-tool", "sid-turn-num",
	} {
		lines = append(lines, agentLine("n-"+sid, "claude", sid))
	}
	return strings.Join(lines, "\n") + "\n" + agentLine("last", "claude", "sid-busy") // no line end
}

// The two waitingFor texts at WhyMax and one past it, once on one line: é is one character.
var (
	sixty    = "é" + strings.Repeat("x", WhyMax-1)
	sixtyOne = sixty + "y"
)

// listing is the fixture's `claude agents --json`: an entry that is no object, a session listed
// twice (the first wins), each status, and waitingFor as a long text with Python's spaces in it, a
// number, a list, 0, exactly WhyMax characters, one past it, and a lone surrogate.
func listing(t *testing.T) string {
	t.Helper()
	long := "  Bash\tcommand:\n rm  -rf\x1c/tmp/x\u3000and\u00a0then\u2028a\u200bvery long tail that runs well past sixty characters in all"
	entries := []any{
		"not an object",
		map[string]any{"sessionId": "sid-wait", "status": "waiting", "waitingFor": long},
		map[string]any{"sessionId": "sid-wait", "status": "busy"},
		map[string]any{"sessionId": "sid-busy", "status": "busy"},
		map[string]any{"sessionId": "sid-idle", "status": "idle"},
		map[string]any{"sessionId": "sid-odd", "status": "compacting"},
		map[string]any{"sessionId": "sid-null", "status": nil},
		map[string]any{"sessionId": "sid-num", "status": "waiting", "waitingFor": 5},
		map[string]any{"sessionId": "sid-list", "status": "waiting", "waitingFor": []any{"x", 1.5, nil, true, map[string]any{"k": "v"}}},
		map[string]any{"sessionId": "sid-sixty", "status": "waiting", "waitingFor": sixty},
		map[string]any{"sessionId": "sid-sixtyone", "status": "waiting", "waitingFor": sixtyOne},
		map[string]any{"sessionId": "sid-zero", "status": "waiting", "waitingFor": 0},
		map[string]any{"sessionId": 7, "status": "busy"},
	}
	out, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	// A lone surrogate, which encoding/json cannot write: one character, in the cut too.
	sur := `,{"sessionId": "sid-sur", "status": "waiting", "waitingFor": "\ud800` + strings.Repeat("z", WhyMax) + `"}]`
	return strings.TrimSuffix(string(out), "]") + sur
}

// entryLine is a session log line of fields, as JSON, with a line end.
func entryLine(t *testing.T, fields map[string]any) string {
	t.Helper()
	out, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(out) + "\n"
}

// The since every turn case reads against, and the slack: a prompt at 09:59:40 is inside it.
const (
	turnSince = "2026-01-05T10:00:00Z"
	turnSlack = 30
)

// user is a user entry with content and timestamp ts, and extra fields.
func user(content any, ts string, extra map[string]any) map[string]any {
	m := map[string]any{"type": "user", "timestamp": ts, "message": map[string]any{"role": "user", "content": content}}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// authFailed is the assistant entry Claude Code logs on an expired login.
var authFailed = map[string]any{"type": "assistant", "timestamp": "2026-01-05T09:00:00Z", "error": "authentication_failed",
	"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": "Login expired · Please run /login"}}}}

// sessionLogs is each session's log in the fixture, by session id.
func sessionLogs(t *testing.T) map[string]string {
	t.Helper()
	l := func(entries ...map[string]any) string {
		var b strings.Builder
		for _, e := range entries {
			b.WriteString(entryLine(t, e))
		}
		return b.String()
	}
	prompt := user("go on", "2026-01-05T09:10:00Z", nil)
	return map[string]string{
		// the last turn is the failed login, under a later automated prompt, so it holds
		"sid-auth": "not json\n[1]\n" + l(prompt, authFailed,
			user("<task-notification>done</task-notification>", "2026-01-05T09:20:00Z", nil)),
		"sid-resumed": l(authFailed, user("resume", "2026-01-05T09:30:00Z", nil)),
		"sid-side":    l(authFailed, user("sub", "2026-01-05T09:30:00Z", map[string]any{"isSidechain": true})),
		"sid-meta":    l(authFailed, user("meta", "2026-01-05T09:30:00Z", map[string]any{"isMeta": true})),
		"sid-interrupt": l(authFailed, user([]any{map[string]any{"type": "text", "text": "[Request interrupted by user]"}},
			"2026-01-05T09:30:00Z", nil)),
		"sid-command": l(authFailed, user("<command-name>/login</command-name>", "2026-01-05T09:30:00Z", nil)),
		// a prompt logged with a space after its colons is not read, so the failure holds
		"sid-spaced": l(authFailed) + `{"type": "user", "message": {"content": "hi"}}` + "\n",
		"sid-raise":  l(authFailed) + `{"type":"user","message":"text"}` + "\n",
		"sid-ok":     l(prompt, map[string]any{"type": "assistant", "message": map[string]any{"content": "done"}}),
		// turns: one typed inside since less slack, then an automated prompt, a sidechain prompt and a
		// tool result, all later
		"sid-turns": l(user("early", "2026-01-05T09:00:00Z", nil),
			user("<task-notification>x</task-notification>", "2026-01-05T10:05:00Z", nil),
			user("side", "2026-01-05T10:05:00Z", map[string]any{"isSidechain": true}),
			user([]any{map[string]any{"type": "tool_result", "content": "ok"}}, "2026-01-05T10:05:00Z", nil),
			user("inside", "2026-01-05T09:59:40.000Z", nil)),
		"sid-turn-old":  l(user("before", "2026-01-05T09:59:20Z", nil)),
		"sid-turn-auto": l(user("<local-command-stdout>x</local-command-stdout>", "2026-01-05T10:05:00Z", nil)),
		"sid-turn-side": l(user("side", "2026-01-05T10:05:00Z", map[string]any{"isSidechain": true})),
		"sid-turn-tool": l(user([]any{map[string]any{"type": "tool_result", "content": "x"}, map[string]any{"type": "text", "text": "pasted"}},
			"2026-01-05T10:05:00Z", nil)),
		// a timestamp that is no string is read through str()
		"sid-turn-num": l(map[string]any{"type": "user", "timestamp": 99, "message": map[string]any{"content": "n"}}),
	}
}

// The projects folders: one named plainly, and one named with [ and *, beside decoys its name
// matches as a pattern, which only login_expired's unescaped glob reads.
const (
	plainProjects   = "plain"
	bracketProjects = "proj[x]*"
)

// compareFixture writes the fixture under a new root and returns the root and what both sides
// read.
func compareFixture(t *testing.T) (string, compareInput) {
	t.Helper()
	root := t.TempDir()
	logs := sessionLogs(t)
	files := map[string]string{"agents.tsv": agentsTSV()}
	for sid, text := range logs {
		files[plainProjects+"/p/"+sid+".jsonl"] = text
		files[bracketProjects+"/p/"+sid+".jsonl"] = text
	}
	decoy := entryLine(t, user("resume", "2026-01-05T11:00:00Z", nil))
	files["projx/p/sid-auth.jsonl"] = logs["sid-auth"] + decoy
	files["projxy/q/sid-ok.jsonl"] = logs["sid-auth"]
	files["projx/p/sid-turns.jsonl"] = ""
	// login_expired takes s[1] as a pattern, which matches s1.jsonl; turn_since reads s[1].jsonl
	files[plainProjects+"/p/s[1].jsonl"] = logs["sid-auth"]
	files[plainProjects+"/p/s1.jsonl"] = logs["sid-ok"]
	files[plainProjects+"/.hidden/sid-hid.jsonl"] = logs["sid-auth"]
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tsv := filepath.Join(root, "agents.tsv")
	var in compareInput
	for _, name := range []string{"a", "b", "cx", "cx2", "dash", "empty", "six", "eight", "crlf", "cr", "bad", "last", "none", "n-s[1]"} {
		in.IDs = append(in.IDs, lookup{tsv, name})
	}
	in.IDs = append(in.IDs, lookup{filepath.Join(root, "missing.tsv"), "a"}, lookup{root, "a"})
	for _, name := range []string{"a", "b", "cx", "crlf", "cr", "none", "n-sid-odd", "n-sid-null", "n-sid-num", "n-sid-list",
		"n-sid-sixty", "n-sid-sixtyone", "n-sid-zero", "n-sid-sur"} {
		in.States = append(in.States, lookup{tsv, name})
	}
	text, notJSON, notList, empty, bom := listing(t), "not json", "{}", "", "\ufeff[]"
	in.Listings = []*string{&text, &notJSON, &notList, &empty, nil, &bom}
	for _, e := range []map[string]any{
		user("<task-notification>x</task-notification>", "", nil), user("hello", "", nil),
		user("hi", "", map[string]any{"isMeta": true}), user("hi", "", map[string]any{"isMeta": 0}),
		user([]any{"x", map[string]any{"type": "image"}, map[string]any{"type": "text", "text": "<command-name>x"}}, "", nil),
		user([]any{map[string]any{"type": "text"}}, "", nil), user([]any{}, "", nil),
		user([]any{map[string]any{"type": "text", "text": []any{"<task-notification>"}}}, "", nil),
		user(5, "", nil), user(nil, "", nil), user(map[string]any{"a": 1}, "", nil),
		{"type": "user"}, {"message": ""}, {"message": "text"}, {"message": []any{1}}, {"message": map[string]any{}},
	} {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		in.Prompts = append(in.Prompts, string(raw))
	}
	names := []string{"cx", "none", "n-sid-hid", "n-sid-nolog", "n-s[1]"}
	for sid := range logs {
		names = append(names, "n-"+sid)
	}
	slices.Sort(names)
	for _, folder := range []string{plainProjects, bracketProjects} {
		projects := filepath.Join(root, folder)
		for _, name := range names {
			in.Logins = append(in.Logins, logQuery{tsv, name, projects})
			for _, since := range []string{turnSince, "-"} {
				in.Turns = append(in.Turns, turnQuery{tsv, name, projects, since, turnSlack})
			}
		}
	}
	// The since forms strptime reads or refuses, over a session that has a turn and over none.
	for _, since := range []string{
		"garbage", "", "2026-02-30T10:00:00", "2023-02-29T10:00:00", "2024-02-29T10:00:30", "0000-01-01T00:00:00",
		"2026-1-5T9:59:9", "2026-1-5T10:00:00Z", "2026-01-05t10:00:00", "2026-01-05T10:00:00.123+00:00",
		"2026-01-05T10:00:60", "2026-01-05T10:00:61", "2026-01-05T10:00:62", "2026-01-05T24:00:00", "2026-13-05T10:00:00",
		"2026-01- 5T10:00:00", "2026-01-00T10:00:00", "20260-01-05T10:00:00", "2026-01-05T10:00:00é",
		"2026-01-01T00:00:10", "0001-01-01T00:01:00",
	} {
		for _, name := range []string{"n-sid-turns", "none"} {
			in.Turns = append(in.Turns, turnQuery{tsv, name, filepath.Join(root, plainProjects), since, turnSlack})
		}
	}
	for _, m := range [][2]string{
		{"*", ".x"}, {"[!a]", "b"}, {"[!a]", "a"}, {"[]]", "]"}, {"[!]]", "a"}, {"[!]]", "]"}, {"[a-c]", "b"},
		{"[a-c]", "-"}, {"[a-]", "-"}, {"[-a]", "-"}, {"[a-c-e]", "-"}, {"[a-c-e]", "d"}, {"[a-c-e]", "e"},
		{"[", "["}, {"a[b", "a[b"}, {`\*`, `\x`}, {`\*`, "*"}, {"?", "é"}, {"[é-ü]", "ö"}, {"[^a]", "^"},
		{"[^a]", "b"}, {"[a&&b]", "&"}, {"*a*b", "xaxb"}, {"*a*b", "xaxbx"}, {"[[]", "["}, {"[!a-c]", "d"},
		{"[!a-c]", "b"}, {"[--0]", "."}, {"[a-a]", "a"}, {"[!--a]", "b"}, {"[!--a]", "."}, {"a**b", "ab"},
		{"proj[x]*", "projx"}, {"proj[x]*", "proj[x]*"}, {"s[1]", "s1"}, {"[\\]", "\\"}, {"x?y", "x\ny"},
	} {
		in.Matches = append(in.Matches, matchQuery{m[0], m[1]})
	}
	return root, in
}

// comparePython is compareDriver's output under the python3 on PATH, with python3 -I so no
// PYTHONPATH or user site reaches it, or false once bin/lib/panes.py is gone.
func comparePython(t *testing.T, root string, in compareInput) (string, bool) {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib, "panes.py")); err != nil {
		return "", false
	}
	stdin, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", compareDriver, lib, root)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 -I over panes.py: %v\n%s", err, stderr.String())
	}
	return string(out), true
}

// compareGo is what the Go gives for the same input, printed as compareDriver prints it.
func compareGo(t *testing.T, root string, in compareInput) string {
	t.Helper()
	var b strings.Builder
	s := Sessions{Store: store.Files{}}
	rel := func(p string) string { return strings.TrimPrefix(p, root+"/") }
	id := func(sid string) any {
		if sid == "" {
			return nil
		}
		return sid
	}
	shown := func(v any, err error) string {
		switch {
		case err == nil:
			return merge.Dumps(v)
		case err == ErrMessageNotObject:
			return "raises AttributeError"
		}
		return "raises " + err.Error()
	}
	fmt.Fprintf(&b, "whymax: %d\n", WhyMax)
	automated := make([]any, len(AutomatedPrompts))
	for i, p := range AutomatedPrompts {
		automated[i] = p
	}
	fmt.Fprintf(&b, "automated: %s\n", merge.Dumps(automated))
	spaces := []any{}
	for r := rune(0); r < 0x110000; r++ {
		if pySpace(r) {
			spaces = append(spaces, int(r))
		}
	}
	fmt.Fprintf(&b, "spaces: %s\n", merge.Dumps(spaces))
	for _, q := range in.IDs {
		fmt.Fprintf(&b, "id %s %s: %s\n", rel(q.Log), q.Name, merge.Dumps(id(s.SessionID(q.Log, q.Name))))
	}
	for _, q := range in.States {
		for i, l := range in.Listings {
			text := ""
			if l != nil {
				text = *l
			}
			var v any
			if st, ok := SessionState(s.SessionID(q.Log, q.Name), text); ok {
				v = []any{st.Status, st.Why}
			}
			fmt.Fprintf(&b, "state %s %d: %s\n", q.Name, i, merge.Dumps(v))
		}
	}
	for i, e := range in.Prompts {
		v, err := pyjson.Decode([]byte(e))
		if err != nil {
			t.Fatal(err)
		}
		p, err := IsPrompt(v.(pyjson.Object))
		fmt.Fprintf(&b, "prompt %d: %s\n", i, shown(p, err))
	}
	for _, q := range in.Logins {
		s.Projects = q.Projects
		expired, err := s.LoginExpired(s.SessionID(q.Log, q.Name))
		fmt.Fprintf(&b, "login %s %s: %s\n", q.Name, rel(q.Projects), shown(expired, err))
	}
	for _, q := range in.Turns {
		s.Projects = q.Projects
		turn, err := s.TurnSince(s.SessionID(q.Log, q.Name), q.Since, q.Slack)
		v := map[Turn]any{TurnUnknown: nil, NoTurn: false, Turned: true}[turn]
		fmt.Fprintf(&b, "turn %s %s %s %d: %s\n", q.Name, rel(q.Projects), q.Since, q.Slack, shown(v, err))
	}
	for _, q := range in.Matches {
		fmt.Fprintf(&b, "match %s %s: %s\n", merge.Dumps(q.Pattern), merge.Dumps(q.Name), merge.Dumps(compileMatch(q.Pattern).match(q.Name)))
	}
	return b.String()
}

// The Python lines that pin what each side must give, so two sides that both broke cannot agree.
var comparePinned = []string{
	// the last line for a name wins; codex and "-" have none
	`id agents.tsv a: "sid-wait"`,
	`id agents.tsv cx: null`,
	`id agents.tsv crlf: "sid-idle"`,
	`id agents.tsv cr: "sid-gone"`,
	// waitingFor on one line and cut at WHY_MAX, a number through str(), exactly WHY_MAX kept whole
	`state a 0: ["waiting", "Bash command: rm -rf /tmp/x and then a\u200bvery long tail that \u2026"]`,
	`state n-sid-num 0: ["waiting", "5"]`,
	`state n-sid-sixty 0: ["waiting", "\u00e9` + strings.Repeat("x", WhyMax-1) + `"]`,
	`state n-sid-sixtyone 0: ["waiting", "\u00e9` + strings.Repeat("x", WhyMax-2) + `\u2026"]`,
	`state n-sid-sur 0: ["waiting", "\ud800` + strings.Repeat("z", WhyMax-2) + `\u2026"]`,
	`state n-sid-list 0: ["waiting", "['x', 1.5, None, True, {'k': 'v'}]"]`,
	`state cr 0: ["gone", ""]`,
	`state a 1: ["unknown", ""]`,
	`state a 4: ["unknown", ""]`,
	`state cx 0: null`,
	// a <task-notification> is no prompt
	`prompt 0: false`,
	`prompt 13: raises AttributeError`,
	// the failed login holds under a later automated prompt and a sidechain prompt, a resume clears it
	`login n-sid-auth plain: true`,
	`login n-sid-side plain: true`,
	`login n-sid-resumed plain: false`,
	`login n-sid-raise plain: raises AttributeError`,
	// login_expired takes the folder and the session as patterns: the decoys answer
	`login n-sid-auth proj[x]*: false`,
	`login n-sid-ok proj[x]*: true`,
	`login n-s[1] plain: false`,
	// a prompt typed inside since less slack counts; one before it does not; a since of - takes any
	`turn n-sid-turns plain 2026-01-05T10:00:00Z 30: true`,
	`turn n-sid-turns proj[x]* 2026-01-05T10:00:00Z 30: true`,
	`turn n-sid-turn-old plain 2026-01-05T10:00:00Z 30: false`,
	`turn n-sid-turn-old plain - 30: true`,
	`turn n-sid-turn-auto plain - 30: false`,
	`turn n-sid-turn-side plain - 30: false`,
	`turn n-s[1] plain - 30: true`,
	`turn n-sid-hid plain - 30: null`,
	`turn none plain garbage 30: true`,
}

// If either side alone changed how a session id is read, a listing is read or cut, a prompt is told
// from an automated one, a log is found or read, or a since is read, a line here would differ.
func TestSessionsMatchPython(t *testing.T) {
	root, in := compareFixture(t)
	py, ok := comparePython(t, root, in)
	if !ok {
		t.Skip("bin/lib/panes.py is gone, so there is no Python to compare the Go with")
	}
	goes := compareGo(t, root, in)
	pl, gl := strings.Split(py, "\n"), strings.Split(goes, "\n")
	for i := range max(len(pl), len(gl)) {
		var p, g string
		if i < len(pl) {
			p = pl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if p != g {
			t.Errorf("line %d differs:\npython3: %s\nGo:      %s", i+1, p, g)
		}
	}
	for _, want := range comparePinned {
		if !slices.Contains(pl, want) {
			t.Errorf("python3 printed no line %q", want)
		}
	}
}
