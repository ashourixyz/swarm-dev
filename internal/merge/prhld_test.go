package merge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The board these tests read is testdata/prhld/docs, at docs/ in repo o/r. HLD a (agreed, grants
// merge) is over epic e, and through it over epic child and story s. HLD b is over epic eb and story
// t. HLD plan is agreed with ## Epics last (planBoardHLD's text), and planFake says it is due a plan.
// Epic p-three, a draft under plan, is on the board.
const (
	prHLDTestRepo = "o/r"
	prHLDTestN    = "7"
	prHLDTestURL  = "https://github.com/o/r/pull/7"
	prHLDTestHead = "1111111111111111111111111111111111111111"
	prHLDTestPin  = "2222222222222222222222222222222222222222"
	prHLDTestBase = "main"
	prHLDTestOwn  = "redscaresu/swarm-dev"
	prHLDNotFound = "gh: Not Found (HTTP 404)"
)

// prHLDTestHost answers gh by its arguments joined with spaces, and fails a call it has no answer
// for. It logs each call, and whether its context had a deadline.
type prHLDTestHost struct {
	t       *testing.T
	answers map[string]iface.GhResult
	calls   []string
	bounded []bool
}

func (h *prHLDTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	_, bounded := ctx.Deadline()
	h.calls, h.bounded = append(h.calls, call), append(h.bounded, bounded)
	r, ok := h.answers[call]
	if !ok {
		h.t.Errorf("gh ran %q, which has no answer", call)
		return failed(1, "no answer")
	}
	return r
}

// prHLDViewCall, prHLDFilesCall, prHLDCompareCall and prHLDAtCall are the gh calls Find makes: the
// PR's view, its files, base...sha's files, and path at the head.
func prHLDViewCall(repo string) string {
	return "pr view " + prHLDTestN + " --repo " + repo + " --json " + prHLDView
}

func prHLDFilesCall(repo string) string {
	return "api --paginate repos/" + repo + "/pulls/" + prHLDTestN + "/files?per_page=100"
}

func prHLDCompareCall(sha string) string {
	return "api repos/" + prHLDTestRepo + "/compare/" + prHLDTestBase + "..." + sha
}

func prHLDAtCall(path string) string {
	return "api -H " + contentsAccept + " repos/" + prHLDTestRepo + "/contents/" + path + "?ref=" + prHLDTestHead
}

// prHLDTestPR is PR #7 of repo at prHLDTestHead into main, which changes files, each
// "<status>:<path>". at holds each file's text at the head; a path it lacks answers a 404.
type prHLDTestPR struct {
	repo  string
	files []string
	at    map[string]string
}

// host is a prHLDTestHost answering the PR's view, its files, base...head's files, and each file at
// the head.
func (pr prHLDTestPR) host(t *testing.T) *prHLDTestHost {
	repo := prHLDOr(pr.repo, prHLDTestRepo)
	var list []string
	h := &prHLDTestHost{t: t, answers: map[string]iface.GhResult{}}
	for _, f := range pr.files {
		st, path, _ := strings.Cut(f, ":")
		list = append(list, fmt.Sprintf(`{"filename":%q,"status":%q}`, path, st))
		h.answers[prHLDAtCall(path)] = failed(1, prHLDNotFound)
		if text, ok := pr.at[path]; ok {
			h.answers[prHLDAtCall(path)] = answered(text)
		}
	}
	files := "[" + strings.Join(list, ",") + "]"
	h.answers[prHLDViewCall(repo)] = answered(fmt.Sprintf(`{"headRefOid":%q,"changedFiles":%d,"baseRefName":%q}`,
		prHLDTestHead, len(pr.files), prHLDTestBase))
	h.answers[prHLDFilesCall(repo)] = answered(files)
	h.answers[prHLDCompareCall(prHLDTestHead)] = answered(`{"files":` + files + `}`)
	return h
}

// prHLDOr is s, or or when s is "".
func prHLDOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// prHLDTestItems is PRHLDItems for these tests: a small Go copy of item_hld, enough for this board. A
// story starts at its epic:, an epic with an hld: answers, and one without goes on to its parent:.
// The answer is the board's hld/<name>.md when that has status: agreed. ItemHLD reads the board, and
// ViewHLD the view's File, the HLDs the board's. err, when set, is ItemHLD's error.
type prHLDTestItems struct {
	look  *planFake
	board string
	err   error
}

func (f prHLDTestItems) ItemHLD(item string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.walk(strings.TrimPrefix(item, f.board+"/"), f.read)
}

func (f prHLDTestItems) ViewHLD(view PlanView, rel string) (string, error) {
	return f.walk(rel, view.File)
}

func (f prHLDTestItems) read(rel string) ([]byte, bool) {
	text, err := store.Files{}.ReadFile(f.board + "/" + rel)
	return text, err == nil
}

func (f prHLDTestItems) walk(rel string, read func(string) ([]byte, bool)) (string, error) {
	text, ok := read(rel)
	if strings.HasPrefix(rel, "stories/") && ok {
		rel = "epics/" + f.look.FrontMatter(text, "epic") + ".md"
		text, ok = read(rel)
	}
	for seen := map[string]bool{}; ok && !seen[rel]; text, ok = read(rel) {
		seen[rel] = true
		if name := f.look.FrontMatter(text, "hld"); name != "" {
			hld := f.board + "/hld/" + name + ".md"
			if b, ok := f.read("hld/" + name + ".md"); ok && f.look.FrontMatter(b, "status") == "agreed" {
				return hld, nil
			}
			return "", nil
		}
		rel = "epics/" + f.look.FrontMatter(text, "parent") + ".md"
	}
	return "", nil
}

// prHLDTestBoard is the board's folder.
func prHLDTestBoard(t *testing.T) string {
	t.Helper()
	board, err := filepath.Abs("testdata/prhld/docs")
	if err != nil {
		t.Fatal(err)
	}
	return board
}

// prHLDFor is the PRHLD over the test board, in repo o/r, for host, with the PR listed by stories.
// planFake says HLD plan is due a plan, ends in ## Epics and grants merge.
func prHLDFor(t *testing.T, host iface.CodeHost, stories ...string) PRHLD {
	board := prHLDTestBoard(t)
	plan := board + "/hld/plan.md"
	look := &planFake{due: map[string]string{plan: "plan"}, last: map[string]bool{plan: true}, grants: map[string][]string{plan: {"merge"}}}
	return PRHLD{
		Host:           host,
		Board:          PlanBoard{Files: store.Files{}, Look: look, Board: board, Prefix: "docs/"},
		Items:          prHLDTestItems{look: look, board: board},
		Stories:        stories,
		InRepo:         true,
		BoardRepo:      prHLDTestRepo,
		PluginRepo:     prHLDTestOwn,
		MergeProtected: "off",
	}
}

// prHLDName is an answer as the test names it: the board's hld/<name>.md, or "" for none.
func prHLDName(t *testing.T, name string) string {
	if name == "" {
		return ""
	}
	return prHLDTestBoard(t) + "/hld/" + name + ".md"
}

// The head texts the cases give a board file.
const (
	prHLDUnderA    = "---\nstatus: review\nepic: e\n---\n\n# s\n"
	prHLDUnderB    = "---\nstatus: review\nepic: eb\n---\n\n# s\n"
	prHLDEpicA     = "---\nstatus: active\nhld: a\n---\n\n# n\n"
	prHLDUnderNew  = "---\nstatus: ready\nepic: n\n---\n\n# n\n"
	prHLDNoEpic    = "---\nstatus: ready\n---\n\n# n\n"
	prHLDPlanDraft = planDraftFM
)

// prHLDPlanPR is the board PR that plans HLD plan: it sets planned: and links p-one and p-two under
// ## Epics, and adds both as drafts. extra are more files it changes.
func prHLDPlanPR(extra ...string) prHLDTestPR {
	return prHLDTestPR{
		files: append([]string{"modified:docs/hld/plan.md", "added:docs/epics/p-one.md", "added:docs/epics/p-two.md"}, extra...),
		at: map[string]string{
			"docs/hld/plan.md": planHeadHLD(planToday), "docs/epics/p-one.md": prHLDPlanDraft, "docs/epics/p-two.md": prHLDPlanDraft,
		},
	}
}

// If Find drops a story's answer, lets one item's HLD stand when another's differs or is none, reads
// a board file only at the board or only at the head, takes an HLD PR that is no plan, lets an
// unlisted PR with a file off the board through, or refuses a plan PR whose head only plans its HLD,
// its case goes red.
func TestPRHLDFindsTheOneHLDOverAPR(t *testing.T) {
	activeEpic := prHLDPlanPR()
	activeEpic.at["docs/epics/p-two.md"] = planActiveFM
	for _, c := range []struct {
		name    string
		pr      prHLDTestPR
		stories []string
		want    string
	}{
		{"one story PR", prHLDTestPR{files: []string{"modified:bin/x.go"}}, []string{"s"}, "a"},
		{"two stories under two HLDs", prHLDTestPR{files: []string{"modified:bin/x.go"}}, []string{"s", "t"}, ""},
		{"a story under no HLD", prHLDTestPR{files: []string{"modified:bin/x.go"}}, []string{"gone"}, ""},
		{"a story PR that changes another HLD's story", prHLDTestPR{files: []string{"modified:bin/x.go", "modified:docs/stories/t.md"},
			at: map[string]string{"docs/stories/t.md": prHLDUnderB}}, []string{"s"}, ""},
		{"a board PR", prHLDTestPR{files: []string{"modified:docs/stories/s.md"}, at: map[string]string{"docs/stories/s.md": prHLDUnderA}}, nil, "a"},
		{"a board PR on an epic under a parent", prHLDTestPR{files: []string{"modified:docs/epics/child.md"},
			at: map[string]string{"docs/epics/child.md": "---\nstatus: active\nparent: e\n---\n"}}, nil, "a"},
		{"a board PR whose head moves a story to another HLD", prHLDTestPR{files: []string{"modified:docs/stories/s.md"},
			at: map[string]string{"docs/stories/s.md": prHLDUnderB}}, nil, ""},
		{"a board PR that deletes a story", prHLDTestPR{files: []string{"removed:docs/stories/s.md"}}, nil, "a"},
		{"a board PR that adds a story under an epic it adds", prHLDTestPR{files: []string{"added:docs/epics/n.md", "added:docs/stories/n.md"},
			at: map[string]string{"docs/epics/n.md": prHLDEpicA, "docs/stories/n.md": prHLDUnderNew}}, nil, "a"},
		{"a board PR that adds a story with no epic", prHLDTestPR{files: []string{"added:docs/stories/n.md"},
			at: map[string]string{"docs/stories/n.md": prHLDNoEpic}}, nil, ""},
		{"a board file neither the board nor the head has", prHLDTestPR{files: []string{"added:docs/stories/n.md"}}, nil, ""},
		{"a PR touching hld/ that is no plan", prHLDTestPR{files: []string{"modified:bin/x.go", "modified:docs/hld/a.md"}}, []string{"s"}, ""},
		{"an unlisted PR with a non-board file", prHLDTestPR{files: []string{"modified:docs/stories/s.md", "modified:bin/x.go"},
			at: map[string]string{"docs/stories/s.md": prHLDUnderA}}, nil, ""},
		{"an unlisted PR with a board file in a folder", prHLDTestPR{files: []string{"added:docs/stories/x/s.md"}}, nil, ""},
		{"a plan PR", prHLDPlanPR(), nil, "plan"},
		{"a plan PR adding an active epic, without the epics grant", activeEpic, nil, ""},
		{"a plan PR deleting an epic", prHLDPlanPR("removed:docs/epics/e.md"), nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := prHLDFor(t, c.pr.host(t), c.stories...).Find(t.Context(), prHLDTestURL, "", "")
			if want := prHLDName(t, c.want); got != want || err != nil {
				t.Errorf("Find = %q, %v; want %q", got, err, want)
			}
		})
	}
}

