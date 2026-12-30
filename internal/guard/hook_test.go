package guard

// These tests run the real hooks/merge-guard.sh under the bash on PATH, most of them with no binary it can
// run, when it refuses by its own short rule. cmd/swarm/guard_hook_test.go runs it with the real binary.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/report"
)

const (
	hookTimeout = time.Minute     // bounds one run of the hook
	hookCPU     = 2 * time.Second // what a big call may take
	hookMin     = 30              // the shortest timeout of a state or reminder hook, in seconds: 5 was too short under load

	hookNone    = "SWARMDEV_BIN=/no/such/binary"
	hookNoCause = "SWARMDEV_BIN names '/no/such/binary', which is not a file"
	hookBinFix  = "set SWARMDEV_BIN to a swarm binary that runs, or unset it"
	hookAgent   = "SWARM_AGENT=b1"

	// What each refusal names.
	hookUnread = "a call it cannot read"
	hookMerge  = "a call that says merge"
	hookGit    = "git with checkout, switch, restore, reset, stash or clean"
	hookCd     = "a cd before ;"
	hookKill   = "an agent's kill, killall or pkill"
)

// hookScene is what a test's runs share. Both folders' paths say merge: the hook never reads a path as part
// of the command. gh, go and git are stubs that log their calls, and hookNew fails the test on any.
type hookScene struct {
	repo, stubs, log string
	project, out     string // a folder below a swarm project's root, and one in no project
}

func hookMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// hookProgram writes body to path as a program. The lock keeps a child forked meanwhile from holding it
// open, when Linux refuses to run it.
func hookProgram(t *testing.T, path, body string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	hookMust(t, err)
}

func hookNew(t *testing.T) hookScene {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	hookMust(t, err)
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	hookMust(t, err)
	s := hookScene{repo: repo, stubs: filepath.Join(base, "stubs"), log: filepath.Join(base, "calls"),
		project: filepath.Join(base, "merge-project", "sub"), out: filepath.Join(base, "merge-out")}
	for _, d := range []string{s.stubs, s.project, s.out, filepath.Join(s.project, "..", ".claude", "swarm")} {
		hookMust(t, os.MkdirAll(d, 0o755))
	}
	for _, name := range []string{"gh", "go", "git"} {
		hookProgram(t, filepath.Join(s.stubs, name), fmt.Sprintf("#!/bin/sh\necho \"%s $*\" >> '%s'\nexit 1\n", name, s.log))
	}
	t.Cleanup(func() {
		if calls, err := os.ReadFile(s.log); !os.IsNotExist(err) {
			t.Errorf("the hook called gh, go or git (%v):\n%s", err, calls)
		}
	})
	return s
}

// hookText is v as a call's JSON holds it, as Claude Code writes it: no HTML escapes.
func hookText(t *testing.T, v string) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	hookMust(t, enc.Encode(v))
	return strings.TrimSuffix(strings.TrimPrefix(b.String(), `"`), "\"\n")
}

// hookInput is a call from cwd of command, both JSON text; "" leaves the cwd out. Its description names
// every word the rule refuses, which must refuse nothing.
func hookInput(cwd, command string) string {
	if cwd != "" {
		cwd = `"cwd": "` + cwd + `", `
	}
	return `{` + cwd + `"tool_name": "Bash", "tool_input": {"command": "` + command +
		`", "timeout": 5000, "description": "merge, git stash; cd x; pkill y"}}`
}

// run feeds input to the hook of the plugin at root, with env added to an environment that holds PATH alone.
// It gives the exit, what it printed, and the CPU time of the hook and its children.
func (s hookScene) run(t *testing.T, root, input string, env ...string) (int, string, time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), hookTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(root, "hooks", "merge-guard.sh"))
	cmd.Env = append([]string{"PATH=" + s.stubs + string(os.PathListSeparator) + os.Getenv("PATH")}, env...)
	var out bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = s.out, strings.NewReader(input), &out, &out
	var exit *exec.ExitError
	if err := cmd.Run(); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("the hook did not run to its end: %v, %v\n%s", err, ctx.Err(), out.String())
	}
	return cmd.ProcessState.ExitCode(), out.String(), cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
}

