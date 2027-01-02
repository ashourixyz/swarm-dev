package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/codexstart"
	"github.com/redscaresu/swarm-dev/internal/doctor"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/logins"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/trust"
)

// The bounds of doctor's probes. storyLoginsBound is the logins'.
const (
	doctorVersionBound = 10 * time.Second // herdr --version
	doctorGitBound     = 10 * time.Second
)

// The environment doctor reads: where programs are looked for, whether this shell is in herdr, and
// where Claude Code keeps its config, as require_trusted and init read them.
const (
	envPath         = "PATH"
	envHerdr        = "HERDR_ENV"
	envClaudeConfig = "CLAUDE_CONFIG_DIR"
	envUserHome     = "HOME"
	envCodexHome    = "CODEX_HOME"
)

// codexDir and codexConfig are codex's own folder under HOME, used when CODEX_HOME is unset, and its
// config file in that folder, as bash's codex_web_search names it.
const (
	codexDir    = ".codex"
	codexConfig = "config.toml"
)

// ghShimDir is the last element of a folder of swarm-dev's gh shim, which bin/swarm.sh puts first on
// PATH. doctor skips such a folder, as the shim does, so the gh it finds is the real one.
const ghShimDir = "gh-shim"

// doctorUsage is doctor's usage line.
const doctorUsage = "usage: swarm.sh doctor [" + merge.AskedFlag + " <file>]"

// doctorDeps are what doctor reaches outside the binary through, so a test can pass stubs.
type doctorDeps struct {
	repo    iface.Repo
	runner  iface.AgentRunner
	desktop iface.Desktop
	getenv  func(string) string // for the notification alone; the other checks read the process's own environment
	now     func() time.Time
	mac     bool   // launchd runs the outside check, else systemd
	linger  string // systemd's folder of the users who linger
}

func init() {
	register("doctor", entry{needsFrame: true, run: func(c *call) int {
		return doctorCmd(c, doctorDeps{repo: git.Repo{}, runner: herdr.Runner{},
			desktop: desktop.Desktop{}, getenv: os.Getenv, now: clock.Real, mac: desktop.Desktop{}.Launchd(), linger: doctorOutsideLinger})
	}})
}

// doctorCmd is swarm.sh doctor: it probes this machine for everything a first /swarm-dev:swarm needs
// and prints one line per check, as doctor.Checks gives them. It exits 0 when no check is missing and 1
// otherwise. It installs nothing. It writes one file, .swarm/notified.tsv, and only when it sends a test
// notification (doctorNotify). With --asked-file <file> it checks nothing and records the user's yes to
// that test (doctorNotifyYes).
func doctorCmd(c *call, d doctorDeps) int {
	if len(c.args) == 2 && c.args[0] == merge.AskedFlag {
		return doctorNotifyYes(c, d, c.args[1])
	}
	if len(c.args) != 0 {
		return c.die(exitUsage, doctorUsage)
	}
	environ := os.Environ()
	session := storyWire{c: c, env: agentEnvMap(environ), environ: environ}
	checked, err := doctorLogins(session)
	if err != nil {
		return c.die(1, err.Error())
	}
	path := os.Getenv(envPath)
	on := func(name string) bool { return onPath(c.store, path, name) }
	f := doctor.Found{
		Platform:     doctor.PlatformOf(on("brew"), on("apt-get")),
		Claude:       on("claude"),
		Herdr:        on("herdr"),
		InHerdr:      os.Getenv(envHerdr) == "1",
		Gh:           on("gh"),
		Git:          on("git"),
		Sha:          on("sha256sum") || on("shasum"),
		Bash:         on("bash"),
		Codex:        on("codex"),
		CodexSetting: settingOf(c, "codex"),
		CodexWeb:     settingOf(c, codexWebSetting),
		MergeSetting: settingOf(c, "merge"),
		Logins:       checked,
		Provider:     logins.Provider(func(name string) string { return session.env[name] }),
	}
	f.CodexProvider = codexProvider(c.store)
	var inGit bool
	f.Root, inGit = doctorRoot(c, d.repo, f.Git)
	config, err := c.store.ReadFile(filepath.Join(claudeHome(), ".claude.json"))
	f.Trusted = trust.Decide(config, err, f.Root, inGit) == 0
	if f.Herdr {
		f.HerdrVersion = versionOrNone(d.runner.Version(doctorVersionBound))
	}
	if f.Git {
		f.Origin = gitOrigin(c, d.repo)
	}
	f.UserSettings = userSettings()
	f.MergeAllowed = doctor.MergeAllowed(mergeSettings(c, f.UserSettings), f.Origin)
	f.Go, f.GoCacheLimit = on("go"), settingOf(c, goCacheSetting)
	if f.Go {
		f.GoCacheDir, f.GoCacheBytes, f.GoCacheErr = goCacheSize(c.store)
	}
	f.Store = doctorStore(c)
	f.Notification = doctorNotify(c, d)
	f.Outside = doctorOutside(store.Files{}, d)
	results := doctor.Checks(f)
	for _, r := range results {
		_, _ = fmt.Fprintln(c.stdout, r.Line())
	}
	return doctor.Exit(results)
}

