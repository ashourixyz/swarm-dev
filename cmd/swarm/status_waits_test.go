package main

// status's login: and board PR rows under Waiting on you (status_waits.go), over status_test.go's fixture.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// statusWaitsSession is the session agent a1 has on record.
const statusWaitsSession = "33333333-4444-5555-6666-777777777777"

// statusWaitsAnswered is an entry of work after the login was renewed.
const statusWaitsAnswered = `{"type":"assistant","timestamp":"2026-10-13T17:00:00.000Z","message":{"content":[]}}` + "\n"

// statusWaitsOf is the rows under Waiting on you in out, less status's closing line.
func statusWaitsOf(t *testing.T, out string) string {
	t.Helper()
	_, rest, ok := strings.Cut(out, "\nWaiting on you\n")
	rows, _, _ := strings.Cut(rest, "\n\n")
	if !ok {
		t.Fatalf("status printed no Waiting on you section:\n%s", out)
	}
	return strings.TrimSuffix(rows, "\n"+statusWaitingEnd)
}

// statusWaitsLoginAge is a login: row's end: how long ago the fixture's login failed, and the agent's pane.
func statusWaitsLoginAge() string {
	return ", waiting " + next.WaitAgeWords(time.Date(2026, 10, 13, 15, 45, 31, 0, time.UTC), clock.Real()) + ", pane w:p1"
}

// statusWaitsLoginFx is the fixture with agent a1 idle in this project's pane w:p1, its session's log
// ending on a failed login, and no provider set. It gives the log's path too.
func statusWaitsLoginFx(t *testing.T) (statusTestFx, string) {
	t.Helper()
	fx := statusTestSetup(t, true, "120")
	t.Setenv(agentenv.UseBedrock, "")
	t.Setenv(agentenv.UseFoundry, "")
	closeTestWrite(t, fx.root+"/bin/herdr", strings.Replace(statusTestHerdr, `{"result":{"panes":[]}}`, `{"result":{"panes":[{"pane_id":"w:p1"}]}}`, 1))
	closeTestWrite(t, fx.root+"/bin/claude", "#!/bin/sh\necho '[{\"sessionId\":\""+statusWaitsSession+"\",\"status\":\"idle\"}]'\n")
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tconduct\ta1\tclaude\topus\thigh\t"+statusWaitsSession+"\n")
	expired, err := os.ReadFile("../../tests/fixtures/login-expired.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	log := fx.root + "/claude/projects/p/" + statusWaitsSession + ".jsonl"
	nextArmsWrite(t, log, string(expired))
	return fx, log
}

// An agent stopped on an expired login waits on the user, with the exit for its provider: /login on a
// subscription, and on Bedrock and Foundry a fresh session, since /login renews no token. If status read no
// logins, kept the row once the log went on, or gave every provider one exit, this goes red.
func TestStatusWaitsLogin(t *testing.T) {
	fx, log := statusWaitsLoginFx(t)
	const fresh = ", exit: start a1 again by the restart rule in commands/swarm.md, which closes its pane first"
	for _, c := range []struct{ name, env, want string }{
		{"a subscription", "", "  login: a1, its login expired, exit: the user runs /login, then swarm.sh tell a1 resume <file>"},
		{"Bedrock", agentenv.UseBedrock, "  login: a1, its login expired (the Bedrock token, which only a fresh session renews)" + fresh},
		{"Foundry", agentenv.UseFoundry, "  login: a1, its login expired (the Foundry token, which only a fresh session renews)" + fresh},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.env != "" {
				t.Setenv(c.env, "1")
			}
			if got := statusWaitsOf(t, fx.run(t).out); got != c.want+statusWaitsLoginAge() {
				t.Errorf("Waiting on you is\n%s\nwant\n%s", got, c.want+statusWaitsLoginAge())
			}
		})
	}
	t.Run("a builder on Bedrock whose story is not ready", func(t *testing.T) {
		t.Setenv(agentenv.UseBedrock, "1")
		nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tcode\ta1\tclaude\topus\thigh\t"+statusWaitsSession+"\n")
		got := statusWaitsOf(t, fx.run(t).out)
		want := "  login: a1, its login expired (the Bedrock token, which only a fresh session renews), exit: tell the user: no login command " +
			"renews a Bedrock token, and no command starts a fresh session for a builder whose story is not ready" + statusWaitsLoginAge()
		if got != want {
			t.Errorf("Waiting on you is\n%s\nwant\n%s", got, want)
		}
	})
	t.Run("once the log goes on", func(t *testing.T) {
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		nextArmsWrite(t, log, string(b)+statusWaitsAnswered)
		if got := statusWaitsOf(t, fx.run(t).out); got != "  nothing" {
			t.Errorf("Waiting on you is\n%s\nwant nothing", got)
		}
	})
}

