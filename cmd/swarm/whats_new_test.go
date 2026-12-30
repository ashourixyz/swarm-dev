package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// whatsNewHostStub is a gh that answers each gh api path from answers (a missing path exits 1) and
// logs the paths it was asked for.
type whatsNewHostStub struct {
	answers map[string]string
	calls   []string
}

func (h *whatsNewHostStub) Run(ctx context.Context, args ...string) iface.GhResult {
	path := ""
	for _, a := range args {
		if strings.HasPrefix(a, "repos/") {
			path = a
		}
	}
	h.calls = append(h.calls, path)
	out, ok := h.answers[path]
	if !ok {
		return iface.GhResult{Exit: 1}
	}
	if out == whatsNewHang { // a gh that never answers: it ends only when ctx does
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Stdout: []byte(out)}
}

const (
	whatsNewHang     = "hang"
	whatsNewTestTags = "repos/o/r/tags?per_page=100"
	whatsNewTestBody = "Release.\n\n## What every project gets on upgrade\n\n- %s\n\n## Docs\n\nnot this\n"
)

// whatsNewTestRun runs whatsNewCmd o/r <old> <new> against host and gives its exit code and stdout.
func whatsNewTestRun(t *testing.T, host iface.CodeHost, old, upTo string) (int, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: []string{"o/r", old, upTo}, stdout: &out, stderr: &errs}
	code := whatsNewCmd(c, host, time.Minute)
	if errs.Len() > 0 {
		t.Errorf("stderr: %q", errs.String())
	}
	return code, out.String()
}

