package boardpull

import (
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Keys is what the key rules read through, as bash's reconcile held it: git through Repo, each
// `git -C Project show` killed once Bound (Pull's LocalBound) passes, the item's file and its board
// state through Store, and Project and Board as bash holds PROJECT_DIR and BOARD. Stderr takes what
// git's reads of HEAD write there, which bash let through to the terminal; nil drops it. The reads of
// the upstream drop theirs, as bash's 2>/dev/null did.
type Keys struct {
	Repo    iface.Repo
	Store   iface.Store
	Bound   time.Duration
	Project string
	Board   string
	Stderr  io.Writer
}

// KeyMove is one line key_moves prints: Key and its Value. With given, Incoming is the upstream's
// value, and an empty Value or Incoming is (none), as bash printed them.
type KeyMove struct {
	Key, Value, Incoming string
}

// The revisions the rules read an item at.
const (
	keysHead     = "HEAD"
	keysUpstream = "@{upstream}"
)

// The front-matter keys the rules read by name, and the value that ends a key's give-way.
const (
	keysStatus    = "status"
	keysPRs       = "prs"
	keysDependsOn = "depends_on"
	keysDone      = "done"
)

// keysGiveWay is the statuses an older swarm.sh wrote while it waited on the finish an incoming done
// brings, space-padded as bash matched a whole word in it.
const keysGiveWay = " review building held "

// keysNone is how given prints an empty value.
const keysNone = "(none)"

// The exits within (bin/lib/merge.sh) gives a call that did not end on its own: 127 for one that did
// not start, 142 for one killed at its bound, and 128+N for one signal N killed.
const (
	keysNoStart = 127
	keysCut     = 142
	keysSignal  = 128
)

// keysDelim is the line that opens and closes front matter, as keys_only's awk counts it.
const keysDelim = "---"

// keysStory is the folder under the board that holds its stories, and keysItem a story file's suffix.
const (
	keysStory  = "/stories/"
	keysItem   = ".md"
	keysReadme = "README.md"
)

// keysSpace is the characters [[:space:]] matches in the C locale.
const keysSpace = " \t\n\v\f\r"

// errKeysRead is the rules' failure: a read of HEAD's item that failed, or one of the upstream's cut
// at Bound or killed, so the caller moves no key it has not checked.
var errKeysRead = errors.New("boardpull: cannot read the item at HEAD and upstream to check its keys")

// KeysOnly is keys_only: whether HEAD's p and the file Project/p read the same once each line of their
// front matter that sets a SET_FM_KEYS key is dropped (an older swarm.sh wrote its keys there). The
// front matter is the lines after the first --- line, wherever it is, and before the next, as bash's
// awk counted them, and a line sets a key when it starts <key>:. awk ends each line it prints with a
// newline, so a last line without one reads the same as one with. HEAD's read counts whatever git
// printed, even when it failed or was cut, as bash's process substitution did; a file that cannot be
// read counts as empty, as awk printed nothing for it.
func (k Keys) KeysOnly(p string) bool {
	head, _ := k.keysShow(keysHead, p)
	file, _ := k.Store.ReadFile(k.Project + "/" + p)
	return slices.Equal(keysRest(head), keysRest(string(file)))
}

// KeyMoves is key_moves: each SET_FM_KEYS key of the story or epic p whose value, read through its
// board state (so a value swarm.sh wrote after the edit wins), differs from HEAD's, in SET_FM_KEYS'
// order: what keys_to_state moves. When the upstream changes p's status or prs, those two are left
// out: an older swarm.sh's status write gives way to the upstream's (a merged PR's status: done).
//
// With given, it gives instead each of those two, status then prs, whose value in the file (never its
// state) the checkout drops for a different incoming one, with that incoming value: none when the
// upstream does not change either, or when its status is done over a review, building or held status
// in the file, the finish an older swarm.sh's status write waited on.
//
// It fails when HEAD's p cannot be read, or the upstream's read is cut at Bound or killed, so no
// caller moves keys it has not checked; an upstream with no such file (git's own failure) changes
// none. It also fails where bash's state read died (a state file that cannot be read), and on a file
// there that cannot be read, which bash read as no value.
func (k Keys) KeyMoves(p string, given bool) ([]KeyMove, error) {
	head, rc := k.keysShow(keysHead, p)
	if rc != 0 {
		return nil, errKeysRead
	}
	up, rc := k.keysShow(keysUpstream, p)
	if rc > keysSignal {
		return nil, errKeysRead
	}
	changed := rc == 0 && (keysFM(up, keysStatus) != keysFM(head, keysStatus) || keysFM(up, keysPRs) != keysFM(head, keysPRs))
	file := k.Project + "/" + p
	if given {
		return keysGiven(k.keysFile(file), head, up, changed), nil
	}
	r := frontmatter.Reader{Store: k.Store, Board: k.Board, ProjectDir: k.Project}
	var moves []KeyMove
	for _, key := range frontmatter.SetFMKeys() {
		if changed && (key == keysStatus || key == keysPRs) {
			continue
		}
		v, _, err := r.GetFM(file, key)
		if err != nil {
			return nil, err
		}
		if value := strings.TrimSuffix(string(v), "\n"); value != keysFM(head, key) {
			moves = append(moves, KeyMove{Key: key, Value: value})
		}
	}
	return moves, nil
}

// keysGiven is KeyMoves with given, over the file's bytes and HEAD's and the upstream's text.
func keysGiven(file, head, up string, changed bool) []KeyMove {
	if keysFM(up, keysStatus) == keysDone && strings.Contains(keysGiveWay, " "+keysFM(file, keysStatus)+" ") {
		return nil
	}
	if !changed {
		return nil
	}
	var moves []KeyMove
	for _, key := range []string{keysStatus, keysPRs} {
		v, u := keysFM(file, key), keysFM(up, key)
		if v == keysFM(head, key) || v == u {
			continue
		}
		moves = append(moves, KeyMove{Key: key, Value: keysOr(v), Incoming: keysOr(u)})
	}
	return moves
}

// KeysMeetBase is keys_meet_base: whether the upstream keeps the story or epic p and changes its
// depends_on, or sets a key KeyMoves would move (never status or prs, which give way) to another value
// than the one moved. Moved to its state, the old values would read over the new ones (a status flipped
// to ready over a new dependency). The same value on both sides goes through. It fails, as bash's
// return 2 did, when it cannot tell: a read of HEAD's p fails, or one of the upstream's is cut at Bound
// or killed, as a cut read would otherwise pass the check. KeyMoves reads both again, as bash did.
func (k Keys) KeysMeetBase(p string) (bool, error) {
	up, rc := k.keysShow(keysUpstream, p)
	if rc > keysSignal {
		return false, errKeysRead
	}
	if rc != 0 {
		return false, nil
	}
	head, rc := k.keysShow(keysHead, p)
	if rc != 0 {
		return false, errKeysRead
	}
	if keysFM(up, keysDependsOn) != keysFM(head, keysDependsOn) {
		return true, nil
	}
	moves, err := k.KeyMoves(p, false)
	if err != nil {
		return false, err
	}
	for _, m := range moves {
		// bash read each move back with IFS set to a tab, which strips a tab at either end of the value.
		v, u := strings.Trim(m.Value, "\t"), keysFM(up, m.Key)
		if u != keysFM(head, m.Key) && u != v {
			return true, nil
		}
	}
	return false, nil
}

// BoardStory is board_story: the slug when p, from the project's root, is one story file right under
// the board's stories folder; "" for any other path (an epic, the README, a nested path, a name with
// a space, or a space-separated list of paths).
func (k Keys) BoardStory(p string) string {
	f, ok := strings.CutPrefix(k.Project+"/"+p, k.Board+keysStory)
	if !ok || !strings.HasSuffix(f, keysItem) || strings.ContainsAny(f, "/"+keysSpace) || f == keysReadme {
		return ""
	}
	return strings.TrimSuffix(f, keysItem)
}

// keysShow is `within <Bound> git -C <Project> show <rev>:<p>`: git's stdout and within's exit, git's
// own, keysSignal+N for a git signal N killed, keysCut for one cut at Bound and keysNoStart for one
// that did not start, with no output. A read of HEAD writes git's stderr to Stderr.
func (k Keys) keysShow(rev, p string) (string, int) {
	got, err := k.Repo.Run(iface.GitCall{Dir: k.Project, Bound: k.Bound, Args: []string{"show", rev + ":" + p}})
	if err != nil {
		return "", keysNoStart
	}
	if rev == keysHead && k.Stderr != nil {
		_, _ = io.WriteString(k.Stderr, got.Stderr)
	}
	switch {
	case got.TimedOut:
		return got.Stdout, keysCut
	case got.Code < 0:
		return got.Stdout, keysSignal - got.Code
	}
	return got.Stdout, got.Code
}

// keysFile is the file's bytes, or "" when it cannot be read, as a failed redirect gave get_fm none.
func (k Keys) keysFile(file string) string {
	b, err := k.Store.ReadFile(file)
	if err != nil {
		return ""
	}
	return string(b)
}

// keysFM is `get_fm - <key>` over text: the first <key>: line's value in its front matter, "" for
// none, as $( ) gave it.
func keysFM(text, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText([]byte(text), key)
	return strings.TrimSuffix(string(out), "\n")
}

// keysRest is keys_only's awk over text: its lines, less each front-matter line that sets a
// SET_FM_KEYS key.
func keysRest(text string) []string {
	keys := frontmatter.SetFMKeys()
	var rest []string
	n := 0
	for _, line := range keysLines(text) {
		if line == keysDelim {
			n++
		}
		if key, _, ok := strings.Cut(line, ":"); n == 1 && ok && slices.Contains(keys, key) {
			continue
		}
		rest = append(rest, line)
	}
	return rest
}

// keysLines is text's lines as awk reads them: split at each newline, with no empty line after a
// last newline, and none at all for empty text.
func keysLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// keysOr is v, or keysNone when it is empty.
func keysOr(v string) string {
	if v == "" {
		return keysNone
	}
	return v
}
