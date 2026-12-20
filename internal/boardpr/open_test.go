package boardpr

// Open runs here over checks_test.go's fixture, a project cloned from a local bare origin and a board
// PR's worktree, with real git and publish_test.go's code host double. Each step it runs has cases of
// its own beside it; these hold the order it runs them in, what it refuses itself, and what it says at
// its end.

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/hld"
)

const openTestTrailer = "Co-Authored-By: Bot <bot@example.com>"

// openDeps is the Deps the entry builds, over f, with gh's answers in host and stderr in errs.
func openDeps(f checksFx, host *publishHost, errs *bytes.Buffer) Deps {
	d := checksDeps(f, errs)
	d.CodeHost, d.ReposDir = host, f.root
	d.Grants = func(_ string, data []byte) ([]string, int, error) { return hld.GrantsData(data) }
	d.Trailers = func() string { return openTestTrailer }
	return d
}

// openHost is a code host with no PR on the branch, whose pr create prints the URL.
func openHost() *publishHost {
	return &publishHost{gh: publishGh{list: publishAnswer{out: "[]\n"}, create: publishAnswer{out: publishTestURL + "\n"}}}
}

// Open commits the edit with the title and the trailers, pushes it, opens the PR and gives its URL; its
// stderr is the warning for the new code story no plan wrote, then the PR's kind, in that order. If Open
// dropped the trailers, the push, the warning or the kind line, or swapped the two lines, this goes red.
func TestOpen(t *testing.T) {
	startGitEnv(t)
	f := checksBuild(t, checksCase{setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/b.md", checksStory) }})
	var errs bytes.Buffer
	host := openHost()
	url, err := openDeps(f, host, &errs).Open(checksTestName, "A fix", f.root+"/body.md")
	if err != nil || url != publishTestURL {
		t.Fatalf("Open = %q, %v; want %q; stderr %q", url, err, publishTestURL, errs.String())
	}
	// Warning's text is written out here, so a change to it goes red.
	if want := "board-pr: warning: b is a kind: code story that no /plan-epic or /plan-hld run wrote; plan its work with " +
		"/plan-epic <epic>, or, for a fix, give it fix: true or the link to the GitHub issue it was filed from\n" +
		"board-pr: fix-docs is a story-scope edit PR: no codex-review\n"; errs.String() != want {
		t.Errorf("stderr %q; want %q", errs.String(), want)
	}
	b := branchOf(checksTestName)
	if got, want := publishRead(f.origin, "log", "-1", "--format=%B", b), "A fix\n\n"+openTestTrailer; got != want {
		t.Errorf("origin's %s has the message %q; want %q", b, got, want)
	}
	create := "pr create -R " + f.origin + " --base main --head " + b + " --title A fix --body-file " + f.root + "/body.md"
	if len(host.calls) != 2 || host.calls[1] != create {
		t.Errorf("gh calls %q; want a pr list, then %q", host.calls, create)
	}
}

// Open refuses in bash's order. Each case breaks one thing and everything checked after it, so a check
// made later than its place gives another line. A refusal makes no gh call and no commit.
func TestOpenRefuses(t *testing.T) {
	startGitEnv(t)
	noBase := func(t *testing.T, f checksFx) {
		startGit(t, f.project, "remote", "set-url", "origin", f.root+"/missing.git")
	}
	offBranch := func(t *testing.T, f checksFx) {
		startGit(t, f.wt, "switch", "-q", "-c", "other")
		noBase(t, f)
	}
	for _, tc := range []struct {
		name, board, title, body string // body is a path under the fixture's root
		setup                    func(t *testing.T, f checksFx)
		want, stderr             string // stderr is a part of the Refusal's Stderr, where one is wanted
	}{
		{name: "a bad name", board: "Bad", body: "none.md", setup: offBranch, want: "board-pr: 'Bad' is not a name (a-z, 0-9 and -)"},
		{name: "no title", board: checksTestName, body: "none.md", setup: offBranch, want: openUsage},
		{name: "no body file", board: checksTestName, title: "T", body: "none.md", setup: offBranch, want: "board-pr: no body file at <root>/none.md"},
		{name: "a folder for a body file", board: checksTestName, title: "T", body: "project", want: "board-pr: no body file at <root>/project"},
		{name: "a worktree on another branch", board: checksTestName, title: "T", body: "body.md", setup: offBranch,
			want: "board-pr: <root>/project-wt/_board-fix-docs is not a worktree on board/fix-docs; run swarm.sh board-pr start fix-docs"},
		{name: "no worktree", board: "gone", title: "T", body: "body.md", setup: noBase,
			want: "board-pr: <root>/project-wt/_board-gone is not a worktree on board/gone; run swarm.sh board-pr start gone"},
		{name: "a base it cannot fetch", board: checksTestName, title: "T", body: "body.md", setup: noBase, stderr: "swarm: <root>/project: cannot tell origin's default branch\n",
			want: "board-pr: cannot fetch origin's base branch, so whether an epic goes active with no ticket is unknown"},
		{name: "nothing changed", board: checksTestName, title: "T", body: "body.md", want: "board-pr: <root>/project-wt/_board-fix-docs changes nothing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := checksBuild(t, checksCase{setup: tc.setup})
			var errs bytes.Buffer
			host := openHost()
			url, err := openDeps(f, host, &errs).Open(tc.board, tc.title, f.root+"/"+tc.body)
			var refusal Refusal
			if !errors.As(err, &refusal) || url != "" {
				t.Fatalf("Open = %q, %v; want a Refusal", url, err)
			}
			tag := func(s string) string { return strings.ReplaceAll(s, f.root, startTestRootTag) }
			if got := tag(refusal.Text); got != tc.want {
				t.Errorf("refused with %q; want %q", got, tc.want)
			}
			if got := tag(refusal.Stderr); !strings.Contains(got, tc.stderr) {
				t.Errorf("the failing call's stderr is %q; want it to hold %q", got, tc.stderr)
			}
			if len(host.calls) != 0 {
				t.Errorf("gh calls %q; want none", host.calls)
			}
		})
	}
}

// A body file that cannot be read is refused as a missing one. If Open only looked for a regular file,
// gh would fail on it once the branch was pushed.
func TestOpenUnreadableBody(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	startGitEnv(t)
	f := checksBuild(t, checksCase{})
	if err := os.Chmod(f.root+"/body.md", 0); err != nil {
		t.Fatal(err)
	}
	var errs bytes.Buffer
	_, err := openDeps(f, openHost(), &errs).Open(checksTestName, "T", f.root+"/body.md")
	if want := "board-pr: no body file at " + f.root + "/body.md"; err == nil || err.Error() != want {
		t.Errorf("Open gave %v; want %q", err, want)
	}
}

// If the warning came for a lead story, a fix: true story, a story linking its issue, one its epic's
// lead.json names or one in its own epic's scope PR, or stopped coming for a plain code story, a row
// goes red.
func TestOpenPlanless(t *testing.T) {
	startGitEnv(t)
	f := checksBuild(t, checksCase{})
	startWrite(t, f.project+"/.swarm/pe-w/lead.json", `{"stories":[{"slug":"planned"}]}`)
	for _, epic := range []string{"pe-w", "pe-x", "Pe.Dot"} {
		f.write(t, "board/epics/"+epic+".md", checksActive)
	}
	for slug, text := range map[string]string{
		"plain":   "---\nkind: code\nepic: pe-w\n---\n\n# plain\n",
		"lead":    "---\nkind: lead\n---\n\n# lead\n",
		"fix":     "---\nkind: code\nfix: true\n---\n\n# fix\n",
		"issue":   "---\nkind: code\n---\n\n# issue\n\nhttps://github.com/o/r/issues/1702, ask 3.\n",
		"planned": "---\nkind: code\nepic: pe-w\n---\n\n# planned\n",
		"loose":   "---\nkind: code\n---\n\n# loose\n",
		"dotted":  "---\nkind: code\nepic: Pe.Dot\n---\n\n# dotted\n",
		"other":   "---\nkind: code\nepic: gone\n---\n\n# other\n",
	} {
		f.write(t, "board/stories/"+slug+".md", text)
	}
	add := func(slugs ...string) string {
		var b strings.Builder
		for _, s := range slugs {
			b.WriteString("A\tboard/stories/" + s + ".md\n")
		}
		return b.String()
	}
	for _, tc := range []struct {
		name, pr, changes, want string
	}{
		{"a plain code story", "x", add("plain"), Warning("plain") + "\n"},
		{"a plain code story with no epic:", "x", add("loose"), Warning("loose") + "\n"},
		{"a lead story", "x", add("lead"), ""},
		{"a fix: true story", "x", add("fix"), ""},
		{"a story linking its issue", "x", add("issue"), ""},
		{"a story its epic's lead.json names", "x", add("planned"), ""},
		{"a plain story in its own epic's scope PR", "scope-pe-w", add("plain"), ""},
		{"a plain story in another epic's scope PR", "scope-pe-x", add("plain"), Warning("plain") + "\n"},
		{"a Pe.Dot story in scope-pe-dot, its epic's name made clean", "scope-pe-dot", add("dotted"), ""},
		{"a Pe.Dot story in any other PR", "x", add("dotted"), Warning("dotted") + "\n"},
		{"a scope- PR that names no epic, so is no plan", "scope-gone", add("other"), Warning("other") + "\n"},
		{"a plain story only modified", "x", "M\tboard/stories/plain.md\n", ""},
		{"all of them", "x", add("fix", "issue", "lead", "loose", "plain", "planned"), Warning("loose") + "\n" + Warning("plain") + "\n"},
		{"a new story it cannot read", "x", add("gone"), "board-pr: warning: cannot read board/stories/gone.md, so whether a plan wrote it is unknown\n"},
	} {
		var errs bytes.Buffer
		openDeps(f, openHost(), &errs).openPlanless(tc.pr, f.wt, f.wt+"/board", tc.changes)
		if errs.String() != tc.want {
			t.Errorf("%s: stderr %q; want %q", tc.name, errs.String(), tc.want)
		}
	}
}
