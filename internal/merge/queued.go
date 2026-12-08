package merge

// The Python ci_gate's queued mode, `queued <owner/repo> <pr> <head> <base> <since> <seconds> <poll>`
// (the Python ci_gate's lines 366-443, and its arm), over hostCalls' graphql and stop.go's stop, stopPR,
// dequeued and removals. The binary's _ci-gate entry runs it.
//
// Python's Stopped can land anywhere in queued's try, until queued returns. Here the first TERM, HUP or
// INT cancels the context the wait runs under (Deps.StopContext), which cuts a gh call short and ends
// a sleep, and a wait that returns once that context has ended is the stop, exit 7, whatever it
// returns.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func init() { registerMode("queued", queuedMode) }

// turns is TURNS: how many CI deadlines a PR may wait its turn in the queue, or for auto-merge to
// enqueue it.
const turns = 6

// queued's exits but the error, ciError (3), as the Python ci_gate's queued numbers them.
const (
	queuedMerged    = 0 // merged, with its merge commit when GitHub names one
	queuedOut       = 1 // a dequeue, or closed
	queuedTimeout   = 2
	queuedNever     = 4 // never read as queued or waiting for auto-merge
	queuedMoved     = 5 // an open PR at another head
	queuedElsewhere = 6 // merged at another head
	queuedStopped   = 7 // a TERM, HUP or INT
)

// The arguments queued reads after <owner/repo>: <pr>, <head> and <base> as they are, then <since>,
// <seconds> and <poll> as Python's float() reads them.
const (
	queuedWords  = 3
	queuedFloats = 3
)

// indexOut is Python's IndexError text for an argument the command line lacks.
const indexOut = "list index out of range"

// queuedWait is one run of queued: its arguments, and what Python's locals hold between reads.
type queuedWait struct {
	h                   hostCalls
	d                   Deps
	repo, n, head, base string
	since, secs, poll   float64
	turnEnd, end        float64 // end is 0 while no merge group of the PR runs, as Python's None
	running, group, pr  any     // the group whose CI end bounds, the last group seen, the last read
	missed, absent, out int
	nocommit            int
	seen                bool
	last                string // what the last read showed, for a timeout's line
}

// queuedMode is the Python ci_gate's queued arm: queued's code and line. Python reads <pr>, <head> and
// <base>, then each float in turn, so a missing argument or a float() refuses is the error of the
// first one that fails.
func queuedMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < queuedWords {
		return 0, errors.New(indexOut)
	}
	var f [queuedFloats]float64
	for i := range f {
		if len(args) <= queuedWords+i {
			return 0, errors.New(indexOut)
		}
		v, err := pyFloatStr(args[queuedWords+i])
		if err != nil {
			return 0, err
		}
		f[i] = v
	}
	w := &queuedWait{h: hostCalls{d.Host}, d: d, repo: repo, n: args[0], head: args[1], base: args[2],
		since: f[0], secs: f[1], poll: f[2], last: "not read yet"}
	return w.run()
}

// run waits for the PR to merge and prints the line that says how the wait ended. A signal before
// the wait returns stops the PR (exit 7), whatever the wait made of its last read, as a gh call can
// end on its own as the signal comes. It stops it with every step, since the last read may be behind,
// on a context no signal ends: the signal left TERM, HUP and INT ignored, so that stop runs to the
// end. With no read yet there is no id to stop the PR by, so stopPR reads it first.
func (w *queuedWait) run() (int, error) {
	owner, name, err := ownerAndName(w.repo)
	if err != nil {
		return 0, err
	}
	w.turnEnd = w.now() + w.secs*turns
	num, err := pyInt(w.n) // Python's int(n) runs at each read, so one it refuses fails before any gh call
	if err != nil {
		return 0, err
	}
	ctx, release := w.d.StopContext(context.Background())
	// Released once the line is printed, so a signal after the wait's end is ignored rather than the
	// end of the run before it says how the wait ended.
	defer release()
	code, msg, err := w.wait(ctx, owner, name, num)
	if stopped := stoppedBy(ctx); stopped != nil {
		var line string
		if pyTruthy(w.pr) {
			line, err = w.h.stop(context.Background(), w.pr, true)
		} else {
			line, err = w.h.stopPR(context.Background(), w.repo, w.n)
		}
		code, msg = queuedStopped, "stopped by "+stopped.Error()+"\n"+line
	}
	if err != nil {
		return 0, err
	}
	// The code says how the wait ended; a stdout that cannot take the line cannot be told so either.
	_, _ = fmt.Fprintln(w.d.Stdout, msg)
	return code, nil
}

