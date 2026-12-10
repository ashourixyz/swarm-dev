package merge

import (
	"slices"
	"strings"
	"testing"
)

// protectedCase is one path and the answer Protected gives it: held or not, in a repo of state own,
// in the case-sensitive form or the any-case one.
type protectedCase struct {
	name    string
	path    string
	own     OwnState
	anyCase bool
	held    bool
}

// protectedCases is a case for each entry of the lists in each form, then the named cases. They are
// written out, not built from the lists, so an entry dropped from a list turns its own cases red.
var protectedCases = []protectedCase{
	{"every repo .claude/", ".claude/settings.json", NotOwn, false, true},
	{"every repo .claude/ any-case", ".Claude/settings.json", NotOwn, true, true},
	{"every repo .github/", ".github/workflows/ci.yml", NotOwn, false, true},
	{"every repo .github/ any-case", ".GitHub/workflows/ci.yml", NotOwn, true, true},
	{"every repo hooks/", "hooks/x.sh", NotOwn, false, true},
	{"every repo hooks/ any-case", "HOOKS/x.sh", NotOwn, true, true},
	{"every repo root GNUmakefile", "GNUmakefile", NotOwn, false, true},
	{"every repo root GNUmakefile any-case", "GNUMakefile", NotOwn, true, true},
	{"every repo root makefile", "makefile", NotOwn, false, true},
	{"every repo root makefile any-case", "MAKEfile", NotOwn, true, true},
	{"every repo root Makefile", "Makefile", NotOwn, false, true},
	{"every repo root Makefile any-case", "MakeFile", NotOwn, true, true},
	{"own internal/guard/", "internal/guard/x.go", Own, false, true},
	{"own internal/guard/ any-case", "Internal/Guard/x.go", Own, true, true},
	{"own internal/merge/", "internal/merge/x.go", Own, false, true},
	{"own internal/merge/ any-case", "INTERNAL/Merge/x", Own, true, true},
	{"own internal/release/", "internal/release/x.go", Own, false, true},
	{"own internal/release/ any-case", "internal/RELEASE/x.go", Own, true, true},
	{"own internal/agentenv/", "internal/agentenv/x.go", Own, false, true},
	{"own internal/agentenv/ any-case", "internal/AgentEnv/x.go", Own, true, true},
	{"own internal/layers/", "internal/layers/x_test.go", Own, false, true},
	{"own internal/layers/ any-case", "Internal/Layers/x_test.go", Own, true, true},
	{"own .claude-plugin/", ".claude-plugin/plugin.json", Own, false, true},
	{"own .claude-plugin/ any-case", ".Claude-Plugin/plugin.json", Own, true, true},

	{"unknown own-repo holds an own dir in a foreign repo", "internal/merge/x.go", OwnUnknown, false, true},
	{"unknown own-repo holds an own dir in a foreign repo any-case", "Internal/Merge/x.go", OwnUnknown, true, true},
	{"a state out of range holds an own dir", "internal/guard/x.go", OwnState(99), false, true},
	{"not own leaves an own dir alone", "internal/merge/x.go", NotOwn, false, false},
	{"not own leaves an own dir alone any-case", "INTERNAL/Merge/x", NotOwn, true, false},
	{"not own still holds hooks/", "hooks/x.sh", NotOwn, false, true},
	{"any-case holds Hooks/x.sh", "Hooks/x.sh", Own, true, true},
	{"any-case holds INTERNAL/Merge/x", "INTERNAL/Merge/x", Own, true, true},
	{"any-case holds the long s, which APFS reads as s", "hook\u017f/x.sh", NotOwn, true, true},
	{"any-case holds the Kelvin sign, which APFS reads as k", "hoo\u212as/x.sh", NotOwn, true, true},
	{"case-sensitive leaves Hooks/x.sh alone", "Hooks/x.sh", Own, false, false},
	{"case-sensitive leaves INTERNAL/Merge/x alone", "INTERNAL/Merge/x", Own, false, false},
	{"case-sensitive leaves GNUMakefile alone", "GNUMakefile", Own, false, false},
	{"negative internal/guardian/x", "internal/guardian/x", Own, true, false},
	{"negative internal/layersx/y", "internal/layersx/y", Own, true, false},
	{"negative sub/Makefile", "sub/Makefile", Own, true, false},
	{"negative docs/hooks/x", "docs/hooks/x", Own, true, false},
	{"negative Makefile.am", "Makefile.am", Own, true, false},
	{"negative hooks with no slash", "hooks", Own, true, false},
	{"negative internal/merge with no slash", "internal/merge", Own, true, false},
	{"negative ./hooks/x", "./hooks/x", Own, true, false},
	{"negative internal/iface/", "internal/iface/x.go", Own, true, false},
}

