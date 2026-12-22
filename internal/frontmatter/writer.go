package frontmatter

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrLockHeld is what a Lock's error wraps when the lock is still held once its wait is over: Set then
// gives up with bash's locked text.
var ErrLockHeld = errors.New("frontmatter: the lock is still held")

// errWriterNoLock is Set's error for a Writer with no Lock: it never writes without one.
var errWriterNoLock = errors.New("frontmatter: Set has no Lock")

// Lock takes the lock folder path, waiting up to wait while another holds it and trying at least
// once, and returns the unlock that lets go of it, which can fail. Its error wraps ErrLockHeld when
// the lock is still held once wait has passed. The caller gives it, as bash's state_lock and
// state_unlock (bin/lib/board.sh) are the binary's _board-lock.
type Lock func(path string, wait time.Duration) (unlock func() error, err error)

// Pair is one key and the value Set or Write gives it: an empty value clears the key.
type Pair struct {
	Key   string
	Value string
}

// Writer writes an item's board state as bin/lib/board.sh's state_set, state_write and
// protected_record do, through the Reader's Store, Board and ProjectDir. Lock takes the item's lock,
// waiting up to Wait. With CheckKeys, Set refuses a key not in SET_FM_KEYS first, as set_fm does.
type Writer struct {
	Reader
	Lock      Lock
	Wait      time.Duration
	CheckKeys bool
}

// writerLockSuffix is the item's lock folder beside its state file, <state>.lock.
const writerLockSuffix = ".lock"

// Set is state_set: in one write to the item's state file (statePath), never the item, each pair's
// `<key>: <value>` line and `<key>@base:` with the item's front-matter value now (Write). It refuses
// an item that is not a story or epic on the board, makes the state file's folder and checks it is
// writable, then holds the item's lock from the read to the write, so two writers to one item keep
// each other's keys. It lets go of the lock whether or not the write worked. Each error is bash's die
// text, without die's "swarm: ".
func (w Writer) Set(item string, pairs []Pair) error {
	if w.CheckKeys {
		for _, p := range pairs {
			if !slices.Contains(setFMKeys, p.Key) {
				return fmt.Errorf("set_fm: %s is not in SET_FM_KEYS", p.Key)
			}
		}
	}
	return w.writerLocked(item, "set_fm", func(state string) error { return w.Write(item, state, pairs) })
}

// writerLocked is the frame of Set and Protected: it refuses an item that is not a story or epic on the
// board (an error that starts with name), makes the state file's folder and checks it is writable,
// then runs write with the state file's path under the item's lock, and lets go of the lock whether or
// not write worked. Each error is bash's die text, without die's "swarm: ".
func (w Writer) writerLocked(item, name string, write func(state string) error) error {
	state := w.statePath(item, "")
	if state == "" {
		return fmt.Errorf("%s: %s is not a story or epic in %s", name, item, w.Board)
	}
	// Checked before the lock, as bash does, so a folder that cannot be written is not read as a lock
	// that is held.
	dir, _ := cutLast(state)
	if !w.writerDirOK(dir) {
		return fmt.Errorf("board state: cannot write %s: %s cannot be made or written", state, dir)
	}
	if w.Lock == nil {
		return errWriterNoLock
	}
	lock := state + writerLockSuffix
	unlock, err := w.Lock(lock, w.Wait)
	if errors.Is(err, ErrLockHeld) {
		return fmt.Errorf("board state: %s is locked (%s is still there after %ss); if no swarm.sh is writing it, remove %s and run this again",
			state, lock, strconv.FormatFloat(w.Wait.Seconds(), 'f', -1, 64), lock)
	}
	if err != nil {
		return fmt.Errorf("board state: cannot take %s", lock)
	}
	werr := write(state)
	if err := unlock(); err != nil {
		return fmt.Errorf("board state: cannot remove %s; remove it by hand", lock)
	}
	return werr
}

// writerDirOK is `mkdir -p <dir> && [[ -w <dir> ]]`: it makes dir and reports whether it is a folder
// whose owner may write it. A Stat cannot tell what access(2) tells, so a folder this user may write
// only through its group or other bits reads as not writable; the folders under .swarm/board-state are
// the user's own.
func (w Writer) writerDirOK(dir string) bool {
	if w.Store.MkdirAll(dir) != nil {
		return false
	}
	info, err := w.Store.Stat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0o200 != 0
}

// writerError is Write's error: bash's text, which names only the state file, and the step's own error
// beneath it.
type writerError struct {
	state string
	err   error
}

