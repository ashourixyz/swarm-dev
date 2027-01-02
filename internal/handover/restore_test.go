package handover

import (
	"context"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// restoreBlock is one sh block of RESTORE.md.
var restoreBlock = regexp.MustCompile("(?ms)^```sh\n(.*?)^```$")

// restoreOld is when the fixture's report and note were last written, in whole seconds, as cp may keep no more.
var restoreOld = time.Unix(1767225600, 0)

// restoreRun runs RESTORE.md's sh blocks from clone's root in one bash, the handover at out.
func restoreRun(t *testing.T, out, clone string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(out, "RESTORE.md"))
	if err != nil {
		t.Fatal(err)
	}
	var script strings.Builder
	for _, m := range restoreBlock.FindAllStringSubmatch(string(text), -1) {
		script.WriteString(m[1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), slugsStepBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-eu")
	cmd.Dir, cmd.Stdin = clone, strings.NewReader(script.String())
	cmd.Env = append(os.Environ(), "HANDOVER_DIR="+out)
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("RESTORE.md's blocks failed: %v\n%s\n%s", err, said, script.String())
	}
}

// TestRestoreBlocks hands over a project with a changed, a new and a deleted story, a .swarm/ and a memory
// folder, then runs RESTORE.md's own blocks in a fresh clone. The clone gets the same board, .swarm/ and
// notes, the store's copy only its owner can read, and each file keeps its time, so an old conductor report still reads as old. If a block's command,
// its path or its order breaks, a new machine cannot take over, and this goes red.
func TestRestoreBlocks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj, mem := filepath.Join(root, "proj"), filepath.Join(root, "mem")
	out, clone := filepath.Join(root, "moved handover"), filepath.Join(root, "a clone") // a space, as another machine's may have
	projects := filepath.Join(root, "projects")
	for k, v := range map[string]string{"GIT_CEILING_DIRECTORIES": root, "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"CLAUDE_PROJECTS_DIR": projects, "TMPDIR": root} {
		t.Setenv(k, v)
	}
	slugsBuild(t, root, []slugsStep{
		{Write: "proj/.gitignore", Text: ".swarm/\n"},
		{Write: "proj/docs/stories/changed.md", Text: "status: draft\n"},
		{Write: "proj/docs/stories/gone.md", Text: "status: ready\n"},
		{In: "proj", Git: []string{"init", "-q", "-b", "main"}},
		{In: "proj", Git: []string{"add", "-A"}},
		{In: "proj", Git: []string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "one"}},
		{Write: "proj/docs/stories/changed.md", Text: "status: ready\n"},
		{Write: "proj/docs/stories/new.md", Text: "status: ready\n"},
		{Write: "proj/.swarm/conduct-e1.report.md", Text: "report\n"},
		{Write: "proj/.swarm/briefs/new.md", Text: "a brief\n"},
		{Write: "mem/lead.md", Text: "a note\n"},
	})
	if err := os.Remove(filepath.Join(proj, "docs/stories/gone.md")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{proj + "/.swarm/conduct-e1.report.md", mem + "/lead.md"} {
		if err := os.Chtimes(p, restoreOld, restoreOld); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Report(ReportDeps{Repo: git.Repo{}, Store: store.Files{}, Host: reportHost{log: &reportLog{t: t}, out: "[]"},
		CopyStore: reportStore(true, nil), Stderr: io.Discard, Board: filepath.Join(proj, "docs"), Project: proj, BoardPaths: []string{"docs/stories/"},
		Bound: reportTestBound, When: "2026-01-02 03:04 UTC"}, []string{out, "--memory", mem}); err != nil {
		t.Fatal(err)
	}
	slugsGitStep(t, root, []string{"clone", "-q", proj, clone})
	restoreRun(t, out, clone)

	restored := filepath.Join(clone, ".swarm", StoreDB)
	if info, err := os.Stat(restored); err != nil || info.Mode() != 0o600 {
		t.Errorf("the store was restored as %v (%v), want a file at 0600, its copy's mode", info, err)
	} else if err := os.Remove(restored); err != nil { // proj's .swarm/, compared below, has no store
		t.Fatal(err)
	}

	memory := filepath.Join(projects, regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(clone, "-"), "memory")
	for _, c := range []struct{ what, from, to string }{
		{"the board", proj + "/docs", clone + "/docs"}, {".swarm/", proj + "/.swarm", clone + "/.swarm"}, {"the memory folder", mem, memory}} {
		want, wantDirs := mainTree(t, c.from, root)
		if got, dirs := mainTree(t, c.to, root); !maps.Equal(got, want) || !slices.Equal(dirs, wantDirs) {
			t.Errorf("%s was restored as %q %q, want %q %q", c.what, got, dirs, want, wantDirs)
		}
	}
	for _, p := range []string{clone + "/.swarm/conduct-e1.report.md", memory + "/lead.md"} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.ModTime(); !got.Equal(restoreOld) {
			t.Errorf("%s was restored with the time %v, want its own, %v", p, got, restoreOld)
		}
	}
}
