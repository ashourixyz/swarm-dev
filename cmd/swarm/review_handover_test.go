package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reviewHandoverHead is the reviewed head, the one reviewThreadsTestPage names.
const reviewHandoverHead = "1111111111111111111111111111111111111111"

// reviewHandoverStubs puts a gh and a herdr first on PATH: every PR's head is reviewHandoverHead, no
// other PR is open, and the read of a PR's threads runs threads. herdr answers nothing.
func reviewHandoverStubs(t *testing.T, threads string) {
	t.Helper()
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "gh"), `#!/bin/sh
case "$1 $2" in
  "pr list") echo '[]' ;;
  "pr view") echo '{"headRefOid":"`+reviewHandoverHead+`"}' ;;
  "api graphql") `+threads+` ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`)
	writeExecutable(t, filepath.Join(bin, "herdr"), "#!/bin/sh\nexit 0\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// review with a head reads the PR's threads and s1's parent before it moves s1. A bot's open thread, or
// a read of them that fails, refuses it with s1 still ready; an open parent holds it, blocked, on a
// record for the reviewed head alone; a done one puts it in review and takes the record away. If the
// entry lost the thread gate, a hold's record or its removal, or the round and verdict its log line
// carries, a row goes red.
func TestReviewHandover(t *testing.T) {
	page := func(s string) string { return "echo '" + s + "'" }
	personal := page(strings.Replace(reviewThreadsTestPage, `"Bot"`, `"User"`, 1)) // no bot's thread is open
	const record = "slug: s1\npr: " + reviewTestURL + "\nhead: " + reviewHandoverHead + "\nheld_by: p1\n"
	head := []string{"s1", "--head", reviewHandoverHead, reviewTestURL}
	held := "swarm: held: s1 waits for p1 to merge;"
	for _, c := range []struct {
		name, threads, p1 string
		args              []string
		before            string // the held record there before the run
		code              int
		says              string
		status, after     string // s1's status and held record after it
		fields            string
	}{
		{"a bot's open thread", page(reviewThreadsTestPage), "done", head, "", 1,
			reviewTestURL + " has a review bot's thread open: open review-bot thread: a.go:12: Leaks a pid. (coderabbitai, thread T1)", "ready", "", ""},
		{"threads gh cannot read", "echo 'HTTP 502' >&2; exit 1", "done", head, "", 1,
			"the review threads of " + reviewTestURL + " cannot be read (could not read the review threads of " + reviewTestURL + ": gh api graphql failed (exit 1): HTTP 502)", "ready", "", ""},
		{"an open parent", personal, "ready", head, "", 1, held, "blocked", record, "round=1 verdict=held"},
		{"an open parent with no head", personal, "ready", []string{"s1", reviewTestURL}, "", 1, held, "blocked", "", "round=1 verdict=held"},
		{"a done parent", personal, "done", head, record, 0, "review: s1 " + reviewTestURL + "\n", "review", "", "round=1 verdict=pass"},
	} {
		t.Run(c.name, func(t *testing.T) {
			reviewHandoverStubs(t, c.threads)
			run, out, errs := reviewTestCall(t, c.p1)
			path := filepath.Join(run.frame.project, reviewHeldDir, "s1")
			if c.before != "" {
				reviewTestWrite(t, path, c.before)
			}
			run.args = c.args
			code := reviewCmd(run)
			if said := out.String() + errs.String(); code != c.code || !strings.Contains(said, c.says) {
				t.Errorf("review exited %d saying %q; want %d and %q", code, said, c.code, c.says)
			}
			if got := reviewTestState(t, run, "status"); got != c.status {
				t.Errorf("s1 is %s; want %s", got, c.status)
			}
			if got, err := os.ReadFile(path); string(got) != c.after || os.IsNotExist(err) != (c.after == "") {
				t.Errorf("the held record is %q (%v); want %q, no file when that is empty", got, err, c.after)
			}
			if got := strings.Join(run.kept.fields, " "); got != c.fields {
				t.Errorf("the log line's fields are %q; want %q", got, c.fields)
			}
			log, _ := os.ReadFile(run.frame.eventsLog)
			if got := strings.Contains(string(log), "\treview-finished\ts1\t"); got != (code == 0) {
				t.Errorf("events.tsv holds %q; want a review-finished line only on a pass", log)
			}
		})
	}
}

// Under merge = human a review sends one note that s1 waits to be merged: to its epic's conductor, or
// the backlog's under its full name for a story with no epic, and none when that conductor ran the
// review itself. A note that fails is a warning on stdout, and review still exits 0. If the agent's name
// went unread, the group's conductor lost its name, or a warning moved or failed the review, a row goes red.
func TestReviewHandoverNote(t *testing.T) {
	const sent = "Story s1 is in review: its PR " + reviewTestURL + " now waits to be merged."
	for _, c := range []struct {
		name, epic, agent string
		breaks            string // what fails: herdr's list, or the tell
		to, says          string // the conductor sent the note, and what stdout says
	}{
		{"its epic's conductor", "e", "review-s1", "", "conduct-e", "noted conduct-e\n"},
		{"the conductor ran it", "e", "conduct-e", "", "", ""},
		{"no epic", "", "", "", "backlog", "noted "},
		{"herdr cannot list", "e", "", "list", "", "warning: herdr cannot list its agents, so conduct-e was not told that s1 is in review"},
		{"a tell that fails", "e", "", "tell", "", "warning: could not note conduct-e that s1 is in review"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active", "stories/s1": "status: building\nkind: code\nepic: " + c.epic})
			backlog := drive.BacklogConductor(p.dir)
			reviewTestWrite(t, p.dir+"/.swarm/state/e", "w:7 conduct-e\nw:8 "+backlog+"\n")
			herdr := strings.Replace(storyNoteTestHerdr, `"agents":[`, `"agents":[{"name":"`+backlog+`","pane_id":"w:8","agent_status":"working"},`, 1)
			switch c.breaks {
			case "list":
				herdr = "#!/bin/sh\nexit 1\n"
			case "tell":
				reviewTestWrite(t, p.dir+"/.swarm/inbox", "")
			}
			bin, _, _ := strings.Cut(os.Getenv("PATH"), string(os.PathListSeparator))
			writeExecutable(t, filepath.Join(bin, "herdr"), herdr)
			t.Setenv(nextEnvAgent, c.agent)
			for i, kv := range p.env {
				if kv == "SWARMDEV_CFG_merge=agent" {
					p.env[i] = "SWARMDEV_CFG_merge=human"
				}
			}
			r := runFixture(t, p.env, "", "review", "s1", reviewTestURL)
			_, after, ok := strings.Cut(r.stdout, "review: s1 "+reviewTestURL+"\n")
			if r.code != 0 || !ok || !strings.HasPrefix(after, c.says) || c.says == "" && after != "" {
				t.Errorf("review exited %d, stdout %q, stderr %q; want 0 and %q after its line", r.code, r.stdout, r.stderr, c.says)
			}
			for who, name := range map[string]string{"conduct-e": "conduct-e", "backlog": backlog} {
				inbox, _ := os.ReadFile(p.dir + "/.swarm/inbox/" + name + ".md")
				if n := strings.Count(string(inbox), sent); (n == 1) != (who == c.to) || n > 1 {
					t.Errorf("%s has the note %d times in %q; the note is for %q", who, n, inbox, c.to)
				}
			}
		})
	}
}

