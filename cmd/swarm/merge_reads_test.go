package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Every want in this file was recorded from main's bash, each read run as merge_pr runs it, over the
// same project, by the record script the PR names.

// mergeReadsTestOwn is the repo the test home's plugin.json names, this plugin's own.
const mergeReadsTestOwn = "ashourixyz/swarm-dev"

// mergeReadsTestURL is the PR stories a and b list.
const mergeReadsTestURL = "https://github.com/o/r/pull/7"

// mergeReadsTestWrite writes body to path, making its folder.
func mergeReadsTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mergeReadsTestStory writes story slug on c's board with lines as its front matter, as record.sh's
// story does.
func mergeReadsTestStory(t *testing.T, c *call, slug string, lines ...string) string {
	t.Helper()
	f := filepath.Join(c.frame.board, "stories", slug+".md")
	mergeReadsTestWrite(t, f, "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
	return f
}

// mergeReadsTestUnreadable makes f unreadable until the test ends; under root, which reads it anyway,
// it skips the test.
func mergeReadsTestUnreadable(t *testing.T, f string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	if err := os.Chmod(f, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f, 0o644) })
}

// mergeReadsTestStub puts an executable script called name first on PATH, its body after #!/bin/sh.
func mergeReadsTestStub(t *testing.T, name, body string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	mergeReadsTestWrite(t, filepath.Join(bin, name), "#!/bin/sh\n"+body)
	if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// mergeReadsTestCall is a call on a project in a temp folder with its board in docs/, its agents.tsv
// in .swarm/, a home whose plugin.json names mergeReadsTestOwn, and settings merge and merge_costs.
// stderr is a buffer.
func mergeReadsTestCall(t *testing.T, merge, costs string) *call {
	t.Helper()
	root := t.TempDir()
	p, home := filepath.Join(root, "proj"), filepath.Join(root, "home")
	mergeReadsTestWrite(t, filepath.Join(p, "docs", "stories", "README.md"), "# Stories\n")
	mergeReadsTestWrite(t, filepath.Join(home, readerPluginJSON), `{"repository":"https://github.com/`+mergeReadsTestOwn+`"}`)
	if err := os.MkdirAll(filepath.Join(p, ".swarm", "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &call{store: store.Files{}, stderr: &bytes.Buffer{}, stdin: strings.NewReader(""), stdout: &bytes.Buffer{},
		frame: frame{project: p, board: filepath.Join(p, "docs"), boardRel: "docs/", boardInRepo: true, home: home,
			agentsLog: filepath.Join(p, ".swarm", "agents.tsv"), agentNameMax: "32",
			settings: []setting{{key: mergeKey, value: merge}, {key: mergeCostsKey, value: costs}}}}
}

// mergeReadsTestStderr is what the call's reads wrote on stderr.
func mergeReadsTestStderr(c *call) string { return c.stderr.(*bytes.Buffer).String() }

// The list is herdr's stdout as $( ) keeps it, its trailing newlines off; a herdr that fails is an error
// and no list, which merge_caller refuses on.
func TestMergeReadsAgents(t *testing.T) {
	const list = `{"result":{"agents":[{"name":"review-s","pane_id":"w:b"}]}}`
	mergeReadsTestStub(t, "herdr", "[ -z \"${HERDR_FAIL:-}\" ] || { echo boom >&2; exit 1; }\nprintf '%s\\n\\n' '"+list+"'\n")
	r := mergeReadsFor(mergeReadsTestCall(t, "", ""))
	got, err := r.agents()
	if err != nil || string(got) != list {
		t.Errorf("agents() = %q, %v; want %q and no error", got, err, list)
	}
	t.Setenv("HERDR_FAIL", "1")
	if got, err := r.agents(); err == nil || got != nil {
		t.Errorf("agents() with a herdr that fails = %q, %v; want no list and an error", got, err)
	}
}

// Own panes are every tab record's pane, as own_panes printed them: a .tmp file's too, a brief's none.
func TestMergeReadsOwnPanes(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	state := filepath.Join(c.frame.project, ".swarm", "state")
	for name, body := range map[string]string{"t1": "w:a s\nw:b review-s\n", "t2": "w:c conductor\n", "t3.tmp": "w:x x\n",
		"brief.md": "a codex brief, two words per line nowhere\n"} {
		mergeReadsTestWrite(t, filepath.Join(state, name), body)
	}
	if got, want := mergeReadsFor(c).ownPanes(), []string{"w:a", "w:b", "w:c", "w:x"}; !slices.Equal(got, want) {
		t.Errorf("ownPanes() = %q, want %q", got, want)
	}
}

// review_pane over the list merge_caller read: the slug for review-<slug>'s pane, "" for another pane
// and for a list with no such agent in the pane.
func TestMergeReadsReviewPane(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	mergeReadsTestWrite(t, filepath.Join(c.frame.project, ".swarm", "state", "t1"), "w:a s\nw:b review-s\n")
	mergeReadsTestWrite(t, c.frame.agentsLog, "2026-12-01T00:00:00Z\treview\treview-s\tclaude\n")
	list := []byte(`{"result":{"agents":[{"name":"review-s","pane_id":"w:b"}]}}`)
	for _, tc := range []struct{ name, pane, list, want string }{
		{"review-s's pane", "w:b", string(list), "s"},
		{"a builder's pane", "w:a", string(list), ""},
		{"a list with no such agent", "w:b", `{"result":{"agents":[]}}`, ""},
	} {
		t.Setenv("HERDR_PANE_ID", tc.pane)
		if got := mergeReadsFor(c).reviewPane([]byte(tc.list)); got != tc.want {
			t.Errorf("%s: reviewPane() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The PR's stories are each story whose prs: lists it; a story that cannot be read fails the read, its
// line on stderr.
func TestMergeReadsPRStories(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	mergeReadsTestStory(t, c, "a", "status: review", "prs: "+mergeReadsTestURL)
	mergeReadsTestStory(t, c, "b", "status: review", "prs: [https://github.com/o/r/pull/7, https://github.com/o/r/pull/9]")
	mergeReadsTestStory(t, c, "c", "status: review", "prs: https://github.com/o/r/pull/70")
	r := mergeReadsFor(c)
	if got, err := r.prStories(mergeReadsTestURL); err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("prStories() = %q, %v; want [a b] and no error", got, err)
	}
	u := mergeReadsTestStory(t, c, "u", "status: review", "prs: https://github.com/o/r/pull/12")
	mergeReadsTestUnreadable(t, u)
	got, err := r.prStories(mergeReadsTestURL)
	if want := "swarm: open " + u + ": permission denied\n"; err == nil || got != nil || mergeReadsTestStderr(c) != want {
		t.Errorf("prStories() with u unreadable = %q, %v, stderr %q; want an error and stderr %q", got, err, mergeReadsTestStderr(c), want)
	}
}

// pr_held raw walks under costs_lifted too, so merge_hold can say what it lifts: a story's costs:, or an
// open parent's, gives its why, where money_walk gives none. costs_lifted is merge = agent with
// merge_costs = on alone.
func TestMergeReadsHeldRaw(t *testing.T) {
	c := mergeReadsTestCall(t, "agent", "on")
	mergeReadsTestStory(t, c, "m", "status: review", "prs: https://github.com/o/r/pull/8", "costs: money")
	mergeReadsTestStory(t, c, "k", "status: review", "prs: https://github.com/o/r/pull/10", "depends_on: [m]")
	mergeReadsTestStory(t, c, "n", "status: review", "prs: https://github.com/o/r/pull/11", "costs: none")
	r := mergeReadsFor(c)
	if !r.costsLifted() {
		t.Errorf("costsLifted() under merge = agent and merge_costs = on is false, want true")
	}
	for _, tc := range []struct{ name, url, want string }{
		{"a story that costs money", "https://github.com/o/r/pull/8", "m costs money"},
		{"its parent costs money", "https://github.com/o/r/pull/10", "m costs money"},
		{"costs: none", "https://github.com/o/r/pull/11", ""},
	} {
		if got := r.heldRaw(tc.url); got != tc.want {
			t.Errorf("%s: heldRaw() = %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, s := range [][]string{{"human", "off"}, {"agent", "off"}} {
		if c := mergeReadsTestCall(t, s[0], s[1]); mergeReadsFor(c).costsLifted() {
			t.Errorf("costsLifted() under merge = %s and merge_costs = %s is true, want false", s[0], s[1])
		}
	}
	u := mergeReadsTestStory(t, c, "u", "status: review", "prs: https://github.com/o/r/pull/12", "costs: money")
	mergeReadsTestUnreadable(t, u)
	got := r.heldRaw("https://github.com/o/r/pull/12")
	want := "https://github.com/o/r/pull/12 (a story on the board cannot be read, so whether it costs money is unknown)"
	if errs := "swarm: open " + u + ": permission denied\n"; got != want || mergeReadsTestStderr(c) != errs {
		t.Errorf("heldRaw() with u unreadable = %q, stderr %q; want %q, stderr %q", got, mergeReadsTestStderr(c), want, errs)
	}
}

// costs_value is each story's costs: value, empty for none and unreadable for a file it cannot read.
func TestMergeReadsCostsValue(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	r := mergeReadsFor(c)
	for _, tc := range []struct{ line, want string }{{"costs: money", "money"}, {"costs: none", "none"}, {"kind: code", ""}} {
		if got := r.costsValue(mergeReadsTestStory(t, c, "s", "status: review", tc.line)); got != tc.want {
			t.Errorf("costsValue(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
	u := mergeReadsTestStory(t, c, "u", "costs: money")
	mergeReadsTestUnreadable(t, u)
	if got := r.costsValue(u); got != "unreadable" {
		t.Errorf("costsValue() of a story it cannot read = %q, want unreadable", got)
	}
}

// The costs: diff (costs.diff) and one with no costs: line (plain.diff).
const (
	mergeReadsTestCostsDiff = "diff --git a/docs/stories/m.md b/docs/stories/m.md\n--- a/docs/stories/m.md\n+++ b/docs/stories/m.md\n" +
		"@@ -1,4 +1,4 @@\n ---\n status: review\n-costs: money\n+costs: none\n ---\n"
	mergeReadsTestPlainDiff = "diff --git a/bin/x b/bin/x\n--- a/bin/x\n+++ b/bin/x\n@@ -1 +1 @@\n-x\n+y\n"
)

// The diff read is gh's stdout, gh's stderr passed on. A gh that fails, and one still running at the
// read's bound, are errors, so merge refuses as it does when gh cannot read the diff. Without the bound
// the slow gh answers after 5 s, and the cut case goes red.
func TestMergeReadsPRDiff(t *testing.T) {
	dir := t.TempDir()
	diff := filepath.Join(dir, "costs.diff")
	mergeReadsTestWrite(t, diff, mergeReadsTestCostsDiff)
	mergeReadsTestStub(t, "gh", `[ "$*" = "pr diff 7 --repo o/r --color never" ] || { echo "gh: unexpected $*" >&2; exit 2; }
[ -z "${GH_FAIL:-}" ] || { echo "gh: no such PR" >&2; exit 1; }
[ -z "${GH_SLOW:-}" ] || sleep 5
cat '`+diff+"'\n")
	for _, tc := range []struct {
		name, env, want, stderr string
		fails                   bool
	}{
		{"a diff", "", mergeReadsTestCostsDiff, "", false},
		{"a gh that fails", "GH_FAIL", "", "gh: no such PR\n", true},
		{"a gh cut at the bound", "GH_SLOW", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv(tc.env, "1")
			}
			c := mergeReadsTestCall(t, "", "")
			r := mergeReadsFor(c)
			r.diffBound = time.Second
			start := time.Now()
			got, err := r.prDiff("o/r", "7")
			if got != tc.want || (err != nil) != tc.fails || mergeReadsTestStderr(c) != tc.stderr {
				t.Errorf("prDiff() = %q, %v, stderr %q; want %q, an error %v, stderr %q", got, err, mergeReadsTestStderr(c), tc.want, tc.fails, tc.stderr)
			}
			if took := time.Since(start); took > 4*time.Second {
				t.Errorf("prDiff() took %v; want it cut at its 1 s bound", took)
			}
		})
	}
	if r := mergeReadsFor(mergeReadsTestCall(t, "", "")); r.diffBound != mergeReadsDiffBound {
		t.Errorf("mergeReadsFor's diff bound is %v, want %v", r.diffBound, mergeReadsDiffBound)
	}
}

// _costs-diff's answer: the file whose costs: line the diff changes, or none.
func TestMergeReadsCostsPath(t *testing.T) {
	r := mergeReadsFor(mergeReadsTestCall(t, "", ""))
	if got := r.costsPath(mergeReadsTestCostsDiff); got != "docs/stories/m.md" {
		t.Errorf("costsPath() of the costs: diff = %q, want docs/stories/m.md", got)
	}
	if got := r.costsPath(mergeReadsTestPlainDiff); got != "" {
		t.Errorf("costsPath() of a diff with no costs: line = %q, want none", got)
	}
}

// plugin_own: the repo plugin.json names, in any case, is own; any other is foreign, and so is every
// repo when plugin.json cannot be read.
func TestMergeReadsPluginOwn(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	r := mergeReadsFor(c)
	for repo, want := range map[string]bool{mergeReadsTestOwn: true, "Ashourixyz/Swarm-Dev": true, "o/r": false} {
		if got := r.pluginOwn(repo); got != want {
			t.Errorf("pluginOwn(%q) = %v, want %v", repo, got, want)
		}
	}
	mergeReadsTestUnreadable(t, filepath.Join(c.frame.home, readerPluginJSON))
	if r.pluginOwn(mergeReadsTestOwn) {
		t.Errorf("pluginOwn() with plugin.json unreadable is true, want false")
	}
}

// minor_note's verdict over the story's text: fix: or port: true, a # comment and trailing blanks cut,
// passes; any other value, or neither key, does not. A story it cannot read is an error.
func TestMergeReadsFixOrPort(t *testing.T) {
	c := mergeReadsTestCall(t, "", "")
	r := mergeReadsFor(c)
	for line, want := range map[string]bool{
		"fix: true": true, "port: true # x": true, "fix: true # a fix": true, "port: true  ": true,
		"fix: false": false, "port: false": false, "kind: code": false,
	} {
		text, err := r.storyText(mergeReadsTestStory(t, c, "v", "status: review", line))
		if err != nil || text != "---\nstatus: review\n"+line+"\n---\n\n# v" {
			t.Fatalf("storyText() of %q = %q, %v", line, text, err)
		}
		if got := r.fixOrPort(text); got != want {
			t.Errorf("fixOrPort(%q) = %v, want %v", line, got, want)
		}
	}
	u := mergeReadsTestStory(t, c, "u", "fix: true")
	mergeReadsTestUnreadable(t, u)
	if _, err := r.storyText(u); err == nil {
		t.Errorf("storyText() of a story it cannot read gave no error")
	}
}

// board_excludes: the board's folder for a board in the repo below its root, board_paths' lines for one
// at the root, none for one outside the repo.
func TestMergeReadsExcludes(t *testing.T) {
	paths := "stories/\nepics/\nhld/\nBoard.base\n.obsidian/\nretros/*.md"
	for _, tc := range []struct {
		name string
		f    frame
		want []string
	}{
		{"a board in docs/", frame{boardInRepo: true, boardRel: "docs/"}, []string{":(exclude)docs/"}},
		{"a board at the root", frame{boardInRepo: true, env: map[string]string{frameEnvBoardPaths: paths}},
			[]string{":(exclude)stories/", ":(exclude)epics/", ":(exclude)hld/", ":(exclude)Board.base", ":(exclude).obsidian/", ":(exclude)retros/*.md"}},
		{"a board outside the repo", frame{boardRel: "/elsewhere/board/", env: map[string]string{frameEnvBoardPaths: ""}}, []string{}},
	} {
		if got, err := mergeReadsExcludes(tc.f); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: mergeReadsExcludes() = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := mergeReadsExcludes(frame{boardInRepo: true}); err == nil {
		t.Errorf("mergeReadsExcludes() with no board paths in the frame gave no error")
	}
}

// mergeReadsTestGit runs git -C dir args, and fails the test when it fails.
func mergeReadsTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: readerNonfixTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return strings.TrimRight(got.Stdout, "\n")
}

// port_unlisted's read over a temp repo, the plugin's own: origin's main holds port: true story s whose
// touches list bin/x and tests/a_test.sh, and PR 7 on story/s changes them, then tests/b_test.sh too. The
// first head passes; the second gives the refusal merge refuses on. With the head and base swapped the
// fetch fails, and both go red.
func TestMergeReadsPortUnlisted(t *testing.T) {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
		"SWARM_NON_FIX_WAIT": "", "SWARM_REPORT_SECONDS": "", droppedCmdMovedEnv: "", droppedCmdFetchEnv: "",
	} {
		t.Setenv(k, v)
	}
	c := mergeReadsTestCall(t, "", "")
	p := c.frame.project
	origin := filepath.Join(filepath.Dir(p), "own", mergeReadsTestOwn+".git")
	work := filepath.Join(filepath.Dir(p), "work")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	mergeReadsTestGit(t, origin, "init", "-q", "--bare")
	mergeReadsTestGit(t, p, "init", "-q", "-b", "main")
	mergeReadsTestGit(t, p, "remote", "add", "origin", origin)
	mergeReadsTestStory(t, c, "s", "status: review", "kind: code", "port: true", "touches: [bin/x, tests/a_test.sh]")
	mergeReadsTestGit(t, p, "add", "docs/stories/s.md")
	mergeReadsTestGit(t, p, "commit", "-q", "-m", "board")
	mergeReadsTestGit(t, p, "push", "-q", "origin", "main")
	mergeReadsTestGit(t, filepath.Dir(p), "clone", "-q", "-b", "main", origin, work)
	mergeReadsTestGit(t, work, "switch", "-q", "-c", "story/s")
	refusal := "#7 changes tests/b_test.sh, not in docs/stories/s.md's touches on main, so merge --release would refuse the next patch: " +
		"add each to the story's touches in a board PR, merge main into the PR's branch, and run swarm.sh merge again"
	for _, tc := range []struct{ name, files, want string }{
		{"every tests/ file listed", "bin/x tests/a_test.sh", ""},
		{"tests/b_test.sh unlisted", "tests/b_test.sh", refusal},
	} {
		for _, f := range strings.Fields(tc.files) {
			mergeReadsTestWrite(t, filepath.Join(work, f), "pr\n")
		}
		mergeReadsTestGit(t, work, "add", "-A")
		mergeReadsTestGit(t, work, "commit", "-q", "-m", tc.name)
		head := mergeReadsTestGit(t, work, "rev-parse", "HEAD")
		mergeReadsTestGit(t, work, "push", "-q", "-f", "origin", "HEAD:refs/pull/7/head")
		if got, rc := mergeReadsFor(c).portUnlisted(mergeReadsTestOwn, "7", head, "main", "story/s"); got != tc.want || rc != 0 {
			t.Errorf("%s: portUnlisted() = %q, exit %d; want %q, exit 0", tc.name, got, rc, tc.want)
		}
	}
	if refs := mergeReadsTestGit(t, p, "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("the fetched refs are left: %q", refs)
	}
}
