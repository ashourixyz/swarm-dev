package merge

// The Python ci_gate's stop mode, and the parts of queued it shares: QUEUE_QUERY, when, group_commit, removals,
// dequeued, stop, Stopped and stop_pr (the Python ci_gate's lines 277-364), over hostCalls' gh and graphql.
// The binary's _ci-gate entry runs them.
//
// graphql reads its answer with encoding/json, so a PR's read reaches this file as encoding/json's
// values; gqlValue turns it into the values the rest of the package holds (pyvalues.go) first. A read
// that Python's .get, iteration or + fails on is an error that is not an Err, as Python's
// AttributeError and TypeError are not ones, with the Go's own text.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func init() { registerMode("stop", stopMode) }

// queueQuery is the read of PR $n that stop_pr makes once and queued makes on each poll: QUEUE_QUERY,
// with mergeStateStatus, which tells queued a PR the merge queue will never take as it conflicts, and
// reviewDecision, which tells it one that waits on a review the repo requires.
const queueQuery = `query($o: String!, $r: String!, $n: Int!) { repository(owner: $o, name: $r) { pullRequest(number: $n) {
  id state headRefOid isInMergeQueue autoMergeRequest { enabledAt } mergeCommit { oid } mergeStateStatus reviewDecision mergeQueueEntry { state headCommit { oid } }
  timelineItems(last: 5, itemTypes: [REMOVED_FROM_MERGE_QUEUE_EVENT]) { nodes { ... on RemovedFromMergeQueueEvent { reason createdAt } } } } } }`

// byHand ends stop's line when it cannot say that no head will merge unwatched.
const byHand = "take it out of the merge queue and turn auto-merge off by hand"

// shortSHA is how many characters of a commit dequeued names, as the Python ci_gate's [:7].
const shortSHA = 7

// pyReprCut is how many characters of the text int() refuses its ValueError shows, as CPython's
// %.200R cuts it.
const pyReprCut = 200

// queueStop is one of the Python ci_gate's STOPS: the key of the PR's read that shows the step is needed,
// what stop's line says once it is done, and the GraphQL mutation that does it.
type queueStop struct{ key, done, mutation string }

// queueStops are STOPS, in their order: auto-merge off first, so it cannot enqueue the PR again,
// then out of the queue.
var queueStops = []queueStop{
	{"autoMergeRequest", "auto-merge is off", "disablePullRequestAutoMerge(input: {pullRequestId: $id})"},
	{"isInMergeQueue", "it is out of the merge queue", "dequeuePullRequest(input: {id: $id})"},
}

// stopMode is the Python ci_gate's stop arm, `stop <owner/repo> <pr>`: stopPR on the PR, its line printed,
// exit 0. Python reads <pr> before stop_pr ignores the signals, so a missing one fails with its
// IndexError's text while they are still caught. The stop runs on context.WithoutCancel of
// Deps.Context, so the caller's deadline does not cut it short either, and it runs to the end.
func stopMode(d Deps, repo string, args []string) (int, error) {
	if len(args) == 0 {
		return 0, errors.New("list index out of range")
	}
	var line string
	var err error
	d.IgnoreStops(func() { line, err = hostCalls{d.Host}.stopPR(context.WithoutCancel(cigateContext(d)), repo, args[0]) })
	if err != nil {
		return 0, err
	}
	// The line is the answer; a stdout that cannot take it cannot be told so either.
	_, _ = fmt.Fprintln(d.Stdout, line)
	return 0, nil
}

