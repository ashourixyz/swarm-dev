package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/gocache"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// goCacheSetting is the setting that caps go's build cache, in GB; 0 trims nothing.
const goCacheSetting = "go_cache_gb"

// goCacheUsage is _go-cache-trim's usage line.
const goCacheUsage = "usage: swarm.sh _go-cache-trim <config file>"

// errGoCacheStore is for a store with no go cache methods, such as a test's double.
var errGoCacheStore = errors.New("this store cannot read go's build cache")

func init() {
	// scripts/test.sh runs it from SWARMDEV_BIN, with no frame, before a run's first file.
	register("_go-cache-trim", entry{run: goCacheTrim})
}

// goCacheTrim is the _go-cache-trim entry: it trims go's build cache as gocache.Trim says, reading
// go_cache_gb from the config file its one argument names, or its default when there is no such file. It
// prints one line when the cache or the disk called for a trim, and nothing otherwise. A config it
// cannot read trims nothing, since the user may have turned the trim off there.
func goCacheTrim(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, goCacheUsage)
	}
	limit, err := goCacheLimit(c.store, c.args[0])
	if err != nil {
		return c.die(1, "_go-cache-trim: "+err.Error())
	}
	st, ok := c.store.(iface.GoCacheStore)
	if !ok {
		return c.die(1, "_go-cache-trim: "+errGoCacheStore.Error())
	}
	dir, err := st.GoCacheDir()
	if err != nil {
		return c.die(1, "_go-cache-trim: "+err.Error())
	}
	line, err := gocache.Trim(st, dir, limit, clock.Real())
	if line != "" {
		_, _ = fmt.Fprintln(c.stdout, line)
	}
	if err != nil {
		return c.die(1, "_go-cache-trim: "+err.Error())
	}
	return 0
}

// goCacheLimit is go_cache_gb in the config file at path, or its default when no file is there.
func goCacheLimit(st iface.Store, path string) (int64, error) {
	text, err := st.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	cfg, _, err := config.Parse(path, text, os.Getenv(envUserHome))
	if err != nil {
		return 0, err
	}
	s, _ := cfg.Get(goCacheSetting)
	// config.Parse let only digits through, so the one error left is a number too long, read as the largest.
	n, _ := strconv.ParseInt(s.Value, 10, 64)
	return n, nil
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
