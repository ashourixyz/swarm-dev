package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerEpicguardRun runs `_reader <args>` as main does, under fr, and gives the exit code, stdout
// and stderr.
func readerEpicguardRun(fr frame, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, frame: fr}
	return run(entries, append([]string{"_reader"}, args...), c), out.String(), errs.String()
}

// readerEpicguardWrite writes body to root/rel, making its folders.
func readerEpicguardWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readerEpicguardBoardPR is a board PR's worktree with its board in docs/: origin/main holds the
// HLD h (agreed, granting epics) and the active epic old, and the worktree deletes old and adds
// e-new, set active with no ticket, e-hld, active under h, and e-stage, active under h too at stage
// v0.2.0, which a base with no tag does not allow. It gives the worktree and the board reader's
// arguments with every path.
func readerEpicguardBoardPR(t *testing.T) (string, []string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	wt := t.TempDir()
	epicReaderGit(t, wt, "init", "-q", "--template=", "-b", "main")
	readerEpicguardWrite(t, wt, "docs/hld/h.md", "---\nstatus: agreed\ngrants: [epics]\n---\n\n# h\n")
	readerEpicguardWrite(t, wt, "docs/epics/old.md", "---\nstatus: active\n---\n\n# old\n")
	epicReaderGit(t, wt, "add", "-A")
	epicReaderGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	epicReaderGit(t, wt, "update-ref", "refs/remotes/origin/main", "HEAD")
	if err := os.Remove(filepath.Join(wt, "docs/epics/old.md")); err != nil {
		t.Fatal(err)
	}
	readerEpicguardWrite(t, wt, "docs/epics/e-new.md", "---\nstatus: active\n---\n\n# e-new\n")
	readerEpicguardWrite(t, wt, "docs/epics/e-hld.md", "---\nstatus: active\nhld: h\n---\n\n# e-hld\n")
	readerEpicguardWrite(t, wt, "docs/epics/e-stage.md", "---\nstatus: active\nhld: h\nstage: v0.2.0\n---\n\n# e-stage\n")
	paths := "docs/epics/old.md\ndocs/epics/e-new.md\ndocs/epics/e-hld.md\ndocs/epics/e-stage.md"
	changes := "D\tdocs/epics/old.md\nA\tdocs/epics/e-new.md\nA\tdocs/epics/e-hld.md\nA\tdocs/epics/e-stage.md"
	return wt, []string{readerEpicguardBoard, wt, "main", changes, paths}
}

// The two PR forms over board-pr open's reader: epic-unticketed names only the epic with no ticket,
// and stage-gate refuses the one above the stage. If the board reader's absent stopped reading as the
// tickets' absent, the deleted epic old would fail the run as unreadable at the head; if the forms
// passed no grants, or not hld's, e-hld would be refused too; if lead_epics were not the frame's,
// the run with it on would refuse e-new; and if the gate ran git anywhere but the project, it could
// not list the base's epics.
func TestReaderEpicguardBoardPR(t *testing.T) {
	wt, args := readerEpicguardBoardPR(t)
	fr := frame{project: wt, board: wt + "/docs", boardRel: "docs/", boardInRepo: true}
	for _, tc := range []struct {
		name string
		fr   frame
		form string
		out  string
	}{
		{"epic-unticketed", fr, readerEpicguardUnticketed, "e-new\n"},
		{"epic-unticketed under lead_epics = on", frame{project: wt, board: wt + "/docs", boardRel: "docs/",
			settings: []setting{{key: readerEpicguardLeadEpics, value: readerEpicguardOn}}}, readerEpicguardUnticketed, ""},
		{"stage-gate", fr, readerEpicguardStage, "e-stage goes active at stage v0.2.0, above what main allows (no v<x.y.z> tag found, " +
			"below v0.1.0, and no v0.2.0 epic active there); commit it as status: draft: next's stage step sets it active once v0.1.0 is tagged\n"},
	} {
		code, out, errs := readerEpicguardRun(tc.fr, append([]string{tc.form}, args...)...)
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.out)
		}
	}
}

// A read that fails prints why on stdout and exits 1, for the caller to refuse with it. If either
// form printed it on stderr, or exited 0, `f="$(epic_unticketed ...)" || die "${f}"` would pass the
// PR or refuse it with no reason.
func TestReaderEpicguardReadFails(t *testing.T) {
	wt := t.TempDir() // no git: the base cannot be read
	readerEpicguardWrite(t, wt, "docs/epics/e.md", "---\nstatus: active\nstage: v0.2.0\n---\n\n# e\n")
	fr := frame{project: wt, board: wt + "/docs", boardRel: "docs/", boardInRepo: true}
	for form, want := range map[string]string{
		readerEpicguardUnticketed: "cannot read docs/epics/e.md at the base\n",
		readerEpicguardStage:      "cannot read docs/epics/e.md at the base\n",
	} {
		code, out, errs := readerEpicguardRun(fr, form, readerEpicguardBoard, wt, "main", "", "docs/epics/e.md")
		if code != 1 || out != want || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, %q, nothing", form, code, out, errs, want)
		}
	}
}

