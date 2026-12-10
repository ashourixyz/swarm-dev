package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The board files of readerHLDBoard, under the project: two agreed HLDs a (grants merge and release,
// ## Epics its last section) and n (no grants, never planned), a planned HLD p and a draft d; epics e
// (hld: a), c (parent: e) and x (hld: d); stories s1 to s4 under e, c, x and no epic. bad and block
// have a grants: hld_grants dies on, eb is under bad and sb under eb.
var readerHLDFiles = map[string]string{
	"docs/hld/a.md":              "---\nstatus: agreed\ngrants: [merge, release]\n---\n\n# A\n\n## Epics\n\n- [e](../epics/e.md)\n",
	"docs/hld/n.md":              "---\nstatus: agreed\n---\n\n# N\n\n## Goals\n",
	"docs/hld/p.md":              "---\nstatus: agreed\nplanned: 2026-12-01\n---\n\n# P\n\n## Epics\n",
	"docs/hld/d.md":              "---\nstatus: draft\n---\n\n# D\n",
	"docs/hld/bad.md":            "---\nstatus: agreed\ngrants: [merge, deploy]\n---\n\n# Bad\n",
	"docs/hld/block.md":          "---\nstatus: agreed\ngrants:\n  - merge\n---\n\n# Block\n",
	"docs/epics/e.md":            "---\nstatus: active\nhld: a\n---\n\n# e\n",
	"docs/epics/c.md":            "---\nstatus: active\nparent: e\n---\n\n# c\n",
	"docs/epics/x.md":            "---\nstatus: active\nhld: d\n---\n\n# x\n",
	"docs/epics/eb.md":           "---\nstatus: active\nhld: bad\n---\n\n# eb\n",
	"docs/stories/s1.md":         "---\nstatus: review\nepic: e\n---\n\n# s1\n",
	"docs/stories/s2.md":         "---\nstatus: review\nepic: c\n---\n\n# s2\n",
	"docs/stories/s3.md":         "---\nstatus: review\nepic: x\n---\n\n# s3\n",
	"docs/stories/s4.md":         "---\nstatus: review\n---\n\n# s4\n",
	"docs/stories/sb.md":         "---\nstatus: review\nepic: eb\n---\n\n# sb\n",
	"view/epics/e.md":            "---\nstatus: active\nhld: n\n---\n\n# e in a view\n",
	"view/hld/a.md":              "---\nstatus: draft\n---\n\n# A in a view\n",
	"out/docs/hld/r.md":          "---\nstatus: agreed\n---\n\n# R\n",
	"out/docs/epics/r1.md":       "---\nstatus: active\nhld: r\n---\n\n# r1\n",
	"out/.swarm/r/writing-epics": "r1\n",
}

// readerHLDBoard writes readerHLDFiles under a temp project and returns its root.
func readerHLDBoard(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for p, body := range readerHLDFiles {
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

// readerHLDRun runs `_reader <args>` on the project at project, its board in docs/, and gives the exit
// code, stdout and stderr.
func readerHLDRun(project string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: project, board: project + "/docs"}}
	return run(entries, append([]string{"_reader"}, args...), c), out.String(), errs.String()
}

// Each form prints one line for each file it is given, in their order, an empty line (or no) for a
// file with no answer, since bash pairs the lines with the files it passed. If a form dropped an empty
// answer's line, read its lead arguments wrong (item-hld's epics and hld dirs, hld-due's and
// hld-resuming's in-repo), or answered from another of internal/hld's reads, a row goes red.
func TestReaderHLDForms(t *testing.T) {
	root := readerHLDBoard(t)
	b := root + "/docs"
	s := func(n string) string { return b + "/stories/" + n + ".md" }
	h := func(n string) string { return b + "/hld/" + n + ".md" }
	out := root + "/out"
	for _, tc := range []struct {
		name, project string
		args          []string
		want          string
	}{
		{"item-hld: a story's epic, a parent's, a draft's and none", root,
			[]string{"item-hld", "", "", s("s1"), s("s2"), s("s3"), s("s4")}, h("a") + "\n" + h("a") + "\n\n\n"},
		{"item-hld reads epics in the dir it is given", root,
			[]string{"item-hld", root + "/view/epics", "", s("s1")}, h("n") + "\n"},
		{"item-hld reads HLDs in the dir it is given", root,
			[]string{"item-hld", "", root + "/view/hld", s("s1")}, "\n"},
		{"item-grants: the grants over each story, none under a draft or no HLD", root,
			[]string{"item-grants", s("s1"), s("s3"), s("s4"), s("s2")}, "merge release\n\n\nmerge release\n"},
		{"hld-grants: one line a file, space-separated", root,
			[]string{"hld-grants", h("a"), h("n")}, "merge release\n\n"},
		{"hld-due in the repo: an epic names a, d is a draft, p is planned, n is not", root,
			[]string{"hld-due", "1", h("a"), h("d"), h("p"), h("n")}, "\n\nfinish\nplan\n"},
		{"hld-due outside the repo: the marker's epics are a rerun's", out,
			[]string{"hld-due", "0", out + "/docs/hld/r.md"}, "plan\n"},
		{"hld-due in the repo: no rerun", out,
			[]string{"hld-due", "1", out + "/docs/hld/r.md"}, "\n"},
		{"epics-last: a ends on ## Epics and its links, n has no ## Epics", root,
			[]string{"epics-last", h("a"), h("n")}, "yes\nno\n"},
		{"hld-epics: the slugs naming each HLD", root,
			[]string{"hld-epics", "a", "d", "n"}, "e\nx\n\n"},
		{"hld-resuming outside the repo", out,
			[]string{"hld-resuming", "0", out + "/docs/epics/r1.md"}, "yes\n"},
		{"hld-resuming in the repo", out,
			[]string{"hld-resuming", "1", out + "/docs/epics/r1.md"}, "no\n"},
	} {
		code, got, errs := readerHLDRun(tc.project, tc.args...)
		if code != 0 || got != tc.want || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, got, errs, tc.want)
		}
	}
}

