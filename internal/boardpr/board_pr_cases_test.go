package boardpr

// Cases of board-pr that only its bash test held, over checks_test.go's fixture with real git. The
// recordings beside this file were made from bash that is gone, so a case added here states its own
// answer.

import (
	"bytes"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	boardPRCasesHLD = "---\nstatus: agreed\ngrants: [epics]\n---\n"
	// boardPRCasesNT is the ticket refusal, <e> for the epic and <why> for what follows the list.
	boardPRCasesNT = "board-pr: <e> goes active with no ticket (agreed: within the last 7 days, parent:, hld: of an agreed HLD " +
		"granting epics, or lead_epics = on)<why>; commit it as status: draft first, then run /swarm-dev:epic <e>"
	// boardPRCasesTaken is a plan's refusal for writing over story s.
	boardPRCasesTaken = "board-pr: this plan changes s, epic pe-other's story on origin/main; give the plan's story another slug, or, to fold s in " +
		"on purpose, name it under the plan's contradictions and put the line \"Folds in: s\" in the body file"
)

// boardPRCasesNoTicket is the refusal of epic, with why after the list.
func boardPRCasesNoTicket(epic, why string) string {
	return strings.NewReplacer("<e>", epic, "<why>", why).Replace(boardPRCasesNT)
}

