package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

const (
	prReadyTestURL  = "https://github.com/o/svc/pull/10"
	prReadyTestHead = "1111111111111111111111111111111111111111"
)

// prReadyTestGh answers gh pr view with a draft at prReadyTestHead, or fails it with viewErr, the read
// of its review threads with none (or fails it with threadsErr), and gh pr ready with nothing, or fails it when readyFails; it logs each call.
type prReadyTestGh struct {
	calls      *[]string
	viewErr    string
	readyFails bool
	threadsErr string
}

func (h prReadyTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	*h.calls = append(*h.calls, call)
	switch call {
	case "pr view " + prReadyTestURL + " --json " + review.ReadyFields:
		if h.viewErr != "" {
			return iface.GhResult{Exit: 1, Stderr: []byte(h.viewErr)}
		}
		return iface.GhResult{Stdout: []byte(`{"state":"OPEN","isDraft":true,"headRefOid":"` + prReadyTestHead + `"}`)}
	case "api graphql --hostname github.com -f query=" + review.ThreadsQuery + " -f owner=o -f name=svc -F number=10":
		if h.threadsErr != "" {
			return iface.GhResult{Exit: 1, Stderr: []byte(h.threadsErr)}
		}
		// The PR's review threads: none.
		return iface.GhResult{Stdout: []byte(`{"data":{"repository":{"pullRequest":{"headRefOid":"` + prReadyTestHead +
			`","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}`)}
	case "pr ready " + prReadyTestURL:
		if h.readyFails {
			return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 403")}
		}
		return iface.GhResult{}
	}
	return iface.GhResult{Exit: 2, Stderr: []byte("unexpected gh call " + call)}
}

// prReadyTestRun runs _pr-ready with args in project proj through h, and gives its exit code, stdout,
// stderr and the gh calls it made.
func prReadyTestRun(proj string, h prReadyTestGh, args ...string) (int, string, string, []string) {
	var out, errs strings.Builder
	var calls []string
	h.calls = &calls
	c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{}, frame: frame{project: proj, board: filepath.Join(proj, "docs")}}
	return prReady(c, h), out.String(), errs.String(), calls
}

// If _pr-ready stops reading the findings file from .swarm/reviews/<slug>.md under the project, or
// its exits stop telling the review agent what happened (0 marked or left; 1 marked nothing and the
// review hands nothing on, an unreadable file included; 5 the head moved, on which it goes on to
// review's refusal; 3 a failed read or mark after the file passed; 2 bad arguments), or stops reading
// the story's own base-accepted lines from .swarm/events.tsv, the brief's steps on each exit go wrong
// and this goes red.
func TestPrReadyExitsSayWhatTheReviewStepDid(t *testing.T) {
	proj := t.TempDir()
	dir := filepath.Join(proj, ".swarm", "reviews")
	if err := os.MkdirAll(filepath.Join(dir, "s3.md"), 0o755); err != nil { // a directory: no file to read
		t.Fatal(err)
	}
	pass := "head: " + prReadyTestHead + "\n\n## Findings\n\nnone\n"
	two := strings.Repeat("2", 40)
	moved := "head: " + two + "\n\n## Findings\n\nnone\n"
	for name, text := range map[string]string{"s1.md": pass, "s4.md": moved, "s5.md": moved} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// review --head took the PR's head as adding only merges of the base to s5's passed head; s4 has
	// no such line, and another story's line about s4's heads is not s4's.
	events := "2026-12-12T00:00:00Z\tbase-accepted\ts5\t-\t" + prReadyTestHead + " from " + two + "\n" +
		"2026-12-12T00:00:00Z\tbase-accepted\ts9\t-\t" + prReadyTestHead + " from " + two + "\n"
	if err := os.WriteFile(filepath.Join(proj, ".swarm", "events.tsv"), []byte(events), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, slug string
		gh         prReadyTestGh
		code       int
		out, errs  string
	}{
		{"pass", "s1", prReadyTestGh{}, 0, "marked ready for review: " + prReadyTestURL + " at " + prReadyTestHead + ", a draft until s1's review passed on 1111111\n", ""},
		{"a head that only merges the base in", "s5", prReadyTestGh{}, 0, "marked ready for review: " + prReadyTestURL + " at " + prReadyTestHead +
			", a draft until s5's review passed on 2222222, which 1111111 adds only merges of the base to\n", ""},
		{"no review file", "s2", prReadyTestGh{}, prReadyNot,
			"not marked ready: " + prReadyTestURL + " is left as it is, as s2 has no review file (.swarm/reviews/s2.md)\n", ""},
		{"moved head", "s4", prReadyTestGh{}, prReadyMoved,
			"not marked ready: " + prReadyTestURL + " is left as it is, as its head is 1111111, not 2222222, the head s4's review passed\n", ""},
		{"view fails", "s1", prReadyTestGh{viewErr: "HTTP 502"}, prReadyFailed, "",
			"swarm: _pr-ready: " + prReadyTestURL + " is left as it is, as it cannot be read: gh pr view failed (exit 1): HTTP 502\n"},
		{"ready fails", "s1", prReadyTestGh{readyFails: true}, prReadyFailed, "",
			"swarm: _pr-ready: " + prReadyTestURL + " is still a draft: gh pr ready failed (exit 1): HTTP 403\n"},
		{"bad slug", "S 1", prReadyTestGh{}, exitUsage, "", "swarm: _pr-ready: S 1 is not a board slug\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errs, _ := prReadyTestRun(proj, tc.gh, tc.slug, prReadyTestURL)
			if code != tc.code || out != tc.out || errs != tc.errs {
				t.Errorf("code %d, stdout %q, stderr %q; want %d, %q, %q", code, out, errs, tc.code, tc.out, tc.errs)
			}
		})
	}
	code, out, _, calls := prReadyTestRun(proj, prReadyTestGh{}, "s3", prReadyTestURL)
	if want := "not marked ready: " + prReadyTestURL + " is left as it is, as .swarm/reviews/s3.md cannot be read: "; code != prReadyNot || !strings.HasPrefix(out, want) || len(calls) != 0 {
		t.Errorf("an unreadable review file: code %d, stdout %q, gh calls %q; want %d, a line that starts %q, no call", code, out, calls, prReadyNot, want)
	}
	if code, _, _, calls := prReadyTestRun(proj, prReadyTestGh{}, prReadyTestURL); code != exitUsage || len(calls) != 0 {
		t.Errorf("one argument: code %d, gh calls %q; want %d and none", code, calls, exitUsage)
	}
}

