// Package ghcache is bin/lib/gh_cache.py in Go: finished GitHub records, which never change, kept
// one JSON file per record under SWARM_GH_CACHE (<project>/.swarm/gh-cache; empty caches nothing),
// in a folder per repo, and the incremental listings flow keeps there. gh_cache.py is deleted here,
// but a session on an older release still runs its own copy over the same folder, so each writes the
// bytes the other writes and reads what the other wrote. compare_test.go checks the Go against the
// files and answers gh_cache.py gave, recorded in testdata/py/.
//
// files.go is the one Go file that names SWARM_GH_CACHE and SWARM_GH_FRESH: the rest of the
// package takes the folder from a Cache's root (its Dir, else Root) and the fresh run from Fresh.
package ghcache

import (
	"os"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// rootVar names the cache's folder; empty caches nothing.
const rootVar = "SWARM_GH_CACHE"

// freshVar, set and not empty (flow --no-cache), reads nothing from the cache, while what gh
// answers is still written over it.
const freshVar = "SWARM_GH_FRESH"

// fileSuffix ends every record's file name.
const fileSuffix = ".json"

// Key names one record: its repo (owner/name, any case) and its name within the repo's folder,
// such as pulls/12.
type Key struct {
	Repo, Name string
}

// Cache reads and writes the records through Store, taking the folder from Dir or Root and the fresh
// run from Fresh at each call, as gh_cache.py reads os.environ at each call.
type Cache struct {
	Store iface.Store
	// Dir, when not nil, is the folder in place of Root's SWARM_GH_CACHE: bash's GH_CACHE, which an
	// entry run in bash's frame reads there. Empty caches nothing, as an empty SWARM_GH_CACHE does.
	Dir *string
}

// Root is the cache's folder, SWARM_GH_CACHE; empty when nothing is cached.
func Root() string {
	return os.Getenv(rootVar)
}

// Fresh reports whether SWARM_GH_FRESH is set and not empty: the cache is then not read.
func Fresh() bool {
	return os.Getenv(freshVar) != ""
}

// Path is the file of k's record: <Root>/<repo lowercased, each / as -->/<name>.json, joined as
// Python's os.path.join joins, so a name with .. or // is kept as it is and one starting with /
// starts the path again. GitHub's repo names are ASCII; past ASCII, strings.ToLower lowers as
// str.lower does but for U+0130 and a word-final capital sigma.
func Path(k Key) string {
	return Cache{}.path(k)
}

// root is the cache's folder: Dir when it is set, else Root.
func (c Cache) root() string {
	if c.Dir != nil {
		return *c.Dir
	}
	return Root()
}

// path is Path under the cache's own root.
func (c Cache) path(k Key) string {
	return pyJoin(c.root(), strings.ReplaceAll(strings.ToLower(k.Repo), "/", "--"), k.Name+fileSuffix)
}

// Get returns k's record as pyjson decodes it, or nil when there is no cache, the run is fresh, or
// the file does not read or parse.
func (c Cache) Get(k Key) any {
	if c.root() == "" || Fresh() {
		return nil
	}
	data, err := c.Store.ReadFile(c.path(k))
	if err != nil {
		return nil
	}
	v, err := pyjson.Decode(data)
	if err != nil {
		return nil
	}
	return v
}

// Put writes value as k's record, best effort, as gh_cache.py's put: flow never fails on a write
// it does only to save a gh call. It makes k's folder first, then writes nothing more for a value
// pyjson.Encode refuses, and otherwise renames a temp file over the old one, so a parallel reader
// never sees half a file.
func (c Cache) Put(k Key, value any) {
	if c.root() == "" {
		return
	}
	p := c.path(k)
	if c.Store.MkdirAll(pyDirname(p)) != nil {
		return
	}
	data, err := pyjson.Encode(value)
	if err != nil {
		return
	}
	_ = c.Store.WriteAtomic(p, data) // best effort, as gh_cache.py's put
}

// pyJoin joins parts as Python's posixpath.join does: a part starting with / starts again, and a
// / goes between two parts unless the path so far is empty or ends with one. Nothing is cleaned.
func pyJoin(first string, rest ...string) string {
	path := first
	for _, part := range rest {
		switch {
		case strings.HasPrefix(part, "/"):
			path = part
		case path == "" || strings.HasSuffix(path, "/"):
			path += part
		default:
			path += "/" + part
		}
	}
	return path
}

// pyDirname is Python's posixpath.dirname: everything before the last /, its trailing slashes
// dropped unless it is all slashes.
func pyDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}
