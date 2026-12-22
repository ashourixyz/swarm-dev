package merge

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Every want here is bash's, recorded from bin/lib/merge.sh's pinned_files, story_files and epic_guard
// with the same inputs: pinned_files over the binary's own _ci-gate with gh stubbed, story_files with
// pinned_files, protected_hold, fm and origin_repo stubbed, and epic_guard with epic_unticketed and
// stage_gate stubbed, each stub logging its call. The PR shows the harness and its output.

const (
	guardTestHead = "1111111111111111111111111111111111111111"
	guardTestURL  = "https://github.com/o/r/pull/7"
	guardTestItem = "/p/proj/board/stories/s.md"
	guardTestFix  = "; commit it as status: draft first, then run /swarm-dev:epic e"
	guardTestNo   = guardTestURL + " sets e active with no ticket (agreed: within the last 7 days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on)"
	// guardTestEpics is a read that changes a code file and an epic, guardTestCode one with only the code.
	guardTestEpics = "modified bin/x.sh\nadded board/epics/e.md"
	guardTestCode  = "modified bin/x.sh"
	guardTestRead  = "cannot tell whether " + guardTestURL + " sets an epic active with no ticket (its files at 1111111 could not be read: gh: HTTP 502), so it waits on the user's merge"
)

// guardTestHost answers each gh call with run, logging its words. A run whose Exit is -2 blocks until
// ctx ends and gives the cut, as the gh adapter does when the wait passes.
type guardTestHost struct {
	run   iface.GhResult
	calls []string
}

func (h *guardTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	if h.run.Exit == -2 {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return h.run
}

// TestGuardPinnedFilesAsBashGaveIt pins GuardPinnedFiles to pinned_files: the lines of a read, a
// renamed file's old path among them; a failed read's line with its "error " off; the cut at the wait,
// named in the wait's words; and files-status' own refusal of a PR that changes no file.
func TestGuardPinnedFilesAsBashGaveIt(t *testing.T) {
	compare := "api repos/o/r/compare/main..." + guardTestHead
	for _, c := range []struct {
		name    string
		changed int
		run     iface.GhResult
		want    string
		wantOK  bool
		calls   []string
	}{
		{name: "a read", changed: 2, run: answered(`{"files":[{"filename":"bin/x.sh","status":"modified"},` +
			`{"filename":"board/epics/e.md","status":"renamed","previous_filename":"board/epics/old.md"}]}`),
			want: "modified bin/x.sh\nrenamed board/epics/e.md\nrenamed board/epics/old.md", wantOK: true, calls: []string{compare}},
		{name: "gh fails", changed: 2, run: failed(1, "gh: Not Found (HTTP 404)\n"),
			want: "gh " + compare + ": gh: Not Found (HTTP 404)", calls: []string{compare}},
		{name: "past the wait", changed: 2, run: iface.GhResult{Exit: -2}, want: "the compare took over 4s", calls: []string{compare}},
		{name: "no file", changed: 0, run: answered(`{"files":[]}`), want: "the PR changes no file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := &guardTestHost{run: c.run}
			gate := Deps{Host: host, Getenv: func(string) string { return "" }, Sleep: func(time.Duration) {}}
			call := GuardPinnedCall{Repo: "o/r", N: "7", Changed: c.changed, Base: "main", Head: guardTestHead,
				Wait: 200 * time.Millisecond, Limit: "4", ReadWait: "0"}
			out, ok := GuardPinnedFiles(call, gate)
			if out != c.want || ok != c.wantOK {
				t.Errorf("gave %q, %v; want %q, %v", out, ok, c.want, c.wantOK)
			}
			if !slices.Equal(host.calls, c.calls) {
				t.Errorf("gh ran %q, want %q", host.calls, c.calls)
			}
		})
	}
}

