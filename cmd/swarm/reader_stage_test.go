package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
)

// readerStageCall runs `_reader <form> <args>` on releaseReadsFixture's project, after edit has
// changed it, and gives the exit code, stdout and stderr.
func readerStageCall(t *testing.T, edit func(root string, c *call), form string, args ...string) (int, string, string) {
	t.Helper()
	root, c := releaseReadsFixture(t, "", append([]string{form}, args...)...)
	if edit != nil {
		edit(root, c)
	}
	code := reader(c)
	return code, c.stdout.(*strings.Builder).String(), c.stderr.(*strings.Builder).String()
}

// TestReaderStageArgs checks each form's arguments. It goes red when release-due takes an argument
// of its own, release-stage runs with other than <tag> <base>, or either runs on a head releaseDeps
// refuses, where each must exit exitUsage with one line naming the form and print nothing.
func TestReaderStageArgs(t *testing.T) {
	for _, tc := range []struct {
		name, form, want string
		args             []string
	}{
		{"release-due with an argument", readerStageDue, "takes no arguments of its own, and was given 1",
			[]string{"", "-", "30", "x", "--"}},
		{"release-stage with one argument", readerStageStage, "takes <tag> <base>, and was given 1 argument(s)",
			[]string{"", "-", "30", "v1.2.0", "--"}},
		{"release-stage with three", readerStageStage, "takes <tag> <base>, and was given 3 argument(s)",
			[]string{"", "-", "30", "v1.2.0", "main", "x", "--"}},
		{"release-due with no --", readerStageDue, "no -- after the first three", []string{"", "-", "30"}},
		{"release-stage with no --", readerStageStage, "no -- after the first three", []string{"", "-", "30", "v1.2.0", "main"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errText := readerStageCall(t, nil, tc.form, tc.args...)
			if code != exitUsage || out != "" || !strings.Contains(errText, "_reader "+tc.form+": ") && !strings.Contains(errText, "_reader "+tc.form+" ") ||
				!strings.Contains(errText, tc.want) || strings.Count(strings.TrimRight(errText, "\n"), "\n") != 0 {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit %d, no stdout and one line holding %q", code, out, errText, exitUsage, tc.want)
			}
		})
	}
}

// TestReaderStageForms runs both forms where they answer without gh. It goes red when release-stage
// prints a line on a board outside the repo or for a tag that is not v<x.y.z>, when a board read
// that fails reads as "no stage" (no lines, so next would name a release a stage holds) in place of
// held and a release-held: line naming the error, or when release-due prints a line, or exits other
// than 0, in a project with no origin/HEAD (no git repo at all).
func TestReaderStageForms(t *testing.T) {
	stage := []string{"", "-", "30", "v1.2.0", "main", "--", ":(exclude)board/"}
	outside := func(_ string, c *call) { c.frame.boardInRepo = false }
	unreadable := func(root string, _ *call) {
		// An epic that is a folder is listed, is there, and cannot be read.
		if err := os.MkdirAll(filepath.Join(root, "board", "epics", "e2.md"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, form string
		edit       func(string, *call)
		args       []string
		want       string
	}{
		{"release-stage, the board outside the repo", readerStageStage, outside, stage, ""},
		{"release-stage, a tag that is not x.y.z", readerStageStage, nil,
			[]string{"", "-", "30", "v1.2", "main", "--"}, ""},
		{"release-stage, an epic that cannot be read", readerStageStage, unreadable, stage,
			readerStageHeld + "\n" + readerStageUnread},
		{"release-due, no git repo, so no origin/HEAD", readerStageDue, nil, []string{"", "-", "30", "--"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errText := readerStageCall(t, tc.edit, tc.form, tc.args...)
			ok := code == 0 && errText == ""
			if tc.want == "" {
				ok = ok && out == ""
			} else {
				ok = ok && strings.HasPrefix(out, tc.want) && strings.HasSuffix(out, "\n") && strings.Count(out, "\n") == 2 &&
					len(strings.TrimSpace(strings.TrimPrefix(out, tc.want))) > 0
			}
			if !ok {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 0, no stderr and stdout %q (then the error, for held)", code, out, errText, tc.want)
			}
		})
	}
}

// TestReaderStageFixes checks the fixes function release-stage hands ReleaseStage. On a board outside
// the repo ReleaseFixes asks no origin and the patch gate refuses the empty repo, so the answer fails.
// It goes red when the function reads that failure as an answer, keeps the failed: line among the
// changes, or gives an error text other than that line past "failed: ".
func TestReaderStageFixes(t *testing.T) {
	_, d, _ := releaseReadsBuild(t, "", releaseReadsArgs...)
	d.BoardInRepo = false
	d.Repo = git.Repo{}
	want, ok := d.ReleaseFixes(d.NonFixChange, "v1.2.3", "main")
	if ok || len(want) == 0 || !strings.HasPrefix(want[len(want)-1], readerStageFailed) {
		t.Fatalf("ReleaseFixes = %q, %v; want a failed answer to check against", want, ok)
	}
	changes, err := readerStageFixes(d, "v1.2.3", "main")()
	if err == nil || len(changes) != len(want)-1 || err.Error() != strings.TrimPrefix(want[len(want)-1], readerStageFailed) {
		t.Errorf("fixes = %q, %v; want %q and the error %q", changes, err, want[:len(want)-1], strings.TrimPrefix(want[len(want)-1], readerStageFailed))
	}
}
