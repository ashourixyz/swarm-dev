package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// grantsTestHead is the head SHA of every PR the fake gh answers for, and grantsTestURL the PR story s1
// lists.
const (
	grantsTestHead = "1111111111111111111111111111111111111111"
	grantsTestURL  = "https://github.com/o/r/pull/7"
)

// The board of these tests, under the project: HLDs a (agreed, grants merge), n (agreed, no grants),
// d (a draft), bad (a grant hld_grants dies on) and s1 (agreed, grants release, named as story s1 is);
// epics e, en and eb under a, n and bad; stories s1 (under e, listing grantsTestURL), s2 (no epic), sn
// and sb. head/ holds the files the fake gh serves at the PR's head, by their path in the repo: s1, e
// moved to n, e-same under a, and s9 under e-new, both added there.
var grantsTestFiles = map[string]string{
	"docs/hld/a.md":             "---\nstatus: agreed\ngrants: [merge]\n---\n\n# A\n",
	"docs/hld/n.md":             "---\nstatus: agreed\n---\n\n# N\n",
	"docs/hld/d.md":             "---\nstatus: draft\ngrants: [merge]\n---\n\n# D\n",
	"docs/hld/bad.md":           "---\nstatus: agreed\ngrants: [merge, deploy]\n---\n\n# Bad\n",
	"docs/hld/s1.md":            "---\nstatus: agreed\ngrants: [release]\n---\n\n# S1\n",
	"docs/epics/e.md":           "---\nstatus: active\nhld: a\n---\n\n# e\n",
	"docs/epics/en.md":          "---\nstatus: active\nhld: n\n---\n\n# en\n",
	"docs/epics/eb.md":          "---\nstatus: active\nhld: bad\n---\n\n# eb\n",
	"docs/stories/s1.md":        "---\nstatus: review\nepic: e\nprs: " + grantsTestURL + "\n---\n\n# s1\n",
	"docs/stories/s2.md":        "---\nstatus: review\n---\n\n# s2\n",
	"docs/stories/sn.md":        "---\nstatus: review\nepic: en\n---\n\n# sn\n",
	"docs/stories/sb.md":        "---\nstatus: review\nepic: eb\n---\n\n# sb\n",
	"head/docs/stories/s1.md":   "---\nstatus: review\nepic: e\nprs: " + grantsTestURL + "\n---\n\n# s1\n",
	"head/docs/epics/e.md":      "---\nstatus: active\nhld: n\n---\n\n# e, moved to n at the head\n",
	"head/docs/epics/e-same.md": "---\nstatus: active\nhld: a\n---\n\n# e, as the board has it\n",
	"head/docs/epics/e-new.md":  "---\nstatus: active\nhld: a\n---\n\n# e-new, added at the head\n",
	"head/docs/stories/s9.md":   "---\nstatus: ready\nepic: e-new\n---\n\n# s9, added at the head\n",
}

// grantsTestProject writes grantsTestFiles under a temp project, with a plugin.json under home/ naming
// another repo, and returns the project's root.
func grantsTestProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"home/.claude-plugin/plugin.json": `{"repository": "https://github.com/x/plugin"}`}
	for p, body := range grantsTestFiles {
		files[p] = body
	}
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// grantsTestHost is the fake gh: pr view answers grantsTestHead on base main, changing files; repo view
// answers name; a PR files or compare read lists files; a contents read serves head/<path> under the
// project, or a 404. It logs each call's arguments, joined by spaces.
type grantsTestHost struct {
	root  string
	name  string
	files []string // "<status>:<path>"
	calls *[]string
}