// guardTestStory is one story_files case: the settings and reads it runs on (each zero value bash's
// default in the recording: merge = human, merge_protected = off, lead_epics = off, the board in the
// repo, two files changed, the story in review naming no repo:), and what bash left.
type guardTestStory struct {
	name                        string
	merge, protected, leadEpics string
	outside, none, noItem       bool   // the board outside the repo, no file changed, no item in review
	repo                        string // the PR's, o/r when empty
	root                        bool   // the board at the repo's root, not in board/
	read                        string
	readFails                   bool
	held                        string // protected_hold's refusal
	storyRepo, own              string
	ownCause                    *OriginCause
	files                       []string
	grant                       *GuardRead
	refusal, hold               string
	calls                       []string
}

// guardTestStoryRun runs GuardStoryFiles on c, each read logging its call as the recording's stubs did.
func guardTestStoryRun(c guardTestStory) (GuardFiles, []string) {
	var calls []string
	s := GuardStory{URL: guardTestURL, Head: guardTestHead, Repo: cmp.Or(c.repo, "o/r"), Changed: 2,
		Merge: cmp.Or(c.merge, "human"), MergeProtected: cmp.Or(c.protected, "off"), LeadEpics: cmp.Or(c.leadEpics, "off"),
		BoardInRepo: !c.outside, BoardRel: guardTestRel(c.root), Item: guardTestItem, Project: "/p/proj", Limit: "4"}
	if c.none {
		s.Changed = 0
	}
	if c.noItem {
		s.Item = ""
	}
	s.Pinned = func() (string, bool) { calls = append(calls, "read"); return c.read, !c.readFails }
	s.Protected = func(ok bool, out string) (string, string) {
		calls = append(calls, "protected "+map[bool]string{true: "ok", false: "failed"}[ok]+": "+out)
		if c.held != "" {
			return c.held, "protected"
		}
		return "", ""
	}
	s.StoryRepo = func(file string) string { calls = append(calls, "repo: of "+file); return c.storyRepo }
	s.Origin = func() (string, *OriginCause) { calls = append(calls, "origin"); return c.own, c.ownCause }
	return GuardStoryFiles(s), calls
}

// guardTestRel is board_rel for the recording's board: "" at the root, else board/.
func guardTestRel(root bool) string {
	if root {
		return ""
	}
	return "board/"
}