// hookLine is the one line a refusal prints.
func hookLine(cause, what, fix string) string {
	return "merge-guard: the guard cannot run (" + cause + "), so " + what + " is refused: " + fix + "\n"
}

// hookWant fails t unless the hook gave want: exit 2 and that text, or exit 0 and nothing for "".
func hookWant(t *testing.T, about string, code int, got, want string) {
	t.Helper()
	exit := RunPass
	if want != "" {
		exit = RunRefused
	}
	if code != exit || got != want {
		t.Errorf("%.200s: exit %d, printed %.400q; want exit %d, %q", about, code, got, exit, want)
	}
}

// noBinary runs input with no binary and wants what refused, or a pass for "".
func (s hookScene) noBinary(t *testing.T, input, what string, env ...string) {
	t.Helper()
	want := ""
	if what != "" {
		want = hookLine(hookNoCause, what, hookBinFix)
	}
	code, got, _ := s.run(t, s.repo, input, append(env, hookNone)...)
	hookWant(t, input, code, got, want)
}

// With no binary the hook refuses each raw merge the guard refuses, outside every project too, and merge
// spelled through quotes, backslashes and the escapes of the call's JSON. If the letters had to touch, an
// escape's own letter ended the word, or only lower case matched, a case goes red.
func TestHookRefusesMerge(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	texts := []string{hookText(t, "gh pr mer\\\nge 7"), hookText(t, "gh pr m\\\n\\\nerge 7")} // line continuations
	for _, c := range mergeRulesLoad(t) {
		if strings.HasPrefix(c.Want, "blocked: ") {
			texts = append(texts, hookText(t, c.Code))
		}
	}
	if n := len(texts) - 2; n != 75 {
		t.Errorf("mergerules.json gave %d blocked cases, want 75", n)
	}
	for _, word := range []string{"merge", "MERGE"} {
		for _, part := range []string{`\"`, `''`, `\\`, `\`, `\\\"`, `\"\\`, `\n`, `\\t`, `\\_`} {
			for i := 1; i < len(word); i++ {
				texts = append(texts, "git "+word[:i]+part+word[i:])
			}
		}
	}
	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			what := hookMerge
			if strings.Contains(text, `\u`) {
				what = hookUnread // Claude Code escapes a control character with no short form
			}
			s.noBinary(t, hookInput(s.out, text), what)
		})
	}
}

// With no binary each command that loses work is refused in a swarm project and passes outside one. If a
// word left the rule, or kill had to start a word, a case goes red.
func TestHookRefusesLostWork(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	type loss struct{ command, what, env string }
	var losses []loss
	for _, l := range formsFileRead(t, formsFilePath) {
		c := loss{command: l.command, what: hookGit}
		if l.session == "agent" {
			c.env = hookAgent
		}
		switch l.form {
		case "cd before ;":
			c.what = hookCd
		case "pattern-kill":
			c.what = hookKill
		}
		losses = append(losses, c)
	}
	if len(losses) == 0 {
		t.Fatalf("%s holds no line", formsFilePath)
	}
	for what, commands := range map[string][]string{
		hookGit: {`git "sta"sh`, `git st''ash`, `git \restore f`, `"git" 'reset' -q "--hard"`, `env -S 'git\_stash\cx'`,
			`git\_stash`, `git\vstash`, `git\fstash`, "ls\ngit\tstash", "git sta\\\nsh", "git reset --soft HEAD~1", "echo stash | xargs git"},
		hookCd: {"cd;ls", "ls\ncd x; ls", `c''d x; ls`, "cd x && ls; pwd", "(cd x; ls)"},
		hookKill: {"/usr/bin/pkill -f x", "kill -9 `pidof x`", "kill $( pgrep x )", `env -S 'pkill\cx' -f x`, "env -Spkill x",
			"env -Skillall x", `env -S 'kill\cx' $(pgrep x)`, "kill ` \"pidof\" x`", "kill $(\n\tpgrep x\n)", "kill 1234", "kill $!"},
	} {
		for _, c := range commands {
			losses = append(losses, loss{c, what, hookAgent})
		}
	}
	for _, c := range losses {
		t.Run(c.command, func(t *testing.T) {
			t.Parallel()
			text := hookText(t, c.command)
			s.noBinary(t, hookInput(s.project, text), c.what, c.env)
			s.noBinary(t, hookInput(s.out, text), "", c.env)
		})
	}
}

