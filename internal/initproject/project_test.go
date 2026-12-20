package initproject

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/allowrule"
)

// projectOn is init over f's project p with its board at p/dir, as the frame names it, printing to out.
func projectOn(f repoFx, dir string, out *bytes.Buffer) Project {
	files, p := store.Files{}, f.root+"/p"
	return Project{
		Out:   out,
		Board: Board{Store: files, Templates: f.home + "/templates/docs", Project: p, Dir: p + "/" + dir, Quote: agentenv.Quote},
		Repo: Repo{Git: git.Repo{}, Store: files, Write: files.WriteFilePerm, Dir: p, Home: f.home,
			MakeCheck: func() bool { return true }, LocalBound: repoTestLocal, AskBound: repoTestAsk},
		Claude: allowrule.Reader{Store: files, Repo: git.Repo{}, ConfigDir: f.root + "/cc", Project: p},
	}
}

// projectLeads is the start of each line of out that begins one of init's steps, in order.
func projectLeads(out string) []string {
	var got []string
	for line := range strings.SplitSeq(out, "\n") {
		for _, lead := range []string{"copied nothing", "created .claude/swarm/", "added a commented", "added ",
			".gitignore already", "wrote  .github/workflows/ci.yml", "left   .github/workflows/ci.yml", "wrote  .git/hooks",
			"left   .git/hooks", "Commit what init wrote", "Claude Code's settings have no", "Auto mode has not", "Last step: "} {
			if strings.HasPrefix(line, lead) {
				if len(got) == 0 || got[len(got)-1] != lead {
					got = append(got, lead)
				}
				break
			}
		}
	}
	return got
}

// init_project's order: if a step is dropped, or runs before one whose files it names (the commit step
// before the hook and CI, say), the leads here differ. The board is not there yet and its parent is a
// symlink: if Run did not resolve it once made, its lines would name link/board/, not real/board/.
func TestProjectRunsEachStepInOrder(t *testing.T) {
	f := repoBuild(t, repoCase{})
	repoOK(t, os.Mkdir(f.root+"/p/real", 0o755))
	repoOK(t, os.Symlink("real", f.root+"/p/link"))
	var out bytes.Buffer
	repoOK(t, projectOn(f, "link/board", &out).Run())
	want := []string{"created .claude/swarm/", "added a commented", "added ", "wrote  .github/workflows/ci.yml", "wrote  .git/hooks",
		"Commit what init wrote", "Claude Code's settings have no", "Auto mode has not", "Last step: "}
	if got := projectLeads(out.String()); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("a first run's steps are %q, want %q; its output:\n%s", got, want, out.String())
	}
	for _, line := range []string{"copied real/board/Board.base\n", "added real/board/.obsidian/* to .gitignore\n"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("a board under a symlinked folder: the output has no %q:\n%s", line, out.String())
		}
	}
	if last := "Last step: run claude once in " + f.root + "/p and accept the folder trust prompt. Agents won't start until it is trusted.\n"; !strings.HasSuffix(out.String(), last) {
		t.Errorf("the output does not end in %q:\n%s", last, out.String())
	}

	out.Reset()
	repoOK(t, projectOn(f, "link/board", &out).Run())
	want = []string{"copied nothing", ".gitignore already", "left   .github/workflows/ci.yml", "left   .git/hooks",
		"Commit what init wrote", "Claude Code's settings have no", "Auto mode has not", "Last step: "}
	if got := projectLeads(out.String()); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("a second run's steps are %q, want %q; its output:\n%s", got, want, out.String())
	}
}

// A step that fails stops init there, with what the steps before it printed on Out. If Run went on, it
// would print the trust step over a project half set up.
func TestProjectStopsAtAFailedStep(t *testing.T) {
	f := repoBuild(t, repoCase{})
	repoWriteFile(t, f.root+"/p/.claude", "a file where init makes a folder\n")
	var out bytes.Buffer
	if err := projectOn(f, "docs", &out).Run(); err == nil {
		t.Error("Run with .claude a file gave no error")
	}
	if got := out.String(); !strings.Contains(got, "copied docs/Board.base\n") || len(projectLeads(got)) != 0 {
		t.Errorf("Run stopped at .claude/swarm/ printed %q, want the copied lines alone", got)
	}
}