// A plan PR whose head lacks an epic it adds, here p-three, which the board has under plan, is under
// none: its head deletes a file it changes. The board's copy and the head's other files all name plan,
// and the HLD grants epics, so only PlanRides' check of a file the head lacks puts it under none. If
// Find goes on reading the head past that file, gh is asked for files pr_hld never read: the call
// list goes red.
func TestPRHLDPlanWhoseHeadLacksAFileIsUnderNone(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		reads []string
	}{
		{"the lacking file last", []string{"modified:docs/hld/plan.md", "added:docs/epics/p-one.md", "added:docs/epics/p-two.md", "added:docs/epics/p-three.md"},
			[]string{"docs/hld/plan.md", "docs/epics/p-one.md", "docs/epics/p-two.md", "docs/epics/p-three.md"}},
		{"the lacking file first", []string{"added:docs/epics/p-three.md", "modified:docs/hld/plan.md", "added:docs/epics/p-one.md", "added:docs/epics/p-two.md"},
			[]string{"docs/epics/p-three.md"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pr := prHLDPlanPR()
			pr.files = c.files
			host := pr.host(t)
			p := prHLDFor(t, host)
			p.Board.Look.(*planFake).grants[prHLDName(t, "plan")] = []string{"epics", "merge"}
			got, err := p.Find(t.Context(), prHLDTestURL, "", "")
			want := []string{prHLDViewCall(prHLDTestRepo), prHLDFilesCall(prHLDTestRepo)}
			for _, r := range c.reads {
				want = append(want, prHLDAtCall(r))
			}
			if got != "" || err != nil || !slices.Equal(host.calls, want) {
				t.Errorf("Find = %q, %v after %q; want none after %q", got, err, host.calls, want)
			}
		})
	}
}

