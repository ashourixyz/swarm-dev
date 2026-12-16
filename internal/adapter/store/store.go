// Package store is the one implementation of iface.Store: the files under .swarm/, the board's
// files and the files bin/swarm.sh hands the binary (the die file and the fields file), and a file
// bash names in an argument, such as .claude.json. It reads, lists, writes and removes them itself.
// It also says whether a pid runs, for a lock's holder.
// The programs it runs are python3 --version, for doctor's check of the Python bin/lib needs,
// uptime and getconf, for story --strict's check of the machine's load, and the project's make, as
// make -n <target>, for init's check of the make check target.
// It also runs bash on the plugin's scripts/build.sh --list, the release contract (stable_store.go).
package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fileMode is the mode of a frame file the store makes: the owner's alone, as mktemp makes them.
const fileMode = 0o600

// appendMode is the mode AppendLine makes a file with, before the umask, as bash's >> makes it.
const appendMode = 0o666

// exclusiveMode is the mode CreateExclusive makes a file with, before the umask, as the Python poll cache's
// lock opens its lock file.
const exclusiveMode = 0o644

// writeMode is the mode WriteFile makes a file with, before the umask, as Python's open(path, "w")
// makes it.
const writeMode = 0o666

// dirMode is the mode AppendLine makes a folder with, before the umask, as mkdir -p makes it. MkdirAll makes one with it too, as Python's os.makedirs does.
const dirMode = 0o777

// storeMake is the program HasMakeTarget runs, and storeMakeDryRun the flag that makes it print the
// target's commands and run none.
const (
	storeMake       = "make"
	storeMakeDryRun = "-n"
)

// tempPattern names WriteAtomic's temp file as Python's tempfile.mkstemp(suffix=".tmp") does: tmp, a
// random part, then .tmp, the suffix the pane-state readers skip.
const tempPattern = "tmp*.tmp"