// A login status could not check is a row that says so. If a failed claude read, an answer that is no list,
// or a herdr list that did not come gave no row, the section would say nothing waits: this goes red.
// Outside herdr one row says it of the questions and the logins both.
func TestStatusWaitsLoginUnchecked(t *testing.T) {
	fx, _ := statusWaitsLoginFx(t)
	for _, c := range []struct{ name, prog, body, want string }{
		{"claude fails", "claude", "#!/bin/sh\nexit 3\n", "  login: not checked: claude agents failed: exit status 3"},
		{"claude gives no list", "claude", "#!/bin/sh\necho '{}'\n", "  login: not checked: claude agents gave no session list"},
		{"herdr gives no pane list", "herdr", strings.Replace(statusTestHerdr, `"pane list") echo '{"result":{"panes":[]}}'`, `"pane list") exit 1`, 1),
			"  login: not checked: herdr gave no agent or pane list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			closeTestWrite(t, fx.root+"/bin/"+c.prog, c.body)
			if got := statusWaitsOf(t, fx.run(t).out); got != c.want {
				t.Errorf("Waiting on you is\n%s\nwant\n%s", got, c.want)
			}
		})
	}
	t.Run("outside herdr", func(t *testing.T) {
		t.Setenv(nextEnvHerdr, "")
		if got := statusWaitsOf(t, fx.run(t).out); got != waitsOutside {
			t.Errorf("Waiting on you is\n%s\nwant\n%s", got, waitsOutside)
		}
	})
}

// statusWaitsBoth is what status lists under Waiting on you and what swarm.sh waits prints.
func statusWaitsBoth(t *testing.T, fx statusTestFx) map[string]string {
	t.Helper()
	return map[string]string{"status": statusWaitsOf(t, fx.run(t).out), "waits": waitsTestRun(t, fx)}
}

// statusWaitsLoginStubs makes the fixture's gh and claude answer the login check with gh and claude, a line of sh
// each. They log every call to login-calls, a login check's with its GH_TOKEN, and answer nothing else. A check has
// no variable of the fixture's, so they name its folder themselves.
func statusWaitsLoginStubs(t *testing.T, fx statusTestFx, gh, claude string) {
	t.Helper()
	for name, c := range map[string]struct{ args, answer, rest string }{
		"gh":     {strings.Join(storyLoginsGh, " "), gh, "exit 1"},
		"claude": {"auth status --json", claude, "echo '[]'"},
	} {
		closeTestWrite(t, fx.root+"/bin/"+name, "#!/bin/sh\nif [ \"$*\" = '"+c.args+"' ]; then\n  echo \""+name+" token=$GH_TOKEN\" >> '"+fx.root+
			"/login-calls'\n  "+c.answer+"\nfi\n"+c.rest+"\n")
	}
}

// statusWaitsLoginEnv takes what a login check goes by out of the test's environment: a token, and each switch to a
// provider, which the session that runs the tests may have on.
func statusWaitsLoginEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GH_TOKEN", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_USE_VERTEX"} {
		t.Setenv(name, "") // back as it was once the test ends
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

// statusWaitsLogins is the login checks in the fixture since the last ask, in order.
func statusWaitsLogins(t *testing.T, fx statusTestFx) string {
	t.Helper()
	calls, err := os.ReadFile(fx.root + "/login-calls")
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err = errors.Join(err, os.Remove(fx.root+"/login-calls")); err != nil {
		t.Fatal(err)
	}
	return string(calls)
}

// A login that stopped a build and that its check cannot tell of is one row on both lists, in herdr and out of it,
// and costs each list one check. With no row neither list checks a login. If either list left .swarm/logins out,
// lost its age or its exit, or checked a login that stopped nothing, this goes red.
func TestStatusWaitsLoginFile(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	statusWaitsLoginEnv(t)
	statusWaitsLoginStubs(t, fx, storyLoginsGhOff, "exit 1")
	_ = statusWaitsBoth(t, fx)
	nextArmsWrite(t, fx.proj+"/.swarm/logins", "")
	_ = statusWaitsBoth(t, fx)
	if got := statusWaitsLogins(t, fx); got != "" {
		t.Errorf("with no row the two checked\n%s\nwant no check", got)
	}
	ago := func(h int) string { return clock.Real().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339) }
	nextArmsWrite(t, fx.proj+"/.swarm/logins", "gh\t"+ago(4)+"\nClaude\t"+ago(50)+"\n")
	const want = "  login: gh, expired or missing, so no build starts, exit: gh auth login, waiting 4 h\n" +
		"  login: Claude, expired or missing, so no build starts, exit: /login, waiting 2 d"
	for name, got := range statusWaitsBoth(t, fx) {
		if rows := strings.TrimSuffix(strings.TrimPrefix(got, waitsHeading+"\n"), "\n"); rows != want {
			t.Errorf("%s lists\n%s\nwant\n%s", name, rows, want)
		}
	}
	if got, want := statusWaitsLogins(t, fx), strings.Repeat("gh token=\nclaude token=\n", 2); got != want {
		t.Errorf("with two rows the two lists checked\n%s\nwant\n%s", got, want)
	}
	t.Setenv(nextEnvHerdr, "")
	for name, got := range statusWaitsBoth(t, fx) {
		if !strings.Contains(got, waitsOutside+"\n"+want) {
			t.Errorf("outside herdr %s lists\n%s\nwant in it\n%s", name, got, want)
		}
	}
}

