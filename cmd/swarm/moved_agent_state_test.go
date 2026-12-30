package main

// The tests of hooks/agent-state.sh that were bash until this file. Each runs the commands hooks/hooks.json
// gives an event, as Claude Code does, so they hold what the hook does and not how: what it hands herdr,
// what it prints, how it exits and how long it takes.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// movedAgentStateEntry is one entry of an event in hooks.json.
type movedAgentStateEntry struct {
	Matcher string
	Hooks   []struct {
		Command string
		Timeout int
	}
}

// movedAgentStateHooks is hooks.json's entries by event.
func movedAgentStateHooks(t *testing.T) map[string][]movedAgentStateEntry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tellRepo(t), "hooks/hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Hooks map[string][]movedAgentStateEntry
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	return file.Hooks
}

// movedAgentStateScript is the hook this file tests.
const movedAgentStateScript = "agent-state.sh"

// movedAgentStateRig is one agent's session, sess-1 in pane w:9: its folder, with its resume command and the
// programs on PATH, and the environment its hooks run in.
type movedAgentStateRig struct {
	t     *testing.T
	dir   string
	hooks map[string][]movedAgentStateEntry
	env   []string
}

// movedAgentStateCall is every program on PATH: it writes its name and arguments to descriptor 3, which
// each process of a hook inherits, then does what then says.
func movedAgentStateCall(then string) string {
	return "#!/bin/sh\necho \"${0##*/} $*\" >&3\n" + then + "\n"
}

func movedAgentStateNew(t *testing.T) *movedAgentStateRig {
	t.Helper()
	r := &movedAgentStateRig{t: t, dir: t.TempDir(), hooks: movedAgentStateHooks(t)}
	r.env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARM") || strings.HasPrefix(kv, "HERDR_") })
	r.env = append(r.env, runMainEnv+"=1", "PATH="+r.dir+":"+os.Getenv("PATH"), "CLAUDE_PLUGIN_ROOT="+tellRepo(t), "SWARMDEV_BIN="+os.Args[0],
		"HERDR_PANE_ID=w:9", "SWARM_AGENT=a1", "SWARM_RESUME="+r.dir+"/a1.argv")
	// The hook takes the binary it is given and never gets one itself: go, gh or curl run by it is a call.
	for _, name := range []string{"herdr", "go", "gh", "curl"} {
		writeExecutable(t, filepath.Join(r.dir, name), movedAgentStateCall(""))
	}
	r.resume("sess-1")
	return r
}

// resume writes the agent's resume command, for session.
func (r *movedAgentStateRig) resume(session string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, "a1.argv"), []byte("env\nclaude\n--resume\n"+session+"\n--model\nopus\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// movedAgentStateInput is the JSON Claude Code gives event's hook in session, subject being the field its matcher reads.
func movedAgentStateInput(event, subject, session string) string {
	field := map[string]string{"PostToolUse": "tool_name", "Notification": "notification_type", "SessionStart": "source", "SessionEnd": "reason"}[event]
	if field == "" {
		field = "prompt"
	}
	return `{"hook_event_name":"` + event + `","session_id":"` + session + `","` + field + `":"` + subject + `"}`
}

// start runs the agent-state.sh commands of event whose matcher takes subject, with input on stdin, env
// added and calls as descriptor 3, until each has exited. A hook that fails or prints anything fails the
// test: either would stop the user's prompt or land in the agent's context.
func (r *movedAgentStateRig) start(calls *os.File, env []string, event, subject, input string) {
	r.t.Helper()
	for _, e := range r.hooks[event] {
		if e.Matcher != "" && !slices.Contains(strings.Split(e.Matcher, "|"), subject) {
			continue
		}
		for _, h := range e.Hooks {
			if !strings.Contains(h.Command, movedAgentStateScript) {
				continue
			}
			var out bytes.Buffer
			cmd := exec.Command("sh", "-c", h.Command)
			cmd.Dir, cmd.Env, cmd.Stdin = r.dir, append(slices.Clone(r.env), env...), strings.NewReader(input)
			cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = &out, &out, []*os.File{calls}
			if err := cmd.Run(); err != nil || out.Len() != 0 {
				r.t.Errorf("%s %s: %v, and it printed %q; want exit 0 and nothing", event, subject, err, out.String())
			}
		}
	}
}

// movedAgentStateSeq is a report's --seq.
var movedAgentStateSeq = regexp.MustCompile(`--seq [0-9]+`)

// calls gives each call run's hooks made, one a line, once every process they started has ended or closed descriptor 3.
func (r *movedAgentStateRig) calls(run func(calls *os.File)) string {
	r.t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = read.Close() }()
	run(write)
	_ = write.Close()
	if err := read.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		r.t.Fatal(err)
	}
	made, err := io.ReadAll(read)
	if err != nil {
		r.t.Errorf("a process a hook started still ran a minute later: %v", err)
	}
	return strings.TrimSpace(string(made))
}

