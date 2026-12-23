package codexreview

import (
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// outputAskRE is codex's own line when its exec mode refuses a request for approval or for the user's
// input, so the run reviewed nothing (bin/swarm.sh's CODEX_ASK_RE). Matched anywhere in a line.
const outputAskRE = `(approval|request_user_input) is not supported in exec mode`

// outputFindingRE is a finding line as codex prints one, `- [P<0-3>] <title> — <file>:<line>`, after
// any blanks (CODEX_FINDING_RE).
const outputFindingRE = `^[[:space:]]*- \[P[0-3]\] `

// outputLimitRE is codex's own usage-limit line, with a curly or a straight apostrophe (CODEX_LIMIT_RE).
const outputLimitRE = `^(ERROR: |■ )?You(’ve|'ve| have) hit your usage limit`

// outputRateLimitRE is codex's own rate-limit line: a provider's limit in the stream, or its retries
// spent on a 429 (CODEX_RATE_LIMIT_RE).
const outputRateLimitRE = `^(ERROR: |■ )?(rate limit exceeded: |exceeded retry limit, last status: 429 Too Many Requests)`

// outputReconnectRE is codex's line as it retries a request or waits for the network (CODEX_RECONNECT_RE).
const outputReconnectRE = `^(ERROR: |■ )?Reconnecting[.][.][.]`

// outputStreamRE is codex's line when a response stream broke off (CODEX_STREAM_RE).
const outputStreamRE = `^(ERROR: |■ )?stream disconnected before completion`

// outputReconnects is how many reconnect lines in a row, with no other output after them, make codex
// unreachable (CODEX_RECONNECTS).
const outputReconnects = 3

// outputLimitLines is how many of the log's last lines Limit reads for a limit line, as `tail -n 5`.
const outputLimitLines = 5

// outputUnreachableLines is how many of the log's last lines Unreachable reads, as `tail -n 50`.
const outputUnreachableLines = 50

// outputAskedBytes is how many bytes of the asked line Asked keeps, as `cut -c 1-200`.
const outputAskedBytes = 200

var (
	outputAsk       = regexp.MustCompile(outputAskRE)
	outputFinding   = regexp.MustCompile(outputFindingRE)
	outputLimit     = regexp.MustCompile(outputLimitRE)
	outputRateLimit = regexp.MustCompile(outputRateLimitRE)
	outputReconnect = regexp.MustCompile(outputReconnectRE)
	outputStream    = regexp.MustCompile(outputStreamRE)
)

// Limit is bin/swarm.sh's codex_limit: "usage" or "rate" when the last 5 lines of codex's output log
// hold codex's own usage-limit or rate-limit line, "unreachable" when Unreachable holds, and "" when
// none does or the log cannot be read.
func Limit(store iface.Store, log string) string {
	lines, ok := outputRead(store, log)
	if !ok {
		return ""
	}
	last := outputTail(lines, outputLimitLines)
	switch {
	case outputAny(outputLimit, last):
		return "usage"
	case outputAny(outputRateLimit, last):
		return "rate"
	case outputUnreachable(lines):
		return "unreachable"
	}
	return ""
}

// Unreachable is codex_unreachable: true when codex's output log ends, blank lines aside, in
// outputReconnects or more reconnect lines in a row, or in a stream line, within its last 50 lines.
// A missing or unreadable log is not unreachable.
func Unreachable(store iface.Store, log string) bool {
	lines, ok := outputRead(store, log)
	return ok && outputUnreachable(lines)
}

// Asked is the first line of codex's output log that says codex asked for approval or input, cut to
// its first 200 bytes; "" when no line says so or the log cannot be read.
func Asked(store iface.Store, log string) string {
	lines, _ := outputRead(store, log)
	for _, l := range lines {
		if outputAsk.MatchString(l) {
			return l[:min(len(l), outputAskedBytes)]
		}
	}
	return ""
}

// Why is codex_why: what stopped codex, as the fallback's line names it. "usage" and "rate" read as
// "usage limit" and "rate limit"; any other kind ("unreachable", "timeout", "") is given as it is.
func Why(kind string) string {
	if kind == "usage" || kind == "rate" {
		return kind + " limit"
	}
	return kind
}

// Findings is codex_findings: how many of file's lines are finding lines, 0 with none, and ok false
// when the file cannot be read (event_fields then writes findings=-: not counted, never clean).
func Findings(store iface.Store, file string) (n int, ok bool) {
	lines, ok := outputRead(store, file)
	for _, l := range lines {
		if outputFinding.MatchString(l) {
			n++
		}
	}
	return n, ok
}

// outputRead reads path's lines as grep and tail see them: split at each newline, a last line with
// none still a line.
func outputRead(store iface.Store, path string) ([]string, bool) {
	b, err := store.ReadFile(path)
	if err != nil {
		return nil, false
	}
	if len(b) == 0 {
		return nil, true
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), true
}

// outputTail is lines' last n, as tail -n.
func outputTail(lines []string, n int) []string {
	return lines[max(0, len(lines)-n):]
}

// outputAny says whether re matches any of lines.
func outputAny(re *regexp.Regexp, lines []string) bool {
	return slices.ContainsFunc(lines, re.MatchString)
}

// outputUnreachable is codex_unreachable's awk over the last 50 lines: each non-blank line (awk's NF,
// so a line of spaces and tabs is blank) adds one to the reconnect run or ends it, and is the last line.
func outputUnreachable(lines []string) bool {
	run, last := 0, ""
	for _, l := range outputTail(lines, outputUnreachableLines) {
		if strings.Trim(l, " \t") == "" {
			continue
		}
		run++
		if !outputReconnect.MatchString(l) {
			run = 0
		}
		last = l
	}
	return run >= outputReconnects || outputStream.MatchString(last)
}
