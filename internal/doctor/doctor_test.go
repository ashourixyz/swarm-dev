package doctor

import (
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/logins"
)

// If the version compare stops reading a version part by part as numbers (so 0.10.0 sorts before
// 0.9.2), or starts passing a text that names no version, an old herdr passes and this goes red.
func TestAtLeast(t *testing.T) {
	for _, c := range []struct {
		text, min string
		want      bool
	}{
		{"0.9.2", MinHerdr, true},
		{"0.9.5", MinHerdr, true},
		{"0.10.0", MinHerdr, true},
		{"1.0", MinHerdr, true},
		{"0.9.1", MinHerdr, false},
		{"0.9", MinHerdr, false},
		{"0.9.5", "1.2", false},
		{"warning: 0.9.5", MinHerdr, false},
		{"", MinHerdr, false},
	} {
		if got := AtLeast(c.text, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v, want %v", c.text, c.min, got, c.want)
		}
	}
}

// If the merge rule check starts counting a rule tied to one form, PR or SHA, or a bare Bash or *
// rule that auto mode sets aside, doctor says ok while Claude Code refuses an agent's merge, and this
// goes red. The cases are merge_allowed's (bin/lib/lifecycle.sh).
func TestMergeAllowed(t *testing.T) {
	const origin = "git@github.com:o/r.git"
	for _, c := range []struct {
		name     string
		settings []string
		want     bool
	}{
		{"the rule the docs give", []string{`{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}`}, true},
		{"the older :* form", []string{`{"permissions":{"allow":["Bash(swarm.sh merge:*)"]}}`}, true},
		{"pooled across files", []string{`{}`, `{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}`}, true},
		{"only --head forms", []string{`{"permissions":{"allow":["Bash(swarm.sh merge --head *)"]}}`}, false},
		{"tied to one PR", []string{`{"permissions":{"allow":["Bash(swarm.sh merge * https://github.com/o/r/pull/1)"]}}`}, false},
		{"tied to this repo's PRs", []string{`{"permissions":{"allow":["Bash(swarm.sh merge *https://github.com/o/r/pull/*)"]}}`}, true},
		{"tied to another repo's PRs", []string{`{"permissions":{"allow":["Bash(swarm.sh merge *https://github.com/x/y/pull/*)"]}}`}, false},
		{"a bare star", []string{`{"permissions":{"allow":["Bash(*)"]}}`}, false},
		{"Bash alone", []string{`{"permissions":{"allow":["Bash"]}}`}, false},
		{"allow not a list", []string{`{"permissions":{"allow":"Bash(swarm.sh merge *)"}}`}, false},
		{"not JSON", []string{`{`}, false},
		{"no files", nil, false},
	} {
		var data [][]byte
		for _, s := range c.settings {
			data = append(data, []byte(s))
		}
		if got := MergeAllowed(data, origin); got != c.want {
			t.Errorf("%s: MergeAllowed = %v, want %v", c.name, got, c.want)
		}
	}
}

// If a check stops picking its install line by platform, a Debian user is told to brew install, and
// this goes red.
func TestInstallLineFollowsPlatform(t *testing.T) {
	for p, want := range map[Platform]string{
		Brew:  "Fix: brew install herdr",
		Apt:   "Fix: curl -fsSL https://herdr.dev/install.sh | sh",
		Other: "Fix: curl -fsSL https://herdr.dev/install.sh | sh (https://herdr.dev/tui/docs/install/)",
	} {
		if got := checkHerdr(Found{Platform: p}).Line(); !strings.HasSuffix(got, want) {
			t.Errorf("platform %d: %q, want it to end %q", p, got, want)
		}
	}
	if PlatformOf(true, true) != Brew || PlatformOf(false, true) != Apt || PlatformOf(false, false) != Other {
		t.Error("PlatformOf does not take brew first, then apt, then neither")
	}
}

// If an optional check (codex with codex = off, the merge rule with merge = human) starts failing the
// run, or a missing one stops failing it, the exit code is wrong and this goes red.
func TestExit(t *testing.T) {
	optional := []Result{checkCodex(Found{CodexSetting: "off"}), checkMergeRule(Found{MergeSetting: "human"})}
	if got := Exit(optional); got != 0 {
		t.Errorf("only optional checks: exit %d, want 0", got)
	}
	if got := Exit(append(optional, checkGit(Found{}))); got != 1 {
		t.Errorf("with git missing: exit %d, want 1", got)
	}
}

