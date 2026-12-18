package merge

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// The wants here are bash's: net_error and net_read, sourced from bin/lib/merge.sh, run over the same
// lines and a stub program that answers each try as netStub does, with nap recording its seconds.

// netReset is gh's line for a connection reset, a failure on the network, with a URL in it.
const netReset = `Post "https://api.github.com/graphql": read tcp 10.0.0.1:5000->140.82.121.6:443: read: connection reset by peer`

// netRateLimit is gh's line for a REST read GitHub's rate limit refused.
const netRateLimit = "HTTP 403: API rate limit exceeded for user ID 1. (https://api.github.com/repos/o/r/commits)"

// netStub is a read whose tries give answers in turn, the last again past the end. It counts its
// tries and keeps each one's deadline, the zero time for none.
type netStub struct {
	answers   []NetTry
	tries     int
	deadlines []time.Time
}

func (s *netStub) run(ctx context.Context) NetTry {
	s.tries++
	dl, _ := ctx.Deadline()
	s.deadlines = append(s.deadlines, dl)
	return s.answers[min(s.tries, len(s.answers))-1]
}

// netNaps records the seconds of each nap.
type netNaps []float64

func (n *netNaps) nap(seconds float64) error {
	*n = append(*n, seconds)
	return nil
}

// netCase is one read: what its tries answer and how it is bounded, and what bash's net_read gave.
type netCase struct {
	name    string
	opts    NetReadOpts
	answers []NetTry
	want    NetTry
	tries   int
	naps    []float64
}

// netRun makes c's read under ctx and checks what it gave, its tries and its naps against c's wants.
func netRun(t *testing.T, ctx context.Context, c netCase) {
	t.Helper()
	stub, naps := &netStub{answers: c.answers}, &netNaps{}
	c.opts.Nap = naps.nap
	got, err := NetRead(ctx, c.opts, stub.run)
	if err != nil || got != c.want {
		t.Errorf("%s: got %+v and %v, want %+v and no error", c.name, got, err, c.want)
	}
	if stub.tries != c.tries || !slices.Equal(*naps, c.naps) {
		t.Errorf("%s: got %d tries and naps %v, want %d and %v", c.name, stub.tries, *naps, c.tries, c.naps)
	}
}

// If NetError kept the words holding a /, dropped its HTTP status check, or missed one of NetErrors,
// this goes red: each line's want is bash's net_error over it.
func TestNetErrorAsNetError(t *testing.T) {
	for line, want := range map[string]bool{
		`Get "https://api.github.com/repos/o/r": net/http: request canceled (Client.Timeout exceeded while awaiting headers)`: true,
		"error connecting to api.github.com: dial tcp: i/o timeout":                                                           true,
		`Post "https://api.github.com/graphql": context deadline exceeded: timed out`:                                         true,
		netReset: true,
		"dial tcp 140.82.121.6:443: connect: connection refused":                  true,
		`Post "https://api.github.com/graphql": unexpected EOF`:                   true,
		`Get "https://api.github.com/repos/o/r": net/http: TLS handshake timeout`: true,
		"dial tcp: lookup api.github.com: no such host":                           true,
		"dial tcp: lookup api.github.com on 10.0.0.1:53: server misbehaving":      true,
		"check your internet connection or https://githubstatus.com":              true,
		"dial tcp 140.82.121.6:443: connect: network is unreachable":              true,
		"stream error: stream ID 3; INTERNAL_ERROR; received from peer":           true,
		"Timeout":                            true,
		"error connecting to api.github.com": false,
		"HTTP 404: Not Found (https://api.github.com/repos/o/r/pulls/1/commits)": false,
		"HTTP 422: Validation Failed (https://api.github.com/repos/o/r/merges)":  false,
		netRateLimit: false,
		"GraphQL: API rate limit already exceeded for user ID 1.":                            false,
		"HTTP 502: Bad Gateway: i/o timeout":                                                 false,
		"HTTP 504: Gateway Timeout (https://api.github.com/repos/o/timeout)":                 false,
		"GraphQL: Could not resolve to a Repository with the name 'o/timeout'. (repository)": false,
		"HTTP 404: Not Found (https://api.github.com/repos/o/timeout)":                       false,
		"no commit found for SHA: https://github.com/o/timeout/commit/abc":                   false,
		"the timeouts were long": false,
	} {
		if got := NetError(line); got != want {
			t.Errorf("NetError(%q) = %v, want %v", line, got, want)
		}
	}
}