// A login's row leaves both lists and .swarm/logins once its check passes, or once no start here checks it, and the
// list says so on stderr. It stays while the login is bad, and when the check cannot tell: offline, cut at the
// deadline, or without the token its story names. If the lists ran no check, as they once did, took a failed check
// for a pass, kept an unused login, or checked with another environment than the builder's, a case goes red.
func TestStatusWaitsLoginClears(t *testing.T) {
	const (
		ghWorks     = "swarm: the gh login works again, so it is off the list\n"
		claudeWorks = "swarm: the Claude login works again, so it is off the list\n"
		unused      = "swarm: no build here uses the Claude login, so it is off the list\n"
		ghGone      = `printf 'HTTP/2.0 200 OK\r\n'; exit 0`
		since       = "\t2026-12-31T10:00:00Z"
	)
	for _, c := range []struct {
		name, row, gh, claude, env string
		said, calls                string // "" in said: the row stays
	}{
		{name: "gh works again", row: "gh" + since, gh: ghGone, said: ghWorks, calls: "gh token=\n"},
		{name: "gh is still bad", row: "gh" + since, gh: storyLoginsGhBad, calls: "gh token=\n"},
		{name: "gh has no login", row: "gh" + since, gh: "exit 4", calls: "gh token=\n"},
		{name: "gh is offline", row: "gh" + since, gh: storyLoginsGhOff, calls: "gh token=\n"},
		{name: "a token in this session alone", row: "gh" + since, gh: ghGone, env: "GH_TOKEN=made-up", said: ghWorks, calls: "gh token=\n"},
		{name: "the token its story names", row: "gh" + since + "\ttok", gh: ghGone, env: "GH_TOKEN=made-up", said: ghWorks, calls: "gh token=made-up\n"},
		{name: "its story's token is not set here", row: "gh" + since + "\ttok", gh: ghGone},
		{name: "its story is gone", row: "gh" + since + "\tgone", gh: ghGone, said: ghWorks, calls: "gh token=\n"},
		{name: "Claude works again", row: "Claude" + since, claude: storyLoginsClaudeFine, said: claudeWorks, calls: "claude token=\n"},
		{name: "Claude is still bad", row: "Claude" + since, claude: storyLoginsClaudeBad, calls: "claude token=\n"},
		{name: "on Bedrock", row: "Claude" + since, claude: storyLoginsClaudeBad, env: "CLAUDE_CODE_USE_BEDROCK=1", said: unused},
		{name: "on Bedrock, without its story's token", row: "Claude" + since + "\ttok", env: "CLAUDE_CODE_USE_BEDROCK=1", said: unused},
		{name: "on Vertex", row: "Claude" + since, claude: storyLoginsClaudeBad, env: "CLAUDE_CODE_USE_VERTEX=1", said: unused},
	} {
		for _, list := range []string{"waits", "status"} {
			t.Run(c.name+", "+list, func(t *testing.T) {
				fx := statusTestSetup(t, true, "120")
				statusWaitsLoginEnv(t)
				if name, value, ok := strings.Cut(c.env, "="); ok {
					t.Setenv(name, value)
				}
				statusWaitsLoginStubs(t, fx, c.gh, c.claude)
				nextArmsWrite(t, fx.proj+"/docs/stories/tok.md", "---\nstatus: blocked\nkind: code\ndepends_on: [s1]\nenv: [GH_TOKEN]\n---\n\n# tok\n")
				nextArmsWrite(t, fx.proj+"/.swarm/logins", c.row+"\n")
				var out, errs string
				if list == "waits" {
					var o, e bytes.Buffer
					if code := waitsCmd(fx.call(t, &o, &e)); code != 0 {
						t.Errorf("waits exited %d", code)
					}
					out, errs = o.String(), e.String()
				} else {
					r := fx.run(t)
					out, errs = r.out, r.errs
				}
				kept := c.row + "\n"
				if c.said != "" {
					kept = ""
				}
				if got := strings.Contains(out, "so no build starts"); got != (kept != "") {
					t.Errorf("the row is listed: %v, want %v:\n%s", got, kept != "", out)
				}
				if errs != c.said {
					t.Errorf("it said %q, want %q", errs, c.said)
				}
				if file, err := os.ReadFile(fx.proj + "/.swarm/logins"); err != nil || string(file) != kept {
					t.Errorf(".swarm/logins holds %q, %v; want %q", file, err, kept)
				}
				if got := statusWaitsLogins(t, fx); got != c.calls {
					t.Errorf("it checked %q, want %q", got, c.calls)
				}
			})
		}
	}
}