// stopPR is the Python ci_gate's stop_pr: stop, with every, on PR n of repo as one read of queueQuery shows
// it, for a signal that landed before queued could stop it. Its caller runs it with TERM, HUP and INT
// ignored (Deps.IgnoreStops), so it runs to the end. repo must be <owner>/<name>, and n is read as
// Python's int(n) reads it. A read that fails with an Err, or whose repository has no pullRequest,
// leaves the PR's state unknown, as stop_pr's except arm does; any other failure ends the run.
func (h hostCalls) stopPR(ctx context.Context, repo, n string) (string, error) {
	owner, name, err := ownerAndName(repo)
	if err != nil {
		return "", err
	}
	num, err := pyInt(n)
	if err != nil {
		return "", err
	}
	var pr any
	read, err := h.graphql(ctx, queueQuery, strVar("o", owner), strVar("r", name), gqlVar{name: "n", value: num, typed: true})
	var gone *Err
	switch {
	case err == nil:
		pr = gqlValue(read["pullRequest"])
	case !errors.As(err, &gone):
		return "", err
	}
	return h.stop(ctx, pr, true)
}

// stop is the Python ci_gate's stop: turn the PR's auto-merge off, then take it out of the queue, each as
// pr, the last read (gqlValue's), shows it needed, or both with every, since the last read may be
// behind, so no head merges unwatched. It says what it did, and what is left to do by hand. A
// mutation that fails with an Err is left for a person; any other failure ends the stop.
func (h hostCalls) stop(ctx context.Context, pr any, every bool) (string, error) {
	unknown := "its state is unknown: " + byHand
	if !pyTruthy(pr) {
		return unknown, nil
	}
	o, ok := pr.(*Object)
	if !ok {
		return "", fmt.Errorf("the PR's read %s is not an object", Repr(pr))
	}
	id := pyGet(o, "id")
	if !pyTruthy(id) {
		return unknown, nil
	}
	var done, left []string
	for _, s := range queueStops {
		if !every && !pyTruthy(pyGet(o, s.key)) {
			continue
		}
		text, ok := id.(string)
		if !ok {
			return "", fmt.Errorf("the PR's id %s is not a string", Repr(id))
		}
		_, err := h.gh(ctx, "api", "graphql", "-f", "id="+text, "-f", "query=mutation($id: ID!) { "+s.mutation+" { clientMutationId } }")
		var failed *Err
		switch {
		case err == nil:
			done = append(done, s.done)
		case errors.As(err, &failed):
			field, _, _ := strings.Cut(s.mutation, "(")
			left = append(left, fmt.Sprintf("%s failed (%s)", field, failed))
		default:
			return "", err
		}
	}
	switch {
	case len(left) > 0:
		return strings.Join(append(done, left...), "; ") + ": " + byHand, nil
	case len(done) == 0:
		return "it was neither queued nor waiting for auto-merge", nil
	}
	return strings.Join(done, " and "), nil
}

// dequeueCall is what dequeued reads: PR n of repo, enqueued at head onto base; group, the merge group
// commit queued last saw (nil when none); pr, its last read (gqlValue's); and since, the epoch
// seconds read just before the enqueue.
type dequeueCall struct {
	repo, base, n, head string
	group, pr           any
	since               float64
}

// dequeued is the Python ci_gate's dequeued: why the PR left the queue. That is GitHub's reason for its last
// removal since the enqueue, then the red or unfinished checks on the merge group's commit (group,
// else the one groupCommit finds), else on the head. A read of the checks that fails with an Err is
// named in the line; any other failure is the error.
func (h hostCalls) dequeued(ctx context.Context, c dequeueCall) (string, error) {
	gone, err := removals(c.pr, c.since)
	if err != nil {
		return "", err
	}
	reason := "no reason given"
	if len(gone) > 0 {
		if r := pyGet(gone[len(gone)-1], "reason"); pyTruthy(r) {
			reason = Str(r)
		}
	}
	why := "dequeued (" + reason + ")"
	sha := c.group
	if !pyTruthy(sha) {
		if sha, err = h.groupCommit(ctx, c); err != nil {
			return "", err
		}
	}
	where, at := "the head", any(c.head)
	if pyTruthy(sha) {
		where, at = "the merge group's commit", sha
	}
	v, _, err := h.checks(ctx, checkCall{repo: c.repo, sha: Str(at), noRunNeeded: true})
	var unread *Err
	switch {
	case errors.As(err, &unread):
		short, err := first7(at)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s: cannot read the checks on %s %s: %s", why, where, short, unread), nil
	case err != nil:
		return "", err
	}
	if lines := append(v.red, v.wait...); len(lines) > 0 {
		return why + ": " + strings.Join(lines, "; "), nil
	}
	// Python slices the commit only here, once the checks are read: a commit no slice takes is an
	// error only when the line names it.
	short, err := first7(at)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: no red check on %s %s", why, where, short), nil
}