// If Find lets a PR through that changes a path only the user changes, in any repo or in the
// plugin's own (or when the plugin's repo is unknown), its case goes red. So does one where
// merge_protected lifts a path it should not (code lifting .github/ or .claude-plugin/), or where it
// holds a path in a repo where it is no one's, or one merge_protected lifts. The board PR cases hold
// a board under .claude/: a check skipped for a PR no story lists lets them through.
func TestPRHLDProtectedPathsAreUnderNone(t *testing.T) {
	type pathCase struct {
		path, plugin, lift string
		want               string
	}
	var cases []pathCase
	for _, dir := range protectedEveryRepo {
		cases = append(cases, pathCase{path: dir + "x", plugin: prHLDTestOwn}, pathCase{path: dir + "x", plugin: prHLDTestRepo})
	}
	for _, name := range protectedMakefiles {
		cases = append(cases, pathCase{path: name, plugin: prHLDTestOwn})
	}
	for _, dir := range OwnList() {
		cases = append(cases, pathCase{path: dir + "x", plugin: prHLDTestRepo}, pathCase{path: dir + "x"},
			pathCase{path: dir + "x", plugin: prHLDTestOwn, want: "a"})
	}
	cases = append(cases,
		pathCase{path: "bin/x.go", plugin: prHLDTestRepo, want: "a"},
		pathCase{path: "sub/Makefile", plugin: prHLDTestOwn, want: "a"},
		pathCase{path: "Hooks/x.sh", plugin: prHLDTestOwn, want: "a"},
		pathCase{path: ".github/x", plugin: prHLDTestRepo, lift: "on", want: "a"},
		pathCase{path: "internal/merge/x.go", plugin: prHLDTestRepo, lift: "code", want: "a"},
		pathCase{path: ".github/x", plugin: prHLDTestRepo, lift: "code"},
		pathCase{path: ".claude-plugin/x", plugin: prHLDTestRepo, lift: "code"},
		pathCase{path: "internal/merge/x.go", plugin: prHLDTestRepo, lift: "no"},
	)
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s in a repo whose plugin is %q, merge_protected %q", c.path, c.plugin, c.lift), func(t *testing.T) {
			p := prHLDFor(t, prHLDTestPR{files: []string{"modified:" + c.path}}.host(t), "s")
			p.PluginRepo, p.MergeProtected = c.plugin, prHLDOr(c.lift, "off")
			got, err := p.Find(t.Context(), prHLDTestURL, "", "")
			if want := prHLDName(t, c.want); got != want || err != nil {
				t.Errorf("Find = %q, %v; want %q", got, err, want)
			}
		})
	}
	for _, c := range []struct {
		name, prefix string
		want         string
	}{
		{"a board PR on a board under .claude/", ".claude/board/", ""},
		{"a board PR on a board under docs/", "docs/", "a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := c.prefix + "stories/s.md"
			host := prHLDTestPR{files: []string{"modified:" + path}}.host(t)
			host.answers["api -H "+contentsAccept+" repos/o/r/contents/"+path+"?ref="+prHLDTestHead] = answered(prHLDUnderA)
			p := prHLDFor(t, host)
			p.Board.Prefix = c.prefix
			got, err := p.Find(t.Context(), prHLDTestURL, "", "")
			if want := prHLDName(t, c.want); got != want || err != nil {
				t.Errorf("Find = %q, %v; want %q", got, err, want)
			}
		})
	}
}