// whatsNewPulls is a commits/<sha>/pulls answer: a PR that only holds sha, with a section of its own,
// then the release PR n, merged as sha, with body.
func whatsNewPulls(sha, n, body string) string {
	type pull struct {
		URL         string `json:"html_url"`
		MergeCommit string `json:"merge_commit_sha"`
		Body        string `json:"body"`
	}
	b, err := json.Marshal([]pull{
		{URL: "https://github.com/o/r/pull/1", MergeCommit: "other", Body: strings.ReplaceAll(whatsNewTestBody, "%s", "not the release PR")},
		{URL: "https://github.com/o/r/pull/" + n, MergeCommit: sha, Body: body},
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// If whatsNewCmd stops reading the tags after the old version up to the new one, stops printing them
// newest first headed by their version, takes a PR that only holds the tag's commit, runs the section
// past the next heading or stops it at a code fence's `# comment`, or stops indenting it (a body's `will move:` line would then read as
// upgrade's own), this goes red.
func TestWhatsNewPrintsEachSectionNewestFirst(t *testing.T) {
	host := &whatsNewHostStub{answers: map[string]string{
		whatsNewTestTags: `[{"name":"v0.41.0","commit":{"sha":"s41"}},{"name":"v0.39.0","commit":{"sha":"s39"}}]` +
			`[{"name":"v0.40.0","commit":{"sha":"s40"}},{"name":"v0.38.0","commit":{"sha":"s38"}}]`,
		"repos/o/r/commits/s40/pulls": whatsNewPulls("s40", "40", strings.ReplaceAll(whatsNewTestBody, "%s", "forty")),
		"repos/o/r/commits/s39/pulls": whatsNewPulls("s39", "39", strings.ReplaceAll(whatsNewTestBody, "%s", "thirty-nine\nwill move: not this\nRelease pages: nor this\n\n```sh\n# a comment, not a heading\n```\n- after the fence")),
	}}
	code, out := whatsNewTestRun(t, host, "0.38.0", "0.40.0")
	// Written out here, not built from whatsnew's own strings, so a change there goes red.
	want := "What changed from 0.38.0 to 0.40.0:\n\n## v0.40.0\n\n  - forty\n\n## v0.39.0\n\n  - thirty-nine\n  will move: not this\n  Release pages: nor this\n\n  ```sh\n  # a comment, not a heading\n  ```\n  - after the fence\n\n" +
		"Release pages: https://github.com/o/r/releases/tag/v0.40.0 https://github.com/o/r/releases/tag/v0.39.0 https://github.com/o/r/releases\n"
	if code != 0 || out != want {
		t.Errorf("code %d, stdout:\n%s\nwant 0 and:\n%s", code, out, want)
	}
}

// If a failed gh read makes whatsNewCmd fail, or print no release page, the upgrade it runs in would
// lose its links or fail: this goes red.
func TestWhatsNewGhFailurePrintsTheLinks(t *testing.T) {
	code, out := whatsNewTestRun(t, &whatsNewHostStub{}, "0.38.0", "0.40.0")
	want := "What changed from 0.38.0 to 0.40.0:\n  not read: gh api repos/o/r/tags?per_page=100 failed (exit 1)\n" +
		"Release pages: https://github.com/o/r/releases/tag/v0.40.0, and the rest at https://github.com/o/r/releases\n"
	if code != 0 || out != want {
		t.Errorf("code %d, stdout:\n%s\nwant 0 and:\n%s", code, out, want)
	}
	host := &whatsNewHostStub{answers: map[string]string{
		whatsNewTestTags: `[{"name":"v0.40.0","commit":{"sha":"s40"}},{"name":"v0.39.0","commit":{"sha":"s39"}}]`,
	}}
	code, out = whatsNewTestRun(t, host, "0.38.0", "0.40.0")
	want = "What changed from 0.38.0 to 0.40.0:\n\n## v0.40.0\n\n" +
		"Not read (gh api repos/o/r/commits/s40/pulls failed (exit 1)): see https://github.com/o/r/releases/tag/v0.40.0\n\n" +
		"## v0.39.0\n\nNot read (an earlier gh read failed): see https://github.com/o/r/releases/tag/v0.39.0\n\n" +
		"Release pages: https://github.com/o/r/releases/tag/v0.40.0 https://github.com/o/r/releases/tag/v0.39.0 https://github.com/o/r/releases\n"
	if code != 0 || out != want {
		t.Errorf("a failed PR read: code %d, stdout:\n%s\nwant 0 and:\n%s", code, out, want)
	}
	if len(host.calls) != 2 {
		t.Errorf("gh was asked %q; want the tags and one PR read, none after it failed", host.calls)
	}
}

// If a release PR with no section (only an example of one in a code fence), or a tag whose commit has
// no release PR, prints nothing for its version, or prints the example, the reader cannot tell it from
// a release that changed nothing: this goes red.
func TestWhatsNewNoSectionOrNoPRPrintsTheLink(t *testing.T) {
	host := &whatsNewHostStub{answers: map[string]string{
		whatsNewTestTags:              `[{"name":"v0.40.0","commit":{"sha":"s40"}},{"name":"v0.39.0","commit":{"sha":"s39"}}]`,
		"repos/o/r/commits/s40/pulls": whatsNewPulls("s40", "40", "Release v0.40.0, as:\n\n```md\n"+whatsNewTestHeading()+"\n\n- an example\n```\n\n## Docs\n\nnone\n"),
		"repos/o/r/commits/s39/pulls": `[]`,
	}}
	code, out := whatsNewTestRun(t, host, "0.38.0", "0.40.0")
	want := "What changed from 0.38.0 to 0.40.0:\n\n## v0.40.0\n\n" +
		"Its release PR https://github.com/o/r/pull/40 has no \"What every project gets on upgrade\" section: see https://github.com/o/r/releases/tag/v0.40.0\n\n" +
		"## v0.39.0\n\nNo release PR found for its commit: see https://github.com/o/r/releases/tag/v0.39.0\n\n" +
		"Release pages: https://github.com/o/r/releases/tag/v0.40.0 https://github.com/o/r/releases/tag/v0.39.0 https://github.com/o/r/releases\n"
	if code != 0 || out != want {
		t.Errorf("code %d, stdout:\n%s\nwant 0 and:\n%s", code, out, want)
	}
}

// If whatsNewCmd reads gh for arguments that are not a repo and two versions, this goes red.
func TestWhatsNewRefusesBadArguments(t *testing.T) {
	for _, args := range [][]string{{"o/r", "0.38.0"}, {"o/r", "0.38", "0.40.0"}, {"o/r; x", "0.38.0", "0.40.0"}, {"o/r", "0.38.0", "0.40.0-rc1"}} {
		host := &whatsNewHostStub{}
		var out, errs bytes.Buffer
		code := whatsNewCmd(&call{args: args, stdout: &out, stderr: &errs}, host, time.Minute)
		if code != exitUsage || out.Len() != 0 || len(host.calls) != 0 {
			t.Errorf("%q: code %d, stdout %q, gh calls %q; want %d, nothing, none", args, code, out.String(), host.calls, exitUsage)
		}
	}
}

// If the reads together can run past their budget, a detached upgrade's starter stops waiting first
// and prints no block at all: this goes red. The tags read answers, the first PR read hangs until the
// budget ends, and the rest are not read.
func TestWhatsNewStopsAtItsBudget(t *testing.T) {
	host := &whatsNewHostStub{answers: map[string]string{
		whatsNewTestTags:              `[{"name":"v0.40.0","commit":{"sha":"s40"}},{"name":"v0.39.0","commit":{"sha":"s39"}}]`,
		"repos/o/r/commits/s40/pulls": whatsNewHang,
	}}
	var out bytes.Buffer
	code := whatsNewCmd(&call{args: []string{"o/r", "0.38.0", "0.40.0"}, stdout: &out, stderr: &out}, host, 50*time.Millisecond)
	want := "What changed from 0.38.0 to 0.40.0:\n\n## v0.40.0\n\n" +
		"Not read (gh api repos/o/r/commits/s40/pulls ran past the 50ms all the reads may take): see https://github.com/o/r/releases/tag/v0.40.0\n\n" +
		"## v0.39.0\n\nNot read (an earlier gh read failed): see https://github.com/o/r/releases/tag/v0.39.0\n\n" +
		"Release pages: https://github.com/o/r/releases/tag/v0.40.0 https://github.com/o/r/releases/tag/v0.39.0 https://github.com/o/r/releases\n"
	if code != 0 || out.String() != want {
		t.Errorf("code %d, output:\n%s\nwant 0 and:\n%s", code, out.String(), want)
	}
}

// whatsNewTestHeading is the section's heading, written out here, not taken from whatsnew, so a change there goes red.
func whatsNewTestHeading() string { return "## What every project gets on upgrade" }
