package waitpr

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Each want below is what bash's wait_pr printed or read for the same replies, recorded with the
// commands in the PR that added this file (swarm.sh wait-pr under a gh stub, and jq over PR_REST_HEAD).

const (
	headTestH  = "1111111111111111111111111111111111111111"
	headTestH2 = "2222222222222222222222222222222222222222"
)

// headTestHost is a CodeHost that gives one reply and logs each run's args.
type headTestHost struct {
	reply iface.GhResult
	runs  [][]string
}

func (h *headTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.runs = append(h.runs, args)
	return h.reply
}

// headTestArgs is the Args of `wait-pr [--head want] https://github.com/o/r/pull/7` with grace.
func headTestArgs(want string, grace int) Args {
	return Args{URL: argsTestURL, Repo: "o/r", N: "7", Want: want, Limit: ArgsDefaultLimit, Grace: grace,
		Poll: ArgsDefaultPoll, Retry: ArgsDefaultRetry, Cap: ArgsDefaultCap}
}

// headTestRead is a good read of stdout.
func headTestRead(stdout string) HeadRead {
	return HeadRead{Fields: ParseHeadFields(stdout), OK: true}
}

func TestReadHeadView(t *testing.T) {
	h := &headTestHost{reply: iface.GhResult{Stdout: []byte(headTestH + " MERGEABLE main OPEN 3 feature\n")}}
	got := ReadHead(context.Background(), h, headTestArgs("", 300), false)
	// bash's gh.log line for the read, word for word.
	want := []string{"pr", "view", "7", "--repo", "o/r", "--json", "headRefOid,mergeable,baseRefName,state,changedFiles,headRefName",
		"-q", `[.headRefOid, .mergeable, .baseRefName, .state, (.changedFiles | tostring), .headRefName] | join(" ")`}
	if len(h.runs) != 1 || !slices.Equal(h.runs[0], want) {
		t.Errorf("gh runs: got %q, want one of %q", h.runs, want)
	}
	if w := (HeadRead{Fields: HeadFields{headTestH, "MERGEABLE", "main", "OPEN", "3", "feature"}, OK: true}); got != w {
		t.Errorf("read: got %+v, want %+v", got, w)
	}
}

func TestReadHeadREST(t *testing.T) {
	h := &headTestHost{reply: iface.GhResult{Stdout: []byte(headTestH + " UNKNOWN main OPEN 3 story/x\n")}}
	got := ReadHead(context.Background(), h, headTestArgs("", 300), true)
	want := []string{"api", "repos/o/r/pulls/7", "-q",
		`[.head.sha, (if .mergeable == null then "UNKNOWN" elif .mergeable then "MERGEABLE" else "CONFLICTING" end), .base.ref, (if .merged then "MERGED" elif .state == "open" then "OPEN" else "CLOSED" end), (.changed_files | tostring), .head.ref] | join(" ")`}
	if len(h.runs) != 1 || !slices.Equal(h.runs[0], want) {
		t.Errorf("gh runs: got %q, want one of %q", h.runs, want)
	}
	if v := JudgeHead(got, headTestArgs("", 300), HeadPass{Stale: NoStale}); v.Kind != HeadFound || !v.Unknown {
		t.Errorf("REST read of an open PR with mergeable null: got %+v, want found, unknown", v)
	}
	// jq -r PR_REST_HEAD over REST replies (mergeable null, true, false; merged; closed), and what each means.
	for _, c := range []struct {
		line    string
		want    HeadFields
		kind    HeadKind
		unknown bool
	}{
		{headTestH + " UNKNOWN main OPEN 3 story/x", HeadFields{headTestH, "UNKNOWN", "main", "OPEN", "3", "story/x"}, HeadFound, true},
		{headTestH + " MERGEABLE main OPEN 3 story/x", HeadFields{headTestH, "MERGEABLE", "main", "OPEN", "3", "story/x"}, HeadFound, false},
		{headTestH + " CONFLICTING dev OPEN 0 story/x", HeadFields{headTestH, "CONFLICTING", "dev", "OPEN", "0", "story/x"}, HeadEnded, false},
		{headTestH + " UNKNOWN main MERGED 12 story/x", HeadFields{headTestH, "UNKNOWN", "main", "MERGED", "12", "story/x"}, HeadFound, false},
		{headTestH + " UNKNOWN main CLOSED 1 story/x", HeadFields{headTestH, "UNKNOWN", "main", "CLOSED", "1", "story/x"}, HeadFound, false},
	} {
		r := headTestRead(c.line)
		if r.Fields != c.want {
			t.Errorf("%q: fields %+v, want %+v", c.line, r.Fields, c.want)
		}
		if v := JudgeHead(r, headTestArgs("", 300), HeadPass{Stale: NoStale}); v.Kind != c.kind || v.Unknown != c.unknown {
			t.Errorf("%q: got %+v, want kind %d, unknown %v", c.line, v, c.kind, c.unknown)
		}
	}
}