// If Find answers for a pinned PR whose head or base moved, misses either move, or reads the files of
// another range than base...pin, a case goes red. The moved answer's text is pr_hld's "<head> <base>".
func TestPRHLDPinnedHeadAndBase(t *testing.T) {
	for _, c := range []struct {
		name, pin, base string
		moved           bool
	}{
		{"a moved head", prHLDTestPin, prHLDTestBase, true},
		{"a moved base", prHLDTestHead, "dev", true},
		{"both moved", prHLDTestPin, "dev", true},
		{"neither moved", prHLDTestHead, prHLDTestBase, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := prHLDTestPR{files: []string{"modified:bin/x.go"}}.host(t)
			got, err := prHLDFor(t, host, "s").Find(t.Context(), prHLDTestURL, c.pin, c.base)
			var moved *PRHLDMoved
			if c.moved {
				if !errors.As(err, &moved) || moved.Error() != prHLDTestHead+" "+prHLDTestBase || got != "" ||
					!slices.Equal(host.calls, []string{prHLDViewCall(prHLDTestRepo)}) {
					t.Errorf("Find = %q, %v after %q; want the move %s %s after the view alone", got, err, host.calls, prHLDTestHead, prHLDTestBase)
				}
				return
			}
			want := []string{prHLDViewCall(prHLDTestRepo), prHLDCompareCall(prHLDTestHead)}
			if got != prHLDName(t, "a") || err != nil || !slices.Equal(host.calls, want) {
				t.Errorf("Find = %q, %v after %q; want a after %q", got, err, host.calls, want)
			}
		})
	}
	host := prHLDTestPR{files: []string{"modified:bin/x.go"}}.host(t)
	host.answers[prHLDViewCall(prHLDTestRepo)] = answered(`{"headRefOid":"` + prHLDTestHead + `","changedFiles":1,"baseRefName":""}`)
	if _, err := prHLDFor(t, host, "s").Find(t.Context(), prHLDTestURL, prHLDTestHead, prHLDTestBase); err == nil ||
		err.Error() != "grants: gh gave no base branch for "+prHLDTestURL {
		t.Errorf("a pinned PR with no base gave %v; want the no-base die", err)
	}
}