// A check that the report's deadline cuts keeps its row, and the list names the check it cut. If the check ran on
// past the deadline, or went unsaid, this goes red.
func TestStatusWaitsLoginCut(t *testing.T) {
	fx := statusTestSetup(t, true, "2")
	statusWaitsLoginStubs(t, fx, "exec sleep 60", "")
	nextArmsWrite(t, fx.proj+"/.swarm/logins", "gh\t2026-12-31T10:00:00Z\n")
	began := clock.Real()
	got := waitsTestRun(t, fx)
	if took := clock.Real().Sub(began); took > storyLoginsBound {
		t.Errorf("waits took %v with a deadline of 2 s", took)
	}
	if !strings.Contains(got, "  login: gh, expired or missing, so no build starts, ") || !strings.Contains(got, statusWaitsLoginRead) {
		t.Errorf("waits printed\n%s\nwant gh's row, and its check among those skipped", got)
	}
}

// A refusal that a start records while the check of an older row runs stays, on the list and in the file. If the check's
// pass dropped it, a login that stops builds would go unsaid: this goes red.
func TestStatusWaitsLoginReplaced(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	statusWaitsLoginEnv(t)
	const newer = "gh\t2026-12-31T12:00:00Z"
	statusWaitsLoginStubs(t, fx, "printf '"+newer+"\\n' > '"+fx.proj+"/.swarm/logins'; "+storyLoginsGhFine, "")
	nextArmsWrite(t, fx.proj+"/.swarm/logins", "gh\t2026-12-31T10:00:00Z\n")
	var out, errs bytes.Buffer
	if code := waitsCmd(fx.call(t, &out, &errs)); code != 0 || !strings.Contains(out.String(), "  login: gh, expired or missing, so no build starts, ") {
		t.Errorf("waits exited %d and printed\n%s\nwant the newer row", code, out.String())
	}
	if file, err := os.ReadFile(fx.proj + "/.swarm/logins"); err != nil || string(file) != newer+"\n" {
		t.Errorf(".swarm/logins holds %q, %v; want %q", file, err, newer+"\n")
	}
}

