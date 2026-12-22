package merge

// merge.sh's net_error and net_read: a read made again when it fails on the network, every try under
// one deadline set at the first. merge's head check (headgreen.go) and the dropped-lines reads run them
// in process, and the binary's _net-read entry (cmd/swarm/net_read.go) runs NetRead for bash's net_read:
// merge's red base read (red_base, through bin/swarm.sh's _red-base arm). A rate limit is no failure on the network here; queued waits for
// its reset itself (queued_rate.go).

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NetErrors are the words of a failure on the network: a timeout, a connection reset or refused, an
// EOF, a TLS handshake, a DNS lookup that failed (gh's own line for one is "check your internet
// connection"), a broken stream.
const NetErrors = `timeout|timed out|connection reset|connection refused|EOF|TLS handshake|no such host|server misbehaving|check your internet connection|network is unreachable|stream error`

// NetTries is how many tries NetRead makes of a read whose every try fails on the network.
const NetTries = 3

// NetFailed is NetRead's exit when every one of those tries failed on the network (NET_FAILED).
const NetFailed = 5

// NetCut is NetRead's exit for a try its deadline cut, or one it did not start as the deadline had
// passed: within's 142, which each caller's "did not list ... within Ns" line reads.
const NetCut = 142

// netWaits are the seconds of the nap before the second and the third try, which Nap scales.
var netWaits = [NetTries - 1]float64{2, 5}

// netWordStart and netWordEnd make a pattern match only as a whole word, as grep -w does: a word is
// letters, digits and the underscore, in any script.
const (
	netWordStart = `(?:^|[^\p{L}\p{N}_])`
	netWordEnd   = `(?:[^\p{L}\p{N}_]|$)`
)

// netWords is NetErrors as net_error's grep -iw matches them.
var netWords = regexp.MustCompile(`(?i)` + netWordStart + `(?:` + NetErrors + `)` + netWordEnd)

// netHTTPStatus is an HTTP status, as net_error's grep -w matches it, in its case.
var netHTTPStatus = regexp.MustCompile(netWordStart + `HTTP [0-9]{3}` + netWordEnd)

// netPathWord is a word holding a / (a URL, a repo path), as net_error's sed takes it out.
var netPathWord = regexp.MustCompile(`[^[:space:]]*/[^[:space:]]*`)

// NetError reports whether line, gh's error line or ci_gate's line naming one, is a failure on the
// network, as merge.sh's net_error has it: with every word holding a / taken out, it names one of
// NetErrors and no HTTP status. A 404, a 422 or a 403 rate limit names its status, so none of them is
// one, and a repo named timeout makes no error a network one.
func NetError(line string) bool {
	t := netPathWord.ReplaceAllString(line, "")
	return !netHTTPStatus.MatchString(t) && netWords.MatchString(t)
}

// NetTry is what one try of a read gave, and what NetRead gives back: its stdout, its stderr and its exit.
type NetTry struct {
	Stdout, Stderr string
	Code           int
}

// NetReadOpts says how NetRead bounds a read and which of its failures it tries again.
type NetReadOpts struct {
	// Seconds bounds the tries: each runs within Seconds of the first, and one under 1 is 1, as
	// within's floor is.
	Seconds int
	// Unbound leaves the tries no bound but ctx's, net_read's - for <seconds>; Seconds is then unread.
	Unbound bool
	// Code is the exit of a try that may have failed on the network.
	Code int
	// AnyCode takes any exit but 0 and NetCut for one, net_read's - for <code>; Code is then unread.
	AnyCode bool
	// Nap naps the seconds it is given, scaled: the wiring's clock.Nap, as bash's nap scales
	// its seconds by the sleep scale. Never Deps.Sleep, which no scale reaches.
	Nap func(seconds float64) error
}

// NetRead makes run, a read, as merge.sh's net_read makes one. Every try runs under one context: ctx,
// ended o.Seconds after the first try unless o.Unbound. A try that returns with that context ended
// was cut, and NetRead gives back its output with NetCut; with the context ended before a try, it
// gives NetCut alone and starts none. A try that exits o.Code (any but 0 and NetCut with o.AnyCode) on
// a network error (NetError over netLine) runs again after o.Nap of the next of netWaits, NetTries
// tries in all. When the last fails on the network too, NetRead gives "the read failed on the network
// after <n> tries: <that line>" on Stdout alone, with NetFailed. Any other try it gives back as it
// ended, its Stdout as net_read prints it (netStdout). The error is Nap's, with no try after it.
func NetRead(ctx context.Context, o NetReadOpts, run func(context.Context) NetTry) (NetTry, error) {
	if !o.Unbound {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(max(o.Seconds, 1))*time.Second)
		defer cancel()
	}
	for try := 1; ; try++ {
		if ctx.Err() != nil {
			return NetTry{Code: NetCut}, nil
		}
		got := run(ctx)
		got.Stdout = netStdout(got.Stdout)
		if ctx.Err() != nil {
			got.Code = NetCut
			return got, nil
		}
		line := netLine(got)
		if !o.netRetries(got.Code) || !NetError(line) {
			return got, nil
		}
		if try >= NetTries {
			return NetTry{Stdout: "the read failed on the network after " + strconv.Itoa(try) + " tries: " + line + "\n", Code: NetFailed}, nil
		}
		if err := o.Nap(netWaits[try-1]); err != nil {
			return NetTry{}, err
		}
	}
}

// netRetries reports whether a try that exited code may have failed on the network: o.Code, or any
// exit but 0 and NetCut with o.AnyCode. A 0 succeeded and a NetCut was cut, so neither ever is.
func (o NetReadOpts) netRetries(code int) bool {
	return code != 0 && code != NetCut && (o.AnyCode || code == o.Code)
}

// netLine is the line net_read reads a failed try by: the last line of its stderr that holds more
// than blanks (awk's NF), else the last line of its stdout.
func netLine(t NetTry) string {
	lines := strings.Split(t.Stderr, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Trim(lines[i], " \t") != "" {
			return lines[i]
		}
	}
	out := strings.TrimSuffix(t.Stdout, "\n")
	return out[strings.LastIndex(out, "\n")+1:]
}

// netStdout is stdout as net_read prints it: none when it is empty or only newlines, else with its
// trailing newlines cut, as $( ) cuts them, and one put back.
func netStdout(stdout string) string {
	s := strings.TrimRight(stdout, "\n")
	if s == "" {
		return ""
	}
	return s + "\n"
}