func (e writerError) Error() string { return "board state: cannot write " + e.state }
func (e writerError) Unwrap() error { return e.err }

// Write is state_write: the pairs over the state file, which it reads (none when it is not a regular
// file) with the item, and writes through Store.WriteAtomic (writerOutput). A state file left empty is then
// removed. It takes no lock: its caller holds the item's, as Set, Protected and bash's protected_record
// do. When a step fails it fails with bash's text, and a failed WriteAtomic leaves the state file's
// bytes as they were and no temp file.
func (w Writer) Write(item, state string, pairs []Pair) error {
	data, err := w.Store.ReadFile(item)
	if err != nil {
		return writerError{state, err}
	}
	var old []byte
	if w.Store.IsFile(state) {
		if old, err = w.Store.ReadFile(state); err != nil {
			return writerError{state, err}
		}
	}
	out := writerOutput(data, old, pairs)
	if err := w.Store.WriteAtomic(state, out); err != nil {
		return writerError{state, err}
	}
	if len(out) > 0 {
		return nil
	}
	if err := w.Store.Remove(state); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return writerError{state, err}
	}
	return nil
}

// writerOutput is state_write's awk, rule for rule: the state file's kept lines, then the pairs' lines. fv
// is the item's front matter (the lines between its first two lines that are exactly ---), each key's
// first line. A state line is `<key>: <value>` or `<key>@base: <value>`, the first of each key
// counting. A kept key is one no pair sets and whose @base, when it has one, is still its fv value;
// it keeps its @base line. A set key whose value is its fv value gets no line; any other gets its line
// and `<key>@base:` with its fv value. A key is the text before a line's first colon, never empty.
func writerOutput(item, state []byte, pairs []Pair) []byte {
	set, order := writerPairs(pairs)
	fv := map[string]string{}
	delimiters := 0
	for _, l := range lines(item) {
		if string(l.text) == fmDelimiter {
			delimiters++
			continue
		}
		if k, v, ok := writerKeyValue(l.text); ok && delimiters == 1 {
			if _, seen := fv[k]; !seen {
				fv[k] = v
			}
		}
	}
	sv, base := map[string]string{}, map[string]string{}
	var keep []string
	for _, l := range lines(state) {
		k, v, ok := writerKeyValue(l.text)
		if !ok {
			continue
		}
		if b, isBase := strings.CutSuffix(k, baseSuffix); isBase {
			if _, seen := base[b]; !seen {
				base[b] = v
			}
		} else if _, seen := sv[k]; !seen {
			sv[k] = v
			keep = append(keep, k)
		}
	}
	var out strings.Builder
	for _, k := range keep {
		b, hasBase := base[k]
		if _, isSet := set[k]; isSet || (hasBase && b != fv[k]) {
			continue
		}
		writerPut(&out, k, sv[k])
		if hasBase {
			writerPut(&out, k+baseSuffix, b)
		}
	}
	for _, k := range order {
		if set[k] != fv[k] {
			writerPut(&out, k, set[k])
			writerPut(&out, k+baseSuffix, fv[k])
		}
	}
	return []byte(out.String())
}

// writerPairs is the awk's BEGIN: the pairs as `<key><tab><value>` lines, split at each newline, and
// each line with a tab read as a key (before its first tab) and a value. A later line for a key sets
// its value, and every line for it adds the key to order again, as the awk does.
func writerPairs(pairs []Pair) (set map[string]string, order []string) {
	var text strings.Builder
	for _, p := range pairs {
		text.WriteString(p.Key + "\t" + p.Value + "\n")
	}
	set = map[string]string{}
	for _, l := range strings.Split(text.String(), "\n") {
		if k, v, ok := strings.Cut(l, "\t"); ok {
			set[k] = v
			order = append(order, k)
		}
	}
	return set, order
}

// writerKeyValue is the awk's `(p = index($0, ":")) > 1` and val: the text before the line's first colon,
// when there is some, and the rest after the colon with its leading spaces (not tabs) stripped.
func writerKeyValue(text []byte) (key, value string, ok bool) {
	k, v, found := strings.Cut(string(text), ":")
	if !found || k == "" {
		return "", "", false
	}
	return k, strings.TrimLeft(v, " "), true
}

// writerPut is the awk's put: `<key>:`, then a space and the value when it is not empty, and a newline.
func writerPut(out *strings.Builder, key, value string) {
	out.WriteString(key + ":")
	if value != "" {
		out.WriteString(" " + value)
	}
	out.WriteString("\n")
}