// If the origin check goes back to matching github.com anywhere in the URL, a non-GitHub remote passes;
// if its line prints the URL, a token in the URL's user part reaches the output. Either way this goes red.
func TestOrigin(t *testing.T) {
	for origin, want := range map[string]string{
		"https://github.com/o/r.git":                   "ok: origin: github.com/o/r",
		"git@github.com:o/r.git":                       "ok: origin: github.com/o/r",
		"ssh://git@github.com/o/r":                     "ok: origin: github.com/o/r",
		"https://x-access-token:s3cret@github.com/o/r": "ok: origin: github.com/o/r",
		"https://notgithub.com/o/r.git":                "missing: origin: origin is not a GitHub repo",
		"/srv/mirrors/github.com/o/r.git":              "missing: origin: origin is not a GitHub repo",
		"https://s3cret@gitlab.com/o/r.git":            "missing: origin: origin is not a GitHub repo",
	} {
		got := checkOrigin(Found{Git: true, Origin: origin}).Line()
		if !strings.HasPrefix(got, want) || strings.Contains(got, "s3cret") {
			t.Errorf("origin %q: %q, want it to start %q and hold no secret", origin, got, want)
		}
	}
}

// If the codex line stops naming the provider or the codex_web setting, stops showing the search a
// pane codex starts with (off on Bedrock under live, off under codex_web = off), drops the reason a
// Bedrock provider turns it off, or stops saying codex exec review never searches, this goes red.
func TestCodexLine(t *testing.T) {
	const pane = " (a pane codex's search; codex exec review never searches)"
	cases := []struct{ name, provider, web, want string }{
		{"no codex config", "", "live",
			"ok: codex: provider not set in config.toml (codex's default), codex_web live: live" + pane},
		{"openai with live", "openai", "live", "ok: codex: provider openai, codex_web live: live" + pane},
		{"bedrock with live", "bedrock", "live",
			"ok: codex: provider bedrock, codex_web live: off, as Bedrock cannot search" + pane},
		{"codex_web off", "openai", "off", "ok: codex: provider openai, codex_web off: off" + pane},
		{"codex_web off on bedrock says no reason", "amazon-bedrock", "off",
			"ok: codex: provider amazon-bedrock, codex_web off: off" + pane},
		{"an empty codex_web says so", "openai", "", "ok: codex: provider openai, codex_web unset: live" + pane},
	}
	for _, c := range cases {
		got := checkCodex(Found{Codex: true, CodexSetting: "on", CodexProvider: c.provider, CodexWeb: c.web}).Line()
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// If the go cache line stops giving the cache's size and folder, stops comparing the size to go_cache_gb,
// gives a size of 0 for a cache it could not read or that is empty, or starts failing doctor, this goes red.
func TestGoCacheLine(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		name  string
		found Found
		want  string
	}{
		{"no go", Found{}, "ok: go cache: not needed (go is not on PATH)"},
		{"unread", Found{Go: true, GoCacheErr: "denied"}, "ok: go cache: size not known, as the cache could not be read: denied"},
		{"empty", Found{Go: true, GoCacheDir: "/c", GoCacheLimit: "30"}, "ok: go cache: no build cached yet in /c"},
		{"within", Found{Go: true, GoCacheDir: "/c", GoCacheBytes: 11.5 * gb, GoCacheLimit: "30"}, "ok: go cache: 11.5 GB in /c, within go_cache_gb = 30"},
		{"at the limit", Found{Go: true, GoCacheDir: "/c", GoCacheBytes: 30 * gb, GoCacheLimit: "30"}, "ok: go cache: 30.0 GB in /c, within go_cache_gb = 30"},
		{"over", Found{Go: true, GoCacheDir: "/c", GoCacheBytes: 30.5 * gb, GoCacheLimit: "30"},
			"ok: go cache: 30.5 GB in /c, over go_cache_gb = 30; with no build running, go clean -cache empties it"},
		{"never trimmed", Found{Go: true, GoCacheDir: "/c", GoCacheBytes: 126 * gb, GoCacheLimit: "0"}, "ok: go cache: 126.0 GB in /c, never trimmed (go_cache_gb = 0)"},
	} {
		got := checkGoCache(c.found)
		if got.Line() != c.want || Exit([]Result{got}) != 0 {
			t.Errorf("%s: %q, exit %d; want %q, exit 0", c.name, got.Line(), Exit([]Result{got}), c.want)
		}
	}
}

// checksReady is a machine with every piece there, with brew on it.
func checksReady() Found {
	return Found{Platform: Brew, Claude: true, Trusted: true, Root: "/p", Herdr: true, HerdrVersion: "herdr 0.9.5\n", InHerdr: true,
		Gh: true, Logins: []logins.Checked{{Login: logins.Gh, State: logins.Fine}, {Login: logins.Claude, State: logins.Fine}}, Git: true, Origin: "https://github.com/o/r.git", Sha: true, Bash: true,
		Codex: true, CodexSetting: "on", CodexWeb: "live", MergeSetting: "agent", MergeAllowed: true, UserSettings: "/cc/settings.json",
		Go: true, GoCacheDir: "/cache", GoCacheLimit: "30", Store: Store{Bytes: 40 << 10}, Notification: Notification{Yes: "2027-01-01"}}
}

// If doctor drops a check, prints them in another order, or says one is missing on a machine that has
// everything, this goes red.
func TestChecksWithEveryPiece(t *testing.T) {
	want := []string{
		"ok: claude: on PATH",
		"ok: trust: Claude Code trusts /p",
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
		"ok: go cache: no build cached yet in /cache",
		"ok: store: fine, 40 KB (.swarm/store.db)",
		"ok: notification: you said on 2027-01-01 that you saw the test",
		"ok: outside check: not installed, so nothing tells you when the lead stops. To install it, run " + OutsideInstall,
		"ok: Claude login: logged in, checked before each build; a login the server has ended shows only when an agent stops on it",
	}
	results := Checks(checksReady())
	if got := checksLines(results, ""); !slices.Equal(got, want) || Exit(results) != 0 {
		t.Errorf("exit %d, the lines\n%s\nwant exit 0 and\n%s", Exit(results), strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// If a missing piece stops failing doctor, fails another check too, or its line loses what it is for or
// gives another piece's install command, the user cannot fix it and this goes red naming the piece.
func TestChecksWithAPieceMissing(t *testing.T) {
	const noHerdr = "missing: herdr: herdr is not on PATH; each agent runs in a herdr pane. Fix: "
	for _, c := range []struct {
		name string
		take func(*Found)
		want []string
	}{
		{"claude", func(f *Found) { f.Claude = false },
			[]string{"missing: claude: Claude Code is not on PATH; it runs every agent. Fix: brew install --cask claude-code",
				"missing: Claude login: claude is not on PATH, so its login cannot be read. Fix: install claude, then run /login in it"}},
		{"trust", func(f *Found) { f.Trusted = false },
			[]string{"missing: trust: Claude Code does not trust /p yet, so each agent would stall on its trust prompt. Fix: run claude in /p once and accept the prompt"}},
		{"herdr", func(f *Found) { f.Herdr, f.HerdrVersion = false, "" }, []string{noHerdr + "brew install herdr"}},
		{"a herdr of 0.9.2 or later", func(f *Found) { f.HerdrVersion = "herdr 0.9.1\n" },
			[]string{"missing: herdr: herdr --version says 'herdr 0.9.1', and swarm-dev needs 0.9.2 or later, which keeps an agent's resume command. Fix: herdr update"}},
		{"a herdr session", func(f *Found) { f.InHerdr = false },
			[]string{"missing: herdr session: this shell is not inside herdr (HERDR_ENV is not 1), and /swarm-dev:swarm opens each agent in a herdr pane. Fix: start herdr, then run claude in its pane"}},
		{"gh", func(f *Found) { f.Gh = false },
			[]string{"missing: gh: the GitHub CLI is not on PATH; it opens PRs, reads CI checks, merges and fetches the swarm binary. Fix: brew install gh",
				"missing: gh login: gh is not on PATH, so its login cannot be read. Fix: install gh, then run gh auth login"}},
		{"git", func(f *Found) { f.Git, f.Origin = false, "" },
			[]string{"missing: git: git is not on PATH; every story builds in a git worktree. Fix: brew install git",
				"missing: origin: git is not on PATH, so the origin cannot be read. Fix: install git, then git remote add origin https://github.com/<owner>/<repo>.git"}},
		{"a GitHub origin", func(f *Found) { f.Origin = "https://gitlab.com/o/r.git" },
			[]string{"missing: origin: origin is not a GitHub repo, and swarm.sh takes the owner and repo from it. Fix: git remote set-url origin https://github.com/<owner>/<repo>.git"}},
		{"sha256sum and shasum", func(f *Found) { f.Sha = false },
			[]string{"missing: sha256: neither sha256sum nor shasum is on PATH; swarm.sh checks the swarm binary's download with one. Fix: brew install coreutils"}},
		{"bash", func(f *Found) { f.Bash = false },
			[]string{"missing: bash: bash is not on PATH; swarm.sh and the hooks run in it. Fix: brew install bash"}},
		{"codex", func(f *Found) { f.Codex = false },
			[]string{"missing: codex: the codex CLI is not on PATH; with codex = on it reviews each story, a second model family. Fix: brew install --cask codex, then codex login"}},
		{"the merge rule", func(f *Found) { f.MergeAllowed = false },
			[]string{"missing: merge rule: Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run, and under merge = agent each review agent merges with it. " +
				"Fix: add \"Bash(swarm.sh merge *)\" to permissions.allow in /cc/settings.json"}},
	} {
		f := checksReady()
		c.take(&f)
		results := Checks(f)
		if got := checksLines(results, "missing: "); !slices.Equal(got, c.want) || Exit(results) != 1 {
			t.Errorf("without %s: exit %d and\n%s\nwant exit 1 and\n%s", c.name, Exit(results), strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// If codex under codex = off, or the merge rule under merge = human, starts to count as missing, a machine
// that needs neither fails doctor and this goes red.
func TestChecksNotNeeded(t *testing.T) {
	f := checksReady()
	f.Codex, f.CodexSetting, f.MergeAllowed, f.MergeSetting = false, "off", false, "human"
	results := Checks(f)
	got := checksLines(results, "")
	for _, want := range []string{"ok: codex: not needed (codex = off)", "ok: merge rule: not needed (merge = human; an HLD that grants merge needs it)"} {
		if !slices.Contains(got, want) {
			t.Errorf("no line %q in\n%s", want, strings.Join(got, "\n"))
		}
	}
	if Exit(results) != 0 {
		t.Errorf("exit %d, want 0", Exit(results))
	}
}

// If a form of the notification's line fails doctor, calls a sent test ok, or speaks for the machine when
// only this session hides notifications, this goes red.
func TestChecksNotification(t *testing.T) {
	for _, c := range []struct {
		n    Notification
		want string
	}{
		{Notification{}, "not confirmed: notification: a test was sent, and only the user can say whether it showed. Ask them. " +
			"If they saw it, write their words to a file and run swarm.sh doctor --asked-file <file>. " +
			"If not, on a Mac they allow Script Editor in System Settings > Notifications and turn off any Focus, then run swarm.sh doctor again"},
		{Notification{Err: "the test could not be sent: no"}, "not confirmed: notification: the test could not be sent: no"},
		{Notification{Quiet: "07:00"}, "not confirmed: notification: quiet hours until 07:00, so no test was sent"},
		{Notification{Yes: "2027-01-01"}, "ok: notification: you said on 2027-01-01 that you saw the test"},
		{Notification{Hidden: "no desktop"}, "ok: notification: this machine shows none (no desktop), so you get only the list: swarm.sh waits"},
		{Notification{Hidden: "an agent", SessionOnly: true}, "ok: notification: not checked (an agent)"},
	} {
		f := checksReady()
		f.Notification = c.n
		results := Checks(f)
		if got := results[len(results)-3].Line(); got != c.want || Exit(results) != 0 {
			t.Errorf("%+v: exit %d and %q; want exit 0 and %q", c.n, Exit(results), got, c.want)
		}
	}
}

// checksLines is each result's line that starts with prefix, in order.
func checksLines(results []Result, prefix string) []string {
	var lines []string
	for _, r := range results {
		if l := r.Line(); strings.HasPrefix(l, prefix) {
			lines = append(lines, l)
		}
	}
	return lines
}