// TestGuardStoryFilesAsBashGaveIt pins GuardStoryFiles to story_files: no read where no check needs
// one, the protected hold's read and refusal under merge = agent, the read handed to the grant's hold
// under merge = human, the guard's refusal of a failed read, and story_elsewhere's skip and refusals.
func TestGuardStoryFilesAsBashGaveIt(t *testing.T) {
	epics := []string{"bin/x.sh", "board/epics/e.md"}
	elsewhere := []string{"read", "repo: of " + guardTestItem, "origin"}
	held := "held: s (its files at 1111111 could not be read: gh: HTTP 502, so whether it changes a path only the user merges is unknown); the user merges it"
	for _, c := range []guardTestStory{
		{name: "the board outside the repo", outside: true, read: guardTestEpics},
		{name: "lead_epics on", leadEpics: "on", read: guardTestEpics},
		{name: "no file changed", none: true, read: guardTestEpics},
		{name: "agent, the guard off: the files cleared", merge: "agent", outside: true, read: guardTestEpics,
			calls: []string{"read", "protected ok: " + guardTestEpics}},
		{name: "agent, a failed read: the protected hold's line", merge: "agent", read: "gh: HTTP 502", readFails: true, held: held,
			refusal: held, hold: "protected", calls: []string{"read", "protected failed: gh: HTTP 502"}},
		{name: "human, a failed read", read: "gh: HTTP 502", readFails: true, refusal: guardTestRead, calls: []string{"read"}},
		{name: "human, merge_protected on, the guard off: the grant's hold takes the read", protected: "on", outside: true,
			read: guardTestEpics, grant: &GuardRead{OK: true, Out: guardTestEpics}, calls: []string{"read"}},
		{name: "human, merge_protected code, a failed read", protected: "code", read: "gh: HTTP 502", readFails: true,
			grant: &GuardRead{Out: "gh: HTTP 502"}, refusal: guardTestRead, calls: []string{"read"}},
		{name: "no epic file", read: guardTestCode, files: []string{"bin/x.sh"}, calls: []string{"read"}},
		{name: "a story naming another repo, its PR in the board's", read: guardTestEpics, storyRepo: "other", own: "o/r",
			files: epics, calls: elsewhere},
		{name: "a story in another repo", repo: "o/other", read: guardTestEpics, storyRepo: "other", own: "o/r", calls: elsewhere},
		{name: "a story naming another repo, its PR's repo in upper case", repo: "O/R", read: guardTestEpics, storyRepo: "other",
			own: "o/r", files: epics, calls: elsewhere},
		{name: "a story naming this repo", read: guardTestEpics, storyRepo: "proj", files: epics,
			calls: []string{"read", "repo: of " + guardTestItem}},
		{name: "the board's repo: gh fails", read: guardTestEpics, storyRepo: "other",
			ownCause: &OriginCause{Kind: OriginFailed, Last: "HTTP 502"}, calls: elsewhere,
			refusal: "cannot tell whether " + guardTestURL + ", whose story names repo other, is in the board's repo: gh repo view failed (HTTP 502); run swarm.sh merge again"},
		{name: "the board's repo: no origin", read: guardTestEpics, storyRepo: "other", ownCause: &OriginCause{Kind: OriginNone}, calls: elsewhere,
			refusal: "cannot tell whether " + guardTestURL + ", whose story names repo other, is in the board's repo: " +
				"/p/proj, the board's repo, has no origin remote: add one (git remote add origin <its URL>) and run swarm.sh merge again, or merge it by hand"},
		{name: "no item in review (--lead)", noItem: true, read: guardTestEpics, storyRepo: "other", files: epics, calls: []string{"read"}},
		{name: "the board at the root", root: true, read: "added epics/e.md", files: []string{"epics/e.md"},
			calls: []string{"read", "repo: of " + guardTestItem}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, calls := guardTestStoryRun(c)
			if !slices.Equal(got.Files, c.files) || got.Refusal != c.refusal || got.Hold != c.hold {
				t.Errorf("files %q, refusal %q, hold %q; want files %q, refusal %q, hold %q", got.Files, got.Refusal, got.Hold, c.files, c.refusal, c.hold)
			}
			if (got.Grant == nil) != (c.grant == nil) || got.Grant != nil && *got.Grant != *c.grant {
				t.Errorf("handed the grant's hold %+v, want %+v", got.Grant, c.grant)
			}
			if !slices.Equal(calls, c.calls) {
				t.Errorf("read %q, want %q", calls, c.calls)
			}
		})
	}
}

// guardTestEpic is one epic_guard case: the route, the board's path, the files and each reader's
// answer, and what bash refused, with each reader's call.
type guardTestEpic struct {
	name, only      string
	root            bool
	files           []string
	unticketed      string
	unticketedFails bool
	stages          string
	stagesFails     bool
	want            string
	calls           []string
}

