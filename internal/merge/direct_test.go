package merge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// directRecordFile holds what bash's direct merge and pull_forward did over each case, from
// bin/lib/merge.sh.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/merge/testdata/direct/record.sh
const directRecordFile = "testdata/direct/direct.json"

// The case's fixed values, as record.sh sets merge_pr's locals.
const (
	directTestURL    = "https://github.com/o/r/pull/7"
	directTestRepo   = "o/r"
	directTestPR     = "7"
	directTestBase   = "main"
	directTestHead   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	directTestNew    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	directTestTarget = "the-story"
	directTestLock   = "/lock"
	directTestWait   = 3 * time.Second   // MERGE_READ_WAIT
	directTestPull   = 120 * time.Second // PULL_FORWARD_WAIT
)

// directTestRun is a stub's answer: its exit and what it printed.
type directTestRun struct {
	RC       int
	Out, Err string
}

// directTestCase is one case of directRecordFile: what each stub answers, and what bash did.
type directTestCase struct {
	Name, Kind, Route string
	Admin             bool
	Lock              struct{ Why, Landed string }
	ReleaseMoved      string                      `json:"release_moved"`
	BaseMoved         struct{ Count, Why string } `json:"base_moved"`
	Rounds            struct {
		Head                 string
		Free, Retake, Landed bool
		Look, Why, Hold      string
	}
	AdminCheck *struct {
		OK  bool
		Why string
	} `json:"admin_check"`
	RedBase     string `json:"red_base"`
	Merge       directTestRun
	Reads       []json.RawMessage // a number: that exit, nothing printed; a string: printed, exit 0
	Decision    directTestRun
	Story       bool
	RepoDirFail bool `json:"repo_dir_fail"`
	MktempFail  bool `json:"mktemp_fail"`
	Pull, Tell  directTestRun
	Want        struct {
		RC       int
		Stdout   string
		Calls    []string
		LockHeld bool `json:"lock_held"`
		Msg      string
	}
}