// hook is the calls of one event's hooks, each --seq shown as N.
func (r *movedAgentStateRig) hook(env []string, event, subject, input string) string {
	r.t.Helper()
	made := r.calls(func(calls *os.File) { r.start(calls, env, event, subject, input) })
	return movedAgentStateSeq.ReplaceAllString(made, "--seq N")
}

// movedAgentStateReport is the call that reports state in session, with the command that resumes it.
func movedAgentStateReport(state, session string) string {
	return "herdr pane report-agent --source swarm --agent claude --state " + state + " --seq N --agent-session-id " + session +
		" w:9 -- env claude --resume " + session + " --model opus"
}

// Which event tells herdr which state, in order in one session, sess-1, until a /clear makes it sess-2;
// child is a claude the agent runs from Bash, which inherits its environment. If hooks.json loses an
// event or a matcher, gives one another state, or the hook reports for a session that is not the pane's,
// a row goes red.
func TestMovedAgentStateEvents(t *testing.T) {
	t.Parallel()
	const none, release = "", "herdr pane release-agent --source swarm --agent claude --seq N w:9"
	working, idle := movedAgentStateReport("working", "sess-1"), movedAgentStateReport("idle", "sess-1")
	r := movedAgentStateNew(t)
	for _, c := range []struct{ event, subject, session, want string }{
		{"UserPromptSubmit", "go", "sess-1", working},
		{"PostToolUse", "Bash", "sess-1", working},
		// A tool's input and response can hold a session_id of their own.
		{"PostToolUse", `mcp__x__run","tool_input":{"session_id":"in"},"tool_response":{"session_id":"out"},"x":"`, "sess-1", working},
		{"Stop", "", "sess-1", idle},
		{"StopFailure", "", "sess-1", idle},
		{"Notification", "permission_prompt", "sess-1", movedAgentStateReport("blocked", "sess-1")},
		{"Notification", "idle_prompt", "sess-1", none},
		{"SessionStart", "resume", "sess-1", idle},
		{"SessionStart", "startup", "sess-1", none},
		{"SessionEnd", "prompt_input_exit", "sess-1", release},
		{"SessionEnd", "logout", "sess-1", release},
		{"SessionEnd", "other", "sess-1", none},
		{"UserPromptSubmit", "go", "child", none},
		{"PostToolUse", "Bash", "child", none},
		{"Stop", "", "child", none},
		{"StopFailure", "", "child", none},
		{"Notification", "permission_prompt", "child", none},
		{"SessionStart", "resume", "child", none},
		{"SessionEnd", "prompt_input_exit", "child", none},
		{"SessionEnd", "clear", "child", none},
		{"SessionStart", "clear", "child-2", none},
		{"Stop", "", "sess-1", idle},
		{"SessionEnd", "clear", "sess-1", none},
		{"SessionStart", "clear", "sess-2", movedAgentStateReport("idle", "sess-2")},
		{"Stop", "", "sess-1", none},
		{"Stop", "", "sess-2", movedAgentStateReport("idle", "sess-2")},
	} {
		if got := r.hook(nil, c.event, c.subject, movedAgentStateInput(c.event, c.subject, c.session)); got != c.want {
			t.Errorf("%s %s in %s called\n %q\nwant\n %q", c.event, c.subject, c.session, got, c.want)
		}
	}
}