// wait is queued's loop: one read of the PR every poll seconds until one decides, a timeout, or
// readTries failed reads in a row. On 2, 3, 4 and 5 the line is the cause, a newline, and what
// stop did.
func (w *queuedWait) wait(ctx context.Context, owner, name, num string) (int, string, error) {
	for {
		pr, err := w.read(ctx, owner, name, num)
		var unread *Err
		switch {
		case errors.As(err, &unread):
			w.missed++
			if w.missed == readTries {
				line, err := w.h.stop(ctx, w.pr, true)
				// One line: the error names the query, which spans lines, and merge cuts at the first.
				return ciError, fmt.Sprintf("error %s (%d reads in a row failed)\n%s", pyWords(unread.Error()), w.missed, line), err
			}
			w.last = "a read failed: " + unread.Error()
		case err != nil:
			return 0, "", err
		default:
			if code, msg, done, err := w.onRead(ctx, pr); done || err != nil {
				return code, msg, err
			}
		}
		deadline := w.turnEnd
		if w.end != 0 {
			deadline = w.end
		}
		if w.now() >= deadline {
			line, err := w.h.stop(ctx, w.pr, false)
			return queuedTimeout, fmt.Sprintf("timeout (%s)\n%s", w.last, line), err
		}
		if err := w.nap(ctx); err != nil {
			return 0, "", err
		}
	}
}

// read is one read of the PR as queued's try has it: queueQuery's pullRequest, which must hold a
// state. queued takes Python's KeyError and TypeError on that read as a missed read, as it takes an
// Err, so each is an Err here, with Python's text.
func (w *queuedWait) read(ctx context.Context, owner, name, num string) (*Object, error) {
	repo, err := w.h.graphql(ctx, queueQuery, strVar("o", owner), strVar("r", name), gqlVar{name: "n", value: num, typed: true})
	if err != nil {
		return nil, err
	}
	raw, ok := repo["pullRequest"]
	if !ok {
		return nil, errf("'pullRequest'")
	}
	switch pr := gqlValue(raw).(type) {
	case *Object:
		if _, ok := pr.Get("state"); !ok {
			return nil, errf("'state'")
		}
		return pr, nil
	case string:
		return nil, errf("string indices must be integers, not 'str'")
	case []any:
		return nil, errf("list indices must be integers or slices, not str")
	default:
		return nil, errf("'%s' object is not subscriptable", pyTypeName(pr))
	}
}

// onRead is what queued makes of a read: the code and line when it decides, and done. A value
// Python's .get or slicing fails on is an error that is not an Err, as Python's AttributeError and
// TypeError escape queued.
func (w *queuedWait) onRead(ctx context.Context, pr *Object) (int, string, bool, error) {
	w.missed, w.pr = 0, pr
	entry := pyGet(pr, "mergeQueueEntry")
	commit, err := pyOrGet(entry, "headCommit")
	if err != nil {
		return 0, "", true, err
	}
	g, err := pyOrGet(commit, "oid")
	if err != nil {
		return 0, "", true, err
	}
	if pyTruthy(g) {
		w.group = g
	}
	switch {
	case pyTruthy(g) && !isStr(pyGet(entry.(*Object), "state"), "QUEUED"): // a truthy g came from an object
		if !pyEqual(g, w.running) {
			w.running, w.end = g, w.now()+w.secs
		}
	case pyTruthy(w.running):
		// Its group was taken apart (a PR ahead failed): it waits its turn again, afresh.
		w.running, w.end, w.turnEnd = nil, 0, w.now()+w.secs*turns
	}
	state := pyGet(pr, "state")
	if !isStr(pyGet(pr, "headRefOid"), w.head) {
		return w.moved(ctx, pr, state)
	}
	if isStr(state, "MERGED") {
		oid, err := pyOrGet(pyGet(pr, "mergeCommit"), "oid")
		if err != nil {
			return 0, "", true, err
		}
		w.nocommit++
		if pyTruthy(oid) || w.nocommit == readTries {
			return queuedMerged, "merged " + Str(pyOr(oid, "")), true, nil
		}
		w.last = "merged, with no merge commit yet"
		return 0, "", false, nil
	}
	if !isStr(state, "OPEN") {
		s, ok := state.(string)
		if !ok {
			return 0, "", true, fmt.Errorf("'%s' object has no attribute 'lower'", pyTypeName(state))
		}
		// Go's ToLower and Python's str.lower part only past ASCII (İ, a final Σ); GitHub's states are
		// ASCII words.
		return queuedOut, strings.ToLower(s) + " while queued", true, nil
	}
	return w.onOpen(ctx, pr)
}

