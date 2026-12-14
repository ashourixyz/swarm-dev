package merge

// The workflow-file cache: a code host that keeps on disk what gh answers for a workflow listing or a
// workflow file at a commit, and serves it from there the next time, in this process or another. A
// commit's tree never changes, so the answer for one argv never changes either. CIGate installs it
// beneath the poll cache's host when SWARM_WORKFLOW_CACHE names a folder. workflows (files.go) makes
// both reads, and requeue's workflow read (requeue.go) makes the file read. Every other read, such as
// requeue's go.mod read, goes to gh as before. The folder must be this user's alone (0700), and a
// listing is kept without the download URLs that carry a private repo's token.

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// wfCacheVar names the cache's folder. Unset or empty, the cache is off.
	wfCacheVar = "SWARM_WORKFLOW_CACHE"
	// wfCacheMaxAge is how old an entry may grow before the folder's prune deletes it.
	wfCacheMaxAge = 7 * 24 * time.Hour
	// wfCacheMaxEntries is how many entries the folder holds at most once a prune and its write are done.
	wfCacheMaxEntries = 2000
	// wfCacheEntries is the glob for the folder's entries. A temp file WriteAtomic leaves ends .tmp,
	// so the prune leaves it.
	wfCacheEntries = "*.json"
	// wfCacheRawHeader is the header of the file read: the file's own bytes, not its JSON.
	wfCacheRawHeader = "Accept: application/vnd.github.raw"
	// wfCacheDirMode is the one mode the folder may have: only its owner may read, write or list it.
	wfCacheDirMode = 0o700
)

// wfCacheListed is the keys of a listing's entry that the cache keeps: all workflowPaths reads.
var wfCacheListed = []string{"type", "name", "path"}

var (
	// wfCacheListing is the listing read's path: the workflows folder at a full 40-hex commit.
	wfCacheListing = regexp.MustCompile(`^repos/[^/?#%]+/[^/?#%]+/contents/\.github/workflows\?ref=[0-9a-f]{40}$`)
	// wfCacheFile is the file read's path: a path under the workflows folder at a full 40-hex commit.
	// The path's segments are checked apart (wfCacheInFolder).
	wfCacheFile = regexp.MustCompile(`^repos/[^/?#%]+/[^/?#%]+/contents/\.github/workflows/([^?#%]+)\?ref=[0-9a-f]{40}$`)
	// wfCacheName is an entry's name: its key, then .json. A prune deletes no other file, so a folder
	// named by mistake loses only entries.
	wfCacheName = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)
)

// wfCache is one process's cache: its folder, through st. opened is set on the first workflow read,
// which checks the folder, and usable says whether it passed. pruned is set on the first write, which
// prunes the folder, so each later write stats nothing.
type wfCache struct {
	st             iface.Store
	dir            string
	now            func() time.Time // the real clock, as an entry's mtime is real time
	opened, usable bool
	pruned         bool
}

// wfCacheHost is a code host whose workflow reads at a commit go through the cache c. Its other gh
// calls go to its CodeHost.
type wfCacheHost struct {
	iface.CodeHost
	c *wfCache
}

// wfCacheWrap is d's host with the cache over it when d.Getenv gives wfCacheVar a folder, and d's
// host when it gives none, or when d has no Store or no Getenv. The folder's trailing separators go,
// so that private's Lstat sees a symlink as one: with a trailing slash it would follow it. Nothing
// else of the path is cleaned (path). A path of separators alone names no folder.
func wfCacheWrap(d Deps) iface.CodeHost {
	if d.Getenv == nil || d.Store == nil {
		return d.Host
	}
	dir := strings.TrimRight(d.Getenv(wfCacheVar), string(filepath.Separator))
	if dir == "" {
		return d.Host
	}
	return wfCacheHost{CodeHost: d.Host, c: &wfCache{st: d.Store, dir: dir, now: clock.Real}}
}

// Run answers a workflow read at a commit from its entry when there is one. Otherwise it runs gh
// and keeps what wfCacheKept takes of the answer when gh started, exited 0 with no signal, was not
// cut short and wrote UTF-8. A call whose ctx has ended goes to gh, which cuts it short, as any other
// call would be. With a folder that is not private (open), every call goes to gh.
func (h wfCacheHost) Run(ctx context.Context, args ...string) iface.GhResult {
	if ctx.Err() != nil || !wfCacheForm(args) || !h.c.open() {
		return h.CodeHost.Run(ctx, args...)
	}
	form := Dumps(args)
	if out, ok := h.c.entry(form); ok {
		return iface.GhResult{Stdout: []byte(out)}
	}
	run := h.CodeHost.Run(ctx, args...)
	if !wfCacheKeeps(run) {
		return run
	}
	if out, ok := wfCacheKept(args, string(run.Stdout)); ok {
		h.c.put(form, out)
	}
	return run
}

// wfCacheForm reports whether args is one of the two reads the cache keeps, word for word: the
// listing, `api repos/<owner>/<repo>/contents/.github/workflows?ref=<sha>`, or a file, `api -H
// Accept: application/vnd.github.raw repos/<owner>/<repo>/contents/<path>?ref=<sha>` with <path>
// in the workflows folder. <sha> is 40 lowercase hex, a commit as git and GitHub name one.
func wfCacheForm(args []string) bool {
	switch {
	case len(args) == 2 && args[0] == "api":
		return wfCacheListing.MatchString(args[1])
	case len(args) == 4 && args[0] == "api" && args[1] == "-H" && args[2] == wfCacheRawHeader:
		m := wfCacheFile.FindStringSubmatch(args[3])
		return m != nil && wfCacheInFolder(m[1])
	}
	return false
}