// TestProtectedCases runs Protected on each case alone: held means it returns the path, else none.
func TestProtectedCases(t *testing.T) {
	for _, c := range protectedCases {
		got := Protected([]string{c.path}, c.own, c.anyCase)
		var want []string
		if c.held {
			want = []string{c.path}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: Protected(%q, %d, anyCase %t) = %q, want %q", c.name, c.path, c.own, c.anyCase, got, want)
		}
	}
}

// TestProtectedKeepsOrderAndRepeats: Protected returns the held paths in the order given, a repeat as
// often as it comes, as grep prints the lines it matches.
func TestProtectedKeepsOrderAndRepeats(t *testing.T) {
	in := []string{"hooks/b.sh", "README.md", "internal/merge/a.go", "hooks/b.sh", "docs/x.md", "Makefile"}
	want := []string{"hooks/b.sh", "internal/merge/a.go", "hooks/b.sh", "Makefile"}
	if got := Protected(in, Own, false); !slices.Equal(got, want) {
		t.Errorf("Protected(%q) = %q, want %q", in, got, want)
	}
	if got := Protected([]string{"README.md"}, Own, true); got != nil {
		t.Errorf("Protected of no protected path = %q, want nil", got)
	}
}

// TestProtectedOwnRepo: own_repo's three answers, the repo lower-cased.
func TestProtectedOwnRepo(t *testing.T) {
	for _, c := range []struct {
		name, repo, plugin string
		ok                 bool
		want               OwnState
	}{
		{"own as written", "redscaresu/swarm-dev", "redscaresu/swarm-dev", true, Own},
		{"own in another case", "RedScareSu/Swarm-Dev", "redscaresu/swarm-dev", true, Own},
		{"own with plugin_repo in another case", "redscaresu/swarm-dev", "RedScareSu/Swarm-Dev", true, Own},
		{"another repo", "other/repo", "redscaresu/swarm-dev", true, NotOwn},
		{"a fork of the same name", "someone/swarm-dev", "redscaresu/swarm-dev", true, NotOwn},
		{"plugin_repo cannot answer", "redscaresu/swarm-dev", "", false, OwnUnknown},
		{"plugin_repo cannot answer, foreign repo", "other/repo", "redscaresu/swarm-dev", false, OwnUnknown},
		{"plugin_repo answers nothing", "", "", true, OwnUnknown},
	} {
		if got := OwnRepo(c.repo, c.plugin, c.ok); got != c.want {
			t.Errorf("%s: OwnRepo(%q, %q, %t) = %d, want %d", c.name, c.repo, c.plugin, c.ok, got, c.want)
		}
	}
	var zero OwnState
	if zero != OwnUnknown {
		t.Errorf("the zero OwnState is %d, want OwnUnknown (%d), so a state nobody set fails closed", zero, OwnUnknown)
	}
}

