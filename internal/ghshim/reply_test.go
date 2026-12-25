package ghshim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// replyTestKept is a call's kept file after the run: its ETag and output.
type replyTestKept struct {
	ETag   string `json:"etag"`
	Output string `json:"output"`
}

// replyTestCase is one run of bin/gh-shim/gh as testdata/reply/cases.json recorded it: a stub gh
// printed Out and Err for the shim's -i run and exited Exit, after the shim had kept Kept's output
// under ETag kept_etag (nil: no answer kept), with a gh-rate file holding Rate (nil: none), a
// --paginate when Paged, and Signal sent to the shim while gh ran. Want is what the shim did.
type replyTestCase struct {
	Name   string  `json:"name"`
	Out    string  `json:"out"`
	Err    string  `json:"err"`
	Exit   int     `json:"exit"`
	Kept   *string `json:"kept"`
	Paged  bool    `json:"paged"`
	Signal string  `json:"signal"`
	Rate   *string `json:"rate"`
	Want   struct {
		Stdout string         `json:"stdout"`
		Stderr string         `json:"stderr"`
		Exit   int            `json:"exit"`
		Free   bool           `json:"free"` // the log line's budget is 304
		Runs   int            `json:"runs"` // how many times gh ran
		Kept   *replyTestKept `json:"kept"`
		Rate   *string        `json:"rate"`
	} `json:"want"`
}

// replyTestData is testdata/reply/cases.json: the cases, the stub's plain run's stdout (it exits
// 0 and prints nothing on stderr) and the kept answers' ETag.
type replyTestData struct {
	Plain    string          `json:"plain"`
	KeptETag string          `json:"kept_etag"`
	Cases    []replyTestCase `json:"cases"`
}

// replyTestRun runs c as the shim will: Reply, KeepREST for a reply with a status line, then
// Outcome, and gives what it printed, its exit code, whether it ran gh again and its kept answer.
func replyTestRun(t *testing.T, d replyTestData, c replyTestCase, rate ghrate.File) (ReplyOutcome, string, string, int, *replyTestKept) {
	t.Helper()
	r := Reply([]byte(c.Out))
	if r.Code != "" {
		rate.KeepREST(r.Rate, c.Signal)
	}
	call := ReplyCall{Kept: c.Kept != nil, Paged: c.Paged, Signal: c.Signal, Exit: c.Exit}
	var kept *replyTestKept
	if c.Kept != nil {
		call.Body = []byte(*c.Kept)
		kept = &replyTestKept{d.KeptETag, *c.Kept}
	}
	o := Outcome(r, call)
	if o.Keep && o.Mark {
		t.Fatalf("Outcome = %+v: it both keeps and marks", o)
	}
	switch {
	case o.Keep:
		kept = &replyTestKept{r.ETag, string(o.Stdout)}
	case o.Mark:
		kept = &replyTestKept{}
	}
	if o.Again {
		if len(o.Stdout) != 0 {
			t.Fatalf("Outcome = %+v: Again prints nothing of the -i run", o)
		}
		return o, d.Plain, "", 0, kept
	}
	stderr := ""
	if o.Stderr {
		stderr = c.Err
	}
	return o, string(o.Stdout), stderr, o.Exit, kept
}

// Reply, Outcome and KeepREST together do what bash's shim did on each recorded reply: what it
// printed, its exit code, a 304 served free, gh run once or twice, the kept file and the rate file.
// If someone drops the graphql line, serves a 304 with no answer kept, keeps many pages, or keeps a
// 200 after a signal, a row goes red.
func TestReplyAsBash(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "reply", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d replyTestData
	if err := json.Unmarshal(raw, &d); err != nil || len(d.Cases) == 0 {
		t.Fatalf("cases.json: %v, %d cases", err, len(d.Cases))
	}
	for _, c := range d.Cases {
		t.Run(c.Name, func(t *testing.T) {
			rate := ghrate.File{Store: store.Files{}, Path: filepath.Join(t.TempDir(), "gh-rate")}
			if c.Rate != nil {
				if err := os.WriteFile(rate.Path, []byte(*c.Rate), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			o, stdout, stderr, exit, kept := replyTestRun(t, d, c, rate)
			runs := 1
			if o.Again {
				runs = 2
			}
			if stdout != c.Want.Stdout || stderr != c.Want.Stderr || exit != c.Want.Exit {
				t.Errorf("stdout %q, stderr %q, exit %d; bash gave %q, %q, %d", stdout, stderr, exit, c.Want.Stdout, c.Want.Stderr, c.Want.Exit)
			}
			if o.Free != c.Want.Free || runs != c.Want.Runs {
				t.Errorf("budget 304 %v, gh runs %d; bash gave %v, %d", o.Free, runs, c.Want.Free, c.Want.Runs)
			}
			if !reflect.DeepEqual(kept, c.Want.Kept) {
				t.Errorf("kept file %+v; bash left %+v", kept, c.Want.Kept)
			}
			got, err := os.ReadFile(rate.Path)
			switch {
			case c.Want.Rate == nil && !os.IsNotExist(err):
				t.Errorf("rate file holds %q, %v; bash left none", got, err)
			case c.Want.Rate != nil && string(got) != *c.Want.Rate:
				t.Errorf("rate file holds %q, %v; bash left %q", got, err, *c.Want.Rate)
			}
		})
	}
}

// Reply reads each header the shim keeps, in any case, the last of each winning, and reads nothing
// past a status line that is not one. If someone matches a header's case exactly, lets a later Link
// clear Next, or keeps the CR on a value, a row goes red.
func TestReplyHeaders(t *testing.T) {
	r := Reply([]byte("HTTP/1.1 200 OK\r\nETAG: \"a\"\r\neTag: \"b\"\r\nLINK: <u>; rel=\"next\"\r\nLink: <u>; rel=\"last\"\r\n" +
		"X-RATELIMIT-REMAINING: 1\r\nx-ratelimit-limit:2\r\nX-RateLimit-Reset: 3\r\nX-RateLimit-Resource: core\r\n\r\nbody"))
	want := ReplyRead{
		Out: r.Out, Code: "200", ETag: `"b"`, Next: true,
		Rate: ghrate.RESTHeaders{Remaining: "1", Limit: "2", Reset: "3", Resource: "core"},
		Body: []byte("body"),
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("Reply = %+v, want %+v", r, want)
	}
	for _, out := range []string{"", "HTTP/2.0 200 OK", "HTTP/2.0 20 OK\r\n\r\nbody", "  HTTP/2.0 200 OK\r\n\r\nbody"} {
		if got := Reply([]byte(out)); !reflect.DeepEqual(got, ReplyRead{Out: []byte(out)}) {
			t.Errorf("Reply(%q) = %+v; it has no status line", out, got)
		}
	}
}
