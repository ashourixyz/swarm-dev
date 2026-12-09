package leadstop

import (
	"bytes"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// CacheSeconds is how long a kept step is reused, as hooks/lead-stop.sh's LEAD_STOP_CACHE_SECONDS.
const CacheSeconds = 60

// collectPrefix starts a kept collect line, which is never reused: collect always blocks, and it
// clears when the conductor's tab closes, which changes no story or epic. A bare "collect" with no
// subject does not match, as the bash's "collect "* does not.
const collectPrefix = "collect "

// cacheSuffix is what lead-stop.sh's STOP_STEP adds to the project.
const cacheSuffix = "/.swarm/lead/stop-step"

// StepPath gives the file a project's step is kept in, lead-stop.sh's STOP_STEP: the project as it
// is given, then /.swarm/lead/stop-step. It takes no . or .. out of the project, as the bash takes
// none. So for a project named through a symlink and .., the file is in the folder the file system
// gives for that name, where filepath.Join would name another.
func StepPath(project string) string {
	return project + cacheSuffix
}

// cacheFolder is path up to its last separator, as dirname gives for a path that ends in a name,
// with no . or .. taken out: "." for a bare name and the root for a name just under it.
func cacheFolder(path string) string {
	i := strings.LastIndexByte(path, '/')
	switch {
	case i < 0:
		return "."
	case i == 0:
		return "/"
	}
	return path[:i]
}

// BoardCheck reports whether a story or epic on the board is newer than file. Its error says the
// lookup failed, such as a board folder that cannot be read.
type BoardCheck func(file string) (bool, error)

// Cache is one project's kept step, hooks/lead-stop.sh's fresh_step and keep_step.
type Cache struct {
	Store iface.StampStore
	// Path is the file the step is kept in, StepPath of the project.
	Path string
	// Forbidden says the project is the checkout the tests run from, or a worktree of it. Fresh
	// then reads nothing and Keep writes nothing.
	Forbidden bool
}

// Fresh gives the kept step's line, as hooks/lead-stop.sh's fresh_step sets it, and true when
// the line can be reused. That needs all of these:
//   - Path is a regular file, its symlinks followed;
//   - its first line ends in a newline, and is neither empty nor a collect line;
//   - its age, now's whole second less its mtime's, is 0 or more and under CacheSeconds, so a time in
//     the future is never fresh;
//   - newer, called last and only once the rest hold, says no story or epic is newer than Path.
//
// It gives "" and false otherwise, and at once for the forbidden checkout.
func (c Cache) Fresh(now time.Time, newer BoardCheck) (string, bool) {
	if c.Forbidden || !c.Store.IsFile(c.Path) {
		return "", false
	}
	data, err := c.Store.ReadFile(c.Path)
	if err != nil {
		return "", false
	}
	// bash's read fails on a line with no newline, even when it read text.
	end := bytes.IndexByte(data, '\n')
	if end < 0 {
		return "", false
	}
	line := string(data[:end])
	info, err := c.Store.Stat(c.Path)
	if err != nil {
		return "", false
	}
	// perl's time and stat[9] are both whole seconds.
	age := now.Unix() - info.ModTime().Unix()
	if age < 0 || age >= CacheSeconds || line == "" || strings.HasPrefix(line, collectPrefix) {
		return "", false
	}
	if isNewer, err := newer(c.Path); err != nil || isNewer {
		return "", false
	}
	return line, true
}

// Keep writes line to Path, as hooks/lead-stop.sh's keep_step does. It makes Path's folder,
// writes line and a newline to a temp file beside Path, dates that file to start's whole second and
// renames it over Path. So a story or epic written while the read ran is newer than the kept step,
// and the next stop reads again. The folder is Path up to its last separator, with no . or ..
// taken out, as the bash's dirname gives and as the store's CreateTemp takes it.
//
// It is best effort: the caller ignores the error, as the bash does. When a step fails it removes the
// temp file. For the forbidden checkout it writes nothing and returns nil, as the bash returns 0.
//
// One case differs from the bash. Where Path is a folder, the rename fails and Keep leaves nothing
// behind; the bash's mv moves its temp file into that folder. Nothing makes a folder there.
//
// The temp file is the store's CreateTemp, a new file of its own for each call, as the bash's
// mktemp gives, so no other Keep writes to the file this one dates and renames.
func (c Cache) Keep(line string, start time.Time) error {
	if c.Forbidden {
		return nil
	}
	if err := c.Store.MkdirAll(cacheFolder(c.Path)); err != nil {
		return err
	}
	tmp, err := c.Store.CreateTemp(c.Path, []byte(line+"\n"))
	if err != nil {
		return err
	}
	err = c.Store.SetModTime(tmp, time.Unix(start.Unix(), 0))
	if err == nil {
		err = c.Store.Rename(tmp, c.Path)
	}
	if err != nil {
		_ = c.Store.Remove(tmp)
	}
	return err
}
