package merge

// The Python ci_gate's queue and pushed modes, `queue <owner/repo> <base> <wait>` and
// `pushed <owner/repo> <base> <commit> <wait>` (the Python ci_gate's lines 252-275, and their arms), over
// hostCalls' gh and graphql. The binary's _ci-gate entry runs them.
//
// Each reads up to readTries times, and sleeps <wait> seconds, as time.sleep takes them, after every
// read but the last that did not decide. The sleep is Deps.Sleep, which no sleep scale reaches.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

func init() {
	registerMode("queue", queueMode)
	registerMode("pushed", pushedMode)
}

// mergeQueueQuery is has_queue's GraphQL read, word for word: GitHub's own answer to whether a branch
// has a merge queue, from a ruleset or classic protection.
const mergeQueueQuery = `query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }`

// The arguments each mode reads after <owner/repo>, as Python indexes them: the words it takes as
// they are, then <wait>, which it reads with float().
const (
	queueWords  = 1 // <base>
	pushedWords = 2 // <base> <commit>
)

// quoteSafe are the bytes urllib.parse.quote never escapes (its _ALWAYS_SAFE); quote's safe="" adds
// none.
const quoteSafe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~"

// queueMode is the Python ci_gate's queue arm: "yes" when <base> has a merge queue, else "no".
func queueMode(d Deps, repo string, args []string) (int, error) {
	words, wait, err := waitArgs(args, queueWords)
	if err != nil {
		return 0, err
	}
	has, err := hasQueue(d, repo, words[0], wait)
	if err != nil {
		return 0, err
	}
	answer := "no"
	if has {
		answer = "yes"
	}
	// The answer is the line; a stdout that cannot take it cannot be told so either.
	_, _ = fmt.Fprintln(d.Stdout, answer)
	return 0, nil
}

// pushedMode is the Python ci_gate's pushed arm: the commit pushed gives, printed as Python's print does.
func pushedMode(d Deps, repo string, args []string) (int, error) {
	words, wait, err := waitArgs(args, pushedWords)
	if err != nil {
		return 0, err
	}
	commit, err := pushed(d, repo, words[0], words[1], wait)
	if err != nil {
		return 0, err
	}
	// The commit is the line; a stdout that cannot take it cannot be told so either.
	_, _ = fmt.Fprintln(d.Stdout, Str(commit))
	return 0, nil
}

// waitArgs reads a mode's arguments as Python's arm does, in order: n words, then <wait> through
// float(). A missing argument is Python's IndexError text, and a <wait> float() refuses its
// ValueError, whichever comes first.
func waitArgs(args []string, n int) ([]string, float64, error) {
	if len(args) <= n {
		return nil, 0, errors.New(indexOut)
	}
	wait, err := pyFloatStr(args[n])
	return args[:n], wait, err
}

// hasQueue is the Python ci_gate's has_queue: whether GitHub's mergeQueue for base is not null. A read that
// fails with an Err, or whose repository has no mergeQueue (Python's KeyError, with its text), is read
// again after wait seconds, readTries reads in all, and the last read's error ends the run. Any other
// error ends it at once, as Python catches only those two.
func hasQueue(d Deps, repo, base string, wait float64) (bool, error) {
	owner, name, err := ownerAndName(repo)
	if err != nil {
		return false, err
	}
	h := hostCalls{d.Host}
	for i := 0; ; i++ {
		read, err := h.graphql(cigateContext(d), mergeQueueQuery, strVar("o", owner), strVar("r", name), strVar("b", base))
		if err == nil {
			queue, ok := read["mergeQueue"]
			if ok {
				return queue != nil, nil
			}
			err = errf("'mergeQueue'")
		}
		var missed *Err
		if !errors.As(err, &missed) || i == readTries-1 {
			return false, err
		}
		if err := napFor(d, wait); err != nil {
			return false, err
		}
	}
}

