package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// Each want in this file was recorded from main's bash: the PR that adds the file quotes the script,
// which builds these fixtures, sources bin/swarm.sh without its last line in each project and runs the
// bash functions merge_pr reaches (epic_unticketed, stage_gate, fm, _reader pr-hld, hld_grants,
// grants, board, board_rel, board_ready --review, base_merged and base_merged_from).

// mergeBoardReadsTestHead is the PR's pinned head in the guard's fixture, and mergeBoardReadsTestNow
// the instant the ticket rule reads as now (SWARM_DASH_NOW), 2026-12-22T12:00:00Z. The agreed: dates
// are 2026-12-19 and 2026-12-20, inside the 7 days back from that day in every time zone.
const (
	mergeBoardReadsTestHead = "1111111111111111111111111111111111111111"
	mergeBoardReadsTestNow  = "1797940800"
)

// The guard's fixture: the base, which origin's main and the fake gh's main/ both hold, and the head,
// which the fake gh holds under the pinned head. The PR deletes old (agreed 2026-12-19), renames ren-a
// to ren-b and adds e-new (no ticket), e-ok (a fresh agreed:), e-reuse (old's agreed:) and e-stage
// (under h, at stage v0.2.0, which a base with no tag does not allow).
var (
	mergeBoardReadsTestBase = map[string]string{
		"docs/hld/h.md":       "---\nstatus: agreed\ngrants: [epics]\n---\n\n# h\n",
		"docs/epics/old.md":   "---\nstatus: active\nagreed: 2026-12-19\n---\n\n# old\n",
		"docs/epics/ren-a.md": "---\nstatus: active\n---\n\n# ren\n",
	}
	mergeBoardReadsTestHeadFiles = map[string]string{
		"docs/hld/h.md":         "---\nstatus: agreed\ngrants: [epics]\n---\n\n# h\n",
		"docs/epics/e-new.md":   "---\nstatus: active\n---\n\n# e-new\n",
		"docs/epics/e-ok.md":    "---\nstatus: active\nagreed: 2026-12-20\n---\n\n# e-ok\n",
		"docs/epics/e-reuse.md": "---\nstatus: active\nagreed: 2026-12-19\n---\n\n# e-reuse\n",
		"docs/epics/ren-b.md":   "---\nstatus: active\n---\n\n# ren\n",
		"docs/epics/e-stage.md": "---\nstatus: active\nhld: h\nstage: v0.2.0\n---\n\n# e-stage\n",
	}
)

// mergeBoardReadsTestFiles is the compare's file list for the guard's PR, and mergeBoardReadsTestChanged
// every path it changes, as story_files hands them to epic_guard.
const mergeBoardReadsTestFiles = `[{"filename": "docs/epics/old.md", "status": "removed"},
{"filename": "docs/epics/e-new.md", "status": "added"}, {"filename": "docs/epics/e-ok.md", "status": "added"},
{"filename": "docs/epics/e-reuse.md", "status": "added"},
{"filename": "docs/epics/ren-b.md", "status": "renamed", "previous_filename": "docs/epics/ren-a.md"},
{"filename": "docs/epics/e-stage.md", "status": "added"}]`

var mergeBoardReadsTestChanged = []string{"docs/epics/old.md", "docs/epics/e-new.md", "docs/epics/e-ok.md",
	"docs/epics/e-reuse.md", "docs/epics/ren-a.md", "docs/epics/ren-b.md", "docs/epics/e-stage.md"}

// mergeBoardReadsTestHost is the fake gh of the guard's PR: a contents read serves root/<ref>/<path>, or
// a 404; a compare read lists files. It logs each call's last argument, the API path.
type mergeBoardReadsTestHost struct {
	root  string
	files string
	calls *[]string
}

func (h mergeBoardReadsTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	last := args[len(args)-1]
	*h.calls = append(*h.calls, last)
	if _, query, ok := strings.Cut(last, "/contents/"); ok {
		p, ref, _ := strings.Cut(query, "?ref=")
		if b, err := os.ReadFile(filepath.Join(h.root, ref, p)); err == nil {
			return iface.GhResult{Stdout: b}
		}
		return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
	}
	if strings.Contains(last, "/compare/main..."+mergeBoardReadsTestHead) {
		return iface.GhResult{Stdout: []byte(`{"files": ` + h.files + `}`)}
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("stub: unexpected gh " + strings.Join(args, " ") + "\n")}
}

