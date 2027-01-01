package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// storyLoginsAccount is a made-up account name, which each stub prints on both streams.
const storyLoginsAccount = "octo-made-up"

// storyLoginsStub answers the one login read of a rig's gh or claude stub, and leaves the rest to it. It
// keeps the read's environment in <program>.env, and runs <program>.login, the case's answer. An agent's
// environment has no MOVED_AGENTS_ROOT, so it finds the root from HOME.
func storyLoginsStub(program, read string) string {
	return strings.Replace(movedAgentsStubs[program], "#!/bin/sh\n", `#!/bin/sh
if [ "$*" = "`+read+`" ]; then
  env > "${HOME%/home}/`+program+`.env"; echo `+storyLoginsAccount+` >&2
  . "${HOME%/home}/`+program+`.login"
fi
`, 1)
}

// The stubs' answers.
const (
	storyLoginsGhFine     = `printf 'HTTP/2.0 200 OK\r\nX-Account: ` + storyLoginsAccount + `\r\n'; exit 0`
	storyLoginsGhBad      = `printf 'HTTP/2.0 401 Unauthorized\r\n\r\n{"login":"` + storyLoginsAccount + `"}'; exit 1`
	storyLoginsGhOff      = `exit 1`
	storyLoginsClaudeFine = `echo '{"loggedIn": true, "email": "` + storyLoginsAccount + `"}'; exit 0`
	storyLoginsClaudeBad  = `echo '{"loggedIn": false, "email": "` + storyLoginsAccount + `"}'; exit 1`
)

// storyLoginsBin is the rig's stubs with the login reads answered.
func storyLoginsBin(t *testing.T) string {
	t.Helper()
	bin := movedAgentsBin(t)
	writeExecutable(t, filepath.Join(bin, "gh"), storyLoginsStub("gh", strings.Join(storyLoginsGh, " ")))
	writeExecutable(t, filepath.Join(bin, "claude"), storyLoginsStub("claude", "auth status --json"))
	return bin
}

// storyLoginsRig is a project with a ready story n, its gh and claude answering as given.
func storyLoginsRig(t *testing.T, bin, gh, claude, front string) *movedAgentsRig {
	t.Helper()
	r := movedAgentsNew(t, bin, "", "sonnet")
	r.write("gh.login", gh+"\n")
	r.write("claude.login", claude+"\n")
	r.sh(`story n "kind: code" ` + front)
	return r
}

