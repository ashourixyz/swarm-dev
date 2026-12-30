package main

// The cases tests/grants_test.sh held. Each runs grants on the frame main() builds for the project, with
// git from PATH and a fake gh; TestMovedReportsGrantsCommand runs the command itself.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// movedReportsGrantsGh is the fake gh. repo view names repo, or fails when it is empty; pr view and pr
// diff answer view and diff by the PR's number, a missing diff failing when noDiff is set; and every api
// call answers api by its path, or a 404.
type movedReportsGrantsGh struct {
	repo            string
	view, diff, api map[string]string
	noDiff          bool
	calls           []string
}

func (g *movedReportsGrantsGh) Run(_ context.Context, args ...string) iface.GhResult {
	g.calls = append(g.calls, strings.Join(args, " "))
	ok := func(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }
	fail := func(err string) iface.GhResult { return iface.GhResult{Exit: 1, Stderr: []byte(err + "\n")} }
	switch args[0] + " " + args[1] {
	case "repo view":
		if g.repo == "" {
			return fail("gh: HTTP 502")
		}
		return ok(`{"nameWithOwner":"` + g.repo + `"}`)
	case "pr view":
		return ok(g.view[args[2]])
	case "pr diff":
		if g.noDiff {
			return fail("gh: HTTP 502")
		}
		return ok(g.diff[args[2]])
	}
	if out, found := g.api[args[len(args)-1]]; found {
		return ok(out)
	}
	return fail("gh: Not Found (HTTP 404)")
}

// movedReportsGrantsHead is the head SHA of PR n.
func movedReportsGrantsHead(n string) string { return strings.Repeat("0", 40-len(n)) + n }

// pr has PR n of repo change files, each "<status>:<path>", with heads the files at its head by path.
func (g *movedReportsGrantsGh) pr(t *testing.T, repo, n string, files []string, heads map[string]string) {
	t.Helper()
	list := []map[string]string{}
	for _, f := range files {
		status, path, _ := strings.Cut(f, ":")
		e := map[string]string{"status": status, "filename": path}
		if was, now, renamed := strings.Cut(path, " -> "); renamed {
			e["previous_filename"], e["filename"] = was, now
		}
		list = append(list, e)
	}
	b, err := json.Marshal(list)
	tellMust(t, err)
	g.view[n] = fmt.Sprintf(`{"headRefOid":%q,"changedFiles":%d}`, movedReportsGrantsHead(n), len(files))
	g.api["repos/"+repo+"/pulls/"+n+"/files?per_page=100"] = string(b)
	for path, body := range heads {
		g.api["repos/"+repo+"/contents/"+strings.ReplaceAll(path, "#", "%23")+"?ref="+movedReportsGrantsHead(n)] = body
	}
}

// movedReportsGrantsNewGh is a gh that answers for the board's repo O/R and no PR yet.
func movedReportsGrantsNewGh() *movedReportsGrantsGh {
	return &movedReportsGrantsGh{repo: "O/R", view: map[string]string{}, diff: map[string]string{}, api: map[string]string{}}
}

// movedReportsGrantsItem is a board item with the front matter lines fm.
func movedReportsGrantsItem(fm ...string) string {
	return "---\n" + strings.Join(fm, "\n") + "\n---\n\n# item\n"
}

// movedReportsGrantsProject writes files under a new project whose origin is o/r, and gives its path.
func movedReportsGrantsProject(t *testing.T, files map[string]string) string {
	t.Helper()
	p := movedReportsRoot(t) + "/proj"
	tellMust(t, os.Mkdir(p, 0o755))
	for path, body := range files {
		tellWrite(t, p+"/"+path, body)
	}
	movedReportsGit(t, p, "init", "-q")
	movedReportsGit(t, p, "remote", "add", "origin", "https://github.com/o/r.git")
	return p
}

// movedReportsGrantsRun runs grants arg on the project p, from the plugin at home, and gives its exit
// code, stdout and stderr.
func movedReportsGrantsRun(t *testing.T, p, home string, gh *movedReportsGrantsGh, arg string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: []string{arg}, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: readFrame([]string{"HOME=" + filepath.Dir(p), "SWARMDEV_HOME=" + home, "SWARM_PROJECT=" + p})}
	if code := mainFrame(entries, []string{grantsName, arg}, c); code != 0 {
		return code, out.String(), errs.String()
	}
	gh.calls = nil
	return grantsRun(c, gh, git.Repo{}), out.String(), errs.String()
}

// movedReportsGrantsIs is the subtest name: grants arg on p exits 0 and prints want alone.
func movedReportsGrantsIs(t *testing.T, name, p string, gh *movedReportsGrantsGh, arg, want string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		if code, out, errs := movedReportsGrantsRun(t, p, tellRepo(t), gh, arg); code != 0 || out != want+"\n" || errs != "" {
			t.Errorf("grants %s: exit %d, stdout %q, stderr %q; want 0 and %q alone", arg, code, out, errs, want+"\n")
		}
	})
}

// movedReportsGrantsDies is the subtest name: grants arg on p exits 1, prints nothing on stdout, and
// says has on stderr.
func movedReportsGrantsDies(t *testing.T, name, p string, gh *movedReportsGrantsGh, arg, has string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		if code, out, errs := movedReportsGrantsRun(t, p, tellRepo(t), gh, arg); code != 1 || out != "" || !strings.Contains(errs, has) {
			t.Errorf("grants %s: exit %d, stdout %q, stderr %q; want 1, nothing and %q", arg, code, out, errs, has)
		}
	})
}

