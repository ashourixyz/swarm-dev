package merge

// This file runs bin/lib/board.sh's own_repo, protected_paths and protected_unlifted's code filter,
// and bin/lib/merge.sh's own_unknown, in one bash process over protectedCandidates, in both forms and
// all three own states. It compares each answer with the Go's, and fails on any difference. It reads
// the bash as text, so docs/port/tests.tsv lists it. Once board.sh has no protected_paths it skips:
// bash then asks the Go, and the comparison goes with the bash lists.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The bash files, from this package's folder.
const (
	protectedBoardSh = "../../bin/lib/board.sh"
	protectedMergeSh = "../../bin/lib/merge.sh"
)

// protectedBashTimeout bounds the one bash run.
const protectedBashTimeout = time.Minute

// protectedPlugin is the repo the bash's plugin_repo stub names, as plugin_repo does: in lower case.
const protectedPlugin = "owner/plugin"

// protectedStates are the three own states: the repo passed to own_repo and protected_paths, and what
// plugin_repo answers (empty: it fails, as when plugin.json cannot be read). own passes the plugin's
// repo in another case, since own_repo lower-cases it. unknown passes a foreign repo, which protected_paths
// still holds own dirs in.
var protectedStates = []struct {
	name, repo, plugin string
	want               OwnState
}{
	{"own", "Owner/Plugin", protectedPlugin, Own},
	{"notown", "other/repo", protectedPlugin, NotOwn},
	{"unknown", "other/repo", "", OwnUnknown},
}

// protectedCandidates are the paths both sides judge: each entry of the lists as written and in
// another case, and near misses. ASCII only: grep -i's reading of other letters depends on the locale,
// and the Go folds the long s and the Kelvin sign as macOS's file system does, where bash does not.
var protectedCandidates = []string{
	".claude/settings.json", ".Claude/settings.json", ".github/workflows/ci.yml", ".GITHUB/x",
	"hooks/x.sh", "Hooks/x.sh", "HOOKS/x.sh",
	"GNUmakefile", "GNUMakefile", "gnumakefile", "makefile", "MAKEFILE", "Makefile", "MakeFile",
	"internal/guard/x.go", "Internal/Guard/x.go", "internal/merge/x.go", "INTERNAL/Merge/x",
	"internal/release/x.go", "internal/Release/x.go", "internal/agentenv/x.go", "internal/AgentEnv/x.go",
	"internal/layers/x_test.go", "internal/LAYERS/x_test.go", ".claude-plugin/plugin.json",
	".Claude-Plugin/plugin.json",
	"internal/guardian/x", "internal/layersx/y", "sub/Makefile", "docs/hooks/x", "Makefile.am",
	"hooks", "internal/merge", "./hooks/x", "internal/iface/x.go", ".claudex/y", "xhooks/y", "README.md",
	"a b/hooks/x", "",
}

// protectedRunner defines the bash from $1 and runs it over the candidates in "$2/candidates", one a
// line, under set -u and pipefail as swarm.sh runs. For each state in "$3" (name:repo:plugin, space
// separated) it writes own_repo's exit status to own-<name> and protected_paths' output, plain and
// any-case, to plain-<name> and any-<name>. Then it writes protected_unlifted's output under
// merge_protected = code to code, and, with plugin_repo failing, a 1 or a 0 to ownunknown for each
// candidate: whether own_unknown printed its note. Each call sits left of || or in a $(), so errexit
// is off inside it, as at the bash's own call sites.
const protectedRunner = `set -uo pipefail
eval "$1"; dir="$2"; c="${dir}/candidates"; PLUGIN=""
plugin_repo() { [[ -n "${PLUGIN}" ]] || return 1; printf '%s\n' "${PLUGIN}"; }
for s in $3; do
  IFS=: read -r name repo PLUGIN <<< "${s}"
  rc=0; own_repo "${repo}" || rc=$?; printf '%s\n' "${rc}" > "${dir}/own-${name}"
  protected_paths "${repo}" < "${c}" > "${dir}/plain-${name}" || exit 1
  protected_paths "${repo}" any-case < "${c}" > "${dir}/any-${name}" || exit 1
done
CFG_merge_protected=code; protected_unlifted < "${c}" > "${dir}/code" || exit 1
PLUGIN=""
while IFS= read -r p; do
  if [[ -n "$(own_unknown other/repo "${p}")" ]]; then echo 1; else echo 0; fi
done < "${c}" > "${dir}/ownunknown"`

// protectedCut is the text of the function name in src: from its line "name() {" to the next line
// that is "}". ok is false when src has no such function.
func protectedCut(src, name string) (string, bool) {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		if out == nil && line != name+"() {" {
			continue
		}
		out = append(out, line)
		if line == "}" {
			return strings.Join(out, "\n") + "\n", true
		}
	}
	return "", false
}