// groupCommit is the Python ci_gate's group_commit: the head_sha of the first merge_group run GitHub lists
// whose branch is this PR's at head (gh-readonly-queue/<base>/pr-<n>-<head>-...) and that started at
// or after since, for a PR that entered and left the queue between two reads. It is nil when there is
// none, or when the read fails with an Err, is not UTF-8 or JSON, or is not an object, as Python's try
// catches those. Its runs are read outside that try, so a list of them that is not one, or a run that
// is not an object, is an error.
func (h hostCalls) groupCommit(ctx context.Context, c dequeueCall) (any, error) {
	out, err := h.gh(ctx, "api", "repos/"+c.repo+"/actions/runs?event=merge_group&per_page=100")
	var failed *Err
	var bad *notText
	switch {
	case errors.As(err, &failed), errors.As(err, &bad):
		return nil, nil
	case err != nil:
		return nil, err
	}
	doc, err := Loads(out)
	switch {
	case errors.Is(err, ErrTooDeep): // Python's RecursionError, which the try does not catch
		return nil, err
	case err != nil:
		return nil, nil
	}
	top, ok := doc.(*Object)
	if !ok {
		return nil, nil
	}
	runs, err := pyIter(pyGet(top, "workflow_runs"))
	if err != nil {
		return nil, err
	}
	pre := "gh-readonly-queue/" + c.base + "/pr-" + c.n + "-" + c.head
	for _, r := range runs {
		run, ok := r.(*Object)
		if !ok {
			return nil, fmt.Errorf("a merge_group run %s is not an object", Repr(r))
		}
		branch, ok := pyOrStr(pyGet(run, "head_branch"))
		if !ok {
			return nil, fmt.Errorf("a merge_group run's head_branch %s is not a string", Repr(pyGet(run, "head_branch")))
		}
		if strings.HasPrefix(branch, pre) && float64(when(pyGet(run, "created_at"))) >= c.since {
			return pyGet(run, "head_sha"), nil
		}
	}
	return nil, nil
}

// removals is the Python ci_gate's removals: the PR's removals from the queue that GitHub dated at or after
// since, which is read just before this enqueue, so never an earlier run's, such as the dequeue its
// stop made. They come as read, oldest first. pr is a read gqlValue gave.
func removals(pr any, since float64) ([]*Object, error) {
	o, ok := pr.(*Object)
	if !ok {
		return nil, fmt.Errorf("the PR's read %s is not an object", Repr(pr))
	}
	nodes, err := pyOrGet(pyGet(o, "timelineItems"), "nodes")
	if err != nil {
		return nil, err
	}
	items, err := pyIter(nodes)
	if err != nil {
		return nil, err
	}
	var gone []*Object
	for _, e := range items {
		if !pyTruthy(e) {
			continue
		}
		node, ok := e.(*Object)
		if !ok {
			return nil, fmt.Errorf("a removal %s is not an object", Repr(e))
		}
		if float64(when(pyGet(node, "createdAt"))) >= since {
			gone = append(gone, node)
		}
	}
	return gone, nil
}

// pyOrGet is Python's (v or {}).get(key): nil for a falsy v, and an error for a truthy v that is not
// an object.
func pyOrGet(v any, key string) (any, error) {
	if !pyTruthy(v) {
		return nil, nil
	}
	o, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("%s is not an object, so it has no %s", Repr(v), key)
	}
	return pyGet(o, key), nil
}