// storyLoginsKept fails the test for each file of the project or its worktrees that holds the account name.
func storyLoginsKept(t *testing.T, r *movedAgentsRig) {
	t.Helper()
	for _, dir := range []string{r.proj, r.proj + "-wt"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			if strings.Contains(string(data), storyLoginsAccount) {
				t.Errorf("%s holds the account name", path)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

// A bad login refuses the start before anything is made, and a login that could not be checked does not. If
// the step moved after the worktree, was left out of one form, counted an attempt, refused an unread login,
// or printed or kept a word of gh's or Claude Code's, a case goes red.
func TestStoryLogins(t *testing.T) {
	t.Parallel()
	bin := storyLoginsBin(t)
	const (
		ghBad     = "n was not started: the gh login has expired or is missing, exit: gh auth login, then start it again"
		claudeBad = "n was not started: the Claude login has expired or is missing, exit: /login, then start it again"
	)
	for _, c := range []struct{ name, gh, claude, args, refusal, says, rows string }{
		{"gh's has expired", storyLoginsGhBad, storyLoginsClaudeFine, "n", ghBad, "", "gh"},
		{"gh's has expired, --strict", storyLoginsGhBad, storyLoginsClaudeFine, "--strict n", ghBad, "", "gh"},
		{"Claude's is missing", storyLoginsGhFine, storyLoginsClaudeBad, "n", claudeBad, "", "Claude"},
		{"both are fine", storyLoginsGhFine, storyLoginsClaudeFine, "n", "", "!login", ""},
		{"gh is offline", storyLoginsGhOff, storyLoginsClaudeFine, "n", "", "n: the gh login could not be checked, which does not stop its start\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := storyLoginsRig(t, bin, c.gh, c.claude, "")
			code, out := r.run(nil, append([]string{"story"}, strings.Fields(c.args)...)...)
			want, made := 0, "worktree\nbranch\nagent"
			if c.refusal != "" {
				want, made = 1, ""
				r.is("the refusal", out, "swarm: "+c.refusal+"\n")
				r.is("its events.tsv line", r.events("story", "n"), c.refusal)
				r.is("the state kept of n", r.read("proj/.swarm/board-state/stories/n"), "")
				if n := r.calls("tab create", "pane split", "agent start"); n != 0 {
					t.Errorf("the refused start opened a pane: %d calls", n)
				}
			}
			if code != want {
				t.Errorf("exit %d, want %d: %s", code, want, out)
			}
			r.is("what it made", movedStoryCommandMade(r, "n"), made)
			r.says(out, c.says, "!"+storyLoginsAccount)
			var rows []string
			for line := range strings.Lines(r.read("proj/.swarm/logins")) {
				name, _, _ := strings.Cut(line, "\t")
				rows = append(rows, name)
			}
			r.is(".swarm/logins", strings.Join(rows, ","), c.rows)
			storyLoginsKept(t, r)
		})
	}
}

// Each login is checked as the builder will have it. If the check got this session's whole environment, a
// token the builder never gets would pass it; if it lacked one the story or agent_env names, a good login
// would be refused; if it ran claude for a provider's session, that build would wait on a login it does not
// use. Each goes red.
func TestStoryLoginsEnvironment(t *testing.T) {
	t.Parallel()
	bin := storyLoginsBin(t)
	for _, c := range []struct {
		name, front, config, provider string
		token, claude                 bool
	}{
		{name: "a token in this session alone", claude: true},
		{name: "a token the story names", front: `"env: [GH_TOKEN]"`, token: true, claude: true},
		{name: "a token agent_env names", config: "agent_env = GH_TOKEN\n", token: true, claude: true},
		{name: "on Bedrock", provider: "CLAUDE_CODE_USE_BEDROCK=1"},
		{name: "on Foundry", provider: "CLAUDE_CODE_USE_FOUNDRY=1"},
		{name: "on Vertex", provider: "CLAUDE_CODE_USE_VERTEX=1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := storyLoginsRig(t, bin, storyLoginsGhBad, storyLoginsClaudeFine, c.front)
			r.write("proj/.claude/swarm/config", c.config)
			env := []string{"GH_TOKEN=made-up"}
			if c.provider != "" {
				env = append(env, c.provider)
			}
			r.write("proj/.swarm/logins", "Claude\t2026-12-31T10:00:00Z\n")
			if code, out := r.run(env, "story", "n"); code != 1 {
				t.Errorf("exit %d, want the refusal: %s", code, out)
			}
			name, rest, _ := strings.Cut(r.read("proj/.swarm/logins"), "\t") // Claude works, or is not used
			if _, story, _ := strings.Cut(strings.TrimSuffix(rest, "\n"), "\t"); name != "gh" || (story == "n") != (c.front != "") {
				t.Errorf(".swarm/logins has login %q of story %q, want gh's alone, with the story only when it names variables", name, story)
			}
			for _, program := range []string{"gh", "claude"} {
				got := "\n" + r.read(program+".env")
				if ran := got != "\n"; ran != (program == "gh" || c.claude) {
					t.Errorf("%s was asked of its login: %v", program, ran)
				} else if ran && strings.Contains(got, "\nGH_TOKEN=") != c.token {
					t.Errorf("%s was given GH_TOKEN: %v, want %v", program, !c.token, c.token)
				}
			}
		})
	}
}