// wfCacheInFolder reports whether rest, a path after .github/workflows/, stays in that folder: no
// empty, . or .. segment.
func wfCacheInFolder(rest string) bool {
	for _, seg := range strings.Split(rest, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// wfCacheKeeps reports whether run is an answer the cache may keep: gh started, exited 0 with no
// signal and was not cut short, and both its streams are UTF-8, as hostCalls.gh needs them.
func wfCacheKeeps(run iface.GhResult) bool {
	return run.NoStart == nil && !run.CutShort && run.Signal == 0 && run.Exit == 0 &&
		utf8.Valid(run.Stdout) && utf8.Valid(run.Stderr)
}

// wfCacheKept is what the cache keeps of out, gh's answer to args, and false when it keeps nothing.
// A file is kept whole. Of a listing it keeps only each entry's type, name and path, the keys
// workflowPaths reads, in their order, so a later run reads the same paths and fails where the live
// listing fails: a private repo's listing carries a token in each entry's download_url. A listing
// that is not JSON, or not a list of objects, is not kept.
func wfCacheKept(args []string, out string) (string, bool) {
	if len(args) != 2 {
		return out, true
	}
	v, err := Loads(out)
	list, ok := v.([]any)
	if err != nil || !ok {
		return "", false
	}
	kept := make([]any, 0, len(list))
	for _, e := range list {
		o, ok := e.(*Object)
		if !ok {
			return "", false
		}
		p := &Object{}
		for _, k := range o.keys {
			if slices.Contains(wfCacheListed, k) {
				p.Set(k, o.vals[k])
			}
		}
		kept = append(kept, p)
	}
	return Dumps(kept), true
}

// open reports whether the folder may be used, checking it on the first call only (private).
func (c *wfCache) open() bool {
	if !c.opened {
		c.opened = true
		c.usable = c.private()
	}
	return c.usable
}

// private reports whether the folder is one no other user can have written: a folder, not a symlink,
// at wfCacheDirMode, made so here (Store.MakePrivateDir) when it is missing. A folder at any other
// mode is left as it is, and the cache stays off: an entry another user planted there could empty
// a head's workflows. So does a missing parent, which it does not make. A folder at 0700 that
// another user owns reads as no entries.
func (c *wfCache) private() bool {
	info, err := c.st.Lstat(c.dir)
	if errors.Is(err, fs.ErrNotExist) {
		if c.st.MakePrivateDir(c.dir) != nil {
			return false
		}
		info, err = c.st.Lstat(c.dir)
	}
	return err == nil && info.IsDir() && info.Mode().Perm() == wfCacheDirMode
}

// path is form's entry: its key (pollKey, the sha256 of its text) and .json, after the folder's path
// as the variable gives it. filepath.Join would clean it, and a symlink before a .. would then send
// the entries to another folder than the one private checked.
func (c *wfCache) path(form string) string {
	sep := string(filepath.Separator)
	name := pollKey(form) + ".json"
	if strings.HasSuffix(c.dir, sep) {
		return c.dir + name
	}
	return c.dir + sep + name
}

// entry gives the output form's entry keeps: a file that reads as a JSON object whose "argv" is
// form, so two argvs never share an entry, and whose "out" is a UTF-8 string. Anything else is a miss.
func (c *wfCache) entry(form string) (string, bool) {
	data, err := c.st.ReadFile(c.path(form))
	if err != nil {
		return "", false
	}
	v, err := Loads(string(data))
	if err != nil {
		return "", false
	}
	o, ok := v.(*Object)
	if !ok {
		return "", false
	}
	if argv, ok := o.Get("argv"); !ok || Dumps(argv) != form {
		return "", false
	}
	outV, _ := o.Get("out")
	out, ok := outV.(string)
	if !ok || !utf8.ValidString(out) {
		return "", false
	}
	return out, true
}

// put keeps out as form's entry, {"argv": <form>, "out": <out>}, through a temp file renamed over
// it (Store.WriteAtomic, whose temp file is 0600). The first put prunes the folder. A write that
// fails costs only a later read, so put drops its error.
func (c *wfCache) put(form, out string) {
	if !c.pruned {
		c.pruned = true
		c.prune()
	}
	entry := `{"argv": ` + form + `, "out": ` + Dumps(out) + `}`
	_ = c.st.WriteAtomic(c.path(form), []byte(entry))
}

// wfCacheAged is one entry a prune found: its path and its mtime.
type wfCacheAged struct {
	path string
	mod  time.Time
}

// prune deletes each entry older than wfCacheMaxAge, then the oldest of the rest until the write
// after it leaves wfCacheMaxEntries. Of two with one mtime, the lower name goes first. It deletes only
// files named as entries (wfCacheName). A file whose stat or delete fails is left.
func (c *wfCache) prune() {
	paths, err := c.st.Glob(c.dir, wfCacheEntries)
	if err != nil {
		return
	}
	cut := c.now().Add(-wfCacheMaxAge)
	var kept []wfCacheAged
	for _, p := range paths {
		if !wfCacheName.MatchString(filepath.Base(p)) {
			continue
		}
		info, err := c.st.Stat(p)
		switch {
		case err != nil || !info.Mode().IsRegular():
		case info.ModTime().Before(cut):
			_ = c.st.Remove(p)
		default:
			kept = append(kept, wfCacheAged{path: p, mod: info.ModTime()})
		}
	}
	extra := len(kept) - (wfCacheMaxEntries - 1)
	if extra <= 0 {
		return
	}
	slices.SortFunc(kept, func(a, b wfCacheAged) int {
		return cmp.Or(a.mod.Compare(b.mod), strings.Compare(a.path, b.path))
	})
	for _, k := range kept[:extra] {
		_ = c.st.Remove(k.path)
	}
}
