package merge

// Contents, the Go copy of merge.sh's pr_contents: one file at a ref on GitHub, its bytes exactly as gh
// gave them. pr_hld read through pr_contents, and its port and release_check's (internal/release's
// Check) read through this, as the epic guard's merge reader (internal/epicguard), merge_read's port,
// does.

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ErrContentsAbsent is Contents's error when the file is not there at the ref: gh's contents API
// answered HTTP 404, pr_contents's exit 1. Every other failure is a *ContentsError, so a caller that
// never asks errors.Is(err, ErrContentsAbsent) reads an absent file as a failure, never as an empty
// one.
var ErrContentsAbsent = errors.New("not found (HTTP 404)")

// contentsAccept is the header that has the contents API answer with the file's raw bytes, not JSON.
const contentsAccept = "Accept: application/vnd.github.raw"

// contentsNotFound marks, anywhere in gh's stderr, a read of a file that is not there.
const contentsNotFound = "HTTP 404"

// contentsSlash is a / as urlQuote writes it, which quote's default safe="/" leaves as it is.
const contentsSlash = "%2F"

// ContentsError is a read that failed for any reason but absence: pr_contents's exit 2.
type ContentsError struct {
	// Stderr is the text pr_contents prints on stderr, before its newline, or "" when it prints nothing.
	// When gh exits non-zero, it is gh's stderr with its trailing newlines cut, as bash's $(...) cuts
	// them. When ctx cuts the read short, it is the text of ctx's cause. A caller
	// that bounds the read as pr_contents's <wait> does makes ctx with context.WithTimeoutCause and the
	// cause "gh api took over <wait>s". When gh cannot start, it is why. When the path or the ref is not
	// UTF-8, it is the UnicodeEncodeError text that ends Python's traceback.
	Stderr string
	why    string // how gh ended, which Error gives when Stderr is ""
	cause  error  // ctx's cause, why gh could not start, or the quote's error; nil when gh exited
}

// Error is Stderr, or how gh ended when Stderr is "".
func (e *ContentsError) Error() string { return cmp.Or(e.Stderr, e.why) }

// Unwrap is ctx's cause when ctx cut the read short, and why when gh could not start.
func (e *ContentsError) Unwrap() error { return e.cause }

// Contents is pr_contents <repo> <ref> <path> (bin/lib/merge.sh), which runs it through the binary's
// _reader contents (cmd/swarm/reader_contents.go): path at ref, a branch or a SHA, in repo
// (owner/name). It runs gh api with the raw Accept header and stdin closed, and gives gh's stdout
// byte for byte: CR, NUL and bytes that are not UTF-8 included, as pr_contents's cat printed them.
// The path is quoted as Python's urllib.parse.quote(path) and the ref as quote(ref, safe=""), so a #
// or ? in a name, or a / or + in a ref, is read as itself.
//
// A gh that ends non-zero, or that a signal kills, with HTTP 404 in its stderr gives
// ErrContentsAbsent, as pr_contents reads either's stderr. Any other end is a *ContentsError: such a
// gh without HTTP 404 in its stderr, one that cannot start, and one that ctx cuts short. ctx is the
// caller's bound, as pr_contents's <wait> is. A read it cuts short fails, never reads as absent,
// whatever gh had written. A path or ref that is not UTF-8 fails before
// gh runs, as Python's quote cannot encode it.
func Contents(ctx context.Context, host iface.CodeHost, repo, path, ref string) ([]byte, error) {
	query, err := contentsQuery(path, ref)
	if err != nil {
		return nil, &ContentsError{Stderr: "UnicodeEncodeError: " + err.Error(), cause: err}
	}
	run := host.Run(ctx, "api", "-H", contentsAccept, "repos/"+repo+"/contents/"+query)
	switch {
	case run.NoStart != nil:
		return nil, &ContentsError{Stderr: "gh cannot start: " + run.NoStart.Error(), cause: run.NoStart}
	case run.CutShort:
		cause := cmp.Or(context.Cause(ctx), context.Canceled)
		return nil, &ContentsError{Stderr: cause.Error(), cause: cause}
	case run.Exit == 0:
		return run.Stdout, nil
	}
	text := strings.TrimRight(string(run.Stderr), "\n")
	if strings.Contains(text, contentsNotFound) {
		return nil, ErrContentsAbsent
	}
	why := "gh exited " + strconv.Itoa(run.Exit)
	if run.Signal != 0 {
		why = "gh was killed by signal " + strconv.Itoa(run.Signal)
	}
	return nil, &ContentsError{Stderr: text, why: why + " and wrote nothing on stderr"}
}

// contentsQuery is pr_contents's Python, quote(path) + "?ref=" + quote(ref, safe=""), through
// queue.go's urlQuote, which is quote with safe="". quote's default safe is "/", so each %2F in the
// quoted path goes back to a /: every % urlQuote writes starts a %XX, so a %2F is always a quoted /.
// The path is quoted first, as Python does, so a path and a ref that are both not UTF-8 fail on the
// path's UnicodeEncodeError.
func contentsQuery(path, ref string) (string, error) {
	p, err := urlQuote(path)
	if err != nil {
		return "", err
	}
	r, err := urlQuote(ref)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(p, contentsSlash, "/") + "?ref=" + r, nil
}