// If Find reads gh for a PR it cannot place, a PR outside the board's repo no story lists, or a board
// whose repo could not be named, or reads the head of a PR outside the board's repo, a case goes red.
// So does one that refuses a URL pr_hld reads (capitals, leading zeros, a trailing newline).
func TestPRHLDWhichPRsItReads(t *testing.T) {
	inX := prHLDTestPR{repo: "x/y", files: []string{"modified:bin/x.go", "modified:docs/stories/t.md"}}
	for _, c := range []struct {
		name, url  string
		pr         prHLDTestPR
		stories    []string
		inRepo     bool
		boardRepo  string
		want       string
		wantCalled []string
	}{
		{"a URL in capitals with leading zeros", "HTTPS://GitHub.com/O/R/pull/007\n", prHLDTestPR{files: []string{"modified:bin/x.go"}}, []string{"s"}, true, prHLDTestRepo, "a",
			[]string{prHLDViewCall(prHLDTestRepo), prHLDFilesCall(prHLDTestRepo)}},
		{"a URL on another host", "https://gitlab.com/o/r/pull/7", prHLDTestPR{}, []string{"s"}, true, prHLDTestRepo, "", nil},
		{"a repo with the Kelvin sign", "https://github.com/o/\u212a/pull/7", prHLDTestPR{}, []string{"s"}, true, prHLDTestRepo, "", nil},
		{"a PR outside the board's repo no story lists", "https://github.com/x/y/pull/7", inX, nil, true, prHLDTestRepo, "", nil},
		{"a PR outside the board's repo a story lists", "https://github.com/x/y/pull/7", inX, []string{"s"}, true, prHLDTestRepo, "a",
			[]string{prHLDViewCall("x/y"), prHLDFilesCall("x/y")}},
		{"a board repo whose name could not be read", prHLDTestURL, prHLDTestPR{}, []string{"s"}, true, "", "", nil},
		{"a board outside the repo, a story listing the PR", prHLDTestURL, prHLDTestPR{files: []string{"modified:docs/stories/t.md"}}, []string{"s"}, false, "", "a",
			[]string{prHLDViewCall(prHLDTestRepo), prHLDFilesCall(prHLDTestRepo)}},
		{"a board outside the repo, no story listing the PR", prHLDTestURL, prHLDTestPR{}, nil, false, prHLDTestRepo, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := c.pr.host(t)
			p := prHLDFor(t, host, c.stories...)
			p.InRepo, p.BoardRepo = c.inRepo, c.boardRepo
			got, err := p.Find(t.Context(), c.url, "", "")
			if want := prHLDName(t, c.want); got != want || err != nil || !slices.Equal(host.calls, c.wantCalled) {
				t.Errorf("Find = %q, %v after %q; want %q after %q", got, err, host.calls, want, c.wantCalled)
			}
		})
	}
	t.Run("an empty head", func(t *testing.T) {
		host := prHLDTestPR{files: []string{"modified:docs/stories/t.md"}}.host(t)
		host.answers[prHLDViewCall(prHLDTestRepo)] = answered(`{"headRefOid":"","changedFiles":1,"baseRefName":"main"}`)
		got, err := prHLDFor(t, host, "s").Find(t.Context(), prHLDTestURL, "", "")
		if got != prHLDName(t, "a") || err != nil || len(host.calls) != 2 {
			t.Errorf("Find = %q, %v after %q; want a, the head unread", got, err, host.calls)
		}
	})
}