// If merge's form fails a merge on a read it could not make (GitHub refuses a draft's merge anyway),
// goes on past a draft gh pr ready could not mark or one whose head is not the head merge checked, or
// goes on past a review-bot thread it could not read, exits 0 once it has marked a draft (merge would then merge while a workflow that runs when a PR is
// marked ready may still run on the head), stops printing the line merge refuses with, or takes a
// cut head or no head, this goes red.
func TestPrReadyMergeStopsAfterItMarksADraft(t *testing.T) {
	proj := t.TempDir()
	code, out, errs, _ := prReadyTestRun(proj, prReadyTestGh{viewErr: "HTTP 502"}, prReadyMerge, prReadyTestHead, prReadyTestURL)
	wantErr := "warning: _pr-ready: whether " + prReadyTestURL + " is a draft is unknown, as it cannot be read: gh pr view failed (exit 1): HTTP 502\n"
	if code != 0 || out != "" || errs != wantErr {
		t.Errorf("a failed read: code %d, stdout %q, stderr %q; want 0, nothing, %q", code, out, errs, wantErr)
	}
	code, out, _, _ = prReadyTestRun(proj, prReadyTestGh{readyFails: true}, prReadyMerge, prReadyTestHead, prReadyTestURL)
	if code != prReadyFailed || !strings.HasPrefix(out, prReadyTestURL+" is a draft, which gh pr merge refuses, and gh pr ready failed") {
		t.Errorf("a failed mark: code %d, stdout %q; want %d and the refusal", code, out, prReadyFailed)
	}
	code, out, _, _ = prReadyTestRun(proj, prReadyTestGh{}, prReadyMerge, prReadyTestHead, prReadyTestURL)
	if want := "marked ready for review: " + prReadyTestURL + " was a draft"; code != prReadyMarked || !strings.HasPrefix(out, want) {
		t.Errorf("a draft: code %d, stdout %q; want %d, a line that starts %q", code, out, prReadyMarked, want)
	}
	code, out, _, calls := prReadyTestRun(proj, prReadyTestGh{threadsErr: "HTTP 502"}, prReadyMerge, prReadyTestHead, prReadyTestURL)
	if want := "held: the review threads of " + prReadyTestURL + " cannot be read"; code != prReadyNot || !strings.HasPrefix(out, want) || len(calls) != 2 {
		t.Errorf("unreadable threads: code %d, stdout %q, gh calls %q; want %d, a line that starts %q, and no mark", code, out, calls, prReadyNot, want)
	}
	other := strings.Repeat("2", 40)
	code, out, _, calls = prReadyTestRun(proj, prReadyTestGh{}, prReadyMerge, other, prReadyTestURL)
	if want := "not marked ready: " + prReadyTestURL + " is left a draft"; code != prReadyMoved || !strings.HasPrefix(out, want) || len(calls) != 1 {
		t.Errorf("a moved head: code %d, stdout %q, gh calls %q; want %d, a line that starts %q, only the read", code, out, calls, prReadyMoved, want)
	}
	for _, args := range [][]string{{prReadyMerge, prReadyTestURL}, {prReadyMerge, "1111111", prReadyTestURL}} {
		if code, _, _, calls := prReadyTestRun(proj, prReadyTestGh{}, args...); code != exitUsage || len(calls) != 0 {
			t.Errorf("%q: code %d, gh calls %q; want %d and none", args, code, calls, exitUsage)
		}
	}
}