func TestParseHeadFields(t *testing.T) {
	for in, want := range map[string]HeadFields{
		"  a\tb  c d e f g  \nsecond line": {"a", "b", "c", "d", "e", "f g"},
		"a b":                              {Oid: "a", Mergeable: "b"},
		"\na b c d e f":                    {},
		"":                                 {},
	} {
		if got := ParseHeadFields(in); got != want {
			t.Errorf("ParseHeadFields(%q): got %+v, want %+v", in, got, want)
		}
	}
}

func TestJudgeHeadFound(t *testing.T) {
	a := headTestArgs("", 300)
	// A head: bash printed `head <H>` and read its checks.
	if v := JudgeHead(headTestRead(headTestH+" MERGEABLE main OPEN - feature"), a, HeadPass{Stale: NoStale}); v != (HeadVerdict{Kind: HeadFound, Stale: NoStale}) {
		t.Errorf("a head: got %+v", v)
	}
	// A conflict: bash ended `swarm: wait-pr: conflicts with main: merge origin/main in, then push`, exit 2.
	if v := JudgeHead(headTestRead(headTestH+" CONFLICTING main OPEN - feature"), a, HeadPass{Stale: NoStale}); v.Kind != HeadEnded ||
		argsTestLine(errors.New(v.Why)) != "swarm: wait-pr: conflicts with main: merge origin/main in, then push" {
		t.Errorf("a conflict: got %+v", v)
	}
	// UNKNOWN then MERGEABLE: bash read the PR again the next pass (`pending: test (in_progress); mergeable
	// state UNKNOWN`, a second pr view), then went green.
	v := JudgeHead(headTestRead(headTestH+" UNKNOWN main OPEN - feature"), a, HeadPass{Stale: NoStale})
	if v.Kind != HeadFound || !v.Unknown {
		t.Errorf("UNKNOWN: got %+v, want found, read again", v)
	}
	if v := JudgeHead(headTestRead(headTestH+" MERGEABLE main OPEN - feature"), a, HeadPass{Head: headTestH, Stale: NoStale}); v.Kind != HeadFound || v.Unknown {
		t.Errorf("UNKNOWN then MERGEABLE: got %+v, want found, not read again", v)
	}
	// UNKNOWN then CONFLICTING: the second read ended the wait with the conflict.
	if v := JudgeHead(headTestRead(headTestH+" CONFLICTING main OPEN - feature"), a, HeadPass{Head: headTestH, Stale: NoStale}); v.Kind != HeadEnded {
		t.Errorf("UNKNOWN then CONFLICTING: got %+v, want ended", v)
	}
	// Once the wait has its head, a re-read is not held to --head.
	if v := JudgeHead(headTestRead(headTestH2+" MERGEABLE main OPEN - feature"), headTestArgs("1111111", 0), HeadPass{Head: headTestH, Stale: NoStale}); v.Kind != HeadFound {
		t.Errorf("a re-read past --head: got %+v, want found", v)
	}
}

