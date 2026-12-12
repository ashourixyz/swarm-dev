package merge

import (
	"slices"
	"testing"
	"time"
)

// methodsArgs is methods' read of o/r.
var methodsArgs = []string{"repo", "view", "o/r", "--json", methodsFields}

// methodsAnswer is a read of o/r that answers with gh's result.
func methodsAnswer(stdout string) recorded {
	return recorded{args: methodsArgs, result: answered(stdout)}
}

// methodsFailed is a read of o/r whose gh exits 1 with stderr.
func methodsFailed(stderr string) recorded {
	return recorded{args: methodsArgs, result: failed(1, stderr)}
}

// methodsReset is gh's line for a connection reset, a failure on the network, with a URL in it.
const methodsReset = `Post "https://api.github.com/graphql": read tcp 10.0.0.1:5000->140.82.121.6:443: read: connection reset by peer`

// methodsAll is an answer that allows every method.
const methodsAll = `{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`

// methodsRun runs `methods o/r` on answers, with SWARM_SLEEP_SCALE unset, so each sleep is its
// seconds as written.
func methodsRun(t *testing.T, answers ...recorded) modeRun {
	t.Helper()
	t.Setenv("SWARM_SLEEP_SCALE", "")
	return runModeOn(t, answers, "methods", "o/r")
}

// If the read were made once again on no network failure, or not again after one, or the answer
// printed a method the repo leaves out, this goes red: a stub that fails once on the network, then
// answers, gives the methods.
func TestMethodsReadsAgainAfterANetworkFailure(t *testing.T) {
	got := methodsRun(t, methodsFailed(methodsReset), methodsAnswer(methodsAll))
	if got.code != 0 || got.stdout != "squash\n" {
		t.Fatalf("got exit %d and %q, want 0 and squash", got.code, got.stdout)
	}
	if len(got.calls) != 2 {
		t.Errorf("got %d reads, want 2", len(got.calls))
	}
	if want := []time.Duration{2 * time.Second}; !slices.Equal(got.sleeps, want) {
		t.Errorf("slept %v, want %v", got.sleeps, want)
	}
}

// If the read gave up before its third try, went on past it, or ended on another line or exit, this
// goes red: three failures on the network print the read's line, as net_read prints it, and exit
// net_read's NET_FAILED.
func TestMethodsFailsAfterThreeNetworkFailures(t *testing.T) {
	got := methodsRun(t, methodsFailed(methodsReset))
	want := "the read failed on the network after 3 tries: " + methodsReset + "\n"
	if got.code != methodsNetFailed || got.stdout != want {
		t.Fatalf("got exit %d and %q, want %d and %q", got.code, got.stdout, methodsNetFailed, want)
	}
	if len(got.calls) != methodsTries {
		t.Errorf("got %d reads, want %d", len(got.calls), methodsTries)
	}
	if want := []time.Duration{2 * time.Second, 5 * time.Second}; !slices.Equal(got.sleeps, want) {
		t.Errorf("slept %v, want %v", got.sleeps, want)
	}
}

// If an error that is not a network failure were read again, or ended as a network failure, this
// goes red: each fails at once, after one read, as ci_gate's error line.
func TestMethodsFailsAtOnceOnAnErrorOffTheNetwork(t *testing.T) {
	for _, line := range []string{
		"HTTP 404: Not Found (https://api.github.com/repos/o/r)",
		"HTTP 502: Bad Gateway: i/o timeout", // a status names an HTTP error, whatever else the line says
		"GraphQL: Could not resolve to a Repository with the name 'o/timeout'.",
		"HTTP 403: API rate limit exceeded",
	} {
		got := methodsRun(t, methodsFailed(line), methodsAnswer(methodsAll))
		want := "error gh " + "repo view o/r --json " + methodsFields + ": " + line + "\n"
		if got.code != ciError || got.stdout != want || len(got.calls) != 1 || len(got.sleeps) != 0 {
			t.Errorf("%s: got exit %d, %q, %d reads and %v slept; want %d, %q, one read and no sleep",
				line, got.code, got.stdout, len(got.calls), got.sleeps, ciError, want)
		}
	}
}

// If the method's order or the empty line for none changed, or an answer it cannot read passed, this
// goes red.
func TestMethodsPicksTheMethodAsMergeDid(t *testing.T) {
	for _, c := range []struct{ answer, want string }{
		{methodsAll, "squash\n"},
		{`{"squashMergeAllowed":false,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`, "merge\n"},
		{`{"squashMergeAllowed":false,"mergeCommitAllowed":false,"rebaseMergeAllowed":true}`, "rebase\n"},
		{`{"squashMergeAllowed":false,"mergeCommitAllowed":false,"rebaseMergeAllowed":false}`, "\n"},
		{`{"squashMergeAllowed":true}`, "squash\n"},
	} {
		if got := methodsRun(t, methodsAnswer(c.answer)); got.code != 0 || got.stdout != c.want {
			t.Errorf("%s: got exit %d and %q, want 0 and %q", c.answer, got.code, got.stdout, c.want)
		}
	}
	for _, answer := range []string{"", "[]", `{"squashMergeAllowed":false}`} {
		if got := methodsRun(t, methodsAnswer(answer)); got.code != ciError || len(got.calls) != 1 {
			t.Errorf("%q: got exit %d after %d reads, want %d after one", answer, got.code, len(got.calls), ciError)
		}
	}
}

// If methodsNetError took a word in a URL or a repo path for a network error, or missed one of
// NET_ERRORS' words, this goes red.
func TestMethodsNetErrorAsNetError(t *testing.T) {
	for line, want := range map[string]bool{
		methodsReset: true,
		`Get "https://api.github.com/repos/o/r": dial tcp: lookup api.github.com: no such host`: true,
		"check your internet connection or https://githubstatus.com":                            true,
		"unexpected EOF":                  true,
		"net/http: TLS handshake timeout": true,
		"HTTP 504: Gateway Timeout":       false,
		"repos/o/timeout not found":       false,
		"Bad credentials":                 false,
		"the timeouts were long":          false,
	} {
		if got := methodsNetError(line); got != want {
			t.Errorf("methodsNetError(%q) = %v, want %v", line, got, want)
		}
	}
}