// globMeta holds the bytes that make a level of a Glob pattern a pattern rather than a name: the three
// Python's glob takes as magic, and the backslash, which filepath.Match takes as an escape.
const globMeta = `*?[\`

// Files reads and writes .swarm/, the board's files and the files bin/swarm.sh hands the binary. It also lists and removes them.
type Files struct{}

var _ iface.Store = Files{}

// ReadFile returns all of path's bytes, or the error the read returned.
func (Files) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Stat returns path's file info, following a symlink. Its error wraps fs.ErrNotExist or
// fs.ErrPermission where the stat failed for that reason, so callers test it with errors.Is.
func (Files) Stat(path string) (fs.FileInfo, error) {
	return os.Stat(path)
}

// Lstat returns path's file info without following a last symlink, so a dangling symlink has one.
// Its error wraps fs.ErrNotExist or fs.ErrPermission as Stat's does.
func (Files) Lstat(path string) (fs.FileInfo, error) {
	return os.Lstat(path)
}

// RealPath returns the physical path `cd <dir> && pwd -P` prints, failing for a missing path or a
// file. As bash's cd does, it first takes dir's . and .. lexically, where the folder before each ..
// must exist; when that path is no folder, it takes dir as written, with each .. physical. Either way
// every symlink is then resolved. It differs from cd in two cases: a folder the caller may not enter,
// whose path it returns where cd fails, and a path that starts with exactly //, which it returns with
// one slash where pwd -P keeps two.
func (Files) RealPath(dir string) (string, error) {
	abs := dir
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		abs = wd + string(filepath.Separator) + dir
	}
	if logical, ok := lexicalPath(abs); ok && isDir(logical) {
		return filepath.EvalSymlinks(logical)
	}
	if !isDir(abs) {
		return "", fmt.Errorf("%s: not a folder", dir)
	}
	return filepath.EvalSymlinks(abs)
}

// lexicalPath takes abs's . and .. as words, not links, as bash's cd does before it changes folder.
// It fails where the path before a .. is not a folder, as cd then does.
func lexicalPath(abs string) (string, bool) {
	sep := string(filepath.Separator)
	kept := []string{}
	for _, part := range strings.Split(abs, sep) {
		switch part {
		case "", ".":
		case "..":
			if !isDir(sep + strings.Join(kept, sep)) {
				return "", false
			}
			if len(kept) > 0 {
				kept = kept[:len(kept)-1]
			}
		default:
			kept = append(kept, part)
		}
	}
	return sep + strings.Join(kept, sep), true
}

// isDir reports whether path, its symlinks followed, is a folder.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// AppendLine makes path's parent folders as mkdir -p does, then adds line and a newline to the end
// of path in one O_APPEND write, making the file if it is missing. It returns the error of the step
// that failed. The parent is path up to its last separator, not cleaned, so a .. after a symlink
// makes the folder the open then writes in, as mkdir -p does.
func (Files) AppendLine(path, line string) error {
	if err := os.MkdirAll(rawParent(path), dirMode); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, appendMode)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(line + "\n")
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// rawParent is path up to its last separator, with no . or .. taken away: "." for a bare name and
// the root for a name just under it.
func rawParent(path string) string {
	i := strings.LastIndexByte(path, filepath.Separator)
	switch {
	case i < 0:
		return "."
	case i == 0:
		return string(filepath.Separator)
	}
	return path[:i]
}

// WriteLine makes path hold line and a newline, and nothing else.
func (Files) WriteLine(path, line string) error {
	return os.WriteFile(path, []byte(line+"\n"), fileMode)
}

// AppendLines adds each line, with a newline, to the end of path, making the file if it is missing.
func (Files) AppendLines(path string, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(strings.Join(lines, "\n") + "\n")
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// Glob returns the paths under dir that pattern matches, sorted, as Python's
// sorted(glob.glob(os.path.join(glob.escape(dir), pattern))) lists them. dir is taken literally: a
// folder named with [, ], *, ? or \ is that folder, not a pattern. Each path is dir, a separator and
// the names each level matched, joined as os.path.join joins them and never cleaned, so a .. after a
// symlink in dir stays the folder it names. pattern is filepath.Match's syntax, and may name more than
// one level (*/x.jsonl). As in Python, a level of pattern that does not start with a dot matches no
// name that does, and a level with no *, ?, [ or \ is a name, found without listing its folder. No
// match, a missing dir or one that cannot be read gives no paths and no error. The one error is
// filepath.ErrBadPattern: for a malformed level, and for an empty, . or .. level, which no folder lists.
func (Files) Glob(dir, pattern string) ([]string, error) {
	levels := strings.Split(pattern, string(filepath.Separator))
	for _, level := range levels {
		if !wellFormed(level) || level == "" || level == "." || level == ".." {
			return nil, filepath.ErrBadPattern
		}
	}
	paths := []string{dir}
	for _, level := range levels {
		var next []string
		for _, base := range paths {
			next = append(next, globLevel(base, level)...)
		}
		paths = next
	}
	sort.Strings(paths)
	return paths, nil
}

// wellFormed reports whether filepath.Match takes level without filepath.ErrBadPattern. Match stops at
// the first part that fails to match and checks no part after it, so Match(level, "") passes x*[. This
// checks each part on its own: level split at each * outside a [ ] class, as Match's scanChunk splits
// it, a backslash keeping the byte after it.
func wellFormed(level string) bool {
	inClass, start := false, 0
	for i := 0; i < len(level); i++ {
		switch c := level[i]; {
		case c == '\\' && i+1 < len(level):
			i++
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '*' && !inClass:
			if !matchTakes(level[start:i]) {
				return false
			}
			start = i + 1
		}
	}
	return matchTakes(level[start:])
}

// matchTakes reports whether filepath.Match takes part, a level with no * outside a class, without
// filepath.ErrBadPattern: Match checks all of such a part, even once it fails to match.
func matchTakes(part string) bool {
	_, err := filepath.Match(part, "") // loose-match: ok only checks the caller's pattern is well formed
	return err == nil
}

// globLevel returns the paths in folder base that level, one level of a Glob pattern, matches: a name
// that exists, for a level that is a name, or each name in base that level matches, skipping a dot
// name unless level starts with a dot. A base that is no folder, or cannot be read, gives none.
func globLevel(base, level string) []string {
	if !strings.ContainsAny(level, globMeta) {
		path := joinRaw(base, level)
		if _, err := os.Lstat(path); err != nil {
			return nil
		}
		return []string{path}
	}
	list := base
	if list == "" {
		list = "."
	}
	entries, err := os.ReadDir(list)
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(level, ".") {
			continue
		}
		if ok, _ := filepath.Match(level, name); ok { // loose-match: ok level is a level of the caller's pattern, checked in Glob
			paths = append(paths, joinRaw(base, name))
		}
	}
	return paths
}

// joinRaw joins base and name as Python's os.path.join does: with one separator, none added after a
// base that ends in one, name alone after an empty base, and nothing cleaned.
func joinRaw(base, name string) string {
	switch {
	case base == "":
		return name
	case strings.HasSuffix(base, string(filepath.Separator)):
		return base + name
	}
	return base + string(filepath.Separator) + name
}

// ReadTail returns path's bytes from n before its end to the end, and the size the file had, as
// internal/sessiontail's LastWork and Ended read a session log from its end: the size
// is where a seek to the end lands, and the bytes run from max(size-n, 0) to the end the read finds,
// so a file that grows between the two gives more than n. A file shorter than n gives all of it, and
// an n of 0 or less gives none. Its error is the os error, which wraps fs.ErrNotExist for a missing
// path and fails a folder.
func (Files) ReadTail(path string, n int64) (tail []byte, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }() // the file is only read, so a failed close loses no byte
	if size, err = f.Seek(0, io.SeekEnd); err != nil {
		return nil, 0, err
	}
	if _, err = f.Seek(max(size-max(n, 0), 0), io.SeekStart); err != nil {
		return nil, 0, err
	}
	if tail, err = io.ReadAll(f); err != nil {
		return nil, 0, err
	}
	return tail, size, nil
}

// ReadFrom returns path's bytes past offset, as session_took reads a session log past the mark
// session_mark took: none for an offset at or past the end. Its error is the os error, which wraps
// fs.ErrNotExist for a missing path and fails a folder or an offset below 0, as Python's seek does.
func (Files) ReadFrom(path string, offset int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // the file is only read, so a failed close loses no byte
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(f)
}

// WalkFiles returns each regular file under dir, at any depth, dir itself included, whose name ends in
// suffix, mapped to its mtime: what the removed usage_estimate.py's
// glob.glob(os.path.join(glob.escape(dir), "**", "*"+suffix), recursive=True) lists, with
// os.path.getmtime of each. dir is taken literally, and each path is joined as Glob joins them. As in
// Python, a dot name below dir is skipped, a folder or file, and a folder below dir that cannot be
// read gives nothing. A symlink is stat'ed through for its mtime, and kept only when it names a
// regular file. Unlike Python, a symlink to a folder is not walked into, so a link loop cannot hold
// the walk. The one error is the os error for a dir that cannot be listed, a missing one included.
func (Files) WalkFiles(dir, suffix string) (map[string]time.Time, error) {
	list := dir
	if list == "" {
		list = "."
	}
	entries, err := os.ReadDir(list)
	if err != nil {
		return nil, err
	}
	files := map[string]time.Time{}
	walkEntries(dir, entries, suffix, files)
	return files, nil
}

// walkEntries adds to files each regular file in entries, folder base's listing, whose name ends in
// suffix, and walks each folder in it the same way, skipping dot names and folders it cannot list.
func walkEntries(base string, entries []os.DirEntry, suffix string, files map[string]time.Time) {
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := joinRaw(base, name)
		if e.IsDir() {
			if sub, err := os.ReadDir(path); err == nil {
				walkEntries(path, sub, suffix, files)
			}
			continue
		}
		if !strings.HasSuffix(name, suffix) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			files[path] = info.ModTime()
		}
	}
}

// ReadDir returns path's entries sorted by name, dot names included, as Python's os.listdir and
// os.walk list a folder. Each entry's type is the entry's own, so a symlink to a folder is a symlink,
// never followed. On an error it returns no entries and the *fs.PathError the os gave, so errors.Is
// tells syscall.ENOENT (a missing path) and syscall.ENOTDIR (a file) apart.
func (Files) ReadDir(path string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// IsFile reports whether path, its symlinks followed, is a regular file, as Python's os.path.isfile
// does: false for a folder, a missing path or one that cannot be stat'ed. A caller that must tell those
// apart uses Stat, which returns the error.
func (Files) IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// MkdirAll makes path and each missing folder above it, as mkdir -p and Python's
// os.makedirs(exist_ok=True) do, 0777 before the umask. A path that is already a folder is no error;
// one that is a file is. It returns the os error, so errors.Is tells fs.ErrPermission apart.
func (Files) MkdirAll(path string) error {
	return os.MkdirAll(path, dirMode)
}

// WriteAtomic makes path hold data and nothing else, so a reader sees the old file or the new one,
// never a part of either. As Python's gh_cache.put does, it writes a temp file (0600, named by
// tempPattern) in path's own folder, which must exist, then renames it over path. When any step
// fails it removes the temp file, leaves path as it was and returns the step's os error, joined with
// the remove's error if that fails too.
func (Files) WriteAtomic(path string, data []byte) (err error) {
	f, err := os.CreateTemp(rawParent(path), tempPattern)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(f.Name()); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
	}()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// WriteFile makes path hold data and nothing else, as Python's open(path, "w") and one write do: it
// truncates path, following a symlink as the open does, or makes it 0666 before the umask. It
// returns the os error, so errors.Is tells fs.ErrNotExist and fs.ErrPermission apart.
func (Files) WriteFile(path string, data []byte) error {
	return os.WriteFile(path, data, writeMode)
}

// WriteFilePerm makes path hold data and nothing else, as cp and a shell's > do: a new file is made
// with perm before the umask, as open(2) makes it, so a copy gets its template's mode as cp gives it;
// a file already there is truncated, following a symlink as the open does, and keeps its mode. Chmod
// would set an exact mode, which differs from cp's under any umask but 022. It returns the os error.
func (Files) WriteFilePerm(path string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(path, data, perm)
}

// Chmod sets path's permission bits to mode, following a symlink, as chmod(1) with an octal mode
// does: the umask plays no part. It returns the os error.
func (Files) Chmod(path string, mode fs.FileMode) error {
	return os.Chmod(path, mode)
}

// MkdirTemp makes a new folder at 0700 in dir, named pattern with its last * taken by a random
// string, and returns its path, as mktemp -d does. An empty dir is os.TempDir: $TMPDIR, or /tmp
// when that is unset or empty, as ${TMPDIR:-/tmp} gives. It returns the os error.
func (Files) MkdirTemp(dir, pattern string) (string, error) {
	return os.MkdirTemp(dir, pattern)
}

// KeepMeta gives dest src's permission bits and times, as handover's copy (internal/handover) does after its write:
// os.chmod(dest, st.st_mode & 0o777), then os.utime(dest, ns=(st.st_atime_ns, st.st_mtime_ns)), with
// st from os.stat(src). All three follow symlinks. The times are kept to the nanosecond where dest's
// file system keeps them. It stops at the first step that fails and returns its os error, or
// errNoAccessTime, before any change, for a stat with no access time it can read.
func (Files) KeepMeta(src, dest string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	atime, err := accessTime(info)
	if err != nil {
		return err
	}
	if err := os.Chmod(dest, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dest, atime, info.ModTime())
}

// Rename moves the file oldpath to newpath, as Python's os.replace does: rename(2), which takes the
// place of a file at newpath in one step, so a reader sees the old file or the new one. It returns the
// os error, an *os.LinkError naming both paths.
func (Files) Rename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}

// Remove deletes the file or symlink path, as Python's os.remove does, and never a folder, which
// os.Remove would take when empty. It returns the os error, so errors.Is tells fs.ErrNotExist apart.
func (Files) Remove(path string) error {
	if err := syscall.Unlink(path); err != nil {
		return &fs.PathError{Op: "remove", Path: path, Err: err}
	}
	return nil
}

// CreateExclusive makes path holding data, as the Python poll cache's lock makes a lock file: an open with
// O_CREAT|O_EXCL, 0644 before the umask, then one write. The open fails when path is there in any
// form, a dangling symlink too, with an error wrapping fs.ErrExist, and leaves it as it was. When
// the write or the close fails it removes path again and returns that error, joined with the
// remove's error if that fails too.
func (Files) CreateExclusive(path string, data []byte) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, exclusiveMode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(path); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
	}()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// MakeDir makes the folder path, 0777 before the umask, with one mkdir(2), as perl's mkdir made
// state_lock's lock (bin/lib/board.sh): it fails when anything is at path, a dangling symlink too,
// with an error wrapping fs.ErrExist, so of two callers at once exactly one makes it. It makes no
// parent, and returns the os error.
func (Files) MakeDir(path string) error {
	return os.Mkdir(path, dirMode)
}

// RemoveDir deletes the folder path when it is empty, as Python's os.rmdir does, and never a file
// or a folder that holds anything. It returns the os error, so errors.Is tells fs.ErrNotExist apart.
func (Files) RemoveDir(path string) error {
	if err := syscall.Rmdir(path); err != nil {
		return &fs.PathError{Op: "rmdir", Path: path, Err: err}
	}
	return nil
}

// RemoveAll deletes path and everything under it, as rm -rf does: nil when nothing is at path, and a
// symlink is removed, never followed. It returns the os error for anything it cannot remove.
func (Files) RemoveAll(path string) error {
	return os.RemoveAll(path)
}

// Alive reports whether process pid runs, as the Python ci_gate's alive does: a signal 0 that finds it, or
// is refused because another user owns it. It is false for a pid of 0 or less, which kill would
// take as a process group, and for one past the largest pid_t, which Python's os.kill refuses with
// an OverflowError and Go's syscall would cut down to another pid.
func (Files) Alive(pid int) bool {
	if pid <= 0 || pid > math.MaxInt32 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// PythonVersion runs python3 from PATH with --version, stdin closed, and gives what it printed on
// stdout and stderr (Python 2 printed its version on stderr). python3 is killed once bound passes, and
// its output is read for at most bound after that. The error is for a python3 that could not start,
// that failed, or that bound cut short.
func (Files) PythonVersion(bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "--version")
	cmd.WaitDelay = bound
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// MachineLoad runs uptime, with LC_ALL=C so its numbers have a point, and then getconf
// _NPROCESSORS_ONLN, each from PATH with stdin closed, and gives what each printed on stdout. Both are
// killed once bound passes from the call, and each one's output is read for at most bound after that.
// A program that could not start, that failed, or that bound cut short gives "".
func (Files) MachineLoad(bound time.Duration) (uptime, cores string) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	up := exec.CommandContext(ctx, "uptime")
	up.Env = append(os.Environ(), "LC_ALL=C")
	n := exec.CommandContext(ctx, "getconf", "_NPROCESSORS_ONLN")
	return outputOrNone(up, bound), outputOrNone(n, bound)
}

// outputOrNone runs cmd and gives its stdout, or "" when it failed in any way. Its output is read for
// at most wait after cmd's context ends.
func outputOrNone(cmd *exec.Cmd, wait time.Duration) string {
	cmd.WaitDelay = wait
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// HasMakeTarget runs make -n target from PATH in dir, as init's within "${INIT_WAIT}" make -n check
// does, with stdin, stdout and stderr on /dev/null. make runs in a process group of its own, and once
// bound passes that whole group is sent SIGKILL, as within kills its group, so a program make started
// cannot outlive it. It reports whether make exited 0 within bound: false past the bound, for a make
// that could not start, and for one that failed.
func (Files) HasMakeTarget(dir, target string, bound time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, storeMake, storeMakeDryRun, target)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd.Run() == nil && ctx.Err() == nil
}
