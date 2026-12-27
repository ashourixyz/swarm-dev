package doctor

import (
	"strings"
	"testing"
)

// If the version compare stops reading a version part by part as numbers (so 0.10.0 sorts before
// 0.9.2), or starts passing a text that names no version, an old herdr or Python passes and this goes
// red.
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
		{"3.9.6", MinPython, true},
		{"3.14.7", MinPython, true},
		{"3.8.10", MinPython, false},
		{"2.7.18", MinPython, false},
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

// If an old python3 on apt gets the missing-package line again, the user runs sudo apt install python3,
// which keeps the release's old Python, and doctor fails the same way; this goes red.
func TestOldPythonOnApt(t *testing.T) {
	got := checkPython(Found{Platform: Apt, Python: true, PythonVersion: "Python 3.8.10"}).Line()
	if strings.Contains(got, "sudo apt install python3") || !strings.HasSuffix(got, "https://www.python.org/downloads/ and put it first on PATH as python3") {
		t.Errorf("old python3 on apt: %q", got)
	}
	if got := checkPython(Found{Platform: Apt}).Line(); !strings.HasSuffix(got, "Fix: sudo apt install python3") {
		t.Errorf("no python3 on apt: %q", got)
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