// A row whose file another process has locked stays, with a warning, and the list ends by its deadline. If the wait for
// the lock took its own 10 seconds, this goes red. On a machine so slow that the check itself is cut, the list names
// it in the warning's place.
func TestStatusWaitsLoginLocked(t *testing.T) {
	fx := statusTestSetup(t, true, "6")
	statusWaitsLoginEnv(t)
	statusWaitsLoginStubs(t, fx, storyLoginsGhFine, "")
	nextArmsWrite(t, fx.proj+"/.swarm/logins", "gh\t2026-12-31T10:00:00Z\n")
	if err := os.Mkdir(fx.proj+"/.swarm/logins.lock", 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	began := clock.Real()
	code := waitsCmd(fx.call(t, &out, &errs))
	if took := clock.Real().Sub(began); code != 0 || took > storyLoginsBound {
		t.Errorf("waits exited %d after %v with a deadline of 6 s", code, took)
	}
	if !strings.Contains(out.String(), "  login: gh, expired or missing, so no build starts, ") ||
		!strings.Contains(errs.String(), "swarm: .swarm/logins could not be brought up to date (") && !strings.Contains(out.String(), statusWaitsLoginRead) {
		t.Errorf("waits printed\n%s\nand said\n%s\nwant gh's row and the warning", out.String(), errs.String())
	}
}

// A .swarm/logins that cannot be read is a row that says so, with its exit. If it were taken as empty, a login that
// stops every build would wait unseen: this goes red.
func TestStatusWaitsLoginFileUnread(t *testing.T) {
	fx := statusTestSetup(t, true, "120")
	for _, c := range []struct {
		name, why string
		make      func()
	}{
		{"a line that is none", "line 1 is not a login and a time", func() { nextArmsWrite(t, fx.proj+"/.swarm/logins", "gh\n") }},
		{"a folder", "read " + fx.proj + "/.swarm/logins: is a directory", func() { // a read of it fails, for root too
			if err := errors.Join(os.Remove(fx.proj+"/.swarm/logins"), os.Mkdir(fx.proj+"/.swarm/logins", 0o755)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.make()
			want := "  login: not checked: .swarm/logins cannot be read: " + c.why + ", exit: remove the file, and the next start writes it again"
			for name, got := range statusWaitsBoth(t, fx) {
				if rows := strings.TrimSuffix(strings.TrimPrefix(got, waitsHeading+"\n"), "\n"); rows != want {
					t.Errorf("%s lists\n%s\nwant\n%s", name, rows, want)
				}
			}
		})
	}
}

// A builder of a ready story that stopped on an expired login is on both lists, with its pane. If loginRows left
// builders out, a build that stopped would wait unseen: this goes red.
func TestStatusWaitsLoginBuilder(t *testing.T) {
	fx, _ := statusWaitsLoginFx(t)
	nextArmsWrite(t, fx.proj+"/docs/stories/a1.md", "---\nstatus: ready\nkind: code\n---\n\n# a1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tcode\ta1\tclaude\topus\thigh\t"+statusWaitsSession+"\n")
	want := "  login: a1, its login expired, exit: the user runs /login, then swarm.sh tell a1 resume <file>" + statusWaitsLoginAge()
	for name, got := range statusWaitsBoth(t, fx) {
		if !strings.Contains("\n"+got+"\n", "\n"+want+"\n") {
			t.Errorf("%s lists\n%s\nwant in it\n%s", name, got, want)
		}
	}
}

// statusWaitsRepo is the fixture as a real repo with an origin: main pushed with board, its epics under the
// HLDs hm (grants merge), hn (grants nothing), hr (grants release) and plan (due a plan), and tag v1.0.0.
type statusWaitsRepo struct {
	statusTestFx
	url  string // the start of a PR's URL
	base string // base_branches, "" for origin's default
}

// statusWaitsBoard is main's board and plugin.json.
var statusWaitsBoard = map[string]string{
	"docs/hld/hm.md":             "---\nstatus: agreed\ngrants: [merge]\n---\n\n# hm\n\n## Epics\n\n- [em](../epics/em.md)\n",
	"docs/hld/hn.md":             "---\nstatus: agreed\n---\n\n# hn\n\n## Epics\n\n- [en](../epics/en.md)\n",
	"docs/hld/hr.md":             "---\nstatus: agreed\ngrants: [release]\n---\n\n# hr\n\n## Epics\n\n- [er](../epics/er.md)\n",
	"docs/hld/plan.md":           "---\nstatus: agreed\n---\n\n# plan\n\n## Epics\n",
	"docs/epics/em.md":           "---\nstatus: active\nhld: hm\n---\n\n# em\n",
	"docs/epics/en.md":           "---\nstatus: active\nhld: hn\n---\n\n# en\n",
	"docs/epics/er.md":           "---\nstatus: active\nhld: hr\n---\n\n# er\n",
	"docs/stories/er1.md":        "---\nstatus: ready\nkind: code\nepic: er\n---\n\n# er1\n",
	".claude-plugin/plugin.json": `{"name": "p", "version": "1.0.0", "repository": "https://github.com/x/p"}` + "\n",
}

// statusWaitsRepoFx makes the repo.
func statusWaitsRepoFx(t *testing.T) statusWaitsRepo {
	t.Helper()
	fx := statusWaitsRepo{statusTestFx: statusTestSetup(t, true, "120")}
	fx.url = "https://github.com/" + storyprs.OriginRepo(fx.root+"/origin.git") + "/pull/"
	for p, body := range statusWaitsBoard {
		nextArmsWrite(t, fx.proj+"/"+p, body)
	}
	nextArmsWrite(t, fx.proj+"/.gitignore", ".swarm/\n")
	fx.git(t, "init", "-q", "--bare", "-b", "main", fx.root+"/origin.git")
	fx.git(t, "checkout", "-q", "-b", "main")
	fx.commit(t, fx.proj, "the board")
	fx.git(t, "tag", "v1.0.0")
	fx.git(t, "push", "-q", "origin", "main")
	fx.git(t, "remote", "set-head", "origin", "main")
	return fx
}

// git runs git in the project.
func (fx statusWaitsRepo) git(t *testing.T, args ...string) {
	t.Helper()
	nextArmsRun(t, fx.nextArmsFx, "git", args...)
}

// commit commits all of the worktree at dir.
func (fx statusWaitsRepo) commit(t *testing.T, dir, subject string) {
	t.Helper()
	fx.git(t, "-C", dir, "add", "-A")
	fx.git(t, "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", subject)
}

// branch makes branch from main with file changed to body, in a worktree beside the project as board-pr
// names it, and pushes it when pushed.
func (fx statusWaitsRepo) branch(t *testing.T, branch, file, body string, pushed bool) {
	t.Helper()
	dir := fx.proj + "-wt/_" + strings.ReplaceAll(branch, "/", "-")
	fx.git(t, "worktree", "add", "-q", "-b", branch, dir, "origin/main")
	nextArmsWrite(t, dir+"/"+file, body)
	fx.commit(t, dir, branch)
	if pushed {
		fx.git(t, "push", "-q", "origin", branch)
	}
}

// row is a branch's row.
func (fx statusWaitsRepo) row(branch string) string {
	return "  board PR open: " + branch + ", " + strings.TrimSuffix(fx.url, "/pull/") + "/pulls?q=is:open+head:" + branch +
		", waiting 1 min (ready: not checked)"
}

// wire is a status run over the project with the merge setting given and base_branches fx.base, started, its errors going to errs.
func (fx statusWaitsRepo) wire(t *testing.T, merge string, errs *bytes.Buffer) *statusWire {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	s := &statusWire{c: &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: errs, store: store.Files{},
		frame: frame{home: checkout, project: fx.proj, board: fx.proj + "/docs", boardRel: "docs/", boardInRepo: true, agentKinds: "code docs chore",
			env: statusArmsFrameEnv(fx.nextArmsFx), eventsLog: fx.proj + "/.swarm/events.tsv", settings: []setting{{key: "merge", value: merge}, {key: "base_branches", value: fx.base}}}}}
	if _, err := s.start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.end)
	return s
}

