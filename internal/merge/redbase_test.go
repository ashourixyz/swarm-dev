package merge

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// redBaseTestRecord holds what bash's red_base did over each case, recorded by testdata/redbase/record.sh
// from main's bin/lib/merge.sh before this port deleted it:
//
//	bash internal/merge/testdata/redbase/record.sh > internal/merge/testdata/redbase/redbase.json
//
// Where RedBase runs in merge (after the rounds and the admin recheck on the direct branch, after the
// queue's lock and in queue_flake's retake, on the story route alone) is direct_test.go's and
// enqueue_test.go's to hold, each recorded from bash's merge_pr.
const redBaseTestRecord = "testdata/redbase/redbase.json"

// The case's fixed values, as record.sh names them.
const (
	redBaseTestRepo   = "o/r"
	redBaseTestBoard  = "/p/docs"
	redBaseTestEvents = "/p/.swarm/events.tsv"
)

// redBaseTestURL is what record.sh's red_names_only takes off each check.
var redBaseTestURL = regexp.MustCompile(` https:[^;]*`)

// redBaseTestRead is one net_read's answer: its exit and what it printed.
type redBaseTestRead struct {
	RC       int
	Out, Err string
}

// redBaseTestCase is one case of redBaseTestRecord: the PR, events.tsv, the board's stories, each read's
// answer, and what bash did.
type redBaseTestCase struct {
	Name, Base, Target, Item, Events string
	Reds, Live, Stories              []string
	Head, CI, Required               redBaseTestRead
	Want                             struct {
		RC             int
		Stdout, Stderr string
		Calls          []string
	}
}

// redBaseTestCases reads redBaseTestRecord.
func redBaseTestCases(t *testing.T) []redBaseTestCase {
	t.Helper()
	b, err := os.ReadFile(redBaseTestRecord)
	if err != nil {
		t.Fatal(err)
	}
	var cs []redBaseTestCase
	if err := json.Unmarshal(b, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

// redBaseTestRun runs RedBase over c with record.sh's stubs: its stdout and exit as red_base's, its
// stderr, and its reads logged as the stubs log them.
func redBaseTestRun(t *testing.T, c redBaseTestCase) (stdout string, rc int, stderr string, calls []string) {
	var errs strings.Builder
	in := RedBaseIn{Repo: redBaseTestRepo, Base: c.Base, Target: c.Target, Board: redBaseTestBoard, Events: redBaseTestEvents,
		Key: redBaseTestRepo + " " + c.Base}
	switch c.Item {
	case "story":
		in.Item = redBaseTestBoard + "/stories/" + c.Target + ".md"
	case "epic":
		in.Item = redBaseTestBoard + "/epics/" + c.Target + ".md"
	}
	why := RedBase(in, RedBaseReads{
		KeyReds: func(key string, live bool) ([]string, error) {
			if key != in.Key {
				t.Errorf("KeyReds read %q, not %q", key, in.Key)
			}
			switch {
			case c.Events == "none":
				return nil, nil
			case c.Events == "unreadable":
				return nil, errors.New("permission denied")
			case live:
				return c.Live, nil
			}
			return c.Reds, nil
		},
		IsFile: func(path string) bool {
			return slices.ContainsFunc(c.Stories, func(s string) bool { return path == redBaseTestBoard+"/stories/"+s+".md" })
		},
		Read: func(o NetReadOpts, form string, args ...string) NetTry {
			code := "-"
			if !o.AnyCode {
				code = strconv.Itoa(o.Code)
			}
			calls = append(calls, strings.Join(append([]string{"net_read", strconv.Itoa(o.Seconds), code, form}, args...), "\t"))
			a := c.Head
			if form == "ci_gate" && args[0] == "base" {
				a = c.CI
			} else if form == "ci_gate" {
				a = c.Required
			}
			return NetTry{Stdout: a.Out, Stderr: a.Err, Code: a.RC}
		},
		CIData:       func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "~", ""), "\n") },
		RedNamesOnly: func(s string) string { return strings.TrimRight(redBaseTestURL.ReplaceAllString(s, ""), "\n") },
		Stderr:       &errs,
	})
	if why != "" {
		stdout, rc = why+"\n", 1
	}
	return stdout, rc, errs.String(), calls
}

// TestRedBase holds RedBase to bash's red_base over every recorded case: each refusal word for word,
// the fix-main story's own PR, an open fix-main story over a pending head, a red a main-green
// cleared, a red only on checks the base does not require, a scheduled run's red, and the reads made,
// each with its bound, in order. If the open-story check is skipped, the open-story cases read the
// base and merge; if the required filter is dropped, a red on checks the base does not require refuses.
func TestRedBase(t *testing.T) {
	for _, c := range redBaseTestCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			stdout, rc, stderr, calls := redBaseTestRun(t, c)
			if rc != c.Want.RC || stdout != c.Want.Stdout {
				t.Errorf("exit %d, stdout %q; bash: exit %d, stdout %q", rc, stdout, c.Want.RC, c.Want.Stdout)
			}
			if stderr != c.Want.Stderr {
				t.Errorf("stderr %q; bash: %q", stderr, c.Want.Stderr)
			}
			if !slices.Equal(calls, c.Want.Calls) {
				t.Errorf("reads\n%s\nbash's\n%s", strings.Join(calls, "\n"), strings.Join(c.Want.Calls, "\n"))
			}
		})
	}
}

// TestRedBaseRefused reads each recorded refusal back: a closed base's gives the base, and its repo when
// the line names one, and any other, a read that failed or a PR that may merge, is not one. If a refusal's
// words change and the reader does not, watch's base-green line never comes: this goes red.
func TestRedBaseRefused(t *testing.T) {
	shut := 0
	for _, c := range redBaseTestCases(t) {
		why := strings.TrimSpace(c.Want.Stdout)
		wantBase, wantRepo, wantOK := "", "", strings.Contains(why, "nothing but a fix-main story's PR merges into")
		if wantOK {
			shut++
			wantBase = c.Base
			if strings.Contains(why, " is open, as ") {
				wantRepo = redBaseTestRepo
			}
		}
		if base, repo, ok := RedBaseRefused(why); base != wantBase || repo != wantRepo || ok != wantOK {
			t.Errorf("%s: %q reads as base %q, repo %q, %v; want %q, %q, %v", c.Name, why, base, repo, ok, wantBase, wantRepo, wantOK)
		}
	}
	if shut == 0 {
		t.Error("no recorded case refuses for a closed base")
	}
}
