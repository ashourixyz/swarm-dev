package main

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
)

// doctorMachineRoot is how the wanted lines name a case's root.
const doctorMachineRoot = "<root>"

// If doctor stops reading one piece of the machine (HERDR_ENV, herdr's version, gh's and Claude's logins,
// Claude Code's trust and settings, the origin, brew or apt-get, sha256sum or shasum, GOCACHE, the store), or reads one in
// another's place, its line says what is not so; if it writes a file, a check changed what it checked. This goes red
// on each. PATH holds the case's stubs and, unless noGit is set, a link to the real git. internal/doctor's
// tests hold each line's rule.
func TestDoctorReadsTheMachine(t *testing.T) {
	const idle = "#!/bin/sh\n"
	outside := doctorOutsideNone
	if runtime.GOOS != "darwin" {
		outside += doctorOutsideLogoutLine // doctorOutsideUser has no linger file on any machine
	}
	for _, c := range []struct {
		name             string
		programs         map[string]string
		inHerdr, origin  string
		claude, settings string // .claude.json and settings.json
		cached           int    // the bytes of the one build in go's cache
		noGit            bool
		store            string // the bytes of the project's store, none when empty
		code             int
		want             []string
	}{
		{name: "with every piece, brew and sha256sum",
			programs: map[string]string{"brew": idle, "claude": doctorLoginsStub("claude", storyLoginsClaudeFine), "bash": idle, "codex": idle, "go": idle, "sha256sum": idle,
				"herdr": "#!/bin/sh\n[ \"$*\" = --version ] && echo 'herdr 0.9.5'\n", "gh": doctorLoginsStub("gh", storyLoginsGhFine)},
			inHerdr: "1", origin: "https://github.com/o/r.git",
			claude:   `{"projects": {"<root>/proj": {"hasTrustDialogAccepted": true}}}`,
			settings: `{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}}`,
			want: []string{
				"ok: claude: on PATH",
				"ok: trust: Claude Code trusts <root>/proj",
				"ok: herdr: herdr 0.9.5",
				"ok: herdr session: this shell is inside herdr",
				"ok: gh: on PATH",
				"ok: gh login: logged in, checked before each build",
				"ok: git: on PATH",
				"ok: origin: github.com/o/r",
				"ok: sha256: sha256sum or shasum is on PATH",
				"ok: bash: on PATH",
				"ok: codex: provider not set in config.toml (codex's default), codex_web live: live (a pane codex's search; codex exec review never searches)",
				"ok: swarm binary: fetched or built; doctor runs in it",
				"ok: merge rule: permissions.allow lets swarm.sh merge run",
				"ok: go cache: no build cached yet in <root>/gocache",
				"ok: store: not made yet (.swarm/store.db)",
				"ok: notification: not checked (SWARM_NOTIFY is off)",
				outside,
				"ok: Claude login: logged in, checked before each build; a login the server has ended shows only when an agent stops on it",
			}},
		{name: "with pieces missing, apt-get and shasum",
			programs: map[string]string{"apt-get": idle, "bash": idle, "go": idle, "shasum": idle,
				"herdr": "#!/bin/sh\necho 'herdr 0.9.1'\n", "gh": doctorLoginsStub("gh", storyLoginsGhBad)},
			origin: "https://gitlab.com/o/r.git",
			claude: `{"projects": {"<root>/proj": {"hasTrustDialogAccepted": false}}}`, settings: `{}`, cached: 1 << 20, store: movedStoreReadsGarbage, code: 1,
			want: []string{
				"missing: claude: Claude Code is not on PATH; it runs every agent. Fix: curl -fsSL https://claude.ai/install.sh | bash",
				"missing: trust: Claude Code does not trust <root>/proj yet, so each agent would stall on its trust prompt. Fix: run claude in <root>/proj once and accept the prompt",
				"missing: herdr: herdr --version says 'herdr 0.9.1', and swarm-dev needs 0.9.2 or later, which keeps an agent's resume command. Fix: herdr update",
				"missing: herdr session: this shell is not inside herdr (HERDR_ENV is not 1), and /swarm-dev:swarm opens each agent in a herdr pane. Fix: start herdr, then run claude in its pane",
				"ok: gh: on PATH",
				"missing: gh login: it has expired or is missing. Fix: gh auth login",
				"ok: git: on PATH",
				"missing: origin: origin is not a GitHub repo, and swarm.sh takes the owner and repo from it. Fix: git remote set-url origin https://github.com/<owner>/<repo>.git",
				"ok: sha256: sha256sum or shasum is on PATH",
				"ok: bash: on PATH",
				"missing: codex: the codex CLI is not on PATH; with codex = on it reviews each story, a second model family. Fix: npm install -g @openai/codex, then codex login",
				"ok: swarm binary: fetched or built; doctor runs in it",
				"missing: merge rule: Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run, and under merge = agent each review agent merges with it. " +
					"Fix: add \"Bash(swarm.sh merge *)\" to permissions.allow in <root>/cc/settings.json",
				"ok: go cache: 1 MB in <root>/gocache, within go_cache_gb = 30",
				"missing: store: .swarm/store.db is damaged (File opened that is not a database file (SQLITE_NOTADB)). Fix: none by hand: the next command that writes to it moves it aside, starts a new one and tells the lead where the old one is",
				"ok: notification: not checked (SWARM_NOTIFY is off)",
				outside,
				"missing: Claude login: claude is not on PATH, so its login cannot be read. Fix: install claude, then run /login in it",
			}},
		{name: "with nothing but brew on PATH", noGit: true, programs: map[string]string{"brew": idle}, inHerdr: "1", origin: "https://github.com/o/r.git",
			claude: `{}`, settings: `{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}}`, code: 1,
			want: []string{
				"missing: claude: Claude Code is not on PATH; it runs every agent. Fix: brew install --cask claude-code",
				"missing: trust: Claude Code does not trust <root>/proj yet, so each agent would stall on its trust prompt. Fix: run claude in <root>/proj once and accept the prompt",
				"missing: herdr: herdr is not on PATH; each agent runs in a herdr pane. Fix: brew install herdr",
				"ok: herdr session: this shell is inside herdr",
				"missing: gh: the GitHub CLI is not on PATH; it opens PRs, reads CI checks, merges and fetches the swarm binary. Fix: brew install gh",
				"missing: gh login: gh is not on PATH, so its login cannot be read. Fix: install gh, then run gh auth login",
				"missing: git: git is not on PATH; every story builds in a git worktree. Fix: brew install git",
				"missing: origin: git is not on PATH, so the origin cannot be read. Fix: install git, then git remote add origin https://github.com/<owner>/<repo>.git",
				"missing: sha256: neither sha256sum nor shasum is on PATH; swarm.sh checks the swarm binary's download with one. Fix: brew install coreutils",
				"missing: bash: bash is not on PATH; swarm.sh and the hooks run in it. Fix: brew install bash",
				"missing: codex: the codex CLI is not on PATH; with codex = on it reviews each story, a second model family. Fix: brew install --cask codex, then codex login",
				"ok: swarm binary: fetched or built; doctor runs in it",
				"ok: merge rule: permissions.allow lets swarm.sh merge run",
				"ok: go cache: not needed (go is not on PATH)",
				"ok: store: not made yet (.swarm/store.db)",
				"ok: notification: not checked (SWARM_NOTIFY is off)",
				outside,
				"missing: Claude login: claude is not on PATH, so its login cannot be read. Fix: install claude, then run /login in it",
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			initMust(t, err)
			git, err := exec.LookPath("git")
			initMust(t, err)
			for _, d := range []string{"bin", "proj", "cc", "home", "codex", "gocache/0a"} {
				initMust(t, os.MkdirAll(filepath.Join(root, d), 0o755))
			}
			initMust(t, os.Symlink(git, root+"/bin/git"))
			for name, body := range c.programs {
				writeExecutable(t, filepath.Join(root, "bin", name), body)
			}
			for path, text := range map[string]string{"cc/.claude.json": c.claude, "cc/settings.json": c.settings} {
				initMust(t, os.WriteFile(filepath.Join(root, path), []byte(strings.ReplaceAll(text, doctorMachineRoot, root)), 0o644))
			}
			if c.cached > 0 {
				initMust(t, os.WriteFile(root+"/gocache/0a/x-d", make([]byte, c.cached), 0o644))
			}
			if c.store != "" {
				initMust(t, os.Mkdir(root+"/proj/.swarm", 0o755))
				initMust(t, os.WriteFile(filepath.Join(root, "proj", sqlite.File), []byte(c.store), 0o600))
			}
			for k, v := range map[string]string{envPath: root + "/bin", envHerdr: c.inHerdr, envClaudeConfig: root + "/cc", envUserHome: root + "/home",
				envCodexHome: root + "/codex", "USER": doctorOutsideUser, "GOCACHE": root + "/gocache", "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
				"CLAUDE_CODE_USE_BEDROCK": "", "CLAUDE_CODE_USE_FOUNDRY": "", "CLAUDE_CODE_USE_VERTEX": ""} {
				t.Setenv(k, v)
			}
			initMust(t, exec.Command("git", "-C", root+"/proj", "init", "-q").Run())
			initMust(t, exec.Command("git", "-C", root+"/proj", "remote", "add", "origin", c.origin).Run())
			if c.noGit {
				initMust(t, os.Remove(root+"/bin/git"))
			}
			before := doctorMachineFiles(t, root)
			got := runFixture(t, append(handoff(), envProject+"="+root+"/proj", "SWARMDEV_CFG_codex=on", "SWARMDEV_CFG_codex_web=live",
				"SWARMDEV_CFG_go_cache_gb=30"), "", "doctor")
			stdout := strings.ReplaceAll(got.stdout, root, doctorMachineRoot)
			if want := strings.Join(c.want, "\n") + "\n"; got.code != c.code || stdout != want || got.stderr != "" {
				t.Errorf("doctor exits %d, stderr %q, and prints\n%s\nwant %d, nothing and\n%s", got.code, got.stderr, stdout, c.code, want)
			}
			if after := doctorMachineFiles(t, root); len(got.writes) != 0 || !maps.Equal(after, before) {
				t.Errorf("doctor wrote %q; the files under its root were %d and are %d, or one changed", got.writes, len(before), len(after))
			}
		})
	}
}

// doctorMachineFiles is each file under root by its path, with its bytes.
func doctorMachineFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	initMust(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	}))
	return files
}
