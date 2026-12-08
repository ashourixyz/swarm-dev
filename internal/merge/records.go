package merge

// main_ci's records of its waits for CI on the base (the Python ci_gate's lines 742-818), over iface.Store
// and the code host. While a merge's wait reads CI on its commit it keeps a record in the records
// folder (.swarm/main-waits), so a newer merge's wait, whose commit holds this one, can end it
// (covering). A record keeps Python's name, <sha>-<pid>.json, its temp, <path>.tmp, and its JSON, so
// a Python wait and a Go wait on one machine read each other's. The binary's _ci-gate entry runs it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// recordExt ends a record's name, after <sha>-<pid>. covering reads only names that end in it.
	recordExt = ".json"
	// recordTemp ends the temp file a record is written to before it is renamed into place.
	recordTemp = ".tmp"
)

// waitRecord is main_ci's record of one wait, as the Python ci_gate's mine holds it.
type waitRecord struct {
	repo, base, sha string
	// pr is the merged PR's number, as Python's str(n) writes it.
	pr string
	// pid is the waiting process's, which names the record and tells a live wait from a dead one.
	pid int
	// want is the workflows the wait expects, nil until it has read them (Python's None).
	want []string
}

// dump is the record as json.dump writes mine: its keys in mine's order, and want null until read.
func (r *waitRecord) dump() string {
	o := &Object{}
	o.Set("repo", r.repo)
	o.Set("base", r.base)
	o.Set("sha", r.sha)
	o.Set("pr", r.pr)
	o.Set("pid", r.pid)
	if r.want == nil {
		o.Set("want", nil)
	} else {
		o.Set("want", r.want)
	}
	return Dumps(o)
}

// mainWaits is main_ci's records folder, read and written through st, with the code host covering
// reads each compare through.
type mainWaits struct {
	st   iface.Store
	host hostCalls
	dir  string
}

// path is os.path.join(dir, name).
func (w mainWaits) path(name string) string {
	sep := string(filepath.Separator)
	if strings.HasSuffix(w.dir, sep) {
		return w.dir + name
	}
	return w.dir + sep + name
}

// write makes rec's record, as wait_record does: it makes the folder as os.makedirs does, writes
// rec's JSON to <path>.tmp, over any temp a killed wait left, then renames it to <path>,
// <dir>/<sha>-<pid>.json, so a reader never sees half of it. It returns the path, or the error of the
// step that failed, which leaves a temp already written in place, as Python's does.
func (w mainWaits) write(rec *waitRecord) (string, error) {
	if err := w.st.MkdirAll(w.dir); err != nil {
		return "", err
	}
	path := w.path(rec.sha + "-" + strconv.Itoa(rec.pid) + recordExt)
	if err := w.st.WriteFile(path+recordTemp, []byte(rec.dump())); err != nil {
		return "", err
	}
	if err := w.st.Rename(path+recordTemp, path); err != nil {
		return "", err
	}
	return path, nil
}

// records returns the paths of the folder's names that end in .json, in name order, as covering's
// sorted os.listdir lists them: dot names too, which a * level skips. A folder that cannot be listed
// has none.
func (w mainWaits) records() []string {
	var paths []string
	for _, pattern := range []string{"*", ".*"} {
		found, _ := w.st.Glob(w.dir, pattern)
		for _, p := range found {
			if strings.HasSuffix(p, recordExt) {
				paths = append(paths, p)
			}
		}
	}
	slices.Sort(paths)
	return paths
}

// covering returns another live wait's record that covers mine, as the Python ci_gate's covering does: the
// first record, in name order, on mine's repo and base, of another commit, whose expected workflows
// include each of mine's, whose pid runs, and whose commit the compare API says is ahead of mine's
// and not behind it. mine's want must be read. ahead keeps each commit's answer, so a commit's compare
// is read once; a compare that fails, or answers what is not UTF-8 or not JSON, is not kept, so the
// next poll reads it again. A folder that cannot be listed covers nothing, and a record that cannot
// be read or is not JSON is skipped.
//
// It fails where Python raises past its catch: for a record whose want holds a list or an object,
// which Python's set() refuses (the text is Python 3.9's; 3.13 put more words around it), for a record
// nested past maxDepth, and for a compare whose gh cannot start or that ctx cuts short.
func (w mainWaits) covering(ctx context.Context, mine *waitRecord, ahead map[string]bool) (*Object, error) {
	for _, path := range w.records() {
		data, err := w.st.ReadFile(path)
		if err != nil {
			continue
		}
		v, err := Loads(string(data))
		if errors.Is(err, ErrNotJSON) {
			continue
		}
		if err != nil {
			return nil, err
		}
		r, ok := v.(*Object)
		if !ok {
			continue
		}
		sha, ok, err := w.rival(r, mine)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if _, known := ahead[sha]; !known {
			isAhead, read, err := w.isAhead(ctx, mine, sha)
			if err != nil {
				return nil, err
			}
			if !read {
				continue
			}
			ahead[sha] = isAhead
		}
		if ahead[sha] {
			return r, nil
		}
	}
	return nil, nil
}