// protectedAssignment is the line of src that sets name, a variable at the top level.
func protectedAssignment(t *testing.T, src, name string) string {
	t.Helper()
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, name+"='") {
			return line + "\n"
		}
	}
	t.Fatalf("%s sets no %s, though it still has protected_paths", protectedBoardSh, name)
	return ""
}

// protectedBash is the bash the runner evals: board.sh's two lists and its three functions, and
// merge.sh's own_unknown. skip is set when board.sh has no protected_paths.
func protectedBash(t *testing.T) (defs string, skip bool) {
	t.Helper()
	board, err := os.ReadFile(protectedBoardSh)
	if err != nil {
		t.Fatal(err)
	}
	mergeSrc, err := os.ReadFile(protectedMergeSh)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := protectedCut(string(board), "protected_paths"); !ok {
		return "", true
	}
	parts := []string{protectedAssignment(t, string(board), "OWN_PROTECTED"), protectedAssignment(t, string(board), "OWN_CODE")}
	for _, f := range []struct{ file, src, name string }{
		{protectedBoardSh, string(board), "own_repo"},
		{protectedBoardSh, string(board), "protected_paths"},
		{protectedBoardSh, string(board), "protected_unlifted"},
		{protectedMergeSh, string(mergeSrc), "own_unknown"},
	} {
		fn, ok := protectedCut(f.src, f.name)
		if !ok {
			t.Fatalf("%s has no %s() { ... } block", f.file, f.name)
		}
		parts = append(parts, fn)
	}
	return strings.Join(parts, ""), false
}

// protectedLines is lines as a file of them: each line and a LF, or nothing for none.
func protectedLines(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// protectedExit is own_repo's exit status for a state.
func protectedExit(s OwnState) string {
	switch s {
	case Own:
		return "0"
	case NotOwn:
		return "1"
	}
	return "2"
}

// TestProtectedBashCompare runs the bash over protectedCandidates and compares, for each state, own_repo's
// exit status with OwnRepo's, and protected_paths' output in each form with Protected's. It compares
// the code filter's output with the candidates CodeDir leaves out, and own_unknown's note with
// OwnDir's answer, both in any case. bash runs under LC_ALL=C so its case folding is ASCII's on every
// machine.
func TestProtectedBashCompare(t *testing.T) {
	defs, skip := protectedBash(t)
	if skip {
		t.Skipf("%s has no protected_paths: bash asks the Go for protected paths now, so there is no bash list to compare", protectedBoardSh)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "candidates"), protectedLines(protectedCandidates), 0o644); err != nil {
		t.Fatal(err)
	}
	var states []string
	for _, s := range protectedStates {
		states = append(states, s.name+":"+s.repo+":"+s.plugin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), protectedBashTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", protectedRunner, "_", defs, dir, strings.Join(states, " "))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, s := range protectedStates {
		got := OwnRepo(s.repo, s.plugin, s.plugin != "")
		if got != s.want {
			t.Errorf("%s: OwnRepo(%q, %q) = %d, want %d", s.name, s.repo, s.plugin, got, s.want)
		}
		if b, g := strings.TrimSpace(string(read("own-"+s.name))), protectedExit(got); b != g {
			t.Errorf("%s: own_repo %s exited %s; OwnRepo's state is own_repo's exit %s", s.name, s.repo, b, g)
		}
		for _, form := range []struct {
			file    string
			anyCase bool
		}{{"plain-", false}, {"any-", true}} {
			b := read(form.file + s.name)
			g := protectedLines(Protected(protectedCandidates, got, form.anyCase))
			if !bytes.Equal(b, g) {
				t.Errorf("%s, any-case %t: protected_paths %s printed\n%s\nProtected gave\n%s", s.name, form.anyCase, s.repo, b, g)
			}
		}
	}
	var kept []string
	var notes []string
	for _, p := range protectedCandidates {
		if !CodeDir(p, true) {
			kept = append(kept, p)
		}
		note := "0"
		if OwnDir(p, true) {
			note = "1"
		}
		notes = append(notes, note)
	}
	if b, g := read("code"), protectedLines(kept); !bytes.Equal(b, g) {
		t.Errorf("merge_protected = code: protected_unlifted kept\n%s\nthe paths CodeDir leaves out are\n%s", b, g)
	}
	b := strings.Split(strings.TrimSuffix(string(read("ownunknown")), "\n"), "\n")
	for i, p := range protectedCandidates {
		if i >= len(b) || b[i] != notes[i] {
			t.Errorf("own_unknown on %q: bash's note %q (1 is a note), OwnDir(any-case) %s", p, protectedAt(b, i), notes[i])
		}
	}
	t.Logf("compared bash and Go on %d paths, in %d own states and both forms", len(protectedCandidates), len(protectedStates))
}

// protectedAt is lines[i], or "none" past its end.
func protectedAt(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "none"
}