// With no binary these pass in a swarm project: what no rule names, and the fixes a refusal gives. If cd
// lost its edges, or the cwd or the description were read as the command, a case goes red.
func TestHookPasses(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	for command, env := range map[string]string{
		"cat skills/x": hookAgent, "ls src dst; pwd": hookAgent, "abcd x; ls": hookAgent, "cd sub && ls": hookAgent,
		"make test": hookAgent, "gh pr checks 1 --watch": hookAgent, "swarm.sh version": hookAgent,
		"rm /x/plugins/cache/swarm-dev/swarm": hookAgent, "cd /x/swarm-dev && go build ./cmd/swarm": hookAgent,
		"until gh pr checks 1; do sleep 30; done": hookAgent, "git status": hookAgent, "git log --format=cleanup": hookAgent,
		"git pull origin story/p": hookAgent, `printf '\u00e9'`: hookAgent, "echo é": hookAgent,
		"pkill -f x": "", "kill -STOP 1234": "",
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			s.noBinary(t, hookInput(s.project, hookText(t, command)), "", env)
		})
	}
}

// With no binary a call the hook cannot read is refused anywhere. If one with no command string, or a \u
// escape in the command, passed, a case goes red.
func TestHookRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	for _, input := range []string{
		"", "{}", `{"tool_input": {"command": 5}}`, `{"tool_input": {"command": "ls`, `{"tool_input": {"command": "gh pr merge`,
		hookInput(s.out, `gh pr \u006derge 7`), hookInput(s.out, `ls \\\u003b`),
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			s.noBinary(t, input, hookUnread)
		})
	}
}

// The folders git stash is refused in with no binary. If the hook walked the cwd as text, without making it
// physical, the link into a project would pass; if it took a cwd it cannot tell as outside, the last four.
func TestHookFindsTheProject(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	hookMust(t, os.Symlink(s.project, filepath.Join(s.out, "link")))
	for _, d := range []string{"worktree/sub", "linked-git", "repo/.git"} {
		hookMust(t, os.MkdirAll(filepath.Join(s.out, d), 0o755))
	}
	hookMust(t, os.WriteFile(filepath.Join(s.out, "worktree", ".git"), []byte("gitdir: /x\n"), 0o644))
	hookMust(t, os.Symlink(filepath.Join(s.out, "repo", ".git"), filepath.Join(s.out, "linked-git", ".git")))
	for _, c := range []struct{ name, cwd, what string }{
		{"a project's root", filepath.Dir(s.project), hookGit},
		{"a link into a project", filepath.Join(s.out, "link"), hookGit},
		{"below a linked worktree", filepath.Join(s.out, "worktree", "sub"), hookGit},
		{"a checkout whose .git is a link", filepath.Join(s.out, "linked-git"), hookGit},
		{"a plain repository", filepath.Join(s.out, "repo"), ""},
		{"no folder in the call", "", hookGit},
		{"a relative folder", "merge-out", hookGit},
		{"a folder with a backslash", s.out + `\\x`, hookGit},
		{"a folder that is gone", filepath.Join(s.out, "gone"), hookGit},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s.noBinary(t, hookInput(c.cwd, "git stash"), c.what)
		})
	}
}

