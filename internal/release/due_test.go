package release

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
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
// the first commit, which holds the board's READMEs and bin/a) and checks ReleaseDue's line, and the
// commit it walks from. It goes red when ReleaseDue counts a board-only commit, stops reading the
// excludes from Deps, names a release with no origin/HEAD, with no plugin.json on the base, with no tag
// for its version or with that tag off the base, names a base other than origin/HEAD's, reads a git
// call cut at gitBound as an answer, counts a tag only this clone has, walks from this clone's tag
// where origin's is elsewhere, takes an annotated tag's object for its commit, or reads a failed read
// of origin's tags as no tag rather than a held release.
func TestReleaseDue(t *testing.T) {
	nonfixRulesUnsetGit(t)
	t.Setenv("GIT_SSH_COMMAND", "") // so the read asks for core.sshCommand, whose call the cut case counts
	pushed := []string{"push"}
	commit := []string{"commit"}
	tag := []string{"tag"}
	story := []string{"story", "s1", "status: ready"}
	unread := OriginTagsHeld(errors.New("git ls-remote origin " + originTagsPattern + " exited 128"))
	for _, tc := range []struct {
		name     string
		steps    [][]string
		excludes []string
		cut      string
		want     string
		at       int    // the commit, counted from 1, that the line walks from; 0 for no line
		held     string // the release-held: line
	}{
		{name: "one commit outside the board", steps: [][]string{dueTestPlugin("1.2.0"), commit, pushed},
			excludes: dueTestExcludes, want: "1 v1.2.0 main", at: 1},
		{name: "board-only commits since the tag", steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, story, commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "two outside and one board commit",
			steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, {"write", "bin/b", "b"}, commit, story, commit,
				{"write", "bin/c", "c"}, commit, pushed},
			excludes: dueTestExcludes, want: "2 v1.2.0 main", at: 2},
		{name: "no excludes counts the board commit too",
			steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, {"write", "bin/b", "b"}, commit, story, commit,
				{"write", "bin/c", "c"}, commit, pushed},
			want: "3 v1.2.0 main", at: 2},
		{name: "a base named by origin/HEAD",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, pushed, {"base", "trunk"}},
			excludes: dueTestExcludes, want: "1 v1.2.0 trunk", at: 1},
		{name: "no origin/HEAD", steps: [][]string{dueTestPlugin("1.2.0"), commit}, excludes: dueTestExcludes, want: ""},
		{name: "no plugin.json on the base", steps: [][]string{{"write", "bin/b", "b"}, commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "no tag for the version", steps: [][]string{dueTestPlugin("1.3.0"), commit, pushed},
			excludes: dueTestExcludes, want: ""},
		{name: "origin's tag off the base",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, pushed, {"write", "bin/b", "b"}, commit, tag, {"pushtags"}},
			excludes: dueTestExcludes, want: ""},
		{name: "a tag only this clone has", steps: [][]string{dueTestPlugin("1.2.0"), commit, {"pushmain"}},
			excludes: dueTestExcludes, want: ""},
		{name: "this clone's tag elsewhere than origin's",
			steps: [][]string{dueTestPlugin("1.2.0"), commit, tag, {"write", "bin/b", "b"}, commit, pushed,
				{"write", "bin/c", "c"}, commit, tag},
			excludes: dueTestExcludes, want: "1 v1.2.0 main", at: 2},
		{name: "an annotated tag on origin",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, {"annotate"}, {"write", "bin/b", "b"}, commit, pushed},
			excludes: dueTestExcludes, want: "1 v1.2.0 main", at: 2},
		{name: "origin cannot be read",
			steps:    [][]string{dueTestPlugin("1.2.0"), commit, pushed, {"unreachable"}},
			excludes: dueTestExcludes, want: "", held: unread},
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
			f := &stageTestRepo{t: t, dir: dir, env: nonfixRulesEnv(os.DevNull)}
			if base != "" {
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
			got := d.ReleaseDue()
			if got.Line() != tc.want || got.Held != tc.held {
				t.Errorf("ReleaseDue() = %q, held %q; want %q, held %q", got.Line(), got.Held, tc.want, tc.held)
			}
			if tc.at > 0 {
				want := f.git("rev-list", "--reverse", "--first-parent", "origin/"+got.Base)
				if i := tc.at - 1; i >= len(strings.Fields(want)) || got.Tag.Commit != strings.Fields(want)[i] {
					t.Errorf("ReleaseDue walks from %q, want commit %d of origin/%s, %q", got.Tag.Commit, tc.at, got.Base, want)
				}
			}
			// The cut must be the call that ended it, after the seven reads before it answered: the
			// symbolic-ref, the show, origin's tags (its URL, the base's commit, the ssh command,
			// ls-remote) and the ancestry read.
			if tc.cut != "" && (len(calls) != 8 || calls[7].Args[0] != tc.cut || calls[7].Dir != dir || calls[7].Bound != gitBound) {
				t.Errorf("git calls = %+v, want eight, the last a %s in %s within gitBound", calls, tc.cut, dir)
			}
		})
	}
}