// movedReportsGrantsBoard is the board these tests share, under docs/: HLD a (agreed, grants merge and
// stories) over epics top and child, HLD b over top-b, and HLDs whose status or grants: gives none.
func movedReportsGrantsBoard() map[string]string {
	item := movedReportsGrantsItem
	return map[string]string{
		"docs/hld/2026-01-01-a.md": item("title: A", "status: agreed", "grants: [merge, stories]"),
		"docs/hld/2026-01-01-b.md": item("title: B", "status: agreed", "grants: [release]"),
		"docs/hld/2026-01-01-c.md": item("title: C", "status: agreed"),
		"docs/hld/2026-01-01-d.md": item("title: D", "status: agreed", "grants: [epics, merge]"),
		"docs/hld/draft.md":        item("status: draft", "grants: [merge]"),
		"docs/hld/old.md":          item("status: superseded", "grants: [merge]"),
		"docs/hld/bad.md":          item("title: Bad", "status: agreed", "grants: [merge, deploy]"),
		"docs/hld/blk.md":          item("title: Block", "status: agreed", "grants:", "  - merge"),
		"docs/hld/blk2.md":         item("title: Block", "status: agreed", "grants:", "", "# the grants", "  - merge"),
		"docs/hld/open.md":         item("title: Open", "status: agreed", "grants: [merge,", "  deploy]"),
		"docs/hld/clash.md":        item("title: Clash", "status: agreed", "grants: [release]"),
		"docs/hld/clash-e.md":      item("title: Clash E", "status: agreed", "grants: [release]"),
		"docs/epics/top.md":        item("status: split", "hld: 2026-01-01-a"),
		"docs/epics/child.md":      item("status: active", "parent: top"),
		"docs/epics/clash-e.md":    item("status: active", "parent: top"),
		"docs/epics/top-b.md":      item("status: active", "hld: 2026-01-01-b"),
		"docs/epics/cyc-a.md":      item("status: active", "parent: cyc-b"),
		"docs/epics/cyc-b.md":      item("status: active", "parent: cyc-a"),
		"docs/stories/s-child.md":  item("status: review", "epic: child", "prs: https://github.com/o/r/pull/3"),
		"docs/stories/clash.md":    item("status: ready", "epic: child"),
		"docs/stories/s-orphan.md": item("status: ready", "epic: no-such-epic"),
		"docs/stories/s-cyc.md":    item("status: ready", "epic: cyc-a"),
		// No epic: in the front matter; a body line naming one is not read.
		"docs/stories/s-none.md": item("status: ready") + "epic: child\n",
	}
}

// Which HLD is over a name. If the walk stopped at a story's epic, went round a parent: cycle, took an
// HLD that is not agreed or read a body line, a case changes; if an HLD's own name printed no HLD, or won
// over a story or epic of that name, its case does; if a grants: that is no one-line list of known grants
// were read as none, its case would exit 0.
func TestMovedReportsGrantsNames(t *testing.T) {
	t.Parallel()
	board := movedReportsGrantsBoard()
	for _, h := range []string{"draft", "old", "no-such-hld", "bad", "blk", "blk2", "open"} {
		board["docs/epics/e-"+h+".md"] = movedReportsGrantsItem("status: active", "hld: "+h)
		board["docs/stories/s-"+h+".md"] = movedReportsGrantsItem("status: ready", "epic: e-"+h)
	}
	p := movedReportsGrantsProject(t, board)
	hld := p + "/docs/hld/"
	a := hld + "2026-01-01-a.md\nmerge\nstories"
	for _, tc := range [][3]string{
		{"a story under a child epic is under its parent's HLD", "s-child", a},
		{"an epic is under its parent's HLD", "child", a},
		{"a draft HLD gives none", "s-draft", "none"},
		{"a superseded HLD gives none", "s-old", "none"},
		{"an HLD with no file gives none", "s-no-such-hld", "none"},
		{"an epic with no file gives none", "s-orphan", "none"},
		{"no epic gives none", "s-none", "none"},
		{"a parent cycle ends", "s-cyc", "none"},
		{"an agreed HLD by its name", "2026-01-01-a", a},
		{"an agreed HLD that grants nothing", "2026-01-01-c", hld + "2026-01-01-c.md\nnone"},
		{"an HLD that grants epics and merge", "2026-01-01-d", hld + "2026-01-01-d.md\nepics\nmerge"},
		{"a draft HLD by its name", "draft", "none"},
		{"a superseded HLD by its name", "old", "none"},
		{"an epic wins over an HLD of its name", "clash-e", a},
		{"a story wins over an HLD of its name", "clash", a},
	} {
		movedReportsGrantsIs(t, tc[0], p, movedReportsGrantsNewGh(), tc[1], tc[2])
	}
	for _, tc := range [][3]string{
		{"an HLD's unknown grant", "bad", hld + "bad.md:4: grants must be epics, stories, merge or release"},
		{"a story's HLD's unknown grant", "s-bad", hld + "bad.md:4: grants must be epics, stories, merge or release"},
		{"a block list", "s-blk", hld + "blk.md:4: grants must be a one-line [..] list"},
		{"a block list after a blank and a comment", "s-blk2", hld + "blk2.md:4: grants must be a one-line [..] list"},
		{"a list left open", "s-open", hld + "open.md:4: grants must be a one-line [..] list"},
		{"a path", "../epics/x", "bad slug"},
	} {
		movedReportsGrantsDies(t, tc[0]+" dies", p, movedReportsGrantsNewGh(), tc[1], tc[2])
	}
}

// movedReportsGrantsNoPlan ends the held line of a PR that changes an HLD and does not only plan one, and
// movedReportsGrantsUser that of a PR that changes a protected path.
const (
	movedReportsGrantsNoPlan = ", and is not a board PR that only plans one agreed HLD into epics"
	movedReportsGrantsUser   = ", which only the user merges"
	movedReportsGrantsURL    = "https://github.com/o/r/pull/"
)

// movedReportsGrantsPR is one PR that changes files, with heads at its head; a story of epic child lists
// it when listed is set. want's (a) stands for HLD a and its grants, and (s) for that story.
type movedReportsGrantsPR struct {
	name   string
	listed bool
	files  []string
	heads  map[string]string
	want   string
}

