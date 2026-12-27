package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.GoCacheStore = Files{}

const (
	goCacheVar  = "GOCACHE"
	goEnvVar    = "GOENV"
	goOff       = "off" // GOCACHE's and GOENV's word for none
	goDiskBlock = 512   // the bytes of one of stat's blocks
)

// GoCacheDir follows go's own order (cmd/go's cache.DefaultDir and cfg.Getenv): GOCACHE in the
// environment, then in the file go env -w writes, then go-build in the user's cache folder. It leaves
// out GOROOT/go.env, which a Go release sets no GOCACHE in.
func (Files) GoCacheDir() (string, error) {
	dir := os.Getenv(goCacheVar)
	if dir == "" {
		dir = goEnvFileValue(goCacheVar)
	}
	if dir == "" {
		user, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(user, "go-build"), nil
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("GOCACHE is '" + dir + "', not an absolute path")
	}
	return dir, nil
}

// goEnvFileValue is name's value in go's env file, GOENV or go/env in the user's config folder: its last
// name=value line, or "" when there is no file or no such line.
func goEnvFileValue(name string) string {
	file := os.Getenv(goEnvVar)
	if file == goOff {
		return ""
	}
	if file == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		file = filepath.Join(dir, "go", "env")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	value := ""
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, name+"="); ok {
			value = v
		}
	}
	return value
}

// GoCacheEntries lists the cache's folders one level down, as go's trimSubdir does.
func (f Files) GoCacheEntries(dir string) ([]iface.GoCacheEntry, error) {
	var out []iface.GoCacheEntry
	var first error
	keep := func(err error) {
		if first == nil && !errors.Is(err, fs.ErrNotExist) {
			first = err
		}
	}
	top, err := os.ReadDir(dir)
	if err != nil {
		keep(err)
		return nil, first
	}
	for _, sub := range top {
		if !sub.IsDir() || !isHexPair(sub.Name()) {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(dir, sub.Name()))
		if err != nil {
			keep(err)
		}
		for _, d := range entries {
			if !strings.HasSuffix(d.Name(), "-a") && !strings.HasSuffix(d.Name(), "-d") {
				continue
			}
			e, err := f.goCacheEntry(filepath.Join(dir, sub.Name(), d.Name()), d)
			if err != nil {
				keep(err)
				continue
			}
			out = append(out, e)
		}
	}
	return out, first
}

// goCacheEntry is the entry at path; an executable's folder has the size of all it holds.
func (f Files) goCacheEntry(path string, d fs.DirEntry) (iface.GoCacheEntry, error) {
	info, err := d.Info()
	if err != nil {
		return iface.GoCacheEntry{}, err
	}
	e := iface.GoCacheEntry{Path: path, Bytes: info.Size(), Used: info.ModTime()}
	if st, ok := diskStat(info); ok {
		e.Bytes = st.Blocks * goDiskBlock
	}
	if d.IsDir() {
		kb, err := f.DiskKB(path)
		if err != nil {
			return iface.GoCacheEntry{}, err
		}
		e.Bytes = kb * 1024
	}
	return e, nil
}

// isHexPair reports whether name is two lower-case hex digits, as the cache names its folders.
func isHexPair(name string) bool {
	return len(name) == 2 && strings.Trim(name, "0123456789abcdef") == ""
}

// DiskFree asks statfs(2) for the blocks a user with no special rights can still take.
func (Files) DiskFree(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, &fs.PathError{Op: "statfs", Path: path, Err: err}
	}
	return int64(uint64(st.Bavail) * uint64(st.Bsize)), nil
}
