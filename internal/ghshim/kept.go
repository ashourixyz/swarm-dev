package ghshim

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// KeptMinutes is the shim's ETAG_KEEP_MINUTES: a kept answer's age past which KeptPrune deletes it.
const KeptMinutes = 1440

// keptETagRE is the shim's ETAG_RE: an ETag as GitHub sends one, weak or strong.
var keptETagRE = regexp.MustCompile(`^(W/)?"[^"[:space:][:cntrl:]]*"$`)

// Kept is a call's kept answer: the ETag GitHub sent, empty for an answer of many pages, which the
// shim marks so later calls of it run plainly, and the output gh printed.
type Kept struct {
	ETag   string
	Output string
}

// KeptPath is the kept file of the call whose Key is key: <dir>/<Checksum(key)>.etag.
func KeptPath(dir, key string) string {
	return filepath.Join(dir, Checksum(key)+".etag")
}

// KeptRead reads the kept file of the call whose Key is key, whole, as the bash shim did
// (v0.48.11's bin/gh-shim/gh:204-209): its key, its ETag and its output's checksum, a line each, then the
// output. It trusts the file only when the key is key, the ETag is empty or of keptETagRE's form,
// and the output is the checksum the file names. A file that is missing, unreadable, short of its
// three lines, holding a NUL byte (which the bash's read stops at) or not trusted gives false: the
// call then runs with no ETag.
func KeptRead(store iface.Store, dir, key string) (Kept, bool) {
	data, err := store.ReadFile(KeptPath(dir, key))
	if err != nil || strings.IndexByte(string(data), 0) >= 0 {
		return Kept{}, false
	}
	lines := strings.SplitN(string(data), "\n", 4)
	if len(lines) < 4 {
		return Kept{}, false
	}
	k, etag, sum, output := lines[0], lines[1], lines[2], lines[3]
	if k != key || (etag != "" && !keptETagRE.MatchString(etag)) || sum == "" || Checksum(output) != sum {
		return Kept{}, false
	}
	return Kept{ETag: etag, Output: output}, true
}

// KeptWrite keeps a call's answer, as the bash shim's keep_answer did (v0.48.11's bin/gh-shim/gh:155-159): its key,
// the ETag, the output's checksum and the output, written to <dir>/.<pid>.new.tmp and renamed over
// the kept file, so a reader never pairs one call's ETag with another's output. A step that fails
// removes the temp file and returns the os error, which the caller may ignore: a file not written
// costs only a later plain read.
func KeptWrite(store iface.Store, dir string, pid int, key string, kept Kept) error {
	tmp := filepath.Join(dir, "."+strconv.Itoa(pid)+".new.tmp")
	data := key + "\n" + kept.ETag + "\n" + Checksum(kept.Output) + "\n" + kept.Output
	err := store.WriteFile(tmp, []byte(data))
	if err == nil {
		err = store.Rename(tmp, KeptPath(dir, key))
	}
	if err != nil {
		_ = store.Remove(tmp)
	}
	return err
}

// KeptPrune deletes each regular file under dir, at any depth, named *.etag or *.tmp (a temp file a
// killed shim left) and older than KeptMinutes at now, as the bash shim's `find -mmin +1440 -delete` did
// (v0.48.11's bin/gh-shim/gh:160-161), which rounds the age up to a whole minute, so a file goes once it is past
// 1440 minutes. Best effort: a folder or file it cannot read or delete is left. The caller draws
// the one-in-every chance of a prune.
func KeptPrune(store iface.Store, dir string, now time.Time) {
	entries, err := store.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			KeptPrune(store, path, now)
			continue
		}
		if !e.Type().IsRegular() || !(strings.HasSuffix(e.Name(), ".etag") || strings.HasSuffix(e.Name(), ".tmp")) {
			continue
		}
		if info, err := store.Lstat(path); err == nil && now.Sub(info.ModTime()) > KeptMinutes*time.Minute {
			_ = store.Remove(path)
		}
	}
}