// Which HLD is over a PR that is no plan. Each case is a PR of its own; story s<n> lists it unless its
// files are the board's alone. If a PR that changes an HLD, a protected path, a second HLD's epic or a
// file outside the board were let through, or its reason were lost, its held line changes; if the head's
// copy of an item, or the board's of one the PR deletes, were not read, the board PRs do.
func TestMovedReportsGrantsPRs(t *testing.T) {
	t.Parallel()
	board := movedReportsGrantsBoard()
	item, gh := movedReportsGrantsItem, movedReportsGrantsNewGh()
	child := board["docs/epics/child.md"]
	const two = "held: the PR is under two HLDs: docs/hld/2026-01-01-a.md over "
	const a, story = "(a)", "docs/stories/s-child.md"
	const code, changesA = "modified:bin/x.sh", "held: the PR changes docs/hld/2026-01-01-a.md" + movedReportsGrantsNoPlan
	cases := []movedReportsGrantsPR{
		{"a story PR", true, []string{code}, nil, a},
		{"a story PR that changes an HLD", true, []string{code, "modified:docs/hld/2026-01-01-a.md"}, nil, changesA},
		{"a board PR on epics of two HLDs", false, []string{"modified:docs/epics/child.md", "modified:docs/epics/top-b.md"},
			map[string]string{"docs/epics/child.md": child, "docs/epics/top-b.md": board["docs/epics/top-b.md"]},
			two + "docs/epics/child.md, and docs/hld/2026-01-01-b.md over docs/epics/top-b.md"},
		{"a board PR that adds a story and its epic and deletes a story", false, []string{"added:docs/epics/grandchild.md", "added:docs/stories/new.md", "removed:" + story},
			map[string]string{"docs/epics/grandchild.md": item("status: active", "parent: child"), "docs/stories/new.md": item("status: ready", "epic: grandchild")}, a},
		{"a board PR that moves an epic to another HLD", false, []string{"modified:docs/epics/child.md"}, map[string]string{"docs/epics/child.md": item("status: active", "parent: top-b")},
			two + "docs/epics/child.md, and docs/hld/2026-01-01-b.md over docs/epics/child.md at the PR's head"},
		{"a board PR that changes an HLD", false, []string{"modified:docs/hld/2026-01-01-a.md", "modified:" + story}, nil, changesA},
		{"a PR on an epics folder outside the board", false, []string{"modified:epics/child.md"}, nil,
			"held: no story's prs: lists the PR, and it changes epics/child.md, which is no story or epic file"},
		{"a story PR that changes another HLD's epic", true, []string{code, "modified:docs/epics/top-b.md"}, nil,
			two + "docs/stories/(s).md, and docs/hld/2026-01-01-b.md over docs/epics/top-b.md"},
		{"a board PR with a # in a file's name", false, []string{"added:docs/stories/we#ird.md", "removed:" + story},
			map[string]string{"docs/stories/we#ird.md": item("status: ready", "epic: child")}, a},
		{"a board PR on a file neither side has", false, []string{"modified:docs/stories/ghost.md", "removed:" + story}, nil,
			"held: the PR changes docs/stories/ghost.md, which neither the board nor the PR's head has, so no HLD is over it"},
		{"a story PR on no protected path", true, []string{code, "modified:README.md"}, nil, a},
		{"a story PR that renames the Makefile away", true, []string{code, "renamed:Makefile -> old/Makefile"}, nil, "held: the PR changes Makefile" + movedReportsGrantsUser},
		{"a story PR on the board and a protected path", true, []string{"modified:" + story, "modified:.github/workflows/ci.yml"}, nil,
			"held: the PR changes .github/workflows/ci.yml" + movedReportsGrantsUser},
		{"the plugin's own paths in another repo", true, []string{code, "modified:internal/merge/x.go"}, nil, a},
		{"a board PR on the board's README", false, []string{"modified:" + story, "modified:docs/README.md"}, nil,
			"held: no story's prs: lists the PR, and it changes docs/README.md, which is no story or epic file"},
		{"a board PR that changes code", false, []string{code, "modified:" + story}, nil, "held: no story's prs: lists the PR, and it changes bin/x.sh, which is no story or epic file"},
	}
	for _, path := range []string{".claude/swarm/config", ".github/workflows/ci.yml", ".github/swarm-board-only.sh", "Makefile", "GNUmakefile", "hooks/hooks.json",
		".claude/settings.json", ".claude/hooks/x.sh"} {
		cases = append(cases, cases[0])
		c := &cases[len(cases)-1]
		c.name, c.files, c.want = "a story PR on "+path, []string{code, "modified:" + path}, "held: the PR changes "+path+movedReportsGrantsUser
	}
	for i, tc := range cases {
		n := strconv.Itoa(100 + i)
		gh.pr(t, "o/r", n, tc.files, tc.heads)
		if tc.listed {
			board["docs/stories/s"+n+".md"] = item("status: review", "epic: child", "prs: "+movedReportsGrantsURL+n)
		}
	}
	// s-null lists #57, whose head gh gives as null, then as no SHA.
	board["docs/stories/s-null.md"] = item("status: review", "epic: child", "prs: "+movedReportsGrantsURL+"57")
	gh.pr(t, "o/r", "57", []string{"modified:" + story}, nil)
	p := movedReportsGrantsProject(t, board)
	hldA := p + "/docs/hld/2026-01-01-a.md\nmerge\nstories"
	for i, tc := range cases {
		n := strconv.Itoa(100 + i)
		movedReportsGrantsIs(t, tc.name, p, gh, movedReportsGrantsURL+n, strings.NewReplacer("(a)", hldA, "(s)", "s"+n).Replace(tc.want))
	}
	movedReportsGrantsIs(t, "a story PR, its number with a 0 before it", p, gh, movedReportsGrantsURL+"0100", hldA)
	movedReportsGrantsIs(t, "a story PR, its host and owner in capitals", p, gh, "https://GitHub.com/O/r/pull/100", hldA)
	movedReportsGrantsIs(t, "a PR that changes an HLD, its host and owner in capitals", p, gh, "https://GitHub.com/O/r/pull/101", changesA)
	movedReportsGrantsIs(t, "a URL gh cannot take", p, gh, movedReportsGrantsURL+"101,", "held: the URL is not a GitHub PR URL, https://github.com/<owner>/<repo>/pull/<number>")
	movedReportsGrantsIs(t, "a PR in another repo", p, gh, "https://github.com/x/y/pull/7", "held: no story's prs: lists the PR, and it is in x/y, not in the board's repo o/r")
	for _, head := range []string{"null", `"None"`} {
		gh.view["57"] = `{"headRefOid":` + head + `,"changedFiles":1}`
		movedReportsGrantsDies(t, "a head of "+head+" dies", p, gh, movedReportsGrantsURL+"57", "")
	}

	// A plugin.json that names no repository, and one that names the board's repo: internal/merge/ is held.
	at := func(name string) int {
		return slices.IndexFunc(cases, func(c movedReportsGrantsPR) bool { return c.name == name })
	}
	own, free := at("the plugin's own paths in another repo"), at("a story PR on no protected path")
	for _, tc := range []struct{ name, plugin, tail string }{
		{"a plugin that names no repo", `{}`, " (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo)"},
		{"the plugin's own repo", `{"repository":"https://github.com/O/R/"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := mainPlugin(t)
			tellMust(t, os.Symlink(tellRepo(t)+"/internal", home+"/internal"))
			tellWrite(t, home+"/.claude-plugin/plugin.json", tc.plugin)
			for i, want := range map[int]string{own: "held: the PR changes internal/merge/x.go" + movedReportsGrantsUser + tc.tail, free: hldA} {
				if code, out, errs := movedReportsGrantsRun(t, p, home, gh, movedReportsGrantsURL+strconv.Itoa(100+i)); code != 0 || out != want+"\n" {
					t.Errorf("grants on %s: exit %d, stdout %q, stderr %q; want 0 and %q", cases[i].name, code, out, errs, want+"\n")
				}
			}
		})
	}

	const unnamed = "held: git or gh could not name the board's repo, so the PR's files could not be checked"
	gh.repo = ""
	movedReportsGrantsIs(t, "gh cannot name the board's repo", p, gh, movedReportsGrantsURL+"100", unnamed)
	gh.repo = "O/R"
	movedReportsGit(t, p, "remote", "remove", "origin")
	movedReportsGrantsIs(t, "the board's repo has no origin", p, gh, movedReportsGrantsURL+"100", unnamed)
}

// movedReportsGrantsHLD is an HLD with the front matter lines fm, before the end of its ## Design, and
// epics then after under its last section, ## Epics.
func movedReportsGrantsHLD(before, epics, after string, fm ...string) string {
	return "---\n" + strings.Join(fm, "\n") + "\n---\n\n# Plan\n\n## Design\nthe design\n" + before + "\n## Open questions\nnone\n\n## Epics\n" + epics + "\n" + after
}

// movedReportsGrantsPlan is one plan PR on the HLD hld of the board: its head sets planned: and links
// epics p-one and p-two, both added as drafts under that HLD. The rest changes that.
type movedReportsGrantsPlan struct {
	name, hld string
	epic      string            // the epic of a story that lists the PR; "" for a PR no story lists
	links     string            // the lines under ## Epics, in place of the two links
	edit      [2]string         // a text of the head's HLD and what stands there instead; the text at its end when the first is ""
	status    string            // the added epics' status
	second    string            // p-two's hld:
	files     []string          // the PR's files, in place of the HLD modified and the two epics added
	heads     map[string]string // more files at the head; "" for one the head has not
	noHead    bool              // gh gives no head SHA
	unread    bool              // no file is read at the head
	want      string            // (h) stands for the HLD's file and (n) for noPlan's line
}

// Which PRs only plan an agreed HLD into epics, and so ride its grants: PR n changes HLD h as /plan-hld
// does. If the head could change a line above its last ## Epics (one that a heading hidden in the design
// seems to end too), add more there than links to the PR's or the board's epics, set planned: to no one
// date, or touch an HLD that is planned, named by an epic, not agreed or not alone, a case that is held
// gives the grants, and the PR would merge unseen. If a plan that is all it should be were held, or a PR
// that is no plan had its head read, its case fails too.
func TestMovedReportsGrantsPlanPRs(t *testing.T) {
	t.Parallel()
	board, gh, item := movedReportsGrantsBoard(), movedReportsGrantsNewGh(), movedReportsGrantsItem
	agreed := []string{"title: Plan", "status: agreed", "grants: [merge]"}
	hld := func(name, before, after string, fm ...string) {
		board["docs/hld/"+name+".md"] = movedReportsGrantsHLD(before, "", after, fm...)
	}
	hld("plan", "", "", agreed...)
	hld("plan-nm", "", "", "title: Plan", "status: agreed")
	hld("plan-draft", "", "", "title: Plan", "status: draft", "grants: [merge]")
	hld("plan-e", "", "", "title: Plan", "status: agreed", "grants: [epics, merge]")
	hld("plan-p", "", "", append(agreed, "planned: 2026-10-01")...)
	hld("plan-pe", "", "", append(agreed, "planned:")...)
	hld("plan-pq", "", "", append(agreed, `planned: ""`)...)
	for _, h := range []string{"plan-ep", "plan-b", "plan-d"} {
		hld(h, "", "", agreed...)
	}
	board["docs/hld/plan-noepics.md"] = item(agreed...)
	board["docs/epics/ep-board.md"] = item("status: active", "hld: plan-ep")
	board["docs/epics/p-draft.md"] = item("status: draft", "hld: plan-d")
	board["docs/epics/p-named.md"] = item("status: active", "hld: plan-b")
	board["docs/epics/p-board.md"] = item("status: active")
	const (
		one, two  = "- [p-one](../epics/p-one.md)\n", "- [p-two](../epics/p-two.md)\n"
		grants    = "(h)\nmerge"
		above     = "held: the PR changes docs/hld/(p).md above its last ## Epics"
		more      = "held: the PR adds more than links to its epics under the last ## Epics of docs/hld/(p).md"
		dates     = "held: docs/hld/(p).md at the PR's head has not exactly one planned: YYYY-MM-DD line"
		notDue    = "held: docs/hld/(p).md is not due a plan, as it is planned already or an epic names it"
		planned   = "planned: 2026-12-29\n"
		onHLD     = "modified:docs/hld/plan.md"
		addsOne   = "added:docs/epics/p-one.md"
		addsTwo   = "added:docs/epics/p-two.md"
		boardEpic = "docs/epics/p-board.md"
	)
	cases := []movedReportsGrantsPlan{
		{name: "a plan PR rides its HLD's merge grant", hld: "plan", want: grants},
		{name: "a plan PR on an HLD that grants nothing", hld: "plan-nm", want: "(h)\nnone"},
		{name: "a draft HLD", hld: "plan-draft", unread: true, want: "(n)"},
		{name: "a draft HLD alone", hld: "plan-draft", files: []string{"modified:docs/hld/plan-draft.md"}, want: "(n)"},
		{name: "a change of status", hld: "plan", edit: [2]string{"status: agreed", "status: superseded"}, want: above},
		{name: "a change of grants", hld: "plan", edit: [2]string{"grants: [merge]", "grants: [merge, release]"}, want: above},
		{name: "a change of the design", hld: "plan", edit: [2]string{"the design", "another design"}, want: above},
		{name: "a second HLD", hld: "plan", files: []string{addsOne, addsTwo, "modified:docs/hld/plan-nm.md", onHLD}, want: "held: the PR changes docs/hld/plan-nm.md" + movedReportsGrantsNoPlan},
		{name: "a head with no HLD", hld: "plan", heads: map[string]string{"docs/hld/plan.md": ""}, want: "held: the PR's head deletes docs/hld/plan.md, a board file the PR changes"},
		{name: "an epic under another HLD", hld: "plan", second: "2026-01-01-b",
			want: "held: the PR is under two HLDs: docs/hld/plan.md over docs/epics/p-one.md at the PR's head, and docs/hld/2026-01-01-b.md over docs/epics/p-two.md at the PR's head"},
		{name: "the HLD with no epic", hld: "plan", files: []string{onHLD}, want: "(n)"},
		{name: "a story added too", hld: "plan", files: []string{addsOne, addsTwo, onHLD, "added:docs/stories/p-story.md"},
			heads: map[string]string{"docs/stories/p-story.md": item("status: ready", "epic: p-one")}, want: "(n)"},
		{name: "a story PR with a file outside the board", hld: "plan-b", epic: "p-named", files: []string{addsOne, "modified:docs/hld/plan-b.md", "added:epics/stray.md"}, want: "(n)"},
		{name: "a story PR that changes its HLD", hld: "2026-01-01-a", epic: "child", files: []string{"modified:bin/x.sh", "modified:docs/hld/2026-01-01-a.md"}, unread: true, want: "(n)"},
		{name: "a story PR that changes its HLD, with no head", hld: "2026-01-01-a", epic: "child", files: []string{"modified:bin/x.sh", "modified:docs/hld/2026-01-01-a.md"}, noHead: true, want: "(n)"},
		{name: "an epic moved from another HLD", hld: "plan", files: []string{"modified:docs/epics/top-b.md", onHLD}, heads: map[string]string{"docs/epics/top-b.md": item("status: active", "hld: plan")}, want: "(n)"},
		{name: "the finish PR, which deletes the HLD", hld: "plan", files: []string{"removed:docs/hld/plan.md"}, unread: true, want: "(n)"},
		{name: "a section added after the links", hld: "plan", edit: [2]string{"", "\n## Decisions\nwe drop the design\n"}, want: more},
		{name: "HTML added after the links", hld: "plan", edit: [2]string{"", "<h2>Constraints</h2>\n"}, want: more},
		{name: "text after a link", hld: "plan", links: "- [p-one](../epics/p-one.md) Design change: auth layer dropped\n" + two, want: more},
		{name: "a link out of the board", hld: "plan", links: "- [p-one](https://evil.example)\n" + two, want: more},
		{name: "a link to an epic neither side has", hld: "plan", links: one + "- [p-x](../epics/p-x.md)\n", want: more},
		{name: "a link with a star for its bullet", hld: "plan", links: "* [p-one](../epics/p-one.md)\n" + two, want: more},
		{name: "links to added epics and the board's, a blank line between", hld: "plan", links: one + "\n- [p-board](../epics/p-board.md)\n" + two, want: grants},
		{name: "prose in a link's text", hld: "plan", links: "- [p-one. NOTE: the Design now drops auth <img src=\"https://evil.example/t.png\">](../epics/p-one.md)\n" + two, want: more},
		{name: "links whose text is the other's slug", hld: "plan", links: "- [p-two](../epics/p-one.md)\n- [p-one](../epics/p-two.md)\n", want: more},
		{name: "an HLD the PR adds", hld: "plan", files: []string{addsOne, addsTwo, "added:docs/hld/plan.md"}, unread: true, want: "(n)"},
		{name: "an HLD the PR copies", hld: "plan", files: []string{addsOne, addsTwo, "copied:docs/hld/plan.md"}, unread: true, want: "(n)"},
		{name: "planned: with prose", hld: "plan", edit: [2]string{planned, "planned: superseded by agent design v2\n"}, want: dates},
		{name: "planned: with a comment", hld: "plan", edit: [2]string{planned, "planned: 2026-10-24 # by the agent\n"}, want: dates},
		{name: "planned: with the day first", hld: "plan", edit: [2]string{planned, "planned: 24-10-2026\n"}, want: dates},
		{name: "two planned: lines", hld: "plan", edit: [2]string{planned, planned + planned}, want: dates},
		{name: "no planned: line", hld: "plan", edit: [2]string{planned, ""}, want: dates},
		{name: "an empty planned:", hld: "plan", edit: [2]string{planned, "planned:\n"}, want: dates},
		{name: "a planned: of two quotes", hld: "plan", edit: [2]string{planned, "planned: \"\"\n"}, want: dates},
		{name: "active epics without the epics grant", hld: "plan", status: "active", want: "held: epic docs/epics/p-one.md is not a draft at the PR's head, and docs/hld/plan.md does not grant epics"},
		{name: "active epics under the epics grant", hld: "plan-e", status: "active", want: "(h)\nepics\nmerge"},
		{name: "a draft epic of the board made active", hld: "plan-d", files: []string{"modified:docs/epics/p-draft.md", "modified:docs/hld/plan-d.md"},
			heads: map[string]string{"docs/epics/p-draft.md": item("status: active", "hld: plan-d")}, want: "(n)"},
		{name: "an epic of the board changed", hld: "plan", files: []string{"modified:" + boardEpic, addsOne, onHLD}, heads: map[string]string{boardEpic: item("status: active", "hld: plan")}, unread: true, want: "(n)"},
		{name: "an epic of the board removed", hld: "plan", files: []string{"removed:" + boardEpic, addsOne, onHLD}, unread: true, want: "(n)"},
		{name: "a plan PR with no head", hld: "plan", noHead: true, want: "held: gh gave no head SHA for the PR, so whether it only plans docs/hld/plan.md cannot be checked"},
		{name: "an HLD with no Epics heading", hld: "plan-noepics", want: "(n)"},
		{name: "an HLD planned already", hld: "plan-p", want: notDue},
		{name: "a planned HLD whose planned: goes", hld: "plan-p", edit: [2]string{planned, ""}, want: dates},
		{name: "a planned HLD whose planned: stays", hld: "plan-p", edit: [2]string{planned, "planned: 2026-10-01\n"}, want: notDue},
		{name: "an empty planned: on the board", hld: "plan-pe", want: grants},
		{name: "a planned: of two quotes on the board", hld: "plan-pq", want: grants},
		{name: "an HLD an epic of the board names", hld: "plan-ep", want: notDue},
	}
	// Each of these HLDs hides a ## Epics line, or a heading, in its design.
	for _, c := range [][2]string{{"pre", "<pre>\n## Epics\nhidden\n</pre>\n"}, {"details", "<details>\n## Epics\nhidden\n</details>\n"}, {"fence", "```\n## Epics\nhidden\n```\n"},
		{"list", "- ## Epics\nhidden\n"}, {"indented", "   ## Epics\nhidden\n"}, {"setext", "Epics\n-----\nhidden\n"}} {
		h := "plan-" + c[0]
		hld(h, c[1], "", agreed...)
		cases = append(cases, movedReportsGrantsPlan{name: "a line changed after a heading hidden by " + c[0], hld: h, edit: [2]string{"\nhidden\n", "\nchanged\n"}, want: above},
			movedReportsGrantsPlan{name: "the links alone, after a heading hidden by " + c[0], hld: h, want: grants})
	}
	// Each of these has more than links after its last ## Epics, which the head keeps, then drops.
	for _, c := range [][2]string{{"h1", "# Appendix"}, {"h3", "### Sub"}, {"after-indented", "   ## Risks"}, {"after-setext", "Risks\n-----"}, {"after-list", "- ## Risks"},
		{"quoted", "> # Note"}, {"html", "<h2>Risks</h2>"}, {"text", "the risk"}, {"bare-link", "[p-x](../epics/p-x.md)"}} {
		h := "plan-" + c[0]
		hld(h, "", c[1]+"\n", agreed...)
		cases = append(cases, movedReportsGrantsPlan{name: "the board's own " + c[0] + " after the links", hld: h, want: "(n)"},
			movedReportsGrantsPlan{name: "the board's own " + c[0] + " after the links, dropped", hld: h, edit: [2]string{c[1] + "\n", ""}, want: "(n)"})
	}
	for i, tc := range cases {
		n, path := strconv.Itoa(200+i), "docs/hld/"+tc.hld+".md"
		files, status := tc.files, cmp.Or(tc.status, "draft")
		if files == nil {
			files = []string{addsOne, addsTwo, "modified:" + path}
		}
		heads := map[string]string{path: movedReportsGrantsPlanned(t, board[path], planned, cmp.Or(tc.links, one+two), tc.edit),
			"docs/epics/p-one.md": item("status: "+status, "hld: "+tc.hld), "docs/epics/p-two.md": item("status: "+status, "hld: "+cmp.Or(tc.second, tc.hld))}
		for f, body := range tc.heads {
			heads[f] = body
			if body == "" {
				delete(heads, f)
			}
		}
		gh.pr(t, "o/r", n, files, heads)
		if tc.noHead {
			gh.view[n] = fmt.Sprintf(`{"headRefOid":"","changedFiles":%d}`, len(files))
		}
		if tc.epic != "" {
			board["docs/stories/s"+n+".md"] = item("status: review", "epic: "+tc.epic, "prs: "+movedReportsGrantsURL+n)
		}
	}
	p := movedReportsGrantsProject(t, board)
	for i, tc := range cases {
		want := strings.NewReplacer("(n)", "held: the PR changes docs/hld/"+tc.hld+".md"+movedReportsGrantsNoPlan, "(p)", tc.hld, "(h)", p+"/docs/hld/"+tc.hld+".md").Replace(tc.want)
		movedReportsGrantsIs(t, tc.name, p, gh, movedReportsGrantsURL+strconv.Itoa(200+i), want)
		if tc.unread && slices.ContainsFunc(gh.calls, func(c string) bool { return strings.Contains(c, "/contents/") }) {
			t.Errorf("%s: grants read a file at the PR's head: %q", tc.name, gh.calls)
		}
	}
}

// movedReportsGrantsPlanned is the board's HLD as a plan PR's head has it: planned in place of its own
// planned: line, and links under its last ## Epics. edit's first text then becomes its second, which goes
// at the end when the first is "".
func movedReportsGrantsPlanned(t *testing.T, hld, planned, links string, edit [2]string) string {
	t.Helper()
	fm, body, _ := strings.Cut(hld, "\n---\n")
	lines := slices.DeleteFunc(strings.Split(fm, "\n"), func(l string) bool { return strings.HasPrefix(l, "planned:") })
	const epics = "\n## Epics\n"
	if at := strings.LastIndex(body, epics); at >= 0 {
		body = body[:at+len(epics)] + links + body[at+len(epics):]
	}
	hld = strings.Join(lines, "\n") + "\n" + planned + "---\n" + body
	if edit[0] == "" {
		return hld + edit[1]
	}
	if !strings.Contains(hld, edit[0]) {
		t.Fatalf("no %q in the head's HLD:\n%s", edit[0], hld)
	}
	return strings.Replace(hld, edit[0], edit[1], 1)
}

// Boards at another place. With board_dir = . the PR's paths are the board's own; if they were read under
// docs/, the HLD a story PR changes would go unseen. A board outside the repo has no files in a PR, and
// .claude/swarm/ is still the user's to merge. There swarm.sh review writes a story's PR to its state
// file alone: if grants read the front matter only, the PR would be under no HLD, as it is once that line
// is gone.
func TestMovedReportsGrantsBoardPlaces(t *testing.T) {
	t.Parallel()
	docs, item := movedReportsGrantsBoard(), movedReportsGrantsItem
	board := func(dir string) map[string]string {
		m := map[string]string{}
		for _, f := range []string{"hld/2026-01-01-a.md", "epics/top.md", "epics/child.md"} {
			m[dir+f] = docs["docs/"+f]
		}
		return m
	}
	story := func(n string) string { return item("status: review", "epic: child", "prs: "+movedReportsGrantsURL+n) }

	gh, files := movedReportsGrantsNewGh(), board("")
	plan := movedReportsGrantsHLD("", "", "", "title: Plan", "status: agreed", "grants: [merge]")
	files[".claude/swarm/config"], files["stories/s21.md"], files["hld/plan.md"] = "board_dir = .\n", story("21"), plan
	gh.pr(t, "o/r", "21", []string{"modified:bin/x.sh", "modified:hld/2026-01-01-a.md"}, nil)
	gh.pr(t, "o/r", "22", []string{"added:stories/new.md"}, map[string]string{"stories/new.md": item("status: ready", "epic: child")})
	gh.pr(t, "o/r", "47", []string{"added:epics/p-one.md", "modified:hld/plan.md"}, map[string]string{"epics/p-one.md": item("status: draft", "hld: plan"),
		"hld/plan.md": movedReportsGrantsPlanned(t, plan, "planned: 2026-12-29\n", "- [p-one](../epics/p-one.md)\n", [2]string{})})
	p := movedReportsGrantsProject(t, files)
	movedReportsGrantsIs(t, "a root board's HLD in a story PR", p, gh, movedReportsGrantsURL+"21", "held: the PR changes hld/2026-01-01-a.md"+movedReportsGrantsNoPlan)
	movedReportsGrantsIs(t, "a root board's board PR", p, gh, movedReportsGrantsURL+"22", p+"/hld/2026-01-01-a.md\nmerge\nstories")
	movedReportsGrantsIs(t, "a root board's plan PR", p, gh, movedReportsGrantsURL+"47", p+"/hld/plan.md\nmerge")

	const sib = "https://github.com/o/sib/pull/23"
	gh, files = movedReportsGrantsNewGh(), board("../board/")
	files[".claude/swarm/config"], files["../board/stories/s18.md"], files["../board/stories/s19.md"] = "board_dir = ../board\n", story("18"), story("19")
	files["../board/stories/o-state.md"] = item("status: in-progress", "epic: child", "repo: sib")
	gh.pr(t, "o/r", "18", []string{"modified:bin/x.sh", "modified:.claude/swarm/brief.md"}, nil)
	gh.pr(t, "o/r", "19", []string{"modified:bin/x.sh"}, nil)
	gh.pr(t, "o/sib", "23", []string{"modified:bin/x.sh"}, nil)
	p = movedReportsGrantsProject(t, files)
	root := filepath.Dir(p)
	tellWrite(t, p+"/.claude/swarm/config", "board_dir = "+root+"/board\n")
	tellMust(t, os.Mkdir(root+"/sib", 0o755))
	movedReportsGit(t, root+"/sib", "init", "-q")
	movedReportsGit(t, root+"/sib", "remote", "add", "origin", "https://github.com/o/sib.git")
	under := root + "/board/hld/2026-01-01-a.md\nmerge\nstories"
	movedReportsGrantsIs(t, "an outside board's story PR", p, gh, movedReportsGrantsURL+"19", under)
	movedReportsGrantsIs(t, "an outside board's story PR on .claude/swarm", p, gh, movedReportsGrantsURL+"18", "held: the PR changes .claude/swarm/brief.md"+movedReportsGrantsUser)

	tellMust(t, os.Mkdir(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", "#!/bin/sh\nexit 1\n")
	writeExecutable(t, root+"/bin/herdr", "#!/bin/sh\nexit 1\n")
	state := p + "/.swarm/board-state/stories/o-state"
	if code, out := movedReportsRun(t, p, movedReportsEnv(t, root), "review", "o-state", sib); code != 0 {
		t.Fatalf("review o-state: exit %d: %s", code, out)
	}
	written, err := os.ReadFile(state)
	tellMust(t, err)
	front, err := os.ReadFile(root + "/board/stories/o-state.md")
	tellMust(t, err)
	if !strings.Contains("\n"+string(written), "\nprs: "+sib+"\n") || strings.Contains(string(front), "prs:") {
		t.Errorf("review wrote the state file %q and the story %q; want prs: %s in the first alone", written, front, sib)
	}
	movedReportsGrantsIs(t, "an outside board's PR in a state file", p, gh, sib, under)
	kept := slices.DeleteFunc(strings.Split(string(written), "\n"), func(l string) bool { return strings.HasPrefix(l, "prs:") || strings.HasPrefix(l, "prs@") })
	tellWrite(t, state, strings.Join(kept, "\n"))
	movedReportsGrantsIs(t, "an outside board's PR in no state file", p, gh, sib,
		"held: no story's prs: lists the PR, and the board is in no git repo, so nothing else can place the PR under an HLD")
}

// The money holds under HLD a, which grants merge. If grants asked less than merge does, a costs: money
// story, one that depends on it while it is open, or a board PR that changes a costs: line would show a's
// grants with merge = human, or with merge_costs off; if it asked more, merge = agent with merge_costs =
// on would still hold them. A costs: walk, a story or a diff that cannot be read must hold or fail, never
// grant.
func TestMovedReportsGrantsMoney(t *testing.T) {
	t.Parallel()
	board, gh, item := movedReportsGrantsBoard(), movedReportsGrantsNewGh(), movedReportsGrantsItem
	story := func(n string, fm ...string) string {
		return item(append([]string{"status: review", "epic: child", "prs: " + movedReportsGrantsURL + n}, fm...)...)
	}
	board["docs/stories/s-money.md"], board["docs/stories/s-kid.md"] = story("30", "costs: money"), story("31", "depends_on: [s-money]")
	board["docs/stories/s-split.md"], board["docs/stories/s-walk.md"] = item("status: split", "epic: child"), story("32", "depends_on: [s-split]")
	for _, n := range []string{"30", "31", "32"} {
		gh.pr(t, "o/r", n, []string{"modified:bin/x.sh"}, nil)
	}
	gh.pr(t, "o/r", "8", []string{"added:docs/stories/new.md"}, map[string]string{"docs/stories/new.md": item("status: ready", "epic: child")})
	diff := func(was, now string) string {
		return "diff --git a/docs/stories/new.md b/docs/stories/new.md\n--- a/docs/stories/new.md\n+++ b/docs/stories/new.md\n@@ -1,3 +1,3 @@\n ---\n-" + was + "\n+" + now + "\n"
	}
	gh.diff["8"] = diff("costs: none", "costs: money")
	p := movedReportsGrantsProject(t, board)
	hldA := p + "/docs/hld/2026-01-01-a.md\nmerge\nstories"
	const costs, line = "held: s-money costs money", "held: " + movedReportsGrantsURL + "8 changes a costs: line in docs/stories/new.md"
	for _, tc := range []struct{ merge, costs, story, board string }{
		{"human", "off", costs, line}, {"human", "on", costs, line}, {"agent", "off", costs, line}, {"agent", "on", hldA, hldA},
	} {
		tellWrite(t, p+"/.claude/swarm/config", "merge = "+tc.merge+"\nmerge_costs = "+tc.costs+"\n")
		name := ", merge = " + tc.merge + ", merge_costs = " + tc.costs
		movedReportsGrantsIs(t, "a costs: money story"+name, p, gh, movedReportsGrantsURL+"30", tc.story)
		if slices.ContainsFunc(gh.calls, func(c string) bool { return strings.HasPrefix(c, "pr diff") }) {
			t.Errorf("a story PR%s: grants read its diff: %q", name, gh.calls)
		}
		movedReportsGrantsIs(t, "a board PR's costs: line"+name, p, gh, movedReportsGrantsURL+"8", tc.board)
	}
	tellWrite(t, p+"/.claude/swarm/config", "merge = human\n")
	movedReportsGrantsIs(t, "a story that depends on a costs: money one", p, gh, movedReportsGrantsURL+"31", costs)
	gh.diff["8"] = diff("status: draft", "status: ready")
	movedReportsGrantsIs(t, "a board PR with no costs: line", p, gh, movedReportsGrantsURL+"8", hldA)
	gh.noDiff = true
	movedReportsGrantsDies(t, "a diff gh cannot read dies", p, gh, movedReportsGrantsURL+"8",
		"gh cannot read the diff of "+movedReportsGrantsURL+"8, so whether it changes a costs: line is unknown")

	if os.Geteuid() == 0 {
		return // root reads a file whatever its mode
	}
	// s-split's walk reads each open child epic, and locked cannot be read.
	locked := p + "/docs/epics/locked.md"
	tellWrite(t, locked, item("status: active", "parent: top"))
	tellMust(t, os.Chmod(locked, 0))
	t.Run("a costs: walk that cannot be read", func(t *testing.T) {
		const want = "held: " + movedReportsGrantsURL + "32 (a story on the board cannot be read, so whether it costs money is unknown)\n"
		if code, out, errs := movedReportsGrantsRun(t, p, tellRepo(t), gh, movedReportsGrantsURL+"32"); code != 0 || out != want || !strings.Contains(errs, "locked.md") {
			t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and locked.md on stderr", code, out, errs, want)
		}
	})
	tellMust(t, os.Remove(locked))
	tellMust(t, os.Chmod(p+"/docs/stories/s-split.md", 0))
	movedReportsGrantsDies(t, "a story that cannot be read dies", p, gh, movedReportsGrantsURL+"30", "s-split.md")
}

// The command itself: if the entry no longer reached grantsRun, or gh were not run from PATH, the PR
// would not be under a; with no argument it must say what it takes; and when the binary fails on grants,
// bin/swarm.sh must fail too and name no HLD, so nothing reads a grant into it.
func TestMovedReportsGrantsCommand(t *testing.T) {
	t.Parallel()
	board := movedReportsGrantsBoard()
	p := movedReportsGrantsProject(t, board)
	root := filepath.Dir(p)
	tellMust(t, os.Mkdir(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", `#!/bin/sh
case "$1 $2" in
  "repo view") echo '{"nameWithOwner":"O/R"}' ;;
  "pr view") echo '{"headRefOid":"1111111111111111111111111111111111111111","changedFiles":1}' ;;
  "api "*) echo '[{"status":"modified","filename":"bin/x.sh"}]' ;;
  *) exit 1 ;;
esac
`)
	env := movedReportsEnv(t, root)
	code, out := movedReportsRun(t, p, env, grantsName, movedReportsGrantsURL+"3")
	if want := p + "/docs/hld/2026-01-01-a.md\nmerge\nstories\n"; code != 0 || out != want {
		t.Errorf("grants on a story PR: exit %d, %q; want 0 and %q", code, out, want)
	}
	if code, out := movedReportsRun(t, p, env, grantsName); code == 0 || !strings.Contains(out, "usage: swarm.sh grants <story | epic | hld | PR URL>") {
		t.Errorf("grants with no argument: exit %d, %q; want a failure and its usage", code, out)
	}
	writeExecutable(t, root+"/failing", "#!/bin/sh\n[ \"$1\" != grants ] || exit 1\nexec '"+os.Args[0]+"' \"$@\"\n")
	cmd := exec.Command("bash", tellRepo(t)+"/bin/swarm.sh", grantsName, movedReportsGrantsURL+"3")
	cmd.Dir, cmd.Env = p, append(env, "SWARMDEV_BIN="+root+"/failing")
	if out, err := cmd.CombinedOutput(); err == nil || strings.Contains(string(out), "/hld/") {
		t.Errorf("bin/swarm.sh grants with a binary that fails on it: %v, %q; want a failure that names no HLD", err, out)
	}
}