// pyOrStr is Python's (v or "") where a string method follows: "" for a falsy v, v for a string, and
// false for any other value, which has no string method.
func pyOrStr(v any) (string, bool) {
	if !pyTruthy(v) {
		return "", true
	}
	s, ok := v.(string)
	return s, ok
}

// pyIter is what Python's for loop over (v or []) visits: nothing for a falsy v, a list's items, an
// object's keys and a string's characters, each as a string. Any other value is not iterable, an error.
func pyIter(v any) ([]any, error) {
	switch v := v.(type) {
	case []any:
		return v, nil
	case *Object:
		keys := make([]any, len(v.keys))
		for i, k := range v.keys {
			keys[i] = k
		}
		return keys, nil
	case string:
		var chars []any
		for i := 0; i < len(v); {
			_, n := pyRune(v[i:])
			chars, i = append(chars, v[i:i+n]), i+n
		}
		return chars, nil
	}
	if !pyTruthy(v) {
		return nil, nil
	}
	return nil, fmt.Errorf("%s is not iterable", Repr(v))
}

// first7 is Python's v[:7] as %s prints it: a string's first seven characters, or a list's first
// seven items. Any other value cannot be sliced, an error.
func first7(v any) (string, error) {
	switch v := v.(type) {
	case string:
		end := 0
		for k := 0; k < shortSHA && end < len(v); k++ {
			_, n := pyRune(v[end:])
			end += n
		}
		return v[:end], nil
	case []any:
		return Str(v[:min(shortSHA, len(v))]), nil
	}
	return "", fmt.Errorf("the commit %s cannot be cut to its first %d characters", Repr(v), shortSHA)
}

// ghTime is the regular expression Python 3.14's time.strptime builds for "%Y-%m-%dT%H:%M:%SZ",
// anchored at both ends as strptime requires. Its \d is any Unicode decimal digit, and it ignores case,
// so a t or a z passes. Python 3.12 and older take no space before a one-digit hour.
var ghTime = regexp.MustCompile(`(?i)^(\p{Nd}{4})-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12]\p{Nd}|0[1-9]|[1-9]| [1-9])` +
	`T(2[0-3]|[01]\p{Nd}|\p{Nd}| \p{Nd}):([0-5]\p{Nd}|\p{Nd}):(6[01]|[0-5]\p{Nd}|\p{Nd})Z$`)

// when is the Python ci_gate's when: a GitHub timestamp as epoch seconds (ghEpoch), or 0 for a value that
// is not a string or that strptime refuses.
func when(v any) int64 {
	at, _ := ghEpoch(v)
	return at
}

// ghEpoch is a GitHub timestamp as epoch seconds, through time.strptime and calendar.timegm, and
// false for a value that is not a string or that strptime refuses. strptime refuses year 0 and a day
// past its month's end, and takes seconds 60 and 61, which timegm counts on into the next minute.
func ghEpoch(v any) (int64, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	m := ghTime.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	var year, month, day, hour, minute, second int
	for i, field := range []*int{&year, &month, &day, &hour, &minute, &second} {
		for _, r := range strings.TrimLeft(m[i+1], " ") {
			d, _ := ndValue(r)
			*field = *field*10 + d
		}
	}
	if year == 0 || day > time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return 0, false
	}
	return time.Date(year, time.Month(month), day, hour, minute, 0, 0, time.UTC).Unix() + int64(second), true
}

// ndValue is r's value as a decimal digit, and whether it is one: Unicode's category Nd, which
// Python's int() and its regular expressions' \d read. Unicode assigns those in runs of ten from a
// zero, so a digit's value is its distance from the start of its run.
func ndValue(r rune) (int, bool) {
	if !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	start := r
	for unicode.Is(unicode.Nd, start-1) {
		start--
	}
	return int(r-start) % 10, true
}

// asciiSpace is the whitespace Python's int() strips from each end of its text, once it has read each
// whitespace character past ASCII as a space.
const asciiSpace = " \t\n\v\f\r"