// rival returns r's commit when r is another live wait, on mine's repo and base, whose want holds
// each of mine's: one that covers mine if its commit is ahead. It tests r as Python's condition does,
// in its order, so the one error, Python's TypeError for a want that holds a list or an object, comes
// only where Python's would.
func (w mainWaits) rival(r *Object, mine *waitRecord) (string, bool, error) {
	repo, _ := r.Get("repo")
	base, _ := r.Get("base")
	shaV, _ := r.Get("sha")
	sha, isStr := shaV.(string)
	if repo != any(mine.repo) || base != any(mine.base) || !isStr || sha == mine.sha {
		return "", false, nil
	}
	wantV, _ := r.Get("want")
	want, isList := wantV.([]any)
	if !isList {
		return "", false, nil
	}
	held := map[string]bool{}
	for _, name := range want {
		switch name := name.(type) {
		case []any:
			return "", false, errors.New("unhashable type: 'list'")
		case *Object:
			return "", false, errors.New("unhashable type: 'dict'")
		case string:
			held[name] = true
		}
	}
	for _, name := range mine.want {
		if !held[name] {
			return "", false, nil
		}
	}
	pid, _ := r.Get("pid")
	return sha, alive(w.st, pid), nil
}

// alive reports whether the pid a record holds runs, as the Python ci_gate's alive does through st: an int
// over 0, or true, which Python's isinstance takes as the int 1. Any other value, false and an int too
// large for a pid among them, is no live wait.
func alive(st iface.Store, pid any) bool {
	switch pid := pid.(type) {
	case bool:
		return pid && st.Alive(1)
	case Int:
		n, err := strconv.Atoi(string(pid))
		return err == nil && st.Alive(n)
	}
	return false
}

// isAhead reads whether sha is ahead of mine's commit and not behind it, through the compare API, as
// covering does: an answer whose status is "ahead" and whose behind_by is 0 in Python's ==. read is
// false for a compare to read again on the next poll: one whose gh failed (an Err), or that answered
// what is not UTF-8 or not JSON, which Python's catch of ValueError takes.
func (w mainWaits) isAhead(ctx context.Context, mine *waitRecord, sha string) (ahead, read bool, err error) {
	out, err := w.host.gh(ctx, "api", fmt.Sprintf("repos/%s/compare/%s...%s", mine.repo, mine.sha, sha))
	var failed *Err
	var bad *notText
	switch {
	case errors.As(err, &failed), errors.As(err, &bad):
		return false, false, nil
	case err != nil:
		return false, false, err
	}
	v, err := Loads(out)
	switch {
	case errors.Is(err, ErrNotJSON):
		return false, false, nil
	case err != nil:
		return false, false, err
	}
	d, ok := v.(*Object)
	if !ok {
		return false, true, nil
	}
	status, _ := d.Get("status")
	behind, _ := d.Get("behind_by")
	return status == any("ahead") && isZero(behind), true, nil
}

// isZero reports whether v == 0 is true in Python: the int 0, the float 0.0 or -0.0, or false.
func isZero(v any) bool {
	switch v := v.(type) {
	case Int:
		return v == "0"
	case float64:
		return v == 0
	case bool:
		return !v
	}
	return false
}

// sharedWait is main_wait's shared: the records folder, this wait's record, and the record's path, ""
// when it could not be written.
type sharedWait struct {
	waits mainWaits
	mine  *waitRecord
	path  string
}

// keepWant puts the workflows the wait expects in its record, as main_wait does once it has read
// them: in mine, which covering compares, and in the record on disk when there is one, a failed write
// dropped. A nil want is kept as an empty list, as Python's expected gives none.
func (s *sharedWait) keepWant(want []string) {
	if want == nil {
		want = []string{}
	}
	s.mine.want = want
	if s.path != "" {
		_, _ = s.waits.write(s.mine)
	}
}

// recorded runs wait as main_ci runs main_wait with a records folder (the Python ci_gate's lines 796-818). It writes
// mine's record first. When it cannot, it warns on stderr, naming the folder and the os error's text,
// which is Go's (Python's OSError prints as [Errno 13] Permission denied: '<path>'), and wait runs
// with no record, so no newer merge's wait can cover it. A warning that cannot be written is dropped.
// Once wait returns, the record, its temp and the folder, when that is left empty, are removed, each
// best effort, so another wait's record stays.
func (w mainWaits) recorded(mine *waitRecord, stderr io.Writer, wait func(*sharedWait)) {
	path, err := w.write(mine)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: cannot record this wait in %s (%s), so no newer merge's wait can cover it\n", w.dir, err)
	} else {
		defer w.tidy(path)
	}
	wait(&sharedWait{waits: w, mine: mine, path: path})
}

// tidy removes the record at path, its temp, and the folder when that is left empty, as main_ci's
// finally does, each best effort.
func (w mainWaits) tidy(path string) {
	_ = w.st.Remove(path)
	_ = w.st.Remove(path + recordTemp)
	_ = w.st.RemoveDir(w.dir)
}