// moved is queued's line for a PR whose head is not the one checked: merged there (6), or open there
// (5), stopped first.
func (w *queuedWait) moved(ctx context.Context, pr *Object, state any) (int, string, bool, error) {
	now, err := first7(pyOr(pyGet(pr, "headRefOid"), "unknown"))
	if err != nil {
		return 0, "", true, err
	}
	head, _ := first7(w.head) // a string always slices
	if isStr(state, "MERGED") {
		oid, err := pyOrGet(pyGet(pr, "mergeCommit"), "oid")
		if err != nil {
			return 0, "", true, err
		}
		short, err := first7(pyOr(oid, "none"))
		return queuedElsewhere, fmt.Sprintf("merged at head %s, not %s, the head that was checked (merge commit %s)", now, head, short), true, err
	}
	line, err := w.h.stop(ctx, pr, false)
	return queuedMoved, fmt.Sprintf("the head is %s, not %s, the head that was checked\n%s", now, head, line), true, err
}

// onOpen is what queued makes of an open PR at the head checked: a removal since the enqueue that
// left it out of the queue is a dequeue (1), stopped first when auto-merge could enqueue it again
// unwatched; in the queue or waiting for auto-merge it waits; out of the queue after it was seen in,
// readTries reads in a row, is a dequeue too; never seen in, readTries reads, is exit 4.
func (w *queuedWait) onOpen(ctx context.Context, pr *Object) (int, string, bool, error) {
	gone, err := removals(pr, w.since)
	if err != nil {
		return 0, "", true, err
	}
	inQueue, auto := pyTruthy(pyGet(pr, "isInMergeQueue")), pyTruthy(pyGet(pr, "autoMergeRequest"))
	switch {
	case len(gone) > 0 && !inQueue:
		why, err := w.h.dequeued(ctx, w.dequeue(pr))
		if err == nil && auto {
			var line string
			line, err = w.h.stop(ctx, pr, false)
			why += "; " + line
		}
		return queuedOut, why, true, err
	case inQueue || auto:
		w.seen, w.out = true, 0
		switch {
		case inQueue && !pyTruthy(w.running):
			w.last = "waiting its turn in the merge queue"
		case inQueue:
			w.last = "in the merge queue"
		default:
			w.last = "auto-merge waits for the head's checks"
		}
	case w.seen:
		// Out of the queue, not merged yet, and no removal: GitHub may not have said merged.
		w.out++
		if w.out == readTries {
			why, err := w.h.dequeued(ctx, w.dequeue(pr))
			return queuedOut, why, true, err
		}
		w.last = "out of the merge queue, not merged yet"
	default:
		w.absent++
		if w.absent == readTries {
			line, err := w.h.stop(ctx, pr, true)
			return queuedNever, "never read as queued or waiting for auto-merge\n" + line, true, err
		}
		w.last = "not yet read as queued"
	}
	return 0, "", false, nil
}

// dequeue is what dequeued reads of this run, with pr its last read.
func (w *queuedWait) dequeue(pr *Object) dequeueCall {
	return dequeueCall{repo: w.repo, base: w.base, n: w.n, head: w.head, group: w.group, pr: pr, since: w.since}
}

// now is Python's time.time(): the clock's seconds since the epoch, with their fraction.
func (w *queuedWait) now() float64 {
	return float64(w.d.Now().UnixNano()) / float64(time.Second)
}

// nap is Python's time.sleep(poll), which a signal ends early: Deps.Sleep runs in the background,
// and nap returns at whichever ends first, the sleep or the stop context. A poll time.sleep refuses is
// its error.
func (w *queuedWait) nap(ctx context.Context) error {
	d, err := sleepLength(w.poll)
	if err != nil {
		return err
	}
	slept := make(chan struct{})
	go func() {
		w.d.Sleep(d)
		close(slept)
	}()
	select {
	case <-slept:
	case <-ctx.Done():
	}
	if s := stoppedBy(ctx); s != nil {
		return s
	}
	return nil
}

