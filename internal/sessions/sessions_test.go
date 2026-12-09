package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// If a range whose end is below its start matched anything, left either end as a member, or the !
// it uncovers at the front of a class did not negate it, a case here would go red. Python 3.9 raises
// on such a range, so it gives no answer to pin: each want is what Python 3.14's
// fnmatch.fnmatchcase gives.
func TestMatchDropsEmptyRanges(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"[z-a]", "m", false},
		{"[!z-a]", "m", true},
		{"[a-cz-b]", "b", true},
		{"[a-cz-b]", "z", false},
		{"[a-cz-b]", "-", false},
		{"[z-a!x]", "a", true},
		{"[z-a!x]", "x", false},
		{"[z-a!]", "x", true},
		{"[z-a!-x]", "-", false},
		{"[z-a!-x]", "!", true},
		{"[!z-a!x]", "!", false},
		{"[z-ab!x]", "!", true},
		{"[z-ab!x]", "a", false},
	} {
		if got := compileMatch(c.pattern).match(c.name); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

// If glob handed a level of . or .. after a wildcard level to Store.Glob, which refuses it, or let
// a wildcard level that does not start with a dot match a dot name, a case here would go red. Each
// want is what Python's glob.glob gives over the same folder.
func TestGlobLevelsAfterAWildcard(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"x", "pa/.dot"} {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := Sessions{Store: store.Files{}}
	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{root + "/p[a]/../x", []string{root + "/pa/../x"}},
		{root + "/p[a]//.*", []string{root + "/pa/.dot"}},
		{root + "/p[a]/*", nil},
		{pyJoin(root, "*", "/abs/none"), nil},
	} {
		if got := s.glob(c.pattern); !slices.Equal(got, c.want) {
			t.Errorf("glob(%q) = %q, want %q", c.pattern, got, c.want)
		}
	}
}

// If cutTime did not take the slack off back across a day, a month and a year, the cut here would
// differ from Python's.
func TestCutTimeCarriesBackOverAYear(t *testing.T) {
	got, ok := cutTime("2026-01-01T00:00:10Z", 30)
	if want := "2025-12-31T23:59:40"; !ok || got != want {
		t.Errorf("cutTime = %q, %v, want %q, true", got, ok, want)
	}
}

