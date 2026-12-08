package leadstop

import (
	"bytes"
	"path/filepath"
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

// StepPath gives the file a project's step is kept in, .swarm/lead/stop-step, lead-stop.sh's STOP_STEP.
func StepPath(project string) string {
	return filepath.Join(project, ".swarm", "lead", "stop-step")
}

// BoardNewer reports whether a story or epic on the board is newer than file. Its error says the
// lookup failed, such as a board folder that cannot be read.
type BoardNewer func(file string) (bool, error)

// Cache is one project's kept step, hooks/lead-stop.sh's fresh_step and keep_step.
type Cache struct {
	Store iface.StampStore
	// Path is the file the step is kept in, StepPath of the project.
	Path string
	// Forbidden says the project is the checkout the tests run from (SWARM_FORBID_PROJECT). Fresh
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
func (c Cache) Fresh(now time.Time, newer BoardNewer) (string, bool) {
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
// and the next stop reads again.
//
// It is best effort: the caller ignores the error, as the bash does. When a step fails it removes the
// temp file. For the forbidden checkout it writes nothing and returns nil, as the bash returns 0.
//
// The temp file is the store's CreateTemp, a new file of its own for each call, as the bash's
// mktemp gives, so no other Keep writes to the file this one dates and renames.
func (c Cache) Keep(line string, start time.Time) error {
	if c.Forbidden {
		return nil
	}
	if err := c.Store.MkdirAll(filepath.Dir(c.Path)); err != nil {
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
