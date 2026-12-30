package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/gocache"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// goCacheSetting is the setting that caps go's build cache, in GB; 0 trims nothing.
const goCacheSetting = "go_cache_gb"

// goCacheEvent is the events.tsv command of a trim's line, whose target is goCacheTarget.
const (
	goCacheEvent  = "go-cache-trim"
	goCacheTarget = "-"
)

// goCacheModule is the first line of swarm-dev's own go.mod, whose project alone is trimmed for.
const goCacheModule = "module github.com/redscaresu/swarm-dev"

// errGoCacheStore is for a store with no go cache methods, such as a test's double.
var errGoCacheStore = errors.New("this store cannot read go's build cache")

// goCacheTrim is tidy --yes' trim of go's build cache (runTidy), as gocache.Trim says, with the frame's
// go_cache_gb. It trims nothing unless the project's own go.mod starts with goCacheModule. When the
// cache or the disk called for a trim it prints the one line that says what went, and logs it to
// events.tsv as goCacheEvent. A trim or a log that fails is a warning on stderr, and tidy's exit stays
// as it was. Each entry is removed on its own, so a trim cut short leaves a cache go can use and the
// rest to the next tidy, but prints and logs no line.
func goCacheTrim(c *call) {
	mod, err := c.store.ReadFile(filepath.Join(c.frame.project, "go.mod"))
	if first, _, _ := strings.Cut(string(mod), "\n"); err != nil || strings.TrimSpace(first) != goCacheModule {
		return
	}
	line, err := goCacheTrimLine(c)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "warning: tidy: the trim of go's build cache failed: "+err.Error())
	}
	if line == "" {
		return
	}
	_, _ = fmt.Fprintln(c.stdout, line)
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	if err := log.Append(clock.Real(), goCacheEvent, goCacheTarget, line); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "warning: tidy: the "+goCacheEvent+" line could not be logged: "+err.Error())
	}
}

// goCacheTrimLine runs gocache.Trim over go's build cache and gives its line and error. A go_cache_gb
// that is no number trims nothing.
func goCacheTrimLine(c *call) (string, error) {
	// A number too long for an int64 is read as the largest.
	limit, err := strconv.ParseInt(c.frame.setting(goCacheSetting), 10, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return "", fmt.Errorf("%s: %w", goCacheSetting, err)
	}
	st, ok := c.store.(iface.GoCacheStore)
	if !ok {
		return "", errGoCacheStore
	}
	dir, err := st.GoCacheDir()
	if err != nil {
		return "", err
	}
	return gocache.Trim(st, dir, limit, clock.Real())
}

// goCacheSize is go's build cache for doctor: its folder, its size in bytes, and why it could not be
// read, "" when it could.
func goCacheSize(store iface.Store) (dir string, size int64, why string) {
	st, ok := store.(iface.GoCacheStore)
	if !ok {
		return "", 0, errGoCacheStore.Error()
	}
	dir, err := st.GoCacheDir()
	if err != nil {
		return "", 0, err.Error()
	}
	entries, err := st.GoCacheEntries(dir)
	if err != nil {
		return dir, 0, err.Error()
	}
	return dir, gocache.Size(entries), ""
}