// pushed is the Python ci_gate's pushed: the base's head once it holds oid, the commit a merge queue's batch
// was pushed at, where the base's push-only workflows run. That is the head when it is oid, or when
// the compare of oid with it is "ahead" or "identical". After readTries reads, wait seconds apart,
// that never show it, it is oid. A read of the branch or the compare that fails with an Err, answers
// what is not UTF-8 or not JSON, or lacks the key read, or is not an object where one is read
// (Python's ValueError, KeyError and TypeError), counts as such a read. Any other error ends the run.
// The head is any value the answer gives, printed and put in the compare's path as Python's %s does.
// A head string that holds a NUL or a lone surrogate, which Python's subprocess refuses with a
// ValueError the try catches, goes to gh as its bytes here: GitHub's commit shas hold neither.
func pushed(d Deps, repo, base, oid string, wait float64) (any, error) {
	b, err := urlQuote(base)
	if err != nil {
		return nil, err
	}
	h := hostCalls{d.Host}
	for i := 0; i < readTries; i++ {
		head, holds, err := h.holds(cigateContext(d), repo, b, oid)
		switch {
		case err != nil:
			return nil, err
		case holds:
			return head, nil
		}
		if i < readTries-1 {
			if err := napFor(d, wait); err != nil {
				return nil, err
			}
		}
	}
	return oid, nil
}

// holds is one of pushed's reads: the head of branch b (quoted), and whether it holds oid. A read
// pushed's try catches is false with no error.
func (h hostCalls) holds(ctx context.Context, repo, b, oid string) (any, bool, error) {
	branch, ok, err := h.restField(ctx, fmt.Sprintf("repos/%s/branches/%s", repo, b), "commit")
	if !ok {
		return nil, false, err
	}
	head, ok := field(branch, "sha")
	switch {
	case !ok:
		return nil, false, nil
	case isStr(head, oid):
		return head, true, nil
	}
	status, ok, err := h.restField(ctx, fmt.Sprintf("repos/%s/compare/%s...%s", repo, oid, Str(head)), "status")
	if !ok {
		return nil, false, err
	}
	return head, isStr(status, "ahead") || isStr(status, "identical"), nil
}

// restField is json.loads(gh("api", path))[key], and true. It is false with no error when pushed's
// try catches the failure: an Err, output that is not UTF-8 or not JSON, or an answer field refuses.
// Any other failure, such as a gh that cannot start or JSON nested past Python's recursion limit, is
// false with its error.
func (h hostCalls) restField(ctx context.Context, path, key string) (any, bool, error) {
	out, err := h.gh(ctx, "api", path)
	var failed *Err
	var bad *notText
	switch {
	case errors.As(err, &failed), errors.As(err, &bad):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	}
	doc, err := Loads(out)
	switch {
	case errors.Is(err, ErrTooDeep): // Python's RecursionError, which the try does not catch
		return nil, false, err
	case err != nil:
		return nil, false, nil
	}
	v, ok := field(doc, key)
	return v, ok, nil
}

// field is Python's v[key] as pushed's try has it: the value, and false when v is not an object or
// has no key, the TypeError and KeyError the try catches.
func field(v any, key string) (any, bool) {
	o, ok := v.(*Object)
	if !ok {
		return nil, false
	}
	return o.Get(key)
}

// napFor is Python's time.sleep(wait) through Deps.Sleep: a wait time.sleep refuses is its error.
func napFor(d Deps, wait float64) error {
	length, err := sleepLength(wait)
	if err != nil {
		return err
	}
	d.Sleep(length)
	return nil
}

// urlQuote is Python's urllib.parse.quote(s, safe=""): s's UTF-8 bytes, each one not in quoteSafe
// written %XX in capitals, so a / is escaped too. Python reads each byte of an argument that is not
// UTF-8 as a lone surrogate, which quote's strict UTF-8 encoding refuses, so such an s is that
// UnicodeEncodeError, word for word.
func urlQuote(s string) (string, error) {
	if err := surrogates(s); err != nil {
		return "", err
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; strings.IndexByte(quoteSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), nil
}

// surrogates is the UnicodeEncodeError Python's strict UTF-8 encoding raises on s, an argument whose
// bytes are not all UTF-8, or nil when they are. Python's argv holds each such byte b as the lone
// surrogate U+DC00+b, one character, and the error names the first run of them by character
// position: one alone by its escape, a longer run by its first and last position.
func surrogates(s string) error {
	pos := 0
	for i := 0; i < len(s); pos++ {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r != utf8.RuneError || n != 1 {
			i += n
			continue
		}
		start, first := pos, s[i]
		for i++; i < len(s); i++ {
			if r, n := utf8.DecodeRuneInString(s[i:]); r != utf8.RuneError || n != 1 {
				break
			}
			pos++
		}
		if pos == start {
			return fmt.Errorf(`'utf-8' codec can't encode character '\udc%02x' in position %d: surrogates not allowed`, first, start)
		}
		return fmt.Errorf("'utf-8' codec can't encode characters in position %d-%d: surrogates not allowed", start, pos)
	}
	return nil
}