// hookPlugin makes a plugin root that holds the hook and bin/binary.sh, with bin/binary.sh's xattr replaced
// by the program at xattr unless that is "", and a swarm that holds body unless that is "". A source root
// has a .git.
func (s hookScene) hookPlugin(t *testing.T, source bool, body, xattr string) string {
	t.Helper()
	root := t.TempDir()
	dirs := []string{"hooks", "bin"}
	if source {
		dirs = append(dirs, ".git")
	}
	for _, d := range dirs {
		hookMust(t, os.Mkdir(filepath.Join(root, d), 0o755))
	}
	for _, f := range []string{"hooks/merge-guard.sh", "bin/binary.sh"} {
		data, err := os.ReadFile(filepath.Join(s.repo, f))
		hookMust(t, err)
		text := string(data)
		if xattr != "" {
			text = strings.Replace(text, "\nBINARY_XATTR=/usr/bin/xattr\n", "\nBINARY_XATTR='"+xattr+"'\n", 1)
		}
		hookProgram(t, filepath.Join(root, f), text)
	}
	if body != "" {
		hookProgram(t, filepath.Join(root, "swarm"), body)
	}
	return root
}

// hookCause runs a raw merge and ls on root's hook: the merge is refused in the one line that names cause
// and fix, and ls passes.
func (s hookScene) hookCause(t *testing.T, root, cause, fix string, env ...string) {
	t.Helper()
	code, got, _ := s.run(t, root, hookInput(s.out, "gh pr merge 7"), env...)
	hookWant(t, "a raw merge", code, got, hookLine(cause, hookMerge, fix))
	code, got, _ = s.run(t, root, hookInput(s.out, "ls"), env...)
	hookWant(t, "ls", code, got, "")
}

// Each way the binary cannot run or judge refuses in one line that names it and the fix of its route:
// SWARMDEV_BIN set, an installed copy, or a source checkout. If an exit 2 with no line of the guard's, or an
// exit 3, passed the call, a case goes red.
func TestHookNamesTheCause(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	const judge = "cannot judge: git ran past the bound"
	for _, c := range []struct{ name, body, cause string }{
		{"exit 1", "exit 1", "the swarm binary exited 1"},
		{"a panic's exit 2", "echo 'panic: boom' >&2\nexit 2", "the swarm binary exited 2"},
		{"exit 3", "echo 'merge-guard: " + judge + "' >&2\nexit 3", judge},
		{"exit 3 with no line", "exit 3", "the swarm binary exited 3"},
		{"exit 126", "exit 126", "the swarm binary exited 126"},
		{"exit 127", "exit 127", "the swarm binary exited 127"},
		{"a signal", "kill -KILL $$", "the swarm binary exited 137"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			body := "#!/bin/sh\n" + c.body + "\n"
			installed, source := s.hookPlugin(t, false, body, ""), s.hookPlugin(t, true, body, "")
			bin := "SWARMDEV_BIN=" + filepath.Join(installed, "swarm")
			s.hookCause(t, s.repo, c.cause, hookBinFix, bin)
			s.hookCause(t, installed, c.cause, "delete "+installed+"/swarm, then run swarm.sh version")
			s.hookCause(t, source, c.cause, "run go build ./cmd/swarm in "+source)
			// The guard that could not judge found a project or was cut short, so exit 3 counts as in one.
			want := ""
			if strings.HasPrefix(c.name, "exit 3") {
				want = hookLine(c.cause, hookGit, hookBinFix)
			}
			code, got, _ := s.run(t, s.repo, hookInput(s.out, "git stash"), bin)
			hookWant(t, "git stash outside every project", code, got, want)
		})
	}
	t.Run("no binary", func(t *testing.T) {
		t.Parallel()
		s.hookCause(t, s.repo, hookNoCause, hookBinFix, hookNone)
		root := s.hookPlugin(t, false, "", "")
		s.hookCause(t, root, "no swarm binary: SWARMDEV_BIN is unset and "+root+" is not a git checkout", "run swarm.sh version, which fetches it")
		root = s.hookPlugin(t, true, "", "")
		s.hookCause(t, root, "no swarm binary: SWARMDEV_BIN is unset and "+root+"/swarm is not an executable file", "run go build ./cmd/swarm in "+root)
		root = s.hookPlugin(t, false, "", "")
		hookMust(t, os.Remove(filepath.Join(root, "bin", "binary.sh")))
		s.hookCause(t, root, root+"/bin/binary.sh cannot be read", "reinstall swarm-dev")
	})
}