// boardRows is the board PR rows status's waiting gives under the merge setting. A gh call or a line on
// stderr fails the test.
func (fx statusWaitsRepo) boardRows(t *testing.T, merge string) string {
	t.Helper()
	nextArmsWrite(t, fx.root+"/calls.log", "")
	var errs bytes.Buffer
	var rows []string
	for l := range strings.SplitSeq(fx.wire(t, merge, &errs).waiting(`{"result":{"agents":[]}}`), "\n") {
		if strings.HasPrefix(l, "  board PR") {
			rows = append(rows, l)
		}
	}
	calls, err := os.ReadFile(fx.root + "/calls.log")
	if err != nil || strings.Contains(string(calls), "gh ") || errs.Len() > 0 {
		t.Errorf("waiting called\n%s(%v)\nand said %q; want no gh and nothing", calls, err, errs.String())
	}
	return strings.Join(rows, "\n")
}

// statusWaitsStory is a story file under epic, with extra front matter.
func statusWaitsStory(epic, extra string) string {
	return "---\nstatus: ready\nkind: code\nepic: " + epic + "\n" + extra + "---\n\n# s\n"
}

// Under merge = human an open board or release PR is the user's to merge, and status says so with a link.
// If a branch origin lacks were listed, one with no worktree, one WaitingOnUser has a row for, one whose PR
// ended, or a branch of another kind, or a name used again were left out for its earlier PR's end, this goes
// red.
func TestStatusWaitsBoardPR(t *testing.T) {
	fx := statusWaitsRepoFx(t)
	const story = "docs/stories/n1.md"
	fx.branch(t, "board/scope-en", story, statusWaitsStory("en", ""), true)
	fx.branch(t, "release/v1.1.0", ".claude-plugin/plugin.json", `{"version": "1.1.0"}`, true)
	fx.branch(t, "board/unpushed", story, statusWaitsStory("en", ""), false)
	fx.branch(t, "story/n1", story, statusWaitsStory("en", ""), true)
	fx.branch(t, "release/notes", story, statusWaitsStory("en", ""), true)
	fx.branch(t, "board/ended", story, statusWaitsStory("en", ""), true)
	fx.branch(t, "board/gone", story, statusWaitsStory("en", ""), true)
	fx.git(t, "worktree", "remove", fx.proj+"-wt/_board-gone")
	fx.branch(t, "board/reused", story, statusWaitsStory("en", ""), true)
	tip := nextArmsRun(t, fx.nextArmsFx, "git", "rev-parse", "origin/board/ended")
	nextArmsWrite(t, fx.proj+"/.swarm/pr-ends.tsv", "board/ended\tMERGED\t"+fx.url+"4\t"+strings.TrimSpace(tip)+"\n"+
		"board/reused\tMERGED\t"+fx.url+"5\t"+strings.Repeat("a", 40)+"\n")
	// The HLD plan is due its plan, so WaitingOnUser has the row for board/plan-plan.
	fx.branch(t, "board/plan-plan", story, statusWaitsStory("en", ""), true)
	want := fx.row("board/reused") + "\n" + fx.row("board/scope-en") + "\n" + fx.row("release/v1.1.0")
	if got := fx.boardRows(t, "human"); got != want {
		t.Errorf("the board PR rows are\n%s\nwant\n%s", got, want)
	}
	_, link, _ := strings.Cut(strings.TrimSuffix(fx.row("board/plan-plan"), ", waiting 1 min (ready: not checked)"), ", ")
	if got, rows := statusWaitsOf(t, fx.run(t).out), "  plan PR awaiting merge: plan, waiting 1 min, "+link+" (ready: not checked)\n"+want; got != rows && !strings.HasSuffix(got, "\n"+rows) {
		t.Errorf("status's Waiting on you is\n%s\nwant it to end\n%s", got, rows)
	}
}