// reviewHandoverHost is a PR whose diff adds a test its body has no FAIL line for.
type reviewHandoverHost struct{ iface.CodeHost }

func (reviewHandoverHost) Run(_ context.Context, args ...string) iface.GhResult {
	if args[1] == "view" {
		return iface.GhResult{Stdout: []byte(`{"body":"Mutation: broke the fix, the test failed."}`)}
	}
	return iface.GhResult{Stdout: []byte("diff --git a/tests/x_test.sh b/tests/x_test.sh\nnew file mode 100755\n--- /dev/null\n+++ b/tests/x_test.sh\n" +
		"@@ -0,0 +1,2 @@\n+#!/usr/bin/env bash\n+check \"x works\" \"yes\" \"$(x)\"\n")}
}

// The brief review-agent starts its agent with names each new test the PR's body has no FAIL line for,
// before the green step. If it stopped reading the PR, or left what it read out of the brief, this goes red.
func TestReviewHandoverBriefFailLines(t *testing.T) {
	was := reviewAgentHost
	t.Cleanup(func() { reviewAgentHost = was })
	reviewAgentHost = reviewHandoverHost{}
	proj, env := reviewBriefProject(t)
	w := &reviewAgentWire{c: &call{stderr: &strings.Builder{}, store: store.Files{}, kept: &frameKept{}, frame: readFrame(env)}}
	text, err := w.brief("s1", reviewBriefPR, "main", proj+"/.swarm/reviews/s1.md", reviewBriefHead, "1")
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Index(text, "\n  rules-unchecked: tests/x_test.sh has no FAIL line in the PR body")
	if green := strings.Index(text, "Before you review, wait for the PR's checks to go green."); line < 0 || green < line {
		t.Errorf("the FAIL line's place is %d and the green step's %d; want the line first, in:\n%s", line, green, text)
	}
}