// Outside an agent's session, and with no binary that answers, a hook calls nothing, prints nothing and
// exits 0. If one lost a check, fetched a binary, or let a binary's failure or its stderr out, a row goes
// red. The last row, the plugin's own binary, reports: the rows before it are silent for their own reason.
func TestMovedAgentStateSilent(t *testing.T) {
	t.Parallel()
	r := movedAgentStateNew(t)
	// Two copies of the plugin, by links: bare has no binary at its root, full has.
	for _, copied := range []string{"bare", "full"} {
		if err := os.Mkdir(filepath.Join(r.dir, copied), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"hooks", "bin"} {
			if err := os.Symlink(filepath.Join(tellRepo(t), name), filepath.Join(r.dir, copied, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Symlink(os.Args[0], filepath.Join(r.dir, "full/swarm")); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(r.dir, "stale"), "#!/bin/sh\necho 'swarm: the binary has no command' >&2\nexit 2\n")
	writeExecutable(t, filepath.Join(r.dir, "older"), "#!/bin/sh\necho sh\n")
	stop := movedAgentStateInput("Stop", "", "sess-1")
	long := movedAgentStateInput("Stop", strings.Repeat("x", 70_000), "sess-1") // past a pipe's 64 KB
	quit := movedAgentStateInput("SessionEnd", "logout", "sess-1")
	for _, c := range []struct {
		name, unset, event, subject, input string
		env                                []string
		want                               string
	}{
		{name: "no SWARM_AGENT", unset: "SWARM_AGENT", event: "Stop", input: stop},
		{name: "no HERDR_PANE_ID", unset: "HERDR_PANE_ID", event: "Stop", input: stop},
		{name: "no SWARM_RESUME", unset: "SWARM_RESUME", event: "Stop", input: stop},
		{name: "no session id", event: "Stop", input: `{"hook_event_name":"Stop"}`},
		{name: "no binary", unset: "SWARMDEV_BIN", event: "Stop", input: stop, env: []string{"CLAUDE_PLUGIN_ROOT=" + r.dir + "/bare"}},
		{name: "SWARMDEV_BIN names no file", event: "Stop", input: stop, env: []string{"CLAUDE_PLUGIN_ROOT=" + r.dir + "/full", "SWARMDEV_BIN=" + r.dir + "/none"}},
		{name: "a stale binary that reads no stdin", event: "Stop", input: long, env: []string{"SWARMDEV_BIN=" + r.dir + "/stale"}},
		{name: "an older binary that prints sh", event: "SessionEnd", subject: "logout", input: quit, env: []string{"SWARMDEV_BIN=" + r.dir + "/older"}},
		{name: "the plugin's own binary", unset: "SWARMDEV_BIN", event: "Stop", input: stop, env: []string{"CLAUDE_PLUGIN_ROOT=" + r.dir + "/full"},
			want: movedAgentStateReport("idle", "sess-1")},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := *r
			in.t = t
			in.env = slices.DeleteFunc(slices.Clone(r.env), func(kv string) bool { return c.unset != "" && strings.HasPrefix(kv, c.unset+"=") })
			if got := in.hook(c.env, c.event, c.subject, c.input); got != c.want {
				t.Errorf("the hook called %q, want %q", got, c.want)
			}
		})
	}
}

// A herdr that fails or hangs holds no prompt: the hook exits 0 at once, its call made. If the hook waited
// for herdr, or took its exit, a row goes red.
func TestMovedAgentStateBadHerdr(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, then string
		limit      time.Duration // on the hook's time
	}{
		{"a herdr that fails", "exit 2", time.Minute},
		{"a herdr that hangs", "exec 3>&-\nexec sleep 5", 2 * time.Second}, // it closes 3, so calls does not wait for it
	} {
		r := movedAgentStateNew(t)
		writeExecutable(t, filepath.Join(r.dir, "herdr"), movedAgentStateCall(c.then))
		var took time.Duration
		got := r.calls(func(calls *os.File) {
			began := time.Now()
			r.start(calls, nil, "UserPromptSubmit", "go", movedAgentStateInput("UserPromptSubmit", "go", "sess-1"))
			took = time.Since(began)
		})
		if got = movedAgentStateSeq.ReplaceAllString(got, "--seq N"); got != movedAgentStateReport("working", "sess-1") || took >= c.limit {
			t.Errorf("%s: the hook called %q in %s, want its report and an end within %s", c.name, got, took, c.limit)
		}
	}
}

// A working report whose binary is slow still has a lower seq than the blocked one after it, so herdr keeps
// the later event's. If the hook took the seq after it let the next one start, this goes red.
func TestMovedAgentStateSeqOrder(t *testing.T) {
	t.Parallel()
	r := movedAgentStateNew(t)
	slow := filepath.Join(r.dir, "slow")
	writeExecutable(t, slow, "#!/bin/sh\nsleep 1\nexec '"+os.Args[0]+"' \"$@\"\n")
	made := r.calls(func(calls *os.File) {
		r.start(calls, []string{"SWARMDEV_BIN=" + slow}, "PostToolUse", "Bash", movedAgentStateInput("PostToolUse", "Bash", "sess-1"))
		r.start(calls, nil, "Notification", "permission_prompt", movedAgentStateInput("Notification", "permission_prompt", "sess-1"))
	})
	seqs := map[string]string{} // each state's --seq, all of one length
	for line := range strings.Lines(made) {
		_, rest, _ := strings.Cut(line, " --state ")
		state, _, _ := strings.Cut(rest, " ")
		seqs[state] = movedAgentStateSeq.FindString(line)
	}
	if len(seqs) != 2 || seqs["working"] == "" || seqs["working"] >= seqs["blocked"] {
		t.Errorf("want working's seq before blocked's, got %q in\n%s", seqs, made)
	}
}

// If a state hook had no timeout, or a long one, a hung hook would hold the agent for Claude Code's own.
func TestMovedAgentStateTimeouts(t *testing.T) {
	t.Parallel()
	found := 0
	for event, entries := range movedAgentStateHooks(t) {
		for _, e := range entries {
			for _, h := range e.Hooks {
				if !strings.Contains(h.Command, movedAgentStateScript) {
					continue
				}
				if found++; h.Timeout < 1 || h.Timeout > 30 {
					t.Errorf("%s's %s has a timeout of %d s, want 1 to 30", event, movedAgentStateScript, h.Timeout)
				}
			}
		}
	}
	if found == 0 {
		t.Error("hooks.json names " + movedAgentStateScript + " nowhere")
	}
}