// If Find goes on, or answers none, where pr_hld dies (gh cannot read the PR, gives no head SHA,
// cannot list every file, or fails on a head file for any reason but a 404; a board read fails), or
// words the die otherwise, a case goes red.
func TestPRHLDDies(t *testing.T) {
	board := prHLDTestBoard(t)
	listed := func(t *testing.T) *prHLDTestHost {
		return prHLDTestPR{files: []string{"modified:docs/stories/s.md"}, at: map[string]string{"docs/stories/s.md": prHLDUnderA}}.host(t)
	}
	for _, c := range []struct {
		name  string
		setup func(h *prHLDTestHost, p *PRHLD)
		want  string
	}{
		{"gh cannot read the PR", func(h *prHLDTestHost, _ *PRHLD) { h.answers[prHLDViewCall(prHLDTestRepo)] = failed(1, "HTTP 502") },
			"grants: gh cannot read " + prHLDTestURL},
		{"gh's answer has no head", func(h *prHLDTestHost, _ *PRHLD) {
			h.answers[prHLDViewCall(prHLDTestRepo)] = answered(`{"changedFiles":1,"baseRefName":"main"}`)
		}, "grants: gh cannot read " + prHLDTestURL},
		{"gh's answer is not JSON", func(h *prHLDTestHost, _ *PRHLD) { h.answers[prHLDViewCall(prHLDTestRepo)] = answered("{") },
			"grants: gh cannot read " + prHLDTestURL},
		{"a head that is no SHA", func(h *prHLDTestHost, _ *PRHLD) {
			h.answers[prHLDViewCall(prHLDTestRepo)] = answered(`{"headRefOid":"abc","changedFiles":1,"baseRefName":"main"}`)
		}, "grants: gh gave no head SHA for " + prHLDTestURL},
		{"gh failing to list files", func(h *prHLDTestHost, _ *PRHLD) {
			h.answers[prHLDFilesCall(prHLDTestRepo)] = failed(1, "HTTP 502: oops")
		},
			"grants: cannot list every file " + prHLDTestURL + " changes: error gh " + prHLDFilesCall(prHLDTestRepo) + ": HTTP 502: oops"},
		{"gh listing fewer files than the PR changes", func(h *prHLDTestHost, _ *PRHLD) { h.answers[prHLDFilesCall(prHLDTestRepo)] = answered("[]") },
			"grants: cannot list every file " + prHLDTestURL + " changes: error " + filesNone},
		{"a non-404 contents error", func(h *prHLDTestHost, _ *PRHLD) {
			h.answers[prHLDAtCall("docs/stories/s.md")] = failed(1, "first line\nHTTP 500: Server Error\n")
		}, "grants: gh cannot read docs/stories/s.md at " + prHLDTestURL + "'s head: HTTP 500: Server Error"},
		{"a contents error with nothing on stderr", func(h *prHLDTestHost, _ *PRHLD) { h.answers[prHLDAtCall("docs/stories/s.md")] = failed(1, "") },
			"grants: gh cannot read docs/stories/s.md at " + prHLDTestURL + "'s head: gh exited 1 and wrote nothing on stderr"},
		{"a story that cannot be read", func(_ *prHLDTestHost, p *PRHLD) {
			p.Stories = []string{"s"}
			p.Items = prHLDTestItems{err: errors.New("boom")}
		}, "grants: cannot tell which HLD is over " + board + "/stories/s.md: boom"},
	} {
		t.Run(c.name, func(t *testing.T) {
			host := listed(t)
			p := prHLDFor(t, host)
			c.setup(host, &p)
			got, err := p.Find(t.Context(), prHLDTestURL, "", "")
			if got != "" || err == nil || err.Error() != c.want {
				t.Errorf("Find = %q, %v; want the die %q", got, err, c.want)
			}
		})
	}
	t.Run("a plan PR whose HLD's grants cannot be read", func(t *testing.T) {
		p := prHLDFor(t, prHLDPlanPR().host(t))
		bad := &prHLDDie{"hld/plan.md:4: grants must be epics, stories, merge or release"}
		p.Board.Look.(*planFake).grantsErr = bad
		if got, err := p.Find(t.Context(), prHLDTestURL, "", ""); got != "" || !errors.Is(err, bad) {
			t.Errorf("Find = %q, %v; want Grants' own error", got, err)
		}
	})
}