// If globEscape rewrote a byte that is not UTF-8, TurnSince would search another folder than the
// one panes.py's glob.escape names. macOS refuses such a folder name, so TestLoginAndTurnLogs
// cannot hold this case.
func TestGlobEscapeKeepsEveryByte(t *testing.T) {
	if got, want := globEscape("proj-\xff[x]*?"), "proj-\xff[[]x][*][?]"; got != want {
		t.Errorf("globEscape = %q, want %q", got, want)
	}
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

// writeFixture writes the session fixture under a new root: agents.tsv, each session's log under
// both projects folders, and the decoys only a pattern finds. It returns the root and agents.tsv's
// path.
func writeFixture(t *testing.T) (root, tsv string) {
	t.Helper()
	root = t.TempDir()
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
	// LoginExpired takes s[1] as a pattern, which matches s1.jsonl; TurnSince reads s[1].jsonl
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
	return root, filepath.Join(root, "agents.tsv")
}

// TestSessionIDLines pins SessionID over each kind of agents.tsv line, each want as panes.py's
// session_id gave it. If the first line for a name won, a codex line or a session of "-" or ""
// gave one, a line of 6 or 8 fields was read, \r or \r\n stopped ending a line, or a bad byte was
// not U+FFFD, a row goes red. A missing file and a folder give none.
func TestSessionIDLines(t *testing.T) {
	root, tsv := writeFixture(t)
	s := Sessions{Store: store.Files{}}
	for _, c := range []struct{ name, want string }{
		{"a", "sid-wait"}, {"b", "sid-busy"}, {"cx", ""}, {"cx2", ""}, {"dash", ""}, {"empty", ""}, {"six", ""},
		{"eight", ""}, {"crlf", "sid-idle"}, {"cr", "sid-gone"}, {"bad", "sid-\ufffdx"}, {"last", "sid-busy"},
		{"none", ""}, {"n-s[1]", "s[1]"},
	} {
		if got := s.SessionID(tsv, c.name); got != c.want {
			t.Errorf("SessionID(%q) = %q, want %q", c.name, got, c.want)
		}
	}
	for _, log := range []string{filepath.Join(root, "missing.tsv"), root} {
		if got := s.SessionID(log, "a"); got != "" {
			t.Errorf("SessionID(%s, a) = %q, want none", log, got)
		}
	}
}

// TestSessionStateListings pins SessionState over the fixture's listing, each want as panes.py's
// session_state gave it, in its json.dumps form. If waitingFor stopped being put on one line with
// Python's spaces, cut at WhyMax characters (a lone surrogate counts as one), or read through str()
// (a number, a list, 0), a row goes red; so do a status that is not busy, idle or waiting not
// reading unknown, a null status not reading gone, and the first entry of a session not winning.
// Over a listing that is no JSON list (not JSON, an object, "", a BOM before the list), any session
// is unknown. A name with no session gives none.
func TestSessionStateListings(t *testing.T) {
	_, tsv := writeFixture(t)
	s := Sessions{Store: store.Files{}}
	text := listing(t)
	for _, c := range []struct{ name, want string }{
		{"a", `["waiting", "Bash command: rm -rf /tmp/x and then a\u200bvery long tail that \u2026"]`},
		{"b", `["busy", ""]`}, {"cx", "null"}, {"crlf", `["idle", ""]`}, {"cr", `["gone", ""]`}, {"none", "null"},
		{"n-sid-odd", `["unknown", ""]`}, {"n-sid-null", `["gone", ""]`}, {"n-sid-num", `["waiting", "5"]`},
		{"n-sid-list", `["waiting", "['x', 1.5, None, True, {'k': 'v'}]"]`},
		{"n-sid-sixty", `["waiting", "\u00e9` + strings.Repeat("x", WhyMax-1) + `"]`},
		{"n-sid-sixtyone", `["waiting", "\u00e9` + strings.Repeat("x", WhyMax-2) + `\u2026"]`},
		{"n-sid-zero", `["waiting", ""]`},
		{"n-sid-sur", `["waiting", "\ud800` + strings.Repeat("z", WhyMax-2) + `\u2026"]`},
	} {
		sid := s.SessionID(tsv, c.name)
		for i, l := range []string{text, "not json", "{}", "", "\ufeff[]"} {
			want := c.want
			if i > 0 && want != "null" {
				want = `["unknown", ""]`
			}
			var v any
			if st, ok := SessionState(sid, l); ok {
				v = []any{st.Status, st.Why}
			}
			if got := merge.Dumps(v); got != want {
				t.Errorf("SessionState(%s, listing %d) = %s, want %s", c.name, i, got, want)
			}
		}
	}
}

// TestIsPromptEntries pins IsPrompt over each kind of user entry, each want as panes.py's
// is_prompt gave it. If an automated prompt counted, isMeta's truth stopped deciding, a content
// list's first text block stopped being the one read, a text that is no string or a content that
// is no string or list stopped counting, or a message that is set and no object stopped raising,
// a row goes red.
func TestIsPromptEntries(t *testing.T) {
	const (
		no = iota
		yes
		raises
	)
	for _, c := range []struct {
		entry map[string]any
		want  int
	}{
		{user("<task-notification>x</task-notification>", "", nil), no},
		{user("hello", "", nil), yes},
		{user("hi", "", map[string]any{"isMeta": true}), no},
		{user("hi", "", map[string]any{"isMeta": 0}), yes},
		{user([]any{"x", map[string]any{"type": "image"}, map[string]any{"type": "text", "text": "<command-name>x"}}, "", nil), no},
		{user([]any{map[string]any{"type": "text"}}, "", nil), yes},
		{user([]any{}, "", nil), yes},
		{user([]any{map[string]any{"type": "text", "text": []any{"<task-notification>"}}}, "", nil), yes},
		{user(5, "", nil), yes},
		{user(nil, "", nil), yes},
		{user(map[string]any{"a": 1}, "", nil), yes},
		{map[string]any{"type": "user"}, yes},
		{map[string]any{"message": ""}, yes},
		{map[string]any{"message": "text"}, raises},
		{map[string]any{"message": []any{1}}, raises},
		{map[string]any{"message": map[string]any{}}, yes},
	} {
		raw := entryLine(t, c.entry)
		v, err := pyjson.Decode([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		p, err := IsPrompt(v.(pyjson.Object))
		got := map[bool]int{false: no, true: yes}[p]
		if err == ErrMessageNotObject {
			got = raises
		}
		if got != c.want || (err != nil && err != ErrMessageNotObject) {
			t.Errorf("IsPrompt(%s) = %v, %v; want %d", raw, p, err, c.want)
		}
	}
}

// TestLoginAndTurnLogs pins LoginExpired and TurnSince over every session log in the fixture,
// under a plain projects folder and one named with [ and *, each want as panes.py's login_expired
// and turn_since gave it. If a later automated, sidechain, meta or interrupt prompt cleared a failed
// login, a resume stopped clearing it, a prompt logged with spaces after its colons was read, or a
// message that is no object stopped raising, a login row goes red. If LoginExpired escaped the
// folder or the session as TurnSince does, the decoys stop answering for proj[x]* and s[1]. If a
// turn counted a prompt typed before since less slack, an automated or sidechain prompt or a tool
// result, read a timestamp that is no string other than through str(), or a dot folder's log, a
// turn row goes red. TurnSince's since is 10:00:00Z, then "-".
func TestLoginAndTurnLogs(t *testing.T) {
	const (
		none = iota
		no
		yes
		raises
	)
	root, tsv := writeFixture(t)
	for _, c := range []struct {
		name  string
		login [2]int
		turn  [2][2]int
	}{
		{"cx", [2]int{no, no}, [2][2]int{{none, none}, {none, none}}},
		{"n-s[1]", [2]int{no, no}, [2][2]int{{no, yes}, {none, none}}},
		{"n-sid-auth", [2]int{yes, no}, [2][2]int{{no, yes}, {no, yes}}},
		{"n-sid-command", [2]int{yes, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-hid", [2]int{no, no}, [2][2]int{{none, none}, {none, none}}},
		{"n-sid-interrupt", [2]int{yes, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-meta", [2]int{yes, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-nolog", [2]int{no, no}, [2][2]int{{none, none}, {none, none}}},
		{"n-sid-ok", [2]int{no, yes}, [2][2]int{{no, yes}, {no, yes}}},
		{"n-sid-raise", [2]int{raises, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-resumed", [2]int{no, no}, [2][2]int{{no, yes}, {no, yes}}},
		{"n-sid-side", [2]int{yes, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-spaced", [2]int{yes, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-turn-auto", [2]int{no, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-turn-num", [2]int{no, no}, [2][2]int{{yes, yes}, {yes, yes}}},
		{"n-sid-turn-old", [2]int{no, no}, [2][2]int{{no, yes}, {no, yes}}},
		{"n-sid-turn-side", [2]int{no, no}, [2][2]int{{no, no}, {no, no}}},
		{"n-sid-turn-tool", [2]int{no, no}, [2][2]int{{yes, yes}, {yes, yes}}},
		{"n-sid-turns", [2]int{no, no}, [2][2]int{{yes, yes}, {yes, yes}}},
		{"none", [2]int{no, no}, [2][2]int{{none, none}, {none, none}}},
	} {
		for i, folder := range []string{plainProjects, bracketProjects} {
			s := Sessions{Store: store.Files{}, Projects: filepath.Join(root, folder)}
			sid := s.SessionID(tsv, c.name)
			expired, err := s.LoginExpired(sid)
			got := map[bool]int{false: no, true: yes}[expired]
			if err == ErrMessageNotObject {
				got = raises
			}
			if got != c.login[i] || (err != nil && err != ErrMessageNotObject) {
				t.Errorf("LoginExpired(%s under %s) = %v, %v; want %d", c.name, folder, expired, err, c.login[i])
			}
			for j, since := range []string{turnSince, "-"} {
				turn, err := s.TurnSince(sid, since, turnSlack)
				if got := map[Turn]int{TurnUnknown: none, NoTurn: no, Turned: yes}[turn]; got != c.turn[i][j] || err != nil {
					t.Errorf("TurnSince(%s under %s, %s) = %v, %v; want %d", c.name, folder, since, turn, err, c.turn[i][j])
				}
			}
		}
	}
}

// TestTurnSinceForms pins which since forms TurnSince reads as strptime's %Y-%m-%dT%H:%M:%S over
// the first 19 characters, each want as panes.py's turn_since gave it. A form it reads gives
// TurnUnknown with no session; a form it refuses gives Turned whatever the log holds. If a day the
// month lacks, a field out of its range (a second past 61), a year not of four digits or text left
// over were read, or one-digit fields, a lowercase t, a space for %d's leading zero or a second of
// 60 or 61 were refused, a row goes red. Over n-sid-turns, whose last prompt is at 09:59:40, a
// second of 60 or 61 carries past it and no turn counts.
func TestTurnSinceForms(t *testing.T) {
	root, tsv := writeFixture(t)
	s := Sessions{Store: store.Files{}, Projects: filepath.Join(root, plainProjects)}
	sid := s.SessionID(tsv, "n-sid-turns")
	for _, c := range []struct {
		since      string
		read, turn bool
	}{
		{"garbage", false, true}, {"", false, true}, {"2026-02-30T10:00:00", false, true},
		{"2023-02-29T10:00:00", false, true}, {"2024-02-29T10:00:30", true, true}, {"0000-01-01T00:00:00", false, true},
		{"2026-1-5T9:59:9", true, true}, {"2026-1-5T10:00:00Z", false, true}, {"2026-01-05t10:00:00", true, true},
		{"2026-01-05T10:00:00.123+00:00", true, true}, {"2026-01-05T10:00:60", true, false},
		{"2026-01-05T10:00:61", true, false}, {"2026-01-05T10:00:62", false, true}, {"2026-01-05T24:00:00", false, true},
		{"2026-13-05T10:00:00", false, true}, {"2026-01- 5T10:00:00", true, true}, {"2026-01-00T10:00:00", false, true},
		{"20260-01-05T10:00:00", false, true}, {"2026-01-05T10:00:00é", true, true},
		{"2026-01-01T00:00:10", true, true}, {"0001-01-01T00:01:00", true, true},
	} {
		want := Turned
		if c.read {
			want = TurnUnknown
		}
		if got, err := s.TurnSince("", c.since, turnSlack); got != want || err != nil {
			t.Errorf("TurnSince(no session, %q) = %v, %v; want %v", c.since, got, err, want)
		}
		want = map[bool]Turn{true: Turned, false: NoTurn}[c.turn]
		if got, err := s.TurnSince(sid, c.since, turnSlack); got != want || err != nil {
			t.Errorf("TurnSince(n-sid-turns, %q) = %v, %v; want %v", c.since, got, err, want)
		}
	}
}

// TestMatchCases pins compileMatch over fnmatch's pattern forms, each want as Python's
// fnmatch.fnmatchcase gave it. If a ! or a ] at a class's front, a - at either end of a class or
// between two ranges, a lone [, a backslash (no escape in fnmatch), ^ (no negation), a run of *, ?
// over a non-ASCII character or a newline came to be read another way, a row goes red.
func TestMatchCases(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"*", ".x", true}, {"[!a]", "b", true}, {"[!a]", "a", false}, {"[]]", "]", true}, {"[!]]", "a", true},
		{"[!]]", "]", false}, {"[a-c]", "b", true}, {"[a-c]", "-", false}, {"[a-]", "-", true}, {"[-a]", "-", true},
		{"[a-c-e]", "-", true}, {"[a-c-e]", "d", false}, {"[a-c-e]", "e", true}, {"[", "[", true},
		{"a[b", "a[b", true}, {`\*`, `\x`, true}, {`\*`, "*", false}, {"?", "é", true},
		{"[é-ü]", "ö", true}, {"[^a]", "^", true}, {"[^a]", "b", false}, {"[a&&b]", "&", true},
		{"*a*b", "xaxb", true}, {"*a*b", "xaxbx", false}, {"[[]", "[", true}, {"[!a-c]", "d", true},
		{"[!a-c]", "b", false}, {"[--0]", ".", true}, {"[a-a]", "a", true}, {"[!--a]", "b", true},
		{"[!--a]", ".", false}, {"a**b", "ab", true}, {"proj[x]*", "projx", true}, {"proj[x]*", "proj[x]*", false},
		{"s[1]", "s1", true}, {`[\]`, `\`, true}, {"x?y", "x\ny", true},
	} {
		if got := compileMatch(c.pattern).match(c.name); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

// TestPythonConstants pins what panes.py set by hand: WHY_MAX, AUTOMATED_PROMPTS, and the
// characters str.isspace takes as whitespace, which pySpace must give. If one changes on one side
// alone, a check here goes red.
func TestPythonConstants(t *testing.T) {
	if WhyMax != 60 {
		t.Errorf("WhyMax = %d, want 60", WhyMax)
	}
	if want := []string{"<task-notification>", "[Request interrupted", "<command-name>", "<local-command"}; !slices.Equal(AutomatedPrompts, want) {
		t.Errorf("AutomatedPrompts = %q, want %q", AutomatedPrompts, want)
	}
	want := []rune{9, 10, 11, 12, 13, 28, 29, 30, 31, 32, 133, 160, 5760, 8192, 8193, 8194, 8195, 8196, 8197, 8198,
		8199, 8200, 8201, 8202, 8232, 8233, 8239, 8287, 12288}
	var got []rune
	for r := rune(0); r < 0x110000; r++ {
		if pySpace(r) {
			got = append(got, r)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("pySpace takes %v, want %v", got, want)
	}
}