func (h grantsTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	ok := func(out string) iface.GhResult { return iface.GhResult{Stdout: []byte(out)} }
	var list []string
	for _, f := range h.files {
		st, p, _ := strings.Cut(f, ":")
		list = append(list, `{"filename":"`+p+`","status":"`+st+`"}`)
	}
	files := "[" + strings.Join(list, ",") + "]"
	switch {
	case args[0] == "pr":
		return ok(`{"headRefOid":"` + grantsTestHead + `","changedFiles":` + strconv.Itoa(len(h.files)) + `,"baseRefName":"main"}`)
	case args[0] == "repo":
		return ok(`{"nameWithOwner":"` + h.name + `"}`)
	}
	path := args[len(args)-1]
	switch {
	case strings.Contains(path, "/pulls/7/files"):
		return ok(files)
	case strings.Contains(path, "/compare/main..."+grantsTestHead):
		return ok(`{"files":` + files + `}`)
	case strings.Contains(path, "/contents/"):
		p, _, _ := strings.Cut(path[strings.Index(path, "/contents/")+len("/contents/"):], "?")
		if b, err := os.ReadFile(filepath.Join(h.root, "head", p)); err == nil {
			return ok(string(b))
		}
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: Not Found (HTTP 404)\n")}
}

// grantsTestGit is the fake git: remote get-url origin prints origin, and every call is logged.
type grantsTestGit struct {
	origin string
	calls  *[]string
}

func (g grantsTestGit) Run(call iface.GitCall) (iface.GitResult, error) {
	*g.calls = append(*g.calls, "git "+strings.Join(call.Args, " "))
	return iface.GitResult{Stdout: g.origin + "\n"}, nil
}
func (grantsTestGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("grants ran a signer")
}
func (grantsTestGit) LookPath(string) (string, error)                { panic("grants looked up a program") }
func (grantsTestGit) Probe(iface.Probe, time.Duration) (bool, error) { panic("grants ran a probe") }

// grantsTestRun runs run (grantsRun or a _reader form) on the project at root with args, the board in
// docs/ (in the repo when inRepo is set), and gives the exit code, stdout, stderr and every gh and git
// call made.
func grantsTestRun(root string, inRepo bool, host grantsTestHost, run func(*call, iface.CodeHost, iface.Repo) int, args ...string) (int, string, string, []string) {
	var out, errs strings.Builder
	var calls []string
	host.root, host.calls = root, &calls
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: root, board: root + "/docs", home: root + "/home", boardRel: "docs/", boardInRepo: inRepo}}
	code := run(c, host, grantsTestGit{origin: "https://github.com/o/r.git", calls: &calls})
	return code, out.String(), errs.String(), calls
}

// TestGrantsItems pins grants on a name that is no PR URL: a story or epic under its HLD with that
// HLD's grants, an HLD of the name when no story or epic has it, and none. If grants stops letting a
// story win over an HLD of its name, s1 prints hld/s1.md and release. If it prints an HLD that is not
// agreed, d prints d.md. If it drops the none line for an HLD with no grants, sn prints n.md alone.
func TestGrantsItems(t *testing.T) {
	root := grantsTestProject(t)
	b := root + "/docs"
	for _, tc := range []struct{ arg, want string }{
		{"s1", b + "/hld/a.md\nmerge\n"},
		{"e", b + "/hld/a.md\nmerge\n"},
		{"s2", "none\n"},
		{"sn", b + "/hld/n.md\nnone\n"},
		{"a", b + "/hld/a.md\nmerge\n"},
		{"n", b + "/hld/n.md\nnone\n"},
		{"d", "none\n"},
	} {
		code, out, errs, calls := grantsTestRun(root, true, grantsTestHost{}, grantsRun, tc.arg)
		if code != 0 || out != tc.want || errs != "" || len(calls) != 0 {
			t.Errorf("grants %s: exit %d, stdout %q, stderr %q, calls %q; want exit 0, stdout %q and no call", tc.arg, code, out, errs, calls, tc.want)
		}
	}
}

// TestGrantsDies pins grants' exit 1 and die lines. If the argument count goes unchecked, two names read
// as the first. If a bad slug or a name with no item stops dying, it prints none and exits 0, so a typo
// reads as "no grant". If a grants: hld_grants dies on is read as no grants, sb prints bad.md and none.
func TestGrantsDies(t *testing.T) {
	root := grantsTestProject(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "swarm: " + grantsUsage + "\n"},
		{[]string{"s1", "s2"}, "swarm: " + grantsUsage + "\n"},
		{[]string{"Bad_Slug"}, "swarm: bad slug 'Bad_Slug'\n"},
		{[]string{"nope"}, "swarm: no story or epic 'nope' in " + root + "/docs\n"},
	} {
		code, out, errs, _ := grantsTestRun(root, true, grantsTestHost{}, grantsRun, tc.args...)
		if code != 1 || out != "" || errs != tc.want {
			t.Errorf("grants %q: exit %d, stdout %q, stderr %q; want exit 1, no stdout, stderr %q", tc.args, code, out, errs, tc.want)
		}
	}
	code, out, errs, _ := grantsTestRun(root, true, grantsTestHost{}, grantsRun, "sb")
	if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: "+root+"/docs/hld/bad.md:") {
		t.Errorf("grants sb: exit %d, stdout %q, stderr %q; want exit 1 and hld_grants' die line for bad.md", code, out, errs)
	}
}