// draft-lead-why over the board as it is: a draft under an HLD that grants epics, one whose parent is
// split, and one with neither; then any draft under lead_epics = on. If the form passed no grants, or
// read another board than the frame's, the first two would print nothing.
func TestReaderEpicguardDraft(t *testing.T) {
	board := t.TempDir()
	readerEpicguardWrite(t, board, "hld/h.md", "---\nstatus: agreed\ngrants: [epics]\n---\n\n# h\n")
	readerEpicguardWrite(t, board, "epics/under.md", "---\nstatus: draft\nhld: h\n---\n\n# under\n")
	readerEpicguardWrite(t, board, "epics/par.md", "---\nstatus: split\n---\n\n# par\n")
	readerEpicguardWrite(t, board, "epics/kid.md", "---\nstatus: draft\nparent: par\n---\n\n# kid\n")
	readerEpicguardWrite(t, board, "epics/plain.md", "---\nstatus: draft\n---\n\n# plain\n")
	fr := frame{project: board, board: board, boardInRepo: true}
	lead := fr
	lead.settings = []setting{{key: readerEpicguardLeadEpics, value: readerEpicguardOn}}
	for _, tc := range []struct {
		name, epic, out string
		fr              frame
	}{
		{"under an HLD that grants epics", "under", "hld h grants epics\n", fr},
		{"a split parent", "kid", "parent par is split\n", fr},
		{"no ticket", "plain", "", fr},
		{"lead_epics = on", "plain", "lead_epics = on\n", lead},
	} {
		code, out, errs := readerEpicguardRun(tc.fr, readerEpicguardDraft, filepath.Join(board, "epics", tc.epic+".md"))
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.out)
		}
	}
}

// The merge reader keeps the PR's file list in the file its last argument names, so the guard's
// runs in one merge list the files once, as merge_files did. The stub gh answers the head's read of
// the epic, a 404 at the base (which asks for the list, to find a rename), and the list, and logs
// each call. If the form dropped that file, the second run would list the files again.
func TestReaderEpicguardMergeKeepsList(t *testing.T) {
	root := t.TempDir()
	bin, log, kept := filepath.Join(root, "bin"), filepath.Join(root, "gh.log"), filepath.Join(root, "kept")
	readerEpicguardWrite(t, bin, "gh", `#!/bin/sh
for a; do :; done
echo "$a" >> "`+log+`"
case "$a" in
  *contents/docs/epics/e.md?ref=abc) printf -- '---\nstatus: active\n---\n\n# e\n' ;;
  *contents/*) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
  *files*) echo '[[{"filename": "docs/epics/e.md", "status": "added"}]]' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
`)
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fr := frame{project: root, board: root + "/docs", boardRel: "docs/", boardInRepo: true}
	args := []string{readerEpicguardUnticketed, readerEpicguardMerge, "o/r", "7", "main", "abc", "--board", "30", "0", kept, "docs/epics/e.md"}
	for i := 1; i <= 2; i++ {
		if code, out, errs := readerEpicguardRun(fr, args...); code != 0 || out != "e\n" || errs != "" {
			t.Fatalf("run %d: code %d, stdout %q, stderr %q; want 0, e, nothing", i, code, out, errs)
		}
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if lists := strings.Count(string(b), "/files?"); lists != 1 {
		t.Errorf("two runs listed the PR's files %d times; want 1. gh's calls:\n%s", lists, b)
	}
}

// Arguments the forms cannot read stop in one line on stderr with exitUsage and nothing on stdout, a
// failure every caller refuses on. If a form ran on them, a merge reader with no wait would read with
// no bound, and a NaN nap would sleep for a time no one chose.
func TestReaderEpicguardUsage(t *testing.T) {
	fr := frame{project: "/proj", board: "/proj/docs", boardRel: "docs/"}
	merge := func(wait, nap string) []string {
		return []string{readerEpicguardUnticketed, readerEpicguardMerge, "o/r", "7", "main", "abc", "", wait, nap, "", "docs/epics/e.md"}
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no reader", []string{readerEpicguardUnticketed}, "it was given none"},
		{"an unknown reader", []string{readerEpicguardStage, "git", "x"}, "it has no reader 'git'"},
		{"a board reader short of its paths", []string{readerEpicguardStage, readerEpicguardBoard, "/wt", "main", ""}, "its board reader was given 3 arguments"},
		{"a merge reader with one too many", append(merge("30", "0"), "x", "y"), "its merge reader was given 11 arguments"},
		{"a wait that is no whole number", merge("1.5", "0"), "its wait '1.5' is not a whole number of seconds"},
		{"a nap that is NaN", merge("30", "NaN"), "its read wait 'NaN' is not a number of seconds"},
		{"a negative nap", merge("30", "-1"), "its read wait '-1' is not a number of seconds"},
	} {
		code, out, errs := readerEpicguardRun(fr, tc.args...)
		want := "swarm: _reader " + tc.args[0] + " takes " + readerEpicguardUsage + "; " + tc.want + "\n"
		if code != exitUsage || out != "" || errs != want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, want)
		}
	}
	code, out, errs := readerEpicguardRun(fr, readerEpicguardDraft)
	if want := "swarm: _reader draft-lead-why takes one epic file, and was given 0\n"; code != exitUsage || out != "" || errs != want {
		t.Errorf("draft-lead-why with no file: code %d, stdout %q, stderr %q; want %d, nothing, %q", code, out, errs, exitUsage, want)
	}
}
