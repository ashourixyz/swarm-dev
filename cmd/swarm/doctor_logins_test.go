package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
)

// doctorLoginsStub is a gh or claude that gives answer, one of story_logins_test.go's, to the read a build's
// start makes of its login, and exits 9 on any other. It prints the made-up account name on stderr too.
func doctorLoginsStub(program, answer string) string {
	read := map[string]string{"gh": strings.Join(storyLoginsGh, " "), "claude": "auth status --json"}[program]
	return "#!/bin/sh\n[ \"$*\" = '" + read + "' ] || exit 9\necho " + storyLoginsAccount + " >&2\n" + answer + "\n"
}

// Doctor's two login lines and its exit, over stubs that print an account name. If doctor called an offline
// gh missing, asked claude on a provider's session or failed there, left a provider out, printed a word of
// gh's or Claude Code's, kept a login in .swarm/logins, or read a token that no agent gets, this goes red.
func TestDoctorLogins(t *testing.T) {
	const (
		ghFine      = "ok: gh login: logged in, checked before each build\n"
		ghBad       = "missing: gh login: it has expired or is missing. Fix: gh auth login\n"
		claudeFine  = "ok: Claude login: logged in, checked before each build; a login the server has ended shows only when an agent stops on it\n"
		notChecked  = " login: not checked, since no command checks it without sending its key or token\n"
		ghWithToken = `[ -n "$GH_TOKEN" ] || { ` + storyLoginsGhBad + `; }; ` + storyLoginsGhFine
	)
	p := doctorNotifyNew(t)
	root := filepath.Dir(p.dir)
	asked := filepath.Join(root, "home", "claude.asked")
	for _, c := range []struct {
		name, gh, claude string
		env              map[string]string
		want             string
		exit             int
	}{
		{"both fine", storyLoginsGhFine, storyLoginsClaudeFine, nil, ghFine + claudeFine, 0},
		{"both bad", storyLoginsGhBad, storyLoginsClaudeBad, nil, ghBad + "missing: Claude login: it has expired or is missing. Fix: /login\n", 1},
		{"gh offline, Claude Code with no answer", storyLoginsGhOff, "echo " + storyLoginsAccount, nil,
			"not confirmed: gh login: GitHub did not answer, so it was not checked\n" +
				"not confirmed: Claude login: Claude Code did not say whether it is logged in, so it was not checked\n", 0},
		{"a token this session alone has", ghWithToken, storyLoginsClaudeFine, map[string]string{"GH_TOKEN": "made-up"}, ghBad + claudeFine, 1},
		{"on Bedrock", storyLoginsGhFine, storyLoginsClaudeBad, map[string]string{"CLAUDE_CODE_USE_BEDROCK": "1"}, ghFine + "ok: Bedrock" + notChecked, 0},
		{"on Foundry", storyLoginsGhFine, storyLoginsClaudeBad, map[string]string{"CLAUDE_CODE_USE_FOUNDRY": "1"}, ghFine + "ok: Foundry" + notChecked, 0},
		{"on Vertex", storyLoginsGhFine, storyLoginsClaudeBad, map[string]string{"CLAUDE_CODE_USE_VERTEX": "1"}, ghFine + "ok: Vertex" + notChecked, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{"CLAUDE_CODE_USE_BEDROCK": "", "CLAUDE_CODE_USE_FOUNDRY": "", "CLAUDE_CODE_USE_VERTEX": ""}
			maps.Copy(env, c.env)
			for name, value := range env {
				t.Setenv(name, value)
			}
			initMust(t, os.RemoveAll(asked))
			writeExecutable(t, filepath.Join(root, "bin", "gh"), doctorLoginsStub("gh", c.gh))
			writeExecutable(t, filepath.Join(root, "bin", "claude"), doctorLoginsStub("claude", `: > "$HOME/claude.asked"; `+c.claude))
			frame := append(handoff(), envProject+"="+p.dir, "SWARMDEV_CFG_codex=off", "SWARMDEV_CFG_merge=human")
			got := runFunc(t, frame, "", func(call *call) int {
				return doctorCmd(call, doctorDeps{repo: git.Repo{}, runner: herdr.Runner{}, desktop: doctorOutsideDesktop{},
					getenv: func(name string) string { return p.env[name] }, now: func() time.Time { return p.now }})
			})
			var lines string
			for line := range strings.Lines(got.stdout) {
				if strings.Contains(line, " login: ") {
					lines += line
				}
			}
			if lines != c.want || !strings.HasSuffix(got.stdout, strings.SplitAfter(c.want, "\n")[1]) || got.code != c.exit || got.stderr != "" {
				t.Errorf("exit %d, stderr %q and\n%s\nwant %d, nothing and, Claude's last,\n%s", got.code, got.stderr, got.stdout, c.exit, c.want)
			}
			if strings.Contains(got.stdout+got.stderr, storyLoginsAccount) {
				t.Errorf("doctor printed the account name:\n%s", got.stdout)
			}
			provider := strings.Contains(c.want, notChecked)
			if _, err := os.Stat(asked); (err == nil) == provider {
				t.Errorf("claude was asked of its login: %v, want %v", err == nil, !provider)
			}
			if kept := p.file(t, ".swarm/logins"); kept != "" {
				t.Errorf("doctor kept %q in .swarm/logins", kept)
			}
		})
	}
}
