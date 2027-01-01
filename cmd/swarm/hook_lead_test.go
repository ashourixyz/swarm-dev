package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// hookLeadClaim is a lead file's claim row by session, with its process.
func hookLeadClaim(session string, pid int, start string) string {
	return "claim\t" + session + "\t" + strconv.Itoa(pid) + "\t" + start + "\t2027-01-01T09:00:00Z\n"
}

// Both hooks, run as registered over the real git and ps, in a session s1 that started in start with its
// shell in cwd. The project is a git repo right under the parent folder. When the start folder is the
// parent, in no project, the project comes from cwd, and only when its lead file names s1 or s1's
// process: if the hooks stop looking from cwd, the first three cases go red; if they take a project whose
// lead is another session, or unknown, the silent cases do. Each refused folder holds a config and a lead
// file that names s1, so only its refusal keeps the hooks silent there. If cwd wins over a start folder
// inside a project, the last case goes red.
func TestHookLead(t *testing.T) {
	ps, err := herdr.Runner{}.Processes(leadfile.PsColumns, baseTestBound)
	if err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid()
	start, ok := leadfile.StartOf(ps, pid)
	if !ok {
		t.Fatalf("ps gives this process, %d, no start", pid)
	}
	mine := hookLeadClaim("s1", 0, "-")
	for _, tc := range []struct {
		name       string
		start, cwd string // under the parent folder; {p} is the project's name
		lead       string // the project's lead file, "" for none
		session    string // s1 when ""
		env        map[string]string
		speaks     bool
	}{
		{name: "started above the project, which this session leads", cwd: "{p}", lead: mine, speaks: true},
		{name: "and the shell in a folder inside it", cwd: "{p}/board", lead: mine, speaks: true},
		{name: "and led by this process under an older id", cwd: "{p}", lead: hookLeadClaim("s0", pid, start), speaks: true},
		{name: "another session leads", cwd: "{p}", lead: hookLeadClaim("s2", 0, "-")},
		{name: "another session took over from this one", cwd: "{p}", lead: mine + hookLeadClaim("s2", 0, "-")},
		{name: "another session led with this pid before it was reused", cwd: "{p}", lead: hookLeadClaim("s2", pid, "Sat Dec 13 10:00:00 2025")},
		{name: "no lead file", cwd: "{p}"},
		{name: "a lead file that cannot be read", cwd: "{p}", lead: mine + "claim\ts1\n"},
		{name: "an input whose session id is none", cwd: "{p}", lead: hookLeadClaim("s2", pid, start), session: " "},
		{name: "an agent's session", cwd: "{p}", lead: mine, env: map[string]string{"SWARM_AGENT": "builder-a"}},
		{name: "an agent's gh caller", cwd: "{p}", lead: mine, env: map[string]string{"SWARM_GH_CALLER": "builder-a"}},
		{name: "the shell in a linked worktree", cwd: "wt", lead: mine},
		{name: "the shell in a plugin copy", cwd: "config/plugins/cache/swarm-dev", lead: mine},
		{name: "started in a linked worktree", start: "wt", cwd: "{p}", lead: mine},
		{name: "started in a plugin copy", start: "config/plugins/cache/swarm-dev", cwd: "{p}", lead: mine},
		{name: "started inside the project, the shell in another this session leads", start: "{p}/board", cwd: "other", speaks: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newLeadStopFx(t, "hld big")
			parent := filepath.Dir(fx.project)
			at := func(dir string) string {
				return filepath.Join(parent, strings.Replace(dir, "{p}", filepath.Base(fx.project), 1))
			}
			t.Setenv("GIT_CEILING_DIRECTORIES", parent)
			baseGit(t, fx.project, "init", "-q")
			baseGit(t, fx.project, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "fixture")
			baseGit(t, fx.project, "worktree", "add", "-q", at("wt"))
			if tc.lead != "" {
				fx.leadStopLeads(t, tc.lead)
			}
			for _, dir := range []string{"wt", "other", "config/plugins/cache/swarm-dev"} {
				leadStopWrite(t, at(dir)+"/.claude/swarm/config", "")
				leadStopWrite(t, leadfile.Path(at(dir)), mine)
			}
			for name, value := range map[string]string{
				"CLAUDE_PROJECT_DIR": at(tc.start), "CLAUDE_CONFIG_DIR": at("config"), "HOME": fx.home,
				"CLAUDE_PID": strconv.Itoa(pid), "HERDR_ENV": "",
				"SWARM_AGENT": tc.env["SWARM_AGENT"], "SWARM_GH_CALLER": tc.env["SWARM_GH_CALLER"], "SWARM_PROJECT": "",
			} {
				t.Setenv(name, value)
			}
			session := tc.session
			if session == "" {
				session = "s1"
			}
			input := `{"session_id": "` + session + `", "cwd": "` + at(tc.cwd) + `"}`

			stop := runFixture(t, nil, input, "_lead-stop", fx.root, fx.root)
			reminder := runFixture(t, nil, input, "_user-caught-reminder", fx.root)
			var calls, events []string
			block, line := "", ""
			if tc.speaks {
				calls, events = []string{"config lead_stop", "_step"}, []string{leadStopLine("hld", "blocked")}
				block, line = leadStopBlock("hld big"), userCaughtReminder+"\n"
			}
			fx.check(t, leadStopResult{stop.code, stop.stdout, stop.stderr}, calls, nil, events, block)
			if reminder.code != 0 || reminder.stdout != line || reminder.stderr != "" {
				t.Errorf("the reminder: code %d, stdout %q, stderr %q; want 0, %q, nothing", reminder.code, reminder.stdout, reminder.stderr, line)
			}
		})
	}
}