// If NetRead tried a read again on no network failure, not again after one, past NetTries or with
// other naps, or read a try by another line, this goes red: each case's want is bash's net_read.
func TestNetReadTriesAsNetRead(t *testing.T) {
	anyCode := NetReadOpts{Unbound: true, AnyCode: true}
	answer := NetTry{Stdout: "answer\n"}
	failed := NetTry{Stdout: "partial\n", Stderr: netReset + "\n", Code: 1}
	refused := "dial tcp 140.82.121.6:443: connect: connection refused\n"
	for _, c := range []netCase{
		{name: "one network failure, then an answer", opts: anyCode,
			answers: []NetTry{{Stderr: netReset + "\n", Code: 1}, answer}, want: answer, tries: 2, naps: []float64{2}},
		{name: "three network failures", opts: anyCode, answers: []NetTry{failed},
			want:  NetTry{Stdout: "the read failed on the network after 3 tries: " + netReset + "\n", Code: NetFailed},
			tries: 3, naps: []float64{2, 5}},
		{name: "a 404", opts: anyCode,
			answers: []NetTry{{Stdout: "partial", Stderr: "HTTP 404: Not Found (https://api.github.com/repos/o/r/pulls/1/commits)\n", Code: 1}, answer},
			want:    NetTry{Stdout: "partial\n", Stderr: "HTTP 404: Not Found (https://api.github.com/repos/o/r/pulls/1/commits)\n", Code: 1}, tries: 1},
		{name: "a network error, then a 404, on stderr", opts: anyCode,
			answers: []NetTry{{Stderr: "dial tcp: i/o timeout\ngh: HTTP 404: Not Found\n", Code: 1}, answer},
			want:    NetTry{Stderr: "dial tcp: i/o timeout\ngh: HTTP 404: Not Found\n", Code: 1}, tries: 1},
		{name: "a network error on another exit than the code", opts: NetReadOpts{Unbound: true, Code: 3},
			answers: []NetTry{{Stderr: refused, Code: 1}, answer}, want: NetTry{Stderr: refused, Code: 1}, tries: 1},
		{name: "a network error on the code, on stdout", opts: NetReadOpts{Unbound: true, Code: 3},
			answers: []NetTry{{Stdout: "error unexpected EOF\n", Code: 3}, answer}, want: answer, tries: 2, naps: []float64{2}},
		{name: "blank stderr, a network error on stdout", opts: anyCode,
			answers: []NetTry{{Stdout: "dial tcp: lookup api.github.com: no such host\n", Stderr: " \n\t\n", Code: 1}, answer},
			want:    answer, tries: 2, naps: []float64{2}},
		{name: "a network error exiting 142", opts: anyCode,
			answers: []NetTry{{Stderr: "dial tcp: i/o timeout\n", Code: NetCut}, answer},
			want:    NetTry{Stderr: "dial tcp: i/o timeout\n", Code: NetCut}, tries: 1},
	} {
		netRun(t, t.Context(), c)
	}
}

// If NetRead tried a 403 rate limit again, as a network failure, this goes red: it gives the line back
// at once, after one try and no nap, as bash's net_read does. queued waits for the limit's reset
// itself (queued_rate.go).
func TestNetReadGivesARateLimitAtOnce(t *testing.T) {
	limited := NetTry{Stderr: netRateLimit + "\n", Code: 1}
	netRun(t, t.Context(), netCase{name: "a 403 rate limit", opts: NetReadOpts{Unbound: true, AnyCode: true},
		answers: []NetTry{limited, {Stdout: "answer\n"}}, want: limited, tries: 1})
}