// hld_grants dies on a grants: it cannot read, naming the file and line; a batch caller drops that
// file and keeps the rest. If hld-grants stopped at the first die, printed a dying file's grants
// before its bad value (which a caller would read as granted), changed the die text bash's callers
// rewrite (hld_ticket) and tests match, or exited 0 after one, a row goes red.
func TestReaderHLDGrantsDie(t *testing.T) {
	root := readerHLDBoard(t)
	h := func(n string) string { return root + "/docs/hld/" + n + ".md" }
	bad := "swarm: " + h("bad") + ":3: grants must be epics, stories, merge or release\n"
	block := "swarm: " + h("block") + ":3: grants must be a one-line [..] list\n"
	for _, tc := range []struct {
		name      string
		args      []string
		out, errs string
	}{
		{"hld-grants over good, bad, block and good", []string{"hld-grants", h("a"), h("bad"), h("block"), h("a")},
			"merge release\n\n\nmerge release\n", bad + block},
		{"hld-grants over bad alone", []string{"hld-grants", h("bad")}, "\n", bad},
		{"item-grants over a story under bad", []string{"item-grants", root + "/docs/stories/s1.md", root + "/docs/stories/sb.md"},
			"merge release\n\n", bad},
	} {
		code, out, errs := readerHLDRun(root, tc.args...)
		if code != 1 || out != tc.out || errs != tc.errs {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, %q, %q", tc.name, code, out, errs, tc.out, tc.errs)
		}
	}
}

// A file that cannot be read is no answer, as bash's awk left it, and the read's error goes on stderr:
// the run neither dies nor drops the file's line. If a read error stopped the run, made it exit
// non-zero or left no line for the file, this goes red.
func TestReaderHLDUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no read mode")
	}
	root := readerHLDBoard(t)
	f := root + "/docs/hld/a.md"
	if err := os.Chmod(f, 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(f, 0o644) }()
	for _, form := range []string{"hld-grants", "epics-last"} {
		code, out, errs := readerHLDRun(root, form, f, root+"/docs/hld/n.md")
		want := map[string]string{"hld-grants": "\n\n", "epics-last": "no\nno\n"}[form]
		if code != 0 || out != want || !strings.HasPrefix(errs, "swarm: ") || !strings.Contains(errs, "permission denied") {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, a swarm: line naming the permission", form, code, out, errs, want)
		}
	}
}

// If a form ran with no file to read, or took an in-repo argument other than bash's 0 or 1 (and read
// the board as outside the repo), it would print nothing bash can pair: each stops in one line with
// exitUsage instead.
func TestReaderHLDRefusals(t *testing.T) {
	root := readerHLDBoard(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"hld-grants"}, "swarm: _reader hld-grants takes <hld file>..., and was given 0 argument(s)\n"},
		{[]string{"item-hld", "", ""}, "swarm: _reader item-hld takes <epics dir> <hld dir> <item>..., and was given 2 argument(s)\n"},
		{[]string{"hld-due", "1"}, "swarm: _reader hld-due takes <in-repo 0|1> <hld file>..., and was given 1 argument(s)\n"},
		{[]string{"hld-due", "yes", root + "/docs/hld/a.md"}, "swarm: _reader hld-due: the in-repo argument is \"yes\", not 0 or 1\n"},
		{[]string{"hld-resuming", "", root + "/docs/epics/e.md"}, "swarm: _reader hld-resuming: the in-repo argument is \"\", not 0 or 1\n"},
	} {
		code, out, errs := readerHLDRun(root, tc.args...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%v: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.args, code, out, errs, exitUsage, tc.want)
		}
	}
}
