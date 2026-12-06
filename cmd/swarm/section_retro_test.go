package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// retroReport is the real retro runner, which the tests copy into a tree of their own.
const retroReport = "../../bin/lib/retro_report.py"

// retroCtxSection is a .py section that prints its context as the retro fixture section does, line
// for line.
const retroCtxSection = `import os
for k in "tag day project board events findings memory findings_open".split():
    print(f"{k} = {globals()[k]}")
with open(findings_open, encoding="utf-8", errors="replace") as f:
    for l in f.read().splitlines():
        print(f"open = {l}")
print(f"reviewers = {os.environ.get('SWARM_FINDING_REVIEWERS', '')}")
`

// retroLast is the section after the fixture in name order.
const retroLast = `print("last ran")` + "\n"

// retroTree builds a plugin tree under a temp dir: the real retro_report.py, the .py sections pys
// (name to source) and an empty marker bin/sections/retro/<name> for each of markers. It returns the
// runner's path.
func retroTree(t *testing.T, pys map[string]string, markers ...string) string {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "bin", "lib")
	retro := filepath.Join(root, "bin", "sections", "retro")
	for _, d := range []string{lib, retro} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	src, err := os.ReadFile(retroReport)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{filepath.Join(lib, "retro_report.py"): string(src)}
	for name, body := range pys {
		files[filepath.Join(lib, "retro_"+name+".py")] = body
	}
	for _, m := range markers {
		files[filepath.Join(retro, m)] = ""
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(lib, "retro_report.py")
}

// retroOpen is a findings_open file's text that exercises how Python reads it: a CRLF, a lone CR, a
// U+2028 line break, an invalid byte, a tab and a blank line.
const retroOpen = "out-of-scope\t2026-02-11 docs o/r#1: a\r\ndeferred\tb\rc\u2028bad \xff byte\n\nlast"

// retroArgs writes a findings_open file and a memory folder under a temp dir, with fixture-exit holding
// exit when it is not "", and returns the eight context arguments.
func retroArgs(t *testing.T, exit string) []string {
	t.Helper()
	dir := t.TempDir()
	open, memory := filepath.Join(dir, "open"), filepath.Join(dir, "memory")
	if err := os.MkdirAll(memory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(open, []byte(retroOpen), 0o644); err != nil {
		t.Fatal(err)
	}
	if exit != "" {
		if err := os.WriteFile(filepath.Join(memory, "fixture-exit"), []byte(exit), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"v0.2.0", "2026-02-10", "/p", "/p/board", "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv", memory, open}
}

// runRetro runs the runner at report as bin/lib/reports.sh's retro_report does, under python3 -I with
// SWARM_LIB and SWARM_FINDING_REVIEWERS, with args, env and this test binary as SWARM_SECTION_BIN,
// and returns its exit code and output.
func runRetro(t *testing.T, report string, env []string, args ...string) (int, string, string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 on PATH, so retro_report.py cannot run")
	}
	cmd := exec.Command(py, append([]string{"-I", report}, args...)...)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARM") })
	cmd.Env = append(append(base, runMainEnv+"=1", "SWARM_SECTION_BIN="+os.Args[0],
		"SWARM_LIB="+filepath.Dir(report), "SWARM_FINDING_REVIEWERS=codex fallback lead"), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.String(), stderr.String()
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("running %s: %v", report, err)
	return 0, "", ""
}

// If retro_report.py stops running a section that has a marker and no .py file, runs it out of name
// order, or hands it another context, findings_open text or SWARM_FINDING_REVIEWERS than a .py
// section gets, this goes red.
func TestRetroRunsAGoSectionAsAPySection(t *testing.T) {
	report := retroTree(t, map[string]string{"aa_context": retroCtxSection, "zz_last": retroLast}, "fixture")
	args := retroArgs(t, "")
	code, out, stderr := runRetro(t, report, nil, args...)
	if code != 0 {
		t.Fatalf("retro_report.py: exit %d, want 0; stdout:\n%s\nstderr:\n%s", code, out, stderr)
	}
	names, body := blocks(out)
	if want := []string{"aa_context", "fixture", "zz_last"}; !slices.Equal(names, want) {
		t.Errorf("sections %q, want %q, in name order; output:\n%s", names, want, out)
	}
	if body["fixture"] != body["aa_context"] {
		t.Errorf("the Go section's context differs from the .py section's:\nGo:\n%s\n.py:\n%s", body["fixture"], body["aa_context"])
	}
	// Written out here, so a change in how either side reads the context goes red even when both
	// change alike.
	want := "tag = v0.2.0\nday = 2026-02-10\nproject = /p\nboard = /p/board\nevents = /p/.swarm/events.tsv\n" +
		"findings = /p/.swarm/findings.tsv\nmemory = " + args[6] + "\nfindings_open = " + args[7] + "\n" +
		"open = out-of-scope\t2026-02-11 docs o/r#1: a\nopen = deferred\tb\nopen = c\nopen = bad \uFFFD byte\n" +
		"open = \nopen = last\nreviewers = codex fallback lead"
	if body["fixture"] != want {
		t.Errorf("the Go section printed:\n%s\nwant:\n%s", body["fixture"], want)
	}
	if body["zz_last"] != "last ran" {
		t.Errorf("the section after the Go one printed %q, want %q", body["zz_last"], "last ran")
	}
}

// If a Go section's failing exit stops showing as its error, stops failing the run, or stops the
// sections after it, this goes red.
func TestRetroGoSectionExitIsItsError(t *testing.T) {
	report := retroTree(t, map[string]string{"aa_context": retroCtxSection, "zz_last": retroLast}, "fixture")
	code, out, _ := runRetro(t, report, nil, retroArgs(t, "3\n")...)
	_, body := blocks(out)
	if code != 1 || !strings.HasSuffix(body["fixture"], "\nerror: fixture: exit 3") || body["zz_last"] != "last ran" {
		t.Errorf("fixture-exit 3: exit %d, fixture's block:\n%s\nzz_last's %q; want exit 1, the block to end in "+
			"error: fixture: exit 3, and last ran", code, body["fixture"], body["zz_last"])
	}
}

// If SWARM_SECTION_BIN's ! line stops being the Go section's error, or a missing binary stops the .py
// sections, this goes red.
func TestRetroGoSectionWithNoBinary(t *testing.T) {
	report := retroTree(t, map[string]string{"zz_last": retroLast}, "fixture")
	code, out, _ := runRetro(t, report, []string{"SWARM_SECTION_BIN=!binary: no swarm binary here"}, retroArgs(t, "")...)
	want := "## fixture\nerror: fixture: binary: no swarm binary here\n\n## zz_last\nlast ran\n"
	if code != 1 || out != want {
		t.Errorf("no binary: exit %d, output:\n%s\nwant exit 1 and:\n%s", code, out, want)
	}
}

// If a name that is both a .py section and a marker runs either of them, or the run passes, this goes
// red.
func TestRetroFailsANameThatIsBoth(t *testing.T) {
	report := retroTree(t, map[string]string{"fixture": `print("py ran")` + "\n", "zz_last": retroLast}, "fixture")
	code, out, stderr := runRetro(t, report, nil, retroArgs(t, "")...)
	want := "retro: fixture: both bin/lib/retro_<name>.py and a Go section's marker bin/sections/retro/<name>; a section is one or the other\n"
	if code != 1 || out != "" || stderr != want {
		t.Errorf("a name both ways: exit %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, stderr, want)
	}
}