// directTestCases reads directRecordFile.
func directTestCases(t *testing.T) []directTestCase {
	t.Helper()
	b, err := os.ReadFile(directRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var cs []directTestCase
	if err := json.Unmarshal(b, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

// directFake is every stub of one case: the code host and the steps. It logs each call as record.sh's
// stubs log it, and keeps whether the lock is held.
type directFake struct {
	c     directTestCase
	calls []string
	held  bool
	reads int
	errs  []string
	msg   string
}

func (f *directFake) log(w ...string) { f.calls = append(f.calls, strings.Join(w, "\t")) }

// directSecs is a wait as bash's sleep and within are given it.
func directSecs(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', -1, 64) }

// Run answers gh pr merge, merged_state's reads in turn (the last again once they run out) and
// review_required's read.
func (f *directFake) Run(_ context.Context, args ...string) iface.GhResult {
	f.log(append([]string{"gh"}, args...)...)
	switch {
	case len(args) > 1 && args[1] == "merge":
		return iface.GhResult{Stdout: []byte(f.c.Merge.Out), Stderr: []byte(f.c.Merge.Err), Exit: f.c.Merge.RC}
	case slices.Contains(args, "reviewDecision"):
		return iface.GhResult{Stdout: []byte(f.c.Decision.Out), Exit: f.c.Decision.RC}
	case len(f.c.Reads) == 0:
		f.errs = append(f.errs, "a read the case has no answer for")
		return iface.GhResult{Exit: 1}
	}
	r := f.c.Reads[min(f.reads, len(f.c.Reads)-1)]
	f.reads++
	var out string
	if err := json.Unmarshal(r, &out); err != nil {
		code, _ := strconv.Atoi(string(r))
		return iface.GhResult{Exit: code}
	}
	return iface.GhResult{Stdout: []byte(out)}
}

// steps are the case's DirectSteps.
func (f *directFake) steps() DirectSteps {
	c := f.c
	return DirectSteps{
		Lock: func() (string, string, string) {
			f.log("merge_lock", directTestRepo, directTestBase)
			if c.Lock.Why != "" || c.Lock.Landed != "" {
				return "", c.Lock.Landed, c.Lock.Why
			}
			f.held = true
			return directTestLock, "", ""
		},
		Free: func(lock string) {
			if lock != directTestLock || !f.held {
				f.errs = append(f.errs, "a free of "+strconv.Quote(lock)+" with the lock held "+strconv.FormatBool(f.held))
			}
			f.held = false
		},
		ReleaseMoved: func() string {
			f.log("release_moved", directTestRepo, directTestBase, directTestHead, directTestPR)
			return c.ReleaseMoved
		},
		BaseMoved: func() (string, string) {
			f.log("base_moved", directTestRepo, directTestHead, directTestBase, directTestPR)
			return c.BaseMoved.Count, c.BaseMoved.Why
		},
		Rounds:     f.rounds,
		AdminCheck: f.admin,
		RedBase: func() string {
			f.log("red_base", directTestRepo, directTestBase)
			return c.RedBase
		},
		Record: func(fields ...string) { f.log(append([]string{"record_event"}, fields...)...) },
	}
}

// rounds is base_rounds as the case's rounds say, in record.sh's order.
func (f *directFake) rounds(head, lock string) DirectRounds {
	r := f.c.Rounds
	f.log("base_rounds", head, lock)
	if r.Free {
		f.held, lock = false, ""
	}
	if r.Retake {
		f.held, lock = true, directTestLock
	}
	return DirectRounds{Head: cmp.Or(r.Head, directTestHead), Lock: lock, Landed: r.Look, BaseLanded: r.Landed && r.Look == "" && r.Why == "",
		Why: r.Why, Hold: r.Hold}
}

// admin is ci_gate admin: it passes unless the case says it fails.
func (f *directFake) admin(head string) (string, bool) {
	f.log("ci_gate", "admin", directTestRepo, directTestBase, head, "squash")
	if f.c.AdminCheck == nil {
		return "", true
	}
	return f.c.AdminCheck.Why, f.c.AdminCheck.OK
}

// directOutcome logs r's end as record.sh's merge_fail and merge_landed stubs do, and gives the exit.
func (f *directFake) directOutcome(r DirectResult) int {
	switch {
	case r.Why != "":
		w := []string{"merge_fail", r.Why}
		if r.Hold != "" {
			w = append(w, "hold="+r.Hold)
		}
		f.log(w...)
		return 1
	case r.Landed != "":
		f.log("merge_landed", r.Landed)
	}
	return 0
}

// TestDirectMatchesTheBash runs DirectMerge, or DirectPullForward, over every recorded case and wants
// what bash did: its exit, stdout, every stub's call in order, the lock free at the end and, for a tell,
// the builder's message.
func TestDirectMatchesTheBash(t *testing.T) {
	for _, c := range directTestCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			f := &directFake{c: c}
			var out bytes.Buffer
			rc := 0
			if c.Kind == "pull" {
				DirectPullForward(&out, f.pullSteps(), PullForwardArgs{Slug: directTestTarget, Old: directTestHead, New: directTestNew,
					Branch: "story/" + directTestTarget, Base: directTestBase, Wait: directTestPull})
			} else {
				d := Deps{Host: f, Stdout: &out, Sleep: func(w time.Duration) { f.log("sleep", directSecs(w)) }}
				rc = f.directOutcome(DirectMerge(d, f.steps(), DirectArgs{Route: c.Route, Target: directTestTarget, URL: directTestURL,
					Repo: directTestRepo, PR: directTestPR, Base: directTestBase, Head: directTestHead, Method: "squash", Admin: c.Admin,
					ReadWait: directTestWait}))
			}
			if rc != c.Want.RC {
				t.Errorf("exit %d, bash's %d", rc, c.Want.RC)
			}
			if out.String() != c.Want.Stdout {
				t.Errorf("stdout:\n%q\nbash's:\n%q", out.String(), c.Want.Stdout)
			}
			if !slices.Equal(f.calls, c.Want.Calls) {
				t.Errorf("calls:\n%s\nbash's:\n%s", strings.Join(f.calls, "\n"), strings.Join(c.Want.Calls, "\n"))
			}
			if f.held != c.Want.LockHeld {
				t.Errorf("lock held at the end: %v, bash's %v", f.held, c.Want.LockHeld)
			}
			if f.msg != c.Want.Msg {
				t.Errorf("message for the builder %q, bash's %q", f.msg, c.Want.Msg)
			}
			for _, e := range f.errs {
				t.Error(e)
			}
		})
	}
}

// pullSteps are the case's DirectPullSteps, logging as record.sh's binary_run and within stubs do.
func (f *directFake) pullSteps() DirectPullSteps {
	c := f.c
	return DirectPullSteps{
		Worktree: func(slug string) (string, bool) {
			if !c.Story || c.RepoDirFail {
				return "", false
			}
			return "/src/r-wt/" + slug, true
		},
		Pull: func(a PullForwardArgs) (string, int) {
			f.log("binary_run", "_pull-forward", a.Slug, a.Worktree, a.Old, a.New, a.Branch, a.Base, directSecs(a.Wait))
			return c.Pull.Out, c.Pull.RC
		},
		Nudge: func(slug, msg string, wait time.Duration) (string, int, error) {
			if c.MktempFail {
				return "", 0, errors.New("mktemp failed")
			}
			f.log("within", directSecs(wait), "tell", slug, "nudge")
			f.msg = msg
			return c.Tell.Out, c.Tell.RC, nil
		},
	}
}

// TestDirectRecordCovers holds the recording to the cases the story names, so a case dropped from
// cases.json fails here, not silently.
func TestDirectRecordCovers(t *testing.T) {
	names := map[string]bool{}
	for _, c := range directTestCases(t) {
		names[c.Name] = true
	}
	for _, want := range []string{
		"a merge read back at once", "a merge read back on the third read", "a failed merge on an open PR",
		"a merge that ran with no merged read", "merged with no merge commit", "unreadable every time",
		"the admin check again after a moved head, passing", "the admin check again after a moved head, refusing",
		"landed while a wait had the lock freed", "landed with the lock held", "the red base refuses after the rounds",
		"pull-forward with no story file", "pull-forward with a pull", "pull-forward with a tell",
		"--lead with the base moved", "--lead with the base not moved", "--board merges with no route step",
		"--release runs release_moved", "a merge refused for a required review is held",
		"REVIEW_REQUIRED in the refusal, its decision read failing", "the --admin hint for another rule",
	} {
		if !names[want] {
			t.Errorf("no recorded case %q", want)
		}
	}
}