// mergeBoardReadsTestWrite writes each file of files under root.
func mergeBoardReadsTestWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		readerEpicguardWrite(t, root, p, body)
	}
}

// mergeBoardReadsTestGuard is the guard's fixture: origin, a repo whose main is the base; the project, a
// clone with origin as its remote and the board in docs/, holding stories s-other (repo: other) and
// s-here; and the fake gh's files. It gives the reads of a merge of PR o/r#7 on the story route, and the
// fake gh's log.
func mergeBoardReadsTestGuard(t *testing.T) (*mergeBoardReads, *[]string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("SWARM_DASH_NOW", mergeBoardReadsTestNow)
	root := t.TempDir()
	origin, project, ghRoot := filepath.Join(root, "origin"), filepath.Join(root, "project"), filepath.Join(root, "gh")
	mergeBoardReadsTestWrite(t, origin, mergeBoardReadsTestBase)
	mergeBoardReadsTestWrite(t, filepath.Join(ghRoot, "main"), mergeBoardReadsTestBase)
	mergeBoardReadsTestWrite(t, filepath.Join(ghRoot, mergeBoardReadsTestHead), mergeBoardReadsTestHeadFiles)
	mergeBoardReadsTestWrite(t, project, map[string]string{
		"docs/stories/s-other.md": "---\nstatus: review\nrepo: other\n---\n\n# s-other\n",
		"docs/stories/s-here.md":  "---\nstatus: review\n---\n\n# s-here\n",
	})
	epicReaderGit(t, origin, "init", "-q", "--template=", "-b", "main")
	epicReaderGit(t, origin, "add", "-A")
	epicReaderGit(t, origin, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	epicReaderGit(t, project, "init", "-q", "--template=", "-b", "main")
	epicReaderGit(t, project, "remote", "add", "origin", origin)
	var calls []string
	c := &call{stdin: strings.NewReader(""), stdout: &strings.Builder{}, stderr: &strings.Builder{}, store: store.Files{},
		frame: frame{project: project, board: project + "/docs", boardRel: "docs/", boardInRepo: true}}
	host := mergeBoardReadsTestHost{root: ghRoot, files: mergeBoardReadsTestFiles, calls: &calls}
	pr := epicguard.MergeReader{GHRepo: "o/r", PR: "7", BaseBranch: "main", HeadSHA: mergeBoardReadsTestHead, Wait: 60}
	return newMergeBoardReads(c, host, git.Repo{}, pr), &calls
}

// The guard's reads, one merge run: epic_unticketed on each epic the PR sets active, then stage_gate
// over them all, and the story's repo:. If the reads stopped sharing one reader, the run would list the
// PR's files from gh once per read, where merge_pr's flist kept it to one. If a renamed epic were read
// at its new path only, ren-b would read as new and be refused. If the deleted epic old were not read
// at the base, e-reuse would pass on old's agreed:. If the gate were not the stage rule, or ran git
// anywhere but the project, e-stage would pass or the gate would fail.
func TestMergeBoardReadsGuard(t *testing.T) {
	r, calls := mergeBoardReadsTestGuard(t)
	for _, tc := range []struct{ epic, want string }{
		{"e-new", "e-new"},
		{"e-ok", ""},
		{"e-reuse", "e-reuse\t: the agreed: date it carries is old's, an epic this PR deletes"},
		{"ren-b", ""},
		{"e-stage", ""},
	} {
		got, err := r.Unticketed("docs/epics/"+tc.epic+".md", mergeBoardReadsTestChanged)
		if got != tc.want || err != nil {
			t.Errorf("Unticketed(%s) = %q, %v; want %q", tc.epic, got, err, tc.want)
		}
	}
	got, err := r.Stage(mergeBoardReadsTestChanged, mergeBoardReadsTestChanged)
	want := "e-stage goes active at stage v0.2.0, above what main allows (no v<x.y.z> tag found, below v0.1.0, " +
		"and no v0.2.0 epic active there); commit it as status: draft: next's stage step sets it active once v0.1.0 is tagged"
	if got != want || err != nil {
		t.Errorf("Stage = %q, %v; want %q", got, err, want)
	}
	lists := 0
	for _, c := range *calls {
		if strings.Contains(c, "/compare/") {
			lists++
		}
	}
	if lists != 1 {
		t.Errorf("one merge run's guard listed the PR's files %d times; want 1. gh's calls:\n%s", lists, strings.Join(*calls, "\n"))
	}
	for _, tc := range []struct{ story, want string }{{"s-other", "other"}, {"s-here", ""}} {
		got, err := r.FM(r.c.frame.board+"/stories/"+tc.story+".md", "repo")
		if got != tc.want || err != nil {
			t.Errorf("FM(%s, repo) = %q, %v; want %q", tc.story, got, err, tc.want)
		}
	}
}

// mergeBoardReadsTestGrant is the reads of a merge over the grants tests' project at root, its board
// outside the repo and merge_protected off, the fake gh's PR changing files, and gives the call too.
func mergeBoardReadsTestGrant(root string, files ...string) (*mergeBoardReads, *call) {
	var calls []string
	c := &call{stdin: strings.NewReader(""), stdout: &strings.Builder{}, stderr: &strings.Builder{}, store: store.Files{},
		frame: frame{project: root, board: root + "/docs", home: root + "/home", boardRel: "docs/",
			settings: []setting{{key: readerPRHLDProtectKey, value: "off"}}}}
	host := grantsTestHost{root: root, files: files, calls: &calls}
	return newMergeBoardReads(c, host, grantsTestGit{origin: "https://github.com/o/r.git", calls: &calls}, epicguard.MergeReader{}), c
}

// The grant's reads: the HLD over the PR, story s1's, at the pinned head (a, which grants merge); the
// grants of a, of n (none) and of bad (a grants: hld_grants dies on); the moved head; and a PR no story
// lists, under none for Find's reason. If HLD dropped the moved answer, merge_grant could not say the
// head moved. If Grants passed bad's partial grants or no error, a bad grants: would read as a grant.
func TestMergeBoardReadsGrant(t *testing.T) {
	root := grantsTestProject(t)
	r, c := mergeBoardReadsTestGrant(root, "modified:bin/x.sh")
	h, held, err := r.HLD(grantsTestURL, grantsTestHead, "main")
	if h != root+"/docs/hld/a.md" || held != "" || err != nil {
		t.Errorf("HLD at the pinned head = %q, %q, %v; want hld/a.md alone", h, held, err)
	}
	_, _, err = r.HLD(grantsTestURL, strings.Repeat("2", len(grantsTestHead)), "main")
	var moved *merge.PRHLDMoved
	if !errors.As(err, &moved) || moved.Head != grantsTestHead || moved.Base != "main" {
		t.Errorf("HLD pinned at another head: error %v; want a *merge.PRHLDMoved naming %s main", err, grantsTestHead)
	}
	h, held, err = r.HLD("https://github.com/o/r/pull/8", grantsTestHead, "main")
	if want := "no story's prs: lists the PR, and the board is in no git repo, so nothing else can place the PR under an HLD"; h != "" || held != want || err != nil {
		t.Errorf("HLD of a PR no story lists = %q, %q, %v; want none and %q", h, held, err, want)
	}
	for _, tc := range []struct {
		hld  string
		want []string
	}{{"a", []string{"merge"}}, {"n", nil}} {
		g, err := r.Grants(root + "/docs/hld/" + tc.hld + ".md")
		if !slices.Equal(g, tc.want) || err != nil {
			t.Errorf("Grants(%s) = %q, %v; want %q", tc.hld, g, err, tc.want)
		}
	}
	g, err := r.Grants(root + "/docs/hld/bad.md")
	var die *hld.DieError
	if want := root + "/docs/hld/bad.md:3: grants must be epics, stories, merge or release"; g != nil || !errors.As(err, &die) || die.Msg != want {
		t.Errorf("Grants(bad) = %q, %v; want no grants and the die line %q", g, err, want)
	}
	if errs := c.stderr.(*strings.Builder).String(); errs != "" {
		t.Errorf("the grant's reads wrote %q on stderr; want nothing", errs)
	}
}

// A PR Find holds for a protected path is under no HLD, and HLD gives Find's reason, the text
// `swarm.sh grants <PR URL>` prints after `held: `, which `_reader pr-hld` drops. If HLD dropped it,
// merge-protected-go's grant step could not name why the PR waits on the user.
func TestMergeBoardReadsHeldProtected(t *testing.T) {
	root := grantsTestProject(t)
	r, _ := mergeBoardReadsTestGrant(root, "modified:hooks/x.sh")
	h, held, err := r.HLD(grantsTestURL, grantsTestHead, "main")
	if want := "the PR changes hooks/x.sh, which only the user merges"; h != "" || held != want || err != nil {
		t.Errorf("HLD of a PR changing hooks/x.sh = %q, %q, %v; want none and %q", h, held, err, want)
	}
	_, out, _, _ := grantsTestRun(root, false, grantsTestHost{files: []string{"modified:hooks/x.sh"}}, grantsRun, grantsTestURL)
	if out != grantsHeld+held+"\n" {
		t.Errorf("swarm.sh grants printed %q; want held: and HLD's reason, %q", out, held)
	}
}

// HLD refuses a frame the PR's HLD read cannot run in, as `_reader pr-hld` does, with no gh call: one
// with no home has no plugin.json to name the plugin's own repo, so its protected paths are unknown.
func TestMergeBoardReadsHLDFrame(t *testing.T) {
	root := grantsTestProject(t)
	r, c := mergeBoardReadsTestGrant(root, "modified:bin/x.sh")
	c.frame.home = ""
	h, held, err := r.HLD(grantsTestURL, grantsTestHead, "main")
	if want := "merge needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under"; h != "" || held != "" || err == nil || err.Error() != want {
		t.Errorf("HLD with no home = %q, %q, %v; want the error %q", h, held, err, want)
	}
}

// The lookup's and the rounds' reads, on a board in docs/ and on one at the project root: the board's
// path in the repo, its stories then its epics (README.md left out), what is ready before a --board
// merge (the ready story and the one in review, not the blocked one), and the base merge an earlier run
// made of s's head aaa from bbb. If BaseMergedFrom dropped the answer, merge would never bring the
// story's worktree to the head it made.
func TestMergeBoardReadsLookup(t *testing.T) {
	for _, tc := range []struct{ where, rel string }{{"docs", "docs/"}, {".", ""}} {
		root := t.TempDir()
		b := filepath.Join(root, tc.where)
		mergeBoardReadsTestWrite(t, b, map[string]string{
			"stories/README.md":    "# stories\n",
			"stories/s-ready.md":   "---\nstatus: ready\nkind: code\n---\n\n# s-ready\n",
			"stories/s-blocked.md": "---\nstatus: blocked\nkind: code\n---\n\n# s-blocked\n",
			"stories/s-review.md":  "---\nstatus: review\nkind: code\nepic: e1\n---\n\n# s-review\n",
			"epics/e1.md":          "---\nstatus: active\n---\n\n# e1\n",
		})
		events := filepath.Join(root, ".swarm", "events.tsv")
		readerEpicguardWrite(t, root, ".swarm/events.tsv", "2026-12-01T00:00:00Z\tmerge\ts\tw:me\tbase-merged aaa from bbb ~~ version=0.48.1\n")
		errs := &strings.Builder{}
		c := &call{stdin: strings.NewReader(""), stdout: &strings.Builder{}, stderr: errs, store: store.Files{},
			frame: frame{project: root, board: b, boardRel: tc.rel, boardInRepo: true, agentKinds: "code docs chore", eventsLog: events}}
		r := newMergeBoardReads(c, grantsTestHostAnswer{}, grantsTestGit{}, epicguard.MergeReader{})
		if got := r.BoardRel(); got != tc.rel {
			t.Errorf("%s: BoardRel = %q; want %q", tc.where, got, tc.rel)
		}
		items, err := r.Items()
		want := []string{b + "/stories/s-blocked.md", b + "/stories/s-ready.md", b + "/stories/s-review.md", b + "/epics/e1.md"}
		if !slices.Equal(items, want) || err != nil {
			t.Errorf("%s: Items = %q, %v; want %q", tc.where, items, err, want)
		}
		ready, err := r.Ready()
		if want := []string{"s-ready -", "s-review e1"}; !slices.Equal(ready, want) || err != nil || errs.String() != "" {
			t.Errorf("%s: Ready = %q, %v, stderr %q; want %q and nothing on stderr", tc.where, ready, err, errs, want)
		}
		if !r.BaseMerged("s", "aaa") || r.BaseMerged("s", "ccc") {
			t.Errorf("%s: BaseMerged(s, aaa) = %v, BaseMerged(s, ccc) = %v; want true, false", tc.where, r.BaseMerged("s", "aaa"), r.BaseMerged("s", "ccc"))
		}
		if from, other := r.BaseMergedFrom("s", "aaa"), r.BaseMergedFrom("s", "ccc"); from != "bbb" || other != "" {
			t.Errorf("%s: BaseMergedFrom(s, aaa) = %q, BaseMergedFrom(s, ccc) = %q; want bbb and nothing", tc.where, from, other)
		}
	}
}