// If NetRead gave a try its deadline cut its own exit, or dropped its output, this goes red: it is
// NetCut with what the try wrote, as within's 142 is in bash's net_read, and no try follows it.
func TestNetReadCutTry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	tries := 0
	got, err := NetRead(ctx, NetReadOpts{Seconds: 60, AnyCode: true, Nap: (&netNaps{}).nap}, func(ctx context.Context) NetTry {
		tries++
		<-ctx.Done()
		return NetTry{Stdout: "partial", Stderr: "cut part\n", Code: -1}
	})
	if want := (NetTry{Stdout: "partial\n", Stderr: "cut part\n", Code: NetCut}); err != nil || got != want || tries != 1 {
		t.Errorf("got %+v and %v after %d tries, want %+v and no error after one", got, err, tries, want)
	}
}

// If NetRead started a try past its deadline, or gave that anything but NetCut alone, this goes red:
// a deadline already past starts no try, and one a nap runs out starts no try after the nap, as
// within's @ form exits 142 at once in bash's net_read.
func TestNetReadPastDeadline(t *testing.T) {
	past, cancel := context.WithDeadline(t.Context(), time.Time{})
	defer cancel()
	netRun(t, past, netCase{name: "a deadline already past", opts: NetReadOpts{Seconds: 60, AnyCode: true},
		answers: []NetTry{{Stdout: "answer\n"}}, want: NetTry{Code: NetCut}})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stub := &netStub{answers: []NetTry{{Stderr: "dial tcp 140.82.121.6:443: connect: connection refused\n", Code: 1}}}
	var naps netNaps
	nap := func(seconds float64) error { cancel(); return naps.nap(seconds) }
	got, err := NetRead(ctx, NetReadOpts{Seconds: 1, AnyCode: true, Nap: nap}, stub.run)
	if err != nil || got != (NetTry{Code: NetCut}) || stub.tries != 1 || !slices.Equal(naps, netNaps{2}) {
		t.Errorf("a nap past the deadline: got %+v and %v after %d tries and naps %v, want exit %d alone after one try and a nap of 2",
			got, err, stub.tries, naps, NetCut)
	}
}

// If NetRead set a deadline per try in place of one from the first, dropped the 1 s floor, or bounded
// an unbound read, this goes red.
func TestNetReadBoundsEveryTryFromTheFirst(t *testing.T) {
	failed := NetTry{Stderr: netReset + "\n", Code: 1}
	for _, c := range []struct {
		opts NetReadOpts
		want time.Duration // the bound from the first try, or 0 for none
	}{
		{NetReadOpts{Seconds: 30, AnyCode: true}, 30 * time.Second},
		{NetReadOpts{Seconds: 0, AnyCode: true}, time.Second},
		{NetReadOpts{Seconds: -5, AnyCode: true}, time.Second},
		{NetReadOpts{Seconds: 30, Unbound: true, AnyCode: true}, 0},
	} {
		stub := &netStub{answers: []NetTry{failed}}
		c.opts.Nap = (&netNaps{}).nap
		before := clock.Real()
		if _, err := NetRead(t.Context(), c.opts, stub.run); err != nil || stub.tries != NetTries {
			t.Fatalf("%+v: got %v after %d tries, want no error after %d", c.opts, err, stub.tries, NetTries)
		}
		first := stub.deadlines[0]
		for i, dl := range stub.deadlines {
			if !dl.Equal(first) {
				t.Errorf("%+v: try %d's deadline is %v, the first's %v; want one for every try", c.opts, i+1, dl, first)
			}
		}
		switch {
		case c.want == 0 && !first.IsZero():
			t.Errorf("%+v: got a deadline %v, want none", c.opts, first)
		case c.want != 0 && (first.Before(before.Add(c.want)) || first.After(clock.Real().Add(c.want))):
			t.Errorf("%+v: got a deadline %v from %v, want %v after the first try", c.opts, first.Sub(before), before, c.want)
		}
	}
}

// If NetRead went on past a nap that failed, or lost its error, this goes red.
func TestNetReadStopsOnANapError(t *testing.T) {
	stub := &netStub{answers: []NetTry{{Stderr: netReset + "\n", Code: 1}, {Stdout: "answer\n"}}}
	bad := errors.New("the sleep scale is not a number")
	_, err := NetRead(t.Context(), NetReadOpts{Unbound: true, AnyCode: true, Nap: func(float64) error { return bad }}, stub.run)
	if !errors.Is(err, bad) || stub.tries != 1 {
		t.Errorf("got %v after %d tries, want %v after one", err, stub.tries, bad)
	}
}