// TestGuardAsBashGaveIt pins Guard to epic_guard: only board epics are read, one at a time and then
// the stages over all; an epic with no ticket, a deleted epic's clause, a reader that fails with or
// without a reason, a read error at either end reworded, and a stage refusal, each with the route's
// prefix on --board and --lead and none on the story route.
func TestGuardAsBashGaveIt(t *testing.T) {
	one := []string{"bin/x.sh", "board/epics/e.md"}
	read := "epic board/epics/e.md: bin/x.sh|board/epics/e.md"
	both := []string{read, "stages board/epics/e.md: bin/x.sh|board/epics/e.md"}
	stagesUnknown := ", so whether " + guardTestURL + " sets an epic active above the stage main allows is unknown"
	unknown := ", so whether " + guardTestURL + " sets e active with no ticket is unknown" + guardTestFix
	for _, c := range []guardTestEpic{
		{name: "no epic file", files: []string{"bin/x.sh"}},
		{name: "no board epic", files: []string{"board/epics/README.md", "board/epics/sub/e.md", "board/epicsx/e.md", "board/epics/e.txt"}},
		{name: "unticketed, the story route", files: one, unticketed: "e", want: guardTestNo + guardTestFix, calls: []string{read}},
		{name: "unticketed, --board", only: "--board", files: one, unticketed: "e", want: "--board: " + guardTestNo + guardTestFix, calls: []string{read}},
		{name: "unticketed, --lead", only: "--lead", files: one, unticketed: "e", want: "--lead: " + guardTestNo + guardTestFix, calls: []string{read}},
		{name: "a deleted epic's clause", files: one, unticketed: "e\t (its agreed: is board/epics/gone.md's, which this PR deletes)",
			want: guardTestNo + " (its agreed: is board/epics/gone.md's, which this PR deletes)" + guardTestFix, calls: []string{read}},
		{name: "an epic reader that fails silently", files: one, unticketedFails: true, want: "cannot check board/epics/e.md" + unknown, calls: []string{read}},
		{name: "a read error at the base", files: one, unticketedFails: true, unticketed: "cannot read board/epics/e.md at the base",
			want: "gh cannot read board/epics/e.md at main" + unknown, calls: []string{read}},
		{name: "a read error at the head", only: "--board", files: one, unticketedFails: true, unticketed: "cannot read board/epics/e.md at the head",
			want: "--board: gh cannot read board/epics/e.md at 1111111" + unknown, calls: []string{read}},
		{name: "another failure", files: one, unticketedFails: true, unticketed: "board/hld/h.md has a bad grants: on line 3",
			want: "board/hld/h.md has a bad grants: on line 3" + unknown, calls: []string{read}},
		{name: "a stage reader that fails silently", files: one, stagesFails: true, want: "cannot check the stages" + stagesUnknown, calls: both},
		{name: "a stage read error at the head", files: one, stagesFails: true, stages: "cannot read board/epics/e.md at the head",
			want: "gh cannot read board/epics/e.md at 1111111" + stagesUnknown, calls: both},
		{name: "a stage refusal", only: "--lead", files: one, stages: "board/epics/e.md sets stage: 4, above the 3 that v0.3.1 allows (exit 0)",
			want: "--lead: board/epics/e.md sets stage: 4, above the 3 that v0.3.1 allows (exit 0)", calls: both},
		{name: "two epics that pass", files: []string{"board/epics/a.md", "board/epics/b.md"}, calls: []string{
			"epic board/epics/a.md: board/epics/a.md|board/epics/b.md", "epic board/epics/b.md: board/epics/a.md|board/epics/b.md",
			"stages board/epics/a.md|board/epics/b.md: board/epics/a.md|board/epics/b.md"}},
		{name: "the board at the root", root: true, files: []string{"epics/e.md", "board/epics/x.md", "epics/README.md"}, unticketed: "e",
			want: guardTestNo + guardTestFix, calls: []string{"epic epics/e.md: epics/e.md|board/epics/x.md|epics/README.md"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			g := GuardCall{Only: c.only, URL: guardTestURL, Base: "main", Head: guardTestHead, BoardRel: guardTestRel(c.root), AgreedMaxAge: 7,
				Files: c.files,
				Unticketed: func(p string, changed []string) (string, bool) {
					calls = append(calls, "epic "+p+": "+strings.Join(changed, "|"))
					return c.unticketed, !c.unticketedFails
				},
				Stages: func(paths, changed []string) (string, bool) {
					calls = append(calls, "stages "+strings.Join(paths, "|")+": "+strings.Join(changed, "|"))
					return c.stages, !c.stagesFails
				},
			}
			if got := Guard(g); got != c.want {
				t.Errorf("refused %q, want %q", got, c.want)
			}
			if !slices.Equal(calls, c.calls) {
				t.Errorf("read %q, want %q", calls, c.calls)
			}
		})
	}
}