// A binary with macOS's quarantine mark is not run, by the route that looks for it: SWARMDEV_BIN names a
// binary of the user's own, which the hook runs as it is.
func TestHookQuarantine(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	const darwin = "OSTYPE=darwin24"
	cause := func(root string) string {
		return root + "/swarm carries macOS's quarantine mark (com.apple.quarantine), so swarm.sh did not run it: " +
			"delete it and run the command again, which downloads and checks a new copy"
	}
	xattr := filepath.Join(s.stubs, "xattr")
	hookProgram(t, xattr, "#!/bin/sh\necho com.apple.quarantine\n")
	root := s.hookPlugin(t, false, "#!/bin/sh\nexit 0\n", xattr)
	s.hookCause(t, root, cause(root), "delete "+root+"/swarm, then run swarm.sh version", darwin)
	source := s.hookPlugin(t, true, "#!/bin/sh\nexit 0\n", xattr)
	s.hookCause(t, source, cause(source), "run go build ./cmd/swarm in "+source, darwin)
	code, got, _ := s.run(t, root, hookInput(s.out, "gh pr merge 7"), darwin, "SWARMDEV_BIN="+root+"/swarm")
	hookWant(t, "a raw merge with SWARMDEV_BIN set", code, got, "")
	if runtime.GOOS != "darwin" {
		return
	}
	// The real mark, on a file that is no program, so macOS never asks about it.
	root = s.hookPlugin(t, false, "\x00\x01 no program", "")
	if out, err := exec.Command("/usr/bin/xattr", "-w", "com.apple.quarantine", "0081;00000000;test;", root+"/swarm").CombinedOutput(); err != nil {
		t.Fatalf("xattr -w: %v\n%s", err, out)
	}
	s.hookCause(t, root, cause(root), "delete "+root+"/swarm, then run swarm.sh version")
}

// The working binary gets the call as it came, the plugin's root, merge or other, and the caller's LC_ALL,
// and its pass and its refusal are the hook's own. If a call that says merge reached it as other, such as one
// cut short, or one that says merge in its cwd or description alone as merge, this goes red.
func TestHookHandsTheBinaryTheCall(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	const refusal = "merge-guard: blocked (gh pr merge). Why.\nA second line.\n"
	for _, c := range []struct{ name, input, says, lc, exit, want string }{
		{"other", hookInput(s.project, "git stash"), "other", "en_US.UTF-8", "exit 0", ""},
		{"merge", hookInput(s.project, "gh pr merge 7"), "merge", "", "exit 0", ""},
		{"merge through quotes", hookInput(s.project, "gh pr me''rge 7"), "merge", "unset", "exit 0", ""},
		{"a call cut short", `{"tool_input": {"command": "gh pr merge`, "merge", "C", "exit 0", ""},
		{"a refusal", hookInput(s.project, "gh pr merge 7"), "merge", "C", "printf '" + refusal + "' >&2\nexit 2", refusal},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			bin := filepath.Join(t.TempDir(), "swarm")
			hookProgram(t, bin, "#!/bin/sh\n{ echo \"$@\"; echo \"${LC_ALL-unset}\"; cat; } > \"$0.got\"\n"+c.exit+"\n")
			env := []string{"SWARMDEV_BIN=" + bin}
			if c.lc != "unset" {
				env = append(env, "LC_ALL="+c.lc)
			}
			code, got, _ := s.run(t, s.repo, c.input, env...)
			hookWant(t, c.input, code, got, c.want)
			saw, err := os.ReadFile(bin + ".got")
			hookMust(t, err)
			if want := "_guard " + c.says + " " + s.repo + "\n" + c.lc + "\n" + c.input + "\n"; string(saw) != want {
				t.Errorf("the binary got %q, want %q", saw, want)
			}
		})
	}
}