// TestReaderItemFile pins _reader item-file, bash's item_file. If the form stops dying on a slug the
// board lacks, finish_item and mark_review read an empty file name as an item. If it looks in epics/
// first, a story and an epic of one name give the epic.
func TestReaderItemFile(t *testing.T) {
	root := grantsTestProject(t)
	if err := os.WriteFile(root+"/docs/epics/s1.md", []byte("---\nstatus: active\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader := func(c *call, _ iface.CodeHost, _ iface.Repo) int { return readerItemFileRun(c) }
	for _, tc := range []struct {
		arg        string
		code       int
		out, stder string
	}{
		{"s1", 0, root + "/docs/stories/s1.md\n", ""},
		{"e", 0, root + "/docs/epics/e.md\n", ""},
		{"a", 1, "", "swarm: no story or epic 'a' in " + root + "/docs\n"},
		{"../x", 1, "", "swarm: bad slug '../x'\n"},
	} {
		code, out, errs, _ := grantsTestRun(root, true, grantsTestHost{}, reader, tc.arg)
		if code != tc.code || out != tc.out || errs != tc.stder {
			t.Errorf("_reader item-file %s: exit %d, stdout %q, stderr %q; want %d, %q, %q", tc.arg, code, out, errs, tc.code, tc.out, tc.stder)
		}
	}
	if code, _, _, _ := grantsTestRun(root, true, grantsTestHost{}, reader); code != exitUsage {
		t.Errorf("_reader item-file with no slug: exit %d, want %d", code, exitUsage)
	}
}

// TestReaderPRHLDPinned pins _reader pr-hld, merge_grant's pinned read, on a PR story s1 lists, its
// board outside the repo. If the form drops exit 3 (merge.PRHLDMovedExit) or its "<head> <base>" line,
// merge_grant cannot say the head moved and reads the moved PR as one it cannot resolve. If it reads
// the board repo's name outside the repo, git and gh run for nothing.
func TestReaderPRHLDPinned(t *testing.T) {
	root := grantsTestProject(t)
	host := grantsTestHost{files: []string{"modified:bin/x.sh"}}
	code, out, errs, calls := grantsTestRun(root, false, host, readerPRHLDRun, grantsTestURL, grantsTestHead, "main")
	if code != 0 || out != root+"/docs/hld/a.md\n" || errs != "" {
		t.Errorf("pr-hld at the head: exit %d, stdout %q, stderr %q; want 0 and hld/a.md", code, out, errs)
	}
	for _, c := range calls {
		if strings.HasPrefix(c, "git ") || strings.HasPrefix(c, "repo ") {
			t.Errorf("pr-hld with the board outside the repo read the board repo: %q", c)
		}
	}
	moved := strings.Repeat("2", len(grantsTestHead))
	code, out, errs, _ = grantsTestRun(root, false, host, readerPRHLDRun, grantsTestURL, moved, "main")
	if code != merge.PRHLDMovedExit || out != grantsTestHead+" main\n" || errs != "" {
		t.Errorf("pr-hld pinned at another head: exit %d, stdout %q, stderr %q; want %d and %q", code, out, errs, merge.PRHLDMovedExit, grantsTestHead+" main\n")
	}
	code, out, _, _ = grantsTestRun(root, false, host, readerPRHLDRun, grantsTestURL, grantsTestHead, "dev")
	if code != merge.PRHLDMovedExit || out != grantsTestHead+" main\n" {
		t.Errorf("pr-hld pinned on another base: exit %d, stdout %q; want %d and the PR's head and base", code, out, merge.PRHLDMovedExit)
	}
	if code, _, _, _ := grantsTestRun(root, false, host, readerPRHLDRun, grantsTestURL); code != exitUsage {
		t.Errorf("pr-hld with one argument: exit %d, want %d", code, exitUsage)
	}
}

// TestGrantsBoardPR pins grants on a PR in the board's own repo, whose board files are read at the head
// as well as on the board. If ViewHLD reads the board's copy of an item in place of the head's, the PR
// whose head moves epic e to HLD n is under a. If it walks a head story's epic: in the board's epics
// in place of the view's, story s9, added at the head with its epic e-new, is under none. If gh's nameWithOwner is not lowered, the board repo
// O/R is not o/r, the head is never read and that PR is under a too. If the board repo is read for a
// URL Find refuses, git and gh run for nothing. A PR under no HLD prints held: and Find's reason, the
// one line, in place of none.
func TestGrantsBoardPR(t *testing.T) {
	root := grantsTestProject(t)
	b := root + "/docs"
	for _, tc := range []struct {
		name  string
		files []string
		want  string
	}{
		{"the story file, as the board has it", []string{"modified:bin/x.sh", "modified:docs/stories/s1.md"}, b + "/hld/a.md\nmerge\n"},
		{"epic e, moved to n at the head", []string{"modified:bin/x.sh", "modified:docs/epics/e.md"}, "held: the PR is under two HLDs: docs/hld/a.md over docs/stories/s1.md, and docs/hld/n.md over docs/epics/e.md at the PR's head\n"},
		{"an epic the head adds under a", []string{"modified:bin/x.sh", "added:docs/epics/e-same.md"}, b + "/hld/a.md\nmerge\n"},
		{"a story and its epic, both added at the head", []string{"added:docs/stories/s9.md", "added:docs/epics/e-new.md"}, b + "/hld/a.md\nmerge\n"},
	} {
		host := grantsTestHost{name: "O/R", files: tc.files}
		code, out, errs, calls := grantsTestRun(root, true, host, grantsRun, grantsTestURL)
		if code != 0 || out != tc.want || errs != "" {
			t.Errorf("grants on a board PR changing %s: exit %d, stdout %q, stderr %q, calls %q; want %q", tc.name, code, out, errs, calls, tc.want)
		}
	}
	code, out, _, calls := grantsTestRun(root, true, grantsTestHost{name: "o/r"}, grantsRun, "https://example.com/o/r/pull/7")
	if code != 0 || out != "held: the URL is not a GitHub PR URL, https://github.com/<owner>/<repo>/pull/<number>\n" || len(calls) != 0 {
		t.Errorf("grants on a URL that is no GitHub PR: exit %d, stdout %q, calls %q; want its held line and no call", code, out, calls)
	}
}

// TestReaderPRHLDBoardRepo pins the board repo's name as pr_hld's Python read it: lowered as str.lower()
// lowers, and "" for an answer it could not read. If the capital I with a dot lowers to a plain i, as
// Go's ToLower has it, a board repo of that name passes for one in ASCII.
func TestReaderPRHLDBoardRepo(t *testing.T) {
	for _, tc := range []struct{ answer, want string }{
		{`{"nameWithOwner":"O/R"}`, "o/r"},
		{`{"nameWithOwner":"O/\u0130"}`, "o/i\u0307"},
		{`{"nameWithOwner":7}`, ""},
		{`{"name":"o/r"}`, ""},
		{`["o/r"]`, ""},
		{`not json`, ""},
	} {
		var calls []string
		host := grantsTestHostAnswer{answer: tc.answer}
		c := &call{store: store.Files{}, frame: frame{project: t.TempDir()}}
		if got := readerPRHLDBoardRepo(c, host, grantsTestGit{origin: "https://github.com/o/r.git", calls: &calls}); got != tc.want {
			t.Errorf("gh repo view answering %s: the board repo is %q, want %q", tc.answer, got, tc.want)
		}
	}
}

// grantsTestHostAnswer is a fake gh that answers every call with answer.
type grantsTestHostAnswer struct{ answer string }

func (h grantsTestHostAnswer) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(h.answer)}
}