// doctorStore is what the project's SQLite store is, as its State says it. It changes nothing.
func doctorStore(c *call) doctor.Store {
	state, size, why := recordStore(c).State()
	switch state {
	case sqlite.StateNone:
		return doctor.Store{}
	case sqlite.StateFine:
		return doctor.Store{Bytes: size}
	case sqlite.StateDamaged:
		return doctor.Store{Damaged: why.Error()}
	case sqlite.StateCutShort:
		return doctor.Store{CutShort: true}
	}
	if newer := (*sqlite.ReleaseError)(nil); errors.As(why, &newer) {
		return doctor.Store{Newer: &doctor.StoreRelease{Wrote: newer.Wrote, This: newer.This}}
	}
	return doctor.Store{Unread: why.Error()}
}

// onPath reports whether name is a file with an execute bit in a folder of path, a PATH value, as
// command -v finds one. It skips an empty entry and a gh-shim folder.
func onPath(st iface.Store, path, name string) bool {
	for _, dir := range filepath.SplitList(path) {
		if dir == "" || filepath.Base(dir) == ghShimDir {
			continue
		}
		info, err := st.Stat(filepath.Join(dir, name))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return true
		}
	}
	return false
}

// settingOf is the frame's value of the setting key, or empty when the frame has none.
func settingOf(c *call, key string) string {
	for _, s := range c.frame.settings {
		if s.key == key {
			return s.value
		}
	}
	return ""
}

// doctorRoot is the folder Claude Code's trust is keyed on, as require_trusted finds it: the git top
// level, or for a linked worktree its main checkout, and true; with no git or no repo, the project's
// physical path and false.
func doctorRoot(c *call, repo iface.Repo, haveGit bool) (string, bool) {
	if haveGit {
		res, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: doctorGitBound,
			Args: []string{"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir"}})
		lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		if err == nil && res.Code == 0 && !res.TimedOut && len(lines) == 3 {
			top, gitDir, common := lines[0], lines[1], lines[2]
			if gitDir != common {
				top = filepath.Dir(common)
			}
			return top, true
		}
	}
	if phys, err := c.store.RealPath(c.frame.project); err == nil {
		return phys, false
	}
	return c.frame.project, false
}

// claudeHome is the folder that holds .claude.json: CLAUDE_CONFIG_DIR, else HOME.
func claudeHome() string {
	if d := os.Getenv(envClaudeConfig); d != "" {
		return d
	}
	return os.Getenv(envUserHome)
}

// codexProvider is codex's model_provider, codexstart.Provider over its config.toml (under CODEX_HOME,
// else HOME's .codex), read through the store. A file it cannot read sets none, as _codex-web reads it.
func codexProvider(st iface.Store) string {
	dir := os.Getenv(envCodexHome)
	if dir == "" {
		dir = filepath.Join(os.Getenv(envUserHome), codexDir)
	}
	data, err := st.ReadFile(filepath.Join(dir, codexConfig))
	if err != nil {
		return ""
	}
	return codexstart.Provider(string(data))
}

// userSettings is the user's Claude Code settings file, as init reads it (internal/allowrule's Files).
func userSettings() string {
	dir := os.Getenv(envClaudeConfig)
	if dir == "" {
		dir = filepath.Join(os.Getenv(envUserHome), ".claude")
	}
	return filepath.Join(dir, "settings.json")
}

// mergeSettings is the bytes of each Claude Code settings file that can hold the merge rule, as
// internal/allowrule's Files lists them: the user's, then the project's shared and local ones. A file that cannot
// be read gives no bytes.
func mergeSettings(c *call, user string) [][]byte {
	var out [][]byte
	for _, p := range []string{user,
		filepath.Join(c.frame.project, ".claude", "settings.json"),
		filepath.Join(c.frame.project, ".claude", "settings.local.json")} {
		if data, err := c.store.ReadFile(p); err == nil {
			out = append(out, data)
		}
	}
	return out
}

// versionOrNone is a version probe's output, or empty when the probe failed.
func versionOrNone(out string, err error) string {
	if err != nil {
		return ""
	}
	return out
}

// doctorLogins is what the check of each login says in what an agent gets of w's environment. It is the check
// that a build's start makes (storyWire's logins), for a story whose env: names nothing.
func doctorLogins(w storyWire) ([]logins.Checked, error) {
	lists, err := agentenv.Load()
	if err != nil {
		return nil, err
	}
	env := w.loginsEnv(lists, "")
	var checked []logins.Checked
	for _, l := range []logins.Login{logins.Gh, logins.Claude} {
		checked = append(checked, logins.Checked{Login: l, State: w.loginsState(l, env)})
	}
	return checked, nil
}

// gitOrigin is the project's origin URL, or empty when it has none or git cannot say.
func gitOrigin(c *call, repo iface.Repo) string {
	res, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: doctorGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || res.Code != 0 || res.TimedOut {
		return ""
	}
	return strings.TrimSpace(res.Stdout)
}