// bash 3.2's ${x//...} takes minutes on a 3 MB call, and glibc's regex seconds in a UTF-8 locale. CPU time,
// since wall time on a loaded machine measures the machine.
func TestHookReadsABigCall(t *testing.T) {
	t.Parallel()
	s := hookNew(t)
	const size = 3_000_000
	for _, c := range []struct{ name, command, what string }{
		{"a 3 MB refusal", "git reset --hard # " + strings.Repeat("x", size), hookGit},
		{"a 3 MB pass", "ls # " + strings.Repeat("git ", size/4), ""},
		{"a word through 6,000 quotes", "git st" + strings.Repeat("'", 6000) + "ash", hookGit},
	} {
		want := ""
		if c.what != "" {
			want = hookLine(hookNoCause, c.what, hookBinFix)
		}
		code, got, cpu := s.run(t, s.repo, hookInput(s.project, c.command), hookNone, hookAgent, "LC_ALL=en_US.UTF-8")
		hookWant(t, c.name, code, got, want)
		t.Logf("%s took %v of CPU", c.name, cpu)
		if cpu > hookCPU {
			t.Errorf("%s took %v of CPU, want at most %v", c.name, cpu, hookCPU)
		}
	}
}

// hooks.json is strict JSON and names files that exist. Its Bash and Monitor calls run merge-guard.sh, as
// Claude Code before 2.1.314 runs a hook on Bash alone on no Monitor command. Each hook that reports a state
// or reminds the lead has a timeout, a number, long enough for a loaded machine.
func TestHooksJSON(t *testing.T) {
	t.Parallel()
	repo := filepath.Join("..", "..")
	f, err := os.Open(filepath.Join(repo, "hooks", "hooks.json"))
	hookMust(t, err)
	defer func() { _ = f.Close() }()
	var file struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct {
				Command string
				Timeout any
			}
		}
	}
	dec := json.NewDecoder(f)
	hookMust(t, dec.Decode(&file))
	if _, err := dec.Token(); err != io.EOF {
		t.Errorf("hooks.json holds more than one value: %v", err)
	}
	seen := map[string]int{}
	for event, groups := range file.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				path, ok := strings.CutPrefix(h.Command, `"${CLAUDE_PLUGIN_ROOT}/`)
				path, _, closed := strings.Cut(path, `"`)
				if _, err := os.Stat(filepath.Join(repo, path)); !ok || !closed || err != nil {
					t.Errorf("%s runs %s, which names no file of the plugin: %v", event, h.Command, err)
				}
				name := filepath.Base(path)
				if event == "PreToolUse" && name == "merge-guard.sh" {
					for tool := range strings.SplitSeq(g.Matcher, "|") {
						seen[tool]++
					}
				}
				if name != "agent-state.sh" && name != "user-caught-reminder.sh" {
					continue
				}
				seen[name]++
				if n, ok := h.Timeout.(float64); !ok || n < hookMin {
					t.Errorf("%s's %s has the timeout %#v, want a number of %d or more", event, name, h.Timeout, hookMin)
				}
			}
		}
	}
	for _, name := range []string{"Bash", "Monitor", "agent-state.sh", "user-caught-reminder.sh"} {
		if seen[name] == 0 {
			t.Errorf("hooks.json runs no hook for %s", name)
		}
	}
}

// fieldsNameMax is the guard's own copy, as a protected package may not import internal/report.
func TestFieldsNameMaxIsTheReports(t *testing.T) {
	if fieldsNameMax != report.AgentNameMax {
		t.Errorf("fieldsNameMax is %d, report.AgentNameMax %d", fieldsNameMax, report.AgentNameMax)
	}
}
