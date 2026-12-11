package release

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// dueTestPlugin is a plugin.json step that names version v.
func dueTestPlugin(v string) []string {
	return []string{"write", duePluginJSON, `{"name": "x", "version": "` + v + `"}`}
}

// dueTestExcludes is board_excludes' line for the fixtures' board, docs/.
var dueTestExcludes = []string{":(exclude)" + stageTestBoard}

// dueTestReads is stageTestReads with plugin_version's read: the "version" string of plugin.json's
// object, false when there is none.
type dueTestReads struct{ stageTestReads }

func (dueTestReads) PluginVersion(b []byte) (string, bool) {
	var p struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &p) != nil || p.Version == "" {
		return "", false
	}
	return p.Version, true
}

// TestReleaseDue builds each case's repo as TestReleaseStage builds its fixtures (the tag v1.2.0 on
// the first commit, which holds the board's READMEs and bin/a) and checks ReleaseDue's line. It goes
// red when ReleaseDue counts a board-only commit, stops reading the excludes from Deps, names a
// release with no origin/HEAD, with no plugin.json on the base, with no tag for its version or with
// that tag off the base, names a base other than origin/HEAD's, or reads a git call cut at gitBound
// as an answer.
func TestReleaseDue(t *testing.T) {
	nonfixRulesUnsetGit(t)
	pushed := []string{"push"}
	commit := []string{"commit"}
	tag := []string{"tag"}
	story := []string{"story", "s1", "status: ready"}
	for _, tc := range []struct {
		name     string
		steps    [][]string
		excludes []string
		cut      string
		want     string
	}{
		{name: "one commit outside the board", steps: [][]string{dueTestPlugin("1.2.0"), commit, pushed},
			excludes: dueTestExcludes, want: "1 v1.2.0 main"},
		{name: "board-only commits since the tag", steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, story, commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "two outside and one board commit",
			steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, {"write", "bin/b", "b"}, commit, story, commit,
				{"write", "bin/c", "c"}, commit, pushed},
			excludes: dueTestExcludes, want: "2 v1.2.0 main"},
		{name: "no excludes counts the board commit too",
			steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, {"write", "bin/b", "b"}, commit, story, commit,
				{"write", "bin/c", "c"}, commit, pushed},
			want: "3 v1.2.0 main"},
		{name: "a base named by origin/HEAD",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, pushed, {"base", "trunk"}},
			excludes: dueTestExcludes, want: "1 v1.2.0 trunk"},
		{name: "no origin/HEAD", steps: [][]string{dueTestPlugin("1.2.0"), commit}, excludes: dueTestExcludes, want: ""},
		{name: "no plugin.json on the base", steps: [][]string{{"write", "bin/b", "b"}, commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "no tag for the version", steps: [][]string{dueTestPlugin("1.3.0"), commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "the tag off the base",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, pushed, {"write", "bin/b", "b"}, commit, tag},
			excludes: dueTestExcludes, want: ""},
		{name: "a cut rev-list", steps: [][]string{dueTestPlugin("1.2.0"), commit, pushed},
			excludes: dueTestExcludes, cut: "rev-list", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps [][]string
			base := ""
			for _, s := range tc.steps {
				if s[0] == "base" {
					base = s[1]
					continue
				}
				steps = append(steps, s)
			}
			dir := stageTestBuild(t, t.TempDir(), stageTestCase{Name: tc.name, Steps: steps})
			if base != "" {
				f := &stageTestRepo{t: t, dir: dir, env: nonfixRulesEnv(os.DevNull)}
				f.git("update-ref", "refs/remotes/origin/"+base, "refs/remotes/origin/main")
				f.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+base)
			}
			d := stageTestDeps(dir)
			d.Reads = dueTestReads{d.Reads.(stageTestReads)}
			d.Excludes = tc.excludes
			var calls []iface.GitCall
			if tc.cut != "" {
				d.Repo = stageTestCutRepo{cut: tc.cut, calls: &calls}
			}
			if got := d.ReleaseDue(); got != tc.want {
				t.Errorf("ReleaseDue() = %q, want %q", got, tc.want)
			}
			// The cut must be the call that ended it, after the three reads before it answered.
			if tc.cut != "" && (len(calls) != 4 || calls[3].Args[0] != tc.cut || calls[3].Dir != dir || calls[3].Bound != gitBound) {
				t.Errorf("git calls = %+v, want four, the last a %s in %s within gitBound", calls, tc.cut, dir)
			}
		})
	}
}