// An HLD's grants make a PR the swarm's, as swarm.sh grants says. If the merge setting alone decided, or a
// PR of an HLD with no grant, of two HLDs, of a file that is no story, or one that changes a costs: line
// were the swarm's, this goes red. So for a release: every story since the tag is under a release grant.
func TestStatusWaitsBoardPRGrants(t *testing.T) {
	fx := statusWaitsRepoFx(t)
	fx.branch(t, "board/a-granted", "docs/stories/m1.md", statusWaitsStory("em", ""), true)
	fx.branch(t, "board/b-no-grant", "docs/stories/n1.md", statusWaitsStory("en", ""), true)
	fx.branch(t, "board/c-costs", "docs/stories/m2.md", statusWaitsStory("em", "costs: money\n"), true)
	fx.branch(t, "board/d-other-file", "README.md", "# p\n", true)
	fx.branch(t, "board/e-moved", "docs/epics/em.md", strings.Replace(statusWaitsBoard["docs/epics/em.md"], "hm", "hn", 1), true)
	fx.branch(t, "release/v1.0.1", ".claude-plugin/plugin.json", `{"version": "1.0.1"}`, true)
	rest := fx.row("board/b-no-grant") + "\n" + fx.row("board/c-costs") + "\n" + fx.row("board/d-other-file") + "\n" + fx.row("board/e-moved")
	if got, want := fx.boardRows(t, "human"), rest+"\n"+fx.row("release/v1.0.1"); got != want {
		t.Errorf("with no story merged since the tag the board PR rows are\n%s\nwant\n%s", got, want)
	}
	fx.git(t, "rm", "-q", "docs/stories/er1.md")
	fx.commit(t, fx.proj, "Build er1 (#2)")
	fx.git(t, "push", "-q", "origin", "main")
	if got := fx.boardRows(t, "human"); got != rest {
		t.Errorf("once a story whose HLD grants release merged the board PR rows are\n%s\nwant\n%s", got, rest)
	}
}

