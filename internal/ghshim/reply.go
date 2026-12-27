package ghshim

// gh -i's reply to a conditional read, and what the shim does with it: the bash shim's read of its
// output (v0.48.11's bin/gh-shim/gh:222-238) and the choice after it (:239-251), rule for rule.

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

var (
	// replyHTTPRE is gh -i's status line, its code captured (HTTP_RE).
	replyHTTPRE = regexp.MustCompile(`^HTTP/[0-9.]+ ([0-9][0-9][0-9])`)
	// replyETagRE is an ETag as GitHub sends one, weak or strong (ETAG_RE).
	replyETagRE = regexp.MustCompile(`^(W/)?"[^"[:space:][:cntrl:]]*"$`)
)

// The headers the read keeps, each matched in any ASCII case.
const (
	replyETag      = "etag:"
	replyLink      = "link:"
	replyLinkNext  = `rel="next"`
	replyRate      = "x-ratelimit-"
	replyRemaining = "-remaining"
	replyLimit     = "-limit"
	replyReset     = "-reset"
	replyResource  = "-resource"
)

// The status codes the choice names.
const (
	replyOK          = "200"
	replyNotModified = "304"
)

// ReplyRead is gh -i's output, read as the shim reads it.
type ReplyRead struct {
	Out  []byte // the output whole
	Code string // the status line's code; "" when the first line is none, and then the rest is unread
	ETag string // the ETag header's value, one leading space and a CR cut
	Next bool   // a Link header names rel="next": the answer has more pages
	Rate ghrate.RESTHeaders
	Body []byte // what follows the CR line: what a plain call prints, up to a NUL byte
	NUL  bool   // a NUL byte ended Body short
}

// Reply reads gh -i's output: a status line, header lines up to a line that is only a CR, then the
// body. A header line counts only once a LF ends it, so a cut header block has no body. The last of
// each header wins, but one Link with rel="next" stands.
func Reply(out []byte) ReplyRead {
	r := ReplyRead{Out: out}
	status, rest, ok := bytes.Cut(out, []byte("\n"))
	m := replyHTTPRE.FindSubmatch(status)
	if !ok || m == nil {
		return r
	}
	r.Code = string(m[1])
	for {
		var h []byte
		if h, rest, ok = bytes.Cut(rest, []byte("\n")); !ok {
			rest = nil
			break
		}
		if string(h) == "\r" {
			break
		}
		r.header(string(h))
	}
	r.Body, _, r.NUL = bytes.Cut(rest, []byte{0})
	return r
}

// header keeps one header line's value, if it is one the read keeps.
func (r *ReplyRead) header(h string) {
	name, value, ok := strings.Cut(h, ":")
	if !ok {
		return
	}
	value = strings.TrimSuffix(strings.TrimPrefix(value, " "), "\r")
	switch {
	case replyFold(h, replyETag, true):
		r.ETag = value
	case replyFold(h, replyLink, true):
		r.Next = r.Next || strings.Contains(h, replyLinkNext)
	case replyFold(h, replyRate, true):
		switch {
		case replyFold(name, replyRemaining, false):
			r.Rate.Remaining = value
		case replyFold(name, replyLimit, false):
			r.Rate.Limit = value
		case replyFold(name, replyReset, false):
			r.Rate.Reset = value
		case replyFold(name, replyResource, false):
			r.Rate.Resource = value
		}
	}
}

// replyFold is whether s starts (or, with prefix false, ends) with the lower-case ASCII word w, in
// any case. It compares bytes, so no other script's letter folds into w's.
func replyFold(s, w string, prefix bool) bool {
	if len(s) < len(w) {
		return false
	}
	if prefix {
		return strings.EqualFold(s[:len(w)], w)
	}
	return strings.EqualFold(s[len(s)-len(w):], w)
}

// ReplyCall is the call a reply answered, as Outcome needs it.
type ReplyCall struct {
	Kept   bool   // the call's file held a whole answer, whose ETag the call sent
	Body   []byte // that answer's output
	Paged  bool   // the call has --paginate
	Signal string // the signal caught while gh ran (TERM, INT or HUP), "" for none
	Exit   int    // gh's exit code
}

// ReplyOutcome is what the shim does once gh -i has answered.
type ReplyOutcome struct {
	Stdout []byte // what it prints
	Stderr bool   // whether it prints gh's stderr after it
	Exit   int    // its exit code, unless Again
	Free   bool   // a 304 served from the kept answer: its log line's budget is 304
	Keep   bool   // keep the reply's ETag and Stdout as the call's answer
	Mark   bool   // mark the call's file (an empty ETag and output), so later calls run plainly
	// Again: run gh again plainly, printing nothing of this run; that run's exit code is the shim's.
	Again bool
}

// Outcome is the shim's choice after gh -i answers. With no status line it prints the output whole.
// A 304 with an answer kept and no signal serves the kept output and exits 0. A signal, or a reply
// that is neither many pages (Paged and Next) nor cut by a NUL, prints the body; it is kept only with
// no signal, a 200, gh's exit 0 and an ETag of the right form. Many pages, or a NUL, run gh again
// plainly; many pages mark the file, and a NUL leaves it. A signal never runs gh again.
// The caller writes the REST line (ghrate's KeepREST) first, for any reply with a status line.
func Outcome(r ReplyRead, c ReplyCall) ReplyOutcome {
	switch {
	case r.Code == "":
		return ReplyOutcome{Stdout: r.Out, Stderr: true, Exit: c.Exit}
	case r.Code == replyNotModified && c.Kept && c.Signal == "":
		return ReplyOutcome{Stdout: c.Body, Free: true}
	case c.Signal != "" || (!r.NUL && !(c.Paged && r.Next)):
		keep := c.Signal == "" && r.Code == replyOK && c.Exit == 0 && replyETagRE.MatchString(r.ETag)
		return ReplyOutcome{Stdout: r.Body, Stderr: true, Exit: c.Exit, Keep: keep}
	}
	return ReplyOutcome{Again: true, Mark: !r.NUL}
}