func TestJudgeHeadBehind(t *testing.T) {
	a := headTestArgs(headTestH[:7], 2)
	behind := headTestRead(headTestH2 + " CONFLICTING main OPEN - feature")
	// Behind, then reached: bash printed `pending: head 2222222, not 1111111` once, read the PR twice
	// more and took the head on the third read. A behind head's conflict is not judged.
	p := HeadPass{Stale: NoStale, Now: 10}
	for _, now := range []int{10, 11} {
		p.Now = now
		v := JudgeHead(behind, a, p)
		if v != (HeadVerdict{Kind: HeadBehind, Why: "head 2222222, not 1111111", Stale: 10}) {
			t.Fatalf("behind at %d: got %+v", now, v)
		}
		p.Stale = v.Stale
	}
	if v := JudgeHead(headTestRead(headTestH+" MERGEABLE main OPEN - feature"), a, HeadPass{Stale: 10, Now: 11}); v.Kind != HeadFound {
		t.Errorf("reached: got %+v, want found", v)
	}
	// Behind past the grace, counted from the first read that found it: with SWARM_WAIT_PR_GRACE=2 bash
	// ended `the PR's head is <H2>, not 1111111, 2s after the first read that found it`.
	p.Now = 12
	v := JudgeHead(behind, a, p)
	want := "swarm: wait-pr: the PR's head is " + headTestH2 + ", not 1111111, 2s after the first read that found it"
	if v.Kind != HeadEnded || argsTestLine(errors.New(v.Why)) != want {
		t.Errorf("past the grace: got %+v, want ended %q", v, want)
	}
	// With grace 0 it ends on the first read, 0s after.
	v = JudgeHead(behind, headTestArgs(headTestH, 0), HeadPass{Stale: NoStale, Now: 3})
	want = "swarm: wait-pr: the PR's head is " + headTestH2 + ", not " + headTestH + ", 0s after the first read that found it"
	if v.Kind != HeadEnded || argsTestLine(errors.New(v.Why)) != want {
		t.Errorf("grace 0: got %+v, want ended %q", v, want)
	}
}

func TestJudgeHeadUnread(t *testing.T) {
	a := headTestArgs("", 300)
	pre := "swarm: wait-pr: gh cannot read the head of https://github.com/o/r/pull/7: "
	for _, c := range []struct {
		name   string
		reply  iface.GhResult
		ending string
	}{
		{"last stderr line", iface.GhResult{Exit: 1, Stderr: []byte("a warning\ngh: Could not resolve to a PullRequest with the number of 7. (repository.pullRequest)\n")},
			"gh: Could not resolve to a PullRequest with the number of 7. (repository.pullRequest)"},
		{"no trailing newline", iface.GhResult{Exit: 1, Stderr: []byte("first line\nlast line")}, "last line"},
		{"a blank last line", iface.GhResult{Exit: 1, Stderr: []byte("error\n\n")}, ""},
		{"no sha", iface.GhResult{Stdout: []byte("zzzz MERGEABLE main OPEN - feature\n")}, ""},
		{"no start", iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}, ""},
		{"a signal", iface.GhResult{Exit: -1, Signal: 9, Stdout: []byte(headTestH + " MERGEABLE main OPEN - feature\n")}, ""},
	} {
		r := ReadHead(context.Background(), &headTestHost{reply: c.reply}, a, false)
		v := JudgeHead(r, a, HeadPass{Stale: NoStale})
		if v.Kind != HeadUnread || argsTestLine(errors.New(v.Why)) != pre+c.ending {
			t.Errorf("%s: got %+v, want unread %q", c.name, v, pre+c.ending)
		}
	}
	cut := ReadHead(context.Background(), &headTestHost{reply: iface.GhResult{Exit: -1, CutShort: true}}, a, false)
	if v := JudgeHead(cut, a, HeadPass{Stale: NoStale}); v.Kind != HeadCut {
		t.Errorf("a cut read: got %+v, want cut", v)
	}
}