// Under merge = agent a board PR is the swarm's until merge holds it. If one with no hold had a row, or the
// row outlived a later merge line, a freeze only the lead lifts, the user's merge or the PR's end, or a PR
// whose number starts as another's ended it, this goes red.
func TestStatusWaitsBoardPRHeld(t *testing.T) {
	fx := statusWaitsRepoFx(t)
	fx.branch(t, "board/scope-en", "docs/stories/n1.md", statusWaitsStory("en", ""), true)
	line := func(pr, outcome string) string {
		return "2026-12-30T13:02:41Z\tmerge\t" + fx.url + pr + "\tw1:p1\t" + outcome + " ~~ version=0.51.2\n"
	}
	hold := line("33", "held: "+fx.url+"33 changes a costs: line in docs/stories/n1.md; the user merges it")
	row := "  board PR open: " + fx.url + "33, waiting " +
		next.WaitAgeWords(time.Date(2026, 12, 30, 13, 2, 41, 0, time.UTC), clock.Real()) + " (ready: not checked)"
	for _, c := range []struct{ name, events, ends, want string }{
		{"no merge line", "", "", ""},
		{"held", hold, "", row},
		{"held for a story, by its slug", strings.Replace(hold, "\t"+fx.url+"33\t", "\tn1\t", 1), "", ""},
		{"merged after the hold", hold + line("33", "ok"), "", ""},
		{"held for a release freeze", line("33", "held: release freeze for v1 since 2026; rerun this merge after the lead lifts it"), "", ""},
		{"ended", hold, "board/other\tCLOSED\t" + fx.url + "33\t" + strings.Repeat("a", 40) + "\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", c.events)
			nextArmsWrite(t, fx.proj+"/.swarm/pr-ends.tsv", c.ends)
			if got := fx.boardRows(t, "agent"); got != c.want {
				t.Errorf("the board PR rows are\n%s\nwant\n%s", got, c.want)
			}
		})
	}
	nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", hold)
	nextArmsWrite(t, fx.proj+"/.swarm/pr-ends.tsv", "")
	// With base_branches = dev the PR goes into dev, so its merge is read there.
	fx.git(t, "push", "-q", "origin", "main:dev")
	for _, c := range []struct{ name, subject, want string }{
		{"PR 333 merged", "Plan en, after #33 (#333)", row},
		{"the user merged it", "Plan en (#33)", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx.commit(t, fx.proj, c.subject)
			fx.git(t, "push", "-q", "origin", "main")
			fx.base = ""
			if got := fx.boardRows(t, "agent"); got != c.want {
				t.Errorf("the board PR rows are\n%s\nwant\n%s", got, c.want)
			}
			fx.base = "dev main"
			if got := fx.boardRows(t, "agent"); got != row {
				t.Errorf("before dev has the commit the board PR rows are\n%s\nwant\n%s", got, row)
			}
			fx.git(t, "push", "-q", "origin", "main:dev")
			if got := fx.boardRows(t, "agent"); got != c.want {
				t.Errorf("once dev has the commit the board PR rows are\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// next's gate and the lead queue go by WaitingOnUser. If either new row were added there, they would name a
// wait they never did: this goes red.
func TestStatusWaitsNotNext(t *testing.T) {
	fx := statusWaitsRepoFx(t)
	fx.branch(t, "board/scope-en", "docs/stories/n1.md", statusWaitsStory("en", ""), true)
	var errs bytes.Buffer
	s := fx.wire(t, "human", &errs)
	s.logins = statusWaitsNotRead("x")
	rows, err := s.w.wait().WaitingOnUser("", false)
	if got := strings.Join(rows, "\n"); err != nil || strings.Contains(got, "board PR open") || strings.Contains(got, "login:") {
		t.Errorf("WaitingOnUser gives\n%s\n%v; want neither a board PR nor a login", got, err)
	}
	if got := s.waiting(`{"result":{"agents":[]}}`); !strings.Contains(got, fx.row("board/scope-en")) {
		t.Errorf("status's waiting rows are\n%s\nwant the board PR's", got)
	}
}

// A merge Claude Code refused waits for the user's yes, so status and waits each give its PR one row, with the
// reason and the note's age, though the swarm merges the story's PRs itself. If WaitItems left the notes out,
// the row took the review's age, a note with no needs-user: line gave one, or a story that is done or off the
// board kept its own, this goes red.
func TestStatusWaitsRefusedMerge(t *testing.T) {
	fx := waitsTestFx(t)
	note := func(slug, more string) {
		t.Helper()
		file := fx.proj + "/.swarm/reviews/" + slug + ".stop.md"
		nextArmsWrite(t, file, "review-"+slug+" stopped on "+strings.Repeat("a", 40)+": the merge was denied\n"+more)
		at := clock.Real().Add(-2 * time.Hour)
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
	const line = next.WaitRefusedLine + " Undermining Oversight\n"
	const row = "refused merge: r " + waitsTestPR + ", Claude Code refused the swarm's merge, so it waits for your yes (Undermining Oversight), waiting 2 h"
	rows := func(when, want string) {
		t.Helper()
		for name, c := range map[string]struct{ out, want string }{
			"status": {statusWaitsOf(t, fx.run(t).out), strings.ReplaceAll(want, "END", waitsReady)},
			"waits":  {waitsTestRun(t, fx), strings.ReplaceAll(strings.ReplaceAll(want, "  refused", "  not ready: refused"), "END", waitsTestUnread)},
		} {
			var got []string
			for l := range strings.SplitSeq(strings.TrimSuffix(c.out, "\n"), "\n") {
				if strings.Contains(l, "/pull/") || strings.Contains(l, "refused") {
					got = append(got, l)
				}
			}
			if strings.Join(got, "\n") != c.want {
				t.Errorf("%s: %s gives the PR rows\n%s\nwant\n%s", when, name, strings.Join(got, "\n"), c.want)
			}
		}
	}
	note("r", line)
	note("gone", line)
	rows("a refused merge", "  "+row+"END")
	note("r", "")
	if got := waitsTestRun(t, fx); strings.Contains(got, "refused") || !strings.Contains(got, "awaiting your merge: r ") {
		t.Errorf("with no needs-user: line waits printed\n%s\nwant r's merge row", got)
	}
	note("r", line)
	nextArmsWrite(t, fx.proj+"/docs/stories/r.md", "---\nstatus: review\nkind: code\nprs: "+waitsTestPR+" "+waitsTestPR+"1\n---\n\n# r\n")
	if got := waitsTestRun(t, fx); strings.Count(got, "(Undermining Oversight), waiting 2 h") != 2 {
		t.Errorf("for a story of two PRs waits printed\n%s\nwant a row for each, with the note's age", got)
	}
	nextArmsWrite(t, fx.proj+"/docs/stories/r.md", "---\nstatus: done\nkind: code\nprs: "+waitsTestPR+"\n---\n\n# r\n")
	rows("the story done", "")
	if err := os.Remove(fx.proj + "/docs/stories/r.md"); err != nil {
		t.Fatal(err)
	}
	rows("the story off the board", "")
}