// TestProtectedOwnAndCodeDir: OwnDir and CodeDir in each form. .claude-plugin/ is an own dir and not
// a code dir.
func TestProtectedOwnAndCodeDir(t *testing.T) {
	for _, c := range []struct {
		name      string
		path      string
		anyCase   bool
		own, code bool
	}{
		{"internal/layers/", "internal/layers/x.go", false, true, true},
		{"internal/layers/ any-case", "INTERNAL/Layers/x.go", true, true, true},
		{"internal/layers/ in another case, case-sensitive", "INTERNAL/Layers/x.go", false, false, false},
		{".claude-plugin/", ".claude-plugin/plugin.json", false, true, false},
		{".claude-plugin/ any-case", ".Claude-Plugin/plugin.json", true, true, false},
		{"internal/guardian/", "internal/guardian/x.go", true, false, false},
		{"hooks/ is no own dir", "hooks/x.sh", true, false, false},
	} {
		if got := OwnDir(c.path, c.anyCase); got != c.own {
			t.Errorf("%s: OwnDir(%q, %t) = %t, want %t", c.name, c.path, c.anyCase, got, c.own)
		}
		if got := CodeDir(c.path, c.anyCase); got != c.code {
			t.Errorf("%s: CodeDir(%q, %t) = %t, want %t", c.name, c.path, c.anyCase, got, c.code)
		}
	}
}

// TestProtectedCodeIsASubsetOfOwn: every code dir (protectedOwnCode) is in the own list, and
// .claude-plugin/ is not a code dir, so merge_protected = code never lifts the hold on the plugin
// manifests.
func TestProtectedCodeIsASubsetOfOwn(t *testing.T) {
	for _, d := range protectedOwnCode {
		if !slices.Contains(protectedOwn, d) {
			t.Errorf("code dir %s is not in the own list %q", d, protectedOwn)
		}
	}
	if slices.Contains(protectedOwnCode, ".claude-plugin/") {
		t.Errorf("the code dirs %q hold .claude-plugin/, which merge_protected = code must not lift", protectedOwnCode)
	}
}

// TestProtectedListsAreWholeDirs: each directory entry ends in a slash, so a sibling whose name starts
// with it (internal/guardian/) is not under it.
func TestProtectedListsAreWholeDirs(t *testing.T) {
	for _, list := range [][]string{protectedEveryRepo, protectedOwn, protectedOwnCode} {
		for _, d := range list {
			if !strings.HasSuffix(d, "/") {
				t.Errorf("%q has no trailing slash, so it matches every path that starts with its name", d)
			}
		}
	}
}

// TestProtectedOwnListIsACopy: a change to OwnList's answer leaves the list the checks read as it was.
func TestProtectedOwnListIsACopy(t *testing.T) {
	l := OwnList()
	if !slices.Equal(l, protectedOwn) {
		t.Fatalf("OwnList() = %q, want %q", l, protectedOwn)
	}
	l[0] = "elsewhere/"
	if !OwnDir("internal/guard/x.go", false) {
		t.Error("writing to OwnList's answer changed the list OwnDir reads")
	}
}

// If Unlifted lifted a path under off, under an unset or unknown value, or under code outside the code
// dirs (.claude-plugin/, hooks/), or matched the code dirs only in their own case, or kept a path under
// on, or changed the order of the paths it keeps, a row goes red: each want is what bash's
// protected_unlifted printed for the same paths and setting.
func TestProtectedUnlifted(t *testing.T) {
	paths := []string{"hooks/x.sh", "internal/merge/x.go", ".claude-plugin/plugin.json", "Internal/Guard/x.go", ".github/ci.yml"}
	for _, c := range []struct {
		setting string
		want    []string
	}{
		{"off", paths},
		{"", paths},
		{"yes", paths},
		{"on", nil},
		{"code", []string{"hooks/x.sh", ".claude-plugin/plugin.json", ".github/ci.yml"}},
	} {
		if got := Unlifted(paths, c.setting); !slices.Equal(got, c.want) {
			t.Errorf("Unlifted(%q, %q) = %q, want %q", paths, c.setting, got, c.want)
		}
	}
	if got := Unlifted(nil, "code"); got != nil {
		t.Errorf("Unlifted(nil, code) = %q, want nil", got)
	}
}