// pyInt is Python's int(s) in base 10, as the decimal digits of its value. Python reads s's ASCII
// characters as they are, any other whitespace as a space and any other decimal digit as its ASCII
// digit. It then takes ASCII whitespace around an optional sign and digits, with single underscores
// between digits. Any other s gets Python's ValueError, word for word. Python 3.11 and later also
// refuse more than 4300 digits, which no caller passes; this reads them, as 3.9 does.
func pyInt(s string) (string, error) {
	refused := fmt.Errorf("invalid literal for int() with base 10: %s", cutRunes(Repr(s), pyReprCut))
	ascii := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, n := pyRune(s[i:])
		i += n
		d, digit := ndValue(r)
		switch {
		case r < unicode.MaxASCII:
			ascii = append(ascii, byte(r))
		case pySpace(r):
			ascii = append(ascii, ' ')
		case digit:
			ascii = append(ascii, byte('0'+d))
		default:
			return "", refused
		}
	}
	t := strings.Trim(string(ascii), asciiSpace)
	sign := ""
	if t != "" && (t[0] == '+' || t[0] == '-') {
		sign, t = strings.TrimPrefix(t[:1], "+"), t[1:]
	}
	var digits strings.Builder
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case isDigit(c):
			digits.WriteByte(c)
		case c != '_' || i == 0 || !isDigit(t[i-1]) || i+1 == len(t) || !isDigit(t[i+1]):
			return "", refused
		}
	}
	if digits.Len() == 0 {
		return "", refused
	}
	if v := strings.TrimLeft(digits.String(), "0"); v != "" {
		return sign + v, nil
	}
	return "0", nil
}

// cutRunes is s cut to its first n characters, as Python's %.<n>s precision cuts it.
func cutRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// ownerAndName splits repo at each /, as Python's owner, name = repo.split("/") does, and fails as its
// unpacking does unless there are exactly two parts. The words are Python 3.14's; 3.12's leave out the
// count when there are too many.
func ownerAndName(repo string) (string, string, error) {
	parts := strings.Split(repo, "/")
	switch {
	case len(parts) < 2:
		return "", "", fmt.Errorf("not enough values to unpack (expected 2, got %d)", len(parts))
	case len(parts) > 2:
		return "", "", fmt.Errorf("too many values to unpack (expected 2, got %d)", len(parts))
	}
	return parts[0], parts[1], nil
}

// maxExactWhole is the largest whole number a float64 holds exactly with every whole number below it.
const maxExactWhole = 1 << 53

// gqlValue is v, a value graphql read with encoding/json, as the decoder in pyvalues.go gives it: an
// object as an *Object and a whole number as an Int, the rest as they are. encoding/json keeps neither
// an object's key order nor whether a number was written as an int, so the keys come sorted, and a
// whole number written as a float (5.0), which json.loads keeps a float, comes as an Int. A whole
// number past 2^53, which a float64 cannot hold exactly, stays a float64. GitHub's queue reads hold
// none of these where stop or dequeued print them.
func gqlValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		o := &Object{}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			o.Set(k, gqlValue(v[k]))
		}
		return o
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = gqlValue(x)
		}
		return out
	case float64:
		switch {
		case v == 0:
			return Int("0") // -0.0 too, as Int has it
		case v == math.Trunc(v) && math.Abs(v) < maxExactWhole:
			return Int(strconv.FormatFloat(v, 'f', 0, 64))
		}
	}
	return v
}

// Stopped is the Python ci_gate's Stopped: a TERM, HUP or INT while queued waits. Its text is the signal's
// name, the cause Deps.StopContext gives the context it cancels.
type Stopped struct{ signal string }

func (s *Stopped) Error() string { return s.signal }

// stoppedBy is the Stopped that ended ctx, a context Deps.StopContext made, or nil while ctx has not
// ended.
func stoppedBy(ctx context.Context) *Stopped {
	if ctx.Err() == nil {
		return nil
	}
	return &Stopped{signal: context.Cause(ctx).Error()}
}