// prHLDDie stands in for hld.DieError, the error hld_grants dies with.
type prHLDDie struct{ msg string }

func (e *prHLDDie) Error() string { return e.msg }

// If Find reads the PR's view or a head file with no deadline, a hung gh hangs grants: this goes red.
func TestPRHLDBoundsItsOwnReads(t *testing.T) {
	host := prHLDTestPR{files: []string{"modified:docs/stories/s.md"}, at: map[string]string{"docs/stories/s.md": prHLDUnderA}}.host(t)
	if _, err := prHLDFor(t, host).Find(context.Background(), prHLDTestURL, "", ""); err != nil {
		t.Fatal(err)
	}
	for i, call := range host.calls {
		if call != prHLDFilesCall(prHLDTestRepo) && !host.bounded[i] {
			t.Errorf("gh %s ran with no deadline", call)
		}
	}
	if len(host.calls) != 3 {
		t.Errorf("Find ran %q; want the view, the files and the story at the head", host.calls)
	}
}

// If prHLDFields splits pr_hld's line otherwise than `read -r count base head` (blanks around and
// between, a short line, a second line), or the view gives a file the head lacks or one cp's glob
// misses, a case goes red.
func TestPRHLDFieldsAndView(t *testing.T) {
	for _, c := range []struct{ line, count, base, head string }{
		{"3 main " + prHLDTestHead, "3", "main", prHLDTestHead},
		{"  3 \t main   a b  ", "3", "main", "a b"},
		{"3 -", "3", "-", ""},
		{"3 main x\nmore", "3", "main", "x"},
	} {
		if count, base, head := prHLDFields(c.line); count != c.count || base != c.base || head != c.head {
			t.Errorf("prHLDFields(%q) = %q %q %q; want %q %q %q", c.line, count, base, head, c.count, c.base, c.head)
		}
	}
	board := prHLDTestBoard(t)
	v := prHLDHeadView{files: store.Files{}, board: board, head: map[string][]byte{"stories/n.md": []byte("n")}, gone: map[string]bool{"epics/e.md": true}}
	for rel, want := range map[string]bool{
		"stories/n.md": true, "epics/eb.md": true, "epics/e.md": false, "stories/s.md": false, "hld/a.md": false,
		"epics/.md": false, "epics/../hld/a.md": false, "epics/missing.md": false,
	} {
		if _, ok := v.File(rel); ok != want {
			t.Errorf("the view has %s: %v; want %v", rel, ok, want)
		}
	}
}