// maxSleepNs is 2^63, the first count of nanoseconds Python's PyTime_t cannot hold.
const maxSleepNs = float64(1 << 63)

// sleepLength is s seconds as time.sleep takes them: rounded away from zero to whole nanoseconds,
// with Python's ValueError for a NaN or a negative length and its OverflowError for one PyTime_t
// cannot hold, checked in that order.
func sleepLength(s float64) (time.Duration, error) {
	if math.IsNaN(s) {
		//lint:ignore ST1005 Python's ValueError text, word for word, starts with a capital
		return 0, errors.New("Invalid value NaN (not a number)")
	}
	ns := s * float64(time.Second)
	if ns >= 0 {
		ns = math.Ceil(ns)
	} else {
		ns = math.Floor(ns)
	}
	switch {
	case !(-maxSleepNs <= ns && ns < maxSleepNs):
		return 0, errors.New("timestamp out of range for C PyTime_t")
	case ns < 0:
		return 0, errors.New("sleep length must be non-negative")
	}
	return time.Duration(ns), nil
}

// floatSyntax is what Python's float() reads once its text is ASCII, trimmed and without its
// underscores: a sign, then digits with a point or an exponent or both, or inf, infinity or nan, in
// any case.
var floatSyntax = regexp.MustCompile(`(?i)^[+-]?(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|inf|infinity|nan)$`)

// pyFloatStr is Python's float(s) on a string. Python reads s's characters below U+007F as they are, any
// other whitespace as a space and any other decimal digit as its ASCII digit, and refuses any other
// character. It then trims ASCII whitespace from each end, takes an underscore only between two
// digits, and reads the rest as floatSyntax has it. A value past the largest float is an infinity, as
// Python has it. Any other s gets Python's ValueError, word for word. It is not mainpoll.go's pyFloat,
// which takes a number GitHub gave and refuses every string.
func pyFloatStr(s string) (float64, error) {
	refused := fmt.Errorf("could not convert string to float: %s", Repr(s))
	var ascii strings.Builder
	for i := 0; i < len(s); {
		r, n := pyRune(s[i:])
		i += n
		d, digit := ndValue(r)
		switch {
		case r < 0x7f:
			ascii.WriteByte(byte(r))
		case pySpace(r):
			ascii.WriteByte(' ')
		case digit:
			ascii.WriteByte(byte('0' + d))
		default:
			return 0, refused
		}
	}
	t := strings.Trim(ascii.String(), asciiSpace)
	for i := 0; i < len(t); i++ {
		if t[i] == '_' && (i == 0 || i+1 == len(t) || !isDigit(t[i-1]) || !isDigit(t[i+1])) {
			return 0, refused
		}
	}
	t = strings.ReplaceAll(t, "_", "")
	if !floatSyntax.MatchString(t) {
		return 0, refused
	}
	if strings.EqualFold(strings.TrimLeft(t, "+-"), "nan") { // Go's ParseFloat takes no sign on a NaN
		return math.NaN(), nil
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, refused
	}
	return f, nil
}

// pyWords is Python's " ".join(s.split()): s's words, split at runs of what str.isspace calls space,
// one space between each.
func pyWords(s string) string {
	return strings.Join(strings.FieldsFunc(s, pySpace), " ")
}

// pyEqual is Python's a == b on the values gqlValue gives: by pyKey for those it has, item by item
// for lists and key by key for objects. graphql's reads hold no NaN, which encoding/json refuses.
func pyEqual(a, b any) bool {
	ka, errA := pyKey(a)
	kb, errB := pyKey(b)
	if errA == nil || errB == nil {
		return errA == nil && errB == nil && ka == kb
	}
	switch a := a.(type) {
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, pyEqual)
	case *Object:
		b, ok := b.(*Object)
		if !ok || len(a.keys) != len(b.keys) {
			return false
		}
		for _, k := range a.keys {
			av, _ := a.Get(k)
			bv, in := b.Get(k)
			if !in || !pyEqual(av, bv) {
				return false
			}
		}
		return true
	}
	return false
}

// pyTypeName is the name Python's errors give the type of v, a value gqlValue gives.
func pyTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case Int:
		return "int"
	case float64:
		return "float"
	case string:
		return "str"
	case []any:
		return "list"
	case *Object:
		return "dict"
	}
	return fmt.Sprintf("%T", v)
}