// boardPRCasesPut is a setup that writes each file, by its path from the repo root, and removes each
// one whose text is "".
func boardPRCasesPut(files map[string]string) func(t *testing.T, f checksFx) {
	return func(t *testing.T, f checksFx) {
		t.Helper()
		for p, text := range files {
			if text != "" {
				f.write(t, p, text)
			} else if err := os.Remove(f.wt + "/" + p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// If open read a fix-main story git ignores as no change, let a plan write over a story whose epic: is a
// list or that it deletes, took a near miss of the fold line for one, judged an epic's ticket at one end
// of the PR alone, dropped the clause naming a deleted epic's reused agreed:, or named the wrong way on
// for a staged epic, a row goes red.
func TestBoardPRCasesChecks(t *testing.T) {
	startGitEnv(t)
	today := time.Now().Format(publishDay)
	const active = "---\nstatus: active\nhld: h\n---\n"
	theirs := map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": strings.Replace(checksStory, "tidy", "pe-other", 1)}
	list := maps.Clone(theirs)
	list["board/stories/s.md"] = strings.Replace(checksStory, "tidy", "[pe-other]", 1)
	over := boardPRCasesPut(map[string]string{"board/stories/s.md": checksStory + "more\n"})
	agreed := map[string]string{"board/hld/h.md": boardPRCasesHLD}
	for _, tc := range []struct {
		checksCase
		want string // the refusal, "" for a pass
	}{
		{checksCase{name: "a fix-main story git ignores, the only change", setup: func(t *testing.T, f checksFx) {
			startWrite(t, f.project+"/.git/info/exclude", "/board/stories/fix-main-*.md\n")
			f.write(t, "board/stories/fix-main-abc1234.md", checksStory)
		}}, "board-pr: fix-main-abc1234 starts with fix-main-, which swarm.sh keeps for its own fix-main-<short sha> stories: git ignores the board's " +
			"stories/fix-main-*.md, so git add skips it; give the story another slug"},
		{checksCase{name: "a plan over a story whose epic: is a list", pr: checksTestSplit, base: list, setup: over}, boardPRCasesTaken},
		{checksCase{name: "a plan that deletes another epic's story", pr: checksTestSplit, base: theirs,
			setup: boardPRCasesPut(map[string]string{"board/stories/s.md": ""})}, boardPRCasesTaken},
		{checksCase{name: "a fold line in another case", pr: checksTestSplit, base: theirs, setup: over, body: "folds in: s\n"}, boardPRCasesTaken},
		{checksCase{name: "an indented fold line", pr: checksTestSplit, base: theirs, setup: over, body: " Folds in: s\n"}, boardPRCasesTaken},
		{checksCase{name: "a fold line with a reason", pr: checksTestSplit, base: theirs, setup: over, body: "Folds in: s (pe-other's): the same topic\n"}, ""},
		{checksCase{name: "an HLD name with capitals and a dot", base: map[string]string{"board/hld/H.dot.md": boardPRCasesHLD},
			setup: boardPRCasesPut(map[string]string{"board/epics/e.md": strings.Replace(active, "hld: h", "hld: H.dot", 1)})}, ""},
		{checksCase{name: "an epic with no status: at the base", base: map[string]string{"board/epics/e.md": "---\ndepends_on: []\n---\n"},
			setup: boardPRCasesPut(map[string]string{"board/epics/e.md": checksActive})}, boardPRCasesNoTicket("e", "")},
		{checksCase{name: "an HLD the PR supersedes", base: agreed, setup: boardPRCasesPut(map[string]string{"board/epics/e.md": active,
			"board/hld/h.md": strings.Replace(boardPRCasesHLD, "agreed", "superseded", 1)})}, boardPRCasesNoTicket("e", "")},
		{checksCase{name: "an HLD the PR deletes", base: agreed,
			setup: boardPRCasesPut(map[string]string{"board/epics/e.md": active, "board/hld/h.md": ""})}, boardPRCasesNoTicket("e", "")},
		{checksCase{name: "an HLD the PR adds", setup: boardPRCasesPut(map[string]string{"board/epics/e.md": active, "board/hld/h.md": boardPRCasesHLD})},
			boardPRCasesNoTicket("e", "")},
		{checksCase{name: "the agreed: of an epic the PR deletes",
			base: map[string]string{"board/epics/old.md": "---\nstatus: draft\nagreed: " + today + "\n---\n\n# Old\n\nIts own body, which the new epic shares no line of.\n"},
			setup: boardPRCasesPut(map[string]string{"board/epics/old.md": "",
				"board/epics/e.md": "---\nstatus: active\nagreed: " + today + "\n---\n\n# New\n\nWritten from scratch: another goal, another scope and other stories.\n"})},
			boardPRCasesNoTicket("e", ": the agreed: date it carries is old's, an epic this PR deletes")},
		{checksCase{name: "a staged epic whose HLD grants epics", base: agreed,
			setup: boardPRCasesPut(map[string]string{"board/epics/e.md": strings.Replace(active, "hld", "stage: v0.2.0\nhld", 1)})},
			"board-pr: e goes active at stage v0.2.0, above what main allows (no v<x.y.z> tag found, below v0.1.0, and no v0.2.0 epic active there); " +
				"commit it as status: draft: next's stage step sets it active once v0.1.0 is tagged"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := checksBuild(t, tc.checksCase)
			var errs bytes.Buffer
			got := ""
			if _, _, err := checksDeps(f, &errs).Checks(checksIn(f, tc.checksCase)); err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("Checks refused with %q; want %q; stderr %q", got, tc.want, errs.String())
			}
		})
	}
}

// If Open kept lead_epics, the grants or sign_commits from the step that reads it, handed Publish no
// split folder, read the PR's kind from the main checkout, where a new epic is not yet, or took a PR
// merged with a merge commit, whose head origin's base now holds, for an earlier use of the name, a row
// goes red.
func TestBoardPRCasesOpen(t *testing.T) {
	startGitEnv(t)
	epic := func(line string) func(t *testing.T, f checksFx) {
		return boardPRCasesPut(map[string]string{"board/epics/new.md": "---\nstatus: active\n" + line + "---\n"})
	}
	kind := "board-pr: fix-docs is a story-scope edit PR: no codex-review\n"
	for _, tc := range []struct {
		checksCase
		deps   func(t *testing.T, f checksFx, d *Deps, host *publishHost)
		want   string // Open's error, "" for none
		stderr string
		after  func(t *testing.T, f checksFx)
	}{
		{checksCase{name: "lead_epics = on", setup: epic("")}, func(_ *testing.T, _ checksFx, d *Deps, _ *publishHost) { d.LeadEpics = true }, "", kind, nil},
		{checksCase{name: "an HLD that grants epics", base: map[string]string{"board/hld/h.md": boardPRCasesHLD}, setup: epic("hld: h\n")}, nil, "", kind, nil},
		{checksCase{name: "an epic agreed in its own PR", pr: "agree-new", setup: epic("agreed: " + time.Now().Format(publishDay) + "\n")}, nil, "",
			"board-pr: agree-new is a agreement PR: it needs one swarm.sh codex-review pass before it merges; skip it if you ran it\n", nil},
		{checksSplitCase("a split", func(t *testing.T, f checksFx) { f.critic(t, checksFindsNil, time.Second) }), nil, "",
			"board-pr: scope-big is a plan PR: it needs one swarm.sh codex-review pass before it merges; skip it if you ran it\n",
			func(t *testing.T, f checksFx) {
				held, err := os.ReadFile(f.project + "/.swarm/big/" + publishSplitFile)
				if err != nil || !strings.HasSuffix(string(held), "\t"+publishTestURL+"\n") {
					t.Errorf("split-pr holds %q, %v; want the PR's day and URL", held, err)
				}
			}},
		{checksCase{name: "sign_commits = true", setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/README.md", "signed\n") }},
			func(t *testing.T, f checksFx, d *Deps, _ *publishHost) {
				d.SignCommits = true
				publishScript(t, f.root+"/gpg", "cat > /dev/null\nprintf '\\n[GNUPG:] SIG_CREATED D 1 8 00 0 0\\n' >&2\necho stub\n")
				startGit(t, f.project, "config", "gpg.format", "openpgp")
				startGit(t, f.project, "config", "gpg.program", f.root+"/gpg")
				startGit(t, f.project, "config", "user.signingkey", "K")
			}, "", kind, func(t *testing.T, f checksFx) {
				if commit := startGit(t, f.wt, "cat-file", "commit", "HEAD"); !strings.Contains(commit, "\ngpgsig ") {
					t.Errorf("the commit is not signed:\n%s", commit)
				}
			}},
		{checksCase{name: "the PR merged with a merge commit", setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/README.md", "first\n") }},
			func(t *testing.T, f checksFx, _ *Deps, host *publishHost) {
				startGit(t, f.wt, "commit", "-q", "-am", "the first open")
				tip := strings.TrimSpace(startGit(t, f.wt, "rev-parse", "HEAD"))
				merge := strings.TrimSpace(startGit(t, f.wt, "commit-tree", tip+"^{tree}", "-p", startFrom+startTestBase, "-p", tip, "-m", "Merge"))
				startGit(t, f.wt, "push", "-q", "origin", merge+":refs/heads/"+startTestBase)
				host.gh.list.out = publishPRs(doneMerged, publishTestURL, tip)
				f.write(t, "board/stories/README.md", "more\n")
			}, "board-pr: the PR on board/fix-docs has merged or closed; run swarm.sh board-pr done fix-docs, then start again", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := checksBuild(t, tc.checksCase)
			var errs bytes.Buffer
			host := openHost()
			d := openDeps(f, host, &errs)
			if tc.deps != nil {
				tc.deps(t, f, &d, host)
			}
			got := ""
			url, err := d.Open(checksOr(tc.pr, checksTestName), "T", f.root+"/body.md")
			if err != nil {
				got = err.Error()
			}
			if got != tc.want || errs.String() != tc.stderr || (tc.want == "") != (url == publishTestURL) {
				t.Errorf("Open = %q, %q; want %q; stderr %q, want %q", url, got, tc.want, errs.String(), tc.stderr)
			}
			if tc.after != nil {
				tc.after(t, f)
			}
		})
	}
}

// If start made the worktree at the main checkout's HEAD, a commit the lead has not pushed would ride
// into every board PR: this goes red.
func TestBoardPRCasesStartsAtOrigin(t *testing.T) {
	startGitEnv(t)
	f := startBuild(t, startCase{})
	startGit(t, f.project, "commit", "-q", "--allow-empty", "-m", "not pushed")
	if run := startGo(t, f, startCase{board: startTestName}); run.RC != 0 {
		t.Fatalf("start exits %d: %s", run.RC, run.Stderr)
	}
	if got, want := startGit(t, f.wt(startTestName), "rev-parse", "HEAD"), startGit(t, f.project, "rev-parse", startFrom+startTestBase); got != want {
		t.Errorf("the worktree is at %s; want origin/main, %s", got, want)
	}
}

// boardPRCasesSecond is startRepo, whose second merge-base is killed.
type boardPRCasesSecond struct {
	*startRepo
	asked int
}

func (r *boardPRCasesSecond) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "merge-base" {
		if r.asked++; r.asked == 2 {
			return iface.GitResult{Code: -9}, nil
		}
	}
	return r.startRepo.Run(call)
}

// If the second read of a closed PR's head, against the branch's start, passed as "no" or "yes" when it
// is killed, open would decide on a guess: this goes red.
func TestBoardPRCasesSecondAncestorKilled(t *testing.T) {
	repo := &boardPRCasesSecond{startRepo: &startRepo{ends: map[string]iface.GitResult{"reflog": {Stdout: "b\na\n"}, "diff": {Code: 1}}}}
	host := &publishHost{gh: publishGh{list: publishAnswer{out: publishPRs(doneMerged, publishTestURL, "h")}}}
	_, err := Deps{Repo: repo, CodeHost: host, NetBound: startTestNet, LocalBound: startTestLocal, Stderr: &bytes.Buffer{}}.
		Publish(PublishIn{Worktree: "/wt", Base: startTestBase, Branch: "board/x", Name: "x"})
	if want := (Refusal{Text: "board-pr: cannot tell whether the PR on board/x has merged or closed"}); err != want || repo.asked != 2 {
		t.Errorf("Publish gave %#v after %d merge-base reads; want %#v after 2", err, repo.asked, want)
	}
	if slices.ContainsFunc(repo.calls, func(c string) bool { return strings.HasPrefix(c, "push ") }) {
		t.Errorf("git calls %q; want no push", repo.calls)
	}
}
