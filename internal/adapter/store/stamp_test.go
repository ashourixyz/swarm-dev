package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// If CreateTemp gave two calls one name, or wrote over a file that was there, two stops keeping a
// step at once would write to one file, and one could change the step the other had dated and
// renamed into place. If it made the file readable by others, or away from path's folder, it would
// differ from mktemp: this goes red.
func TestCreateTempMakesANewFileEachCall(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stop-step")
	var names []string
	for _, data := range []string{"story a\n", "story b\n"} {
		name, err := (Files{}).CreateTemp(path, []byte(data))
		if err != nil {
			t.Fatalf("CreateTemp(%s) = %v, want nil", path, err)
		}
		if filepath.Dir(name) != dir || !strings.HasPrefix(filepath.Base(name), "stop-step.") {
			t.Errorf("CreateTemp gave %s, want a stop-step.<random> beside %s", name, path)
		}
		got, err := os.ReadFile(name)
		if err != nil || string(got) != data {
			t.Errorf("%s holds %q, %v; want %q", name, got, err, data)
		}
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != fileMode {
			t.Errorf("%s has mode %v, %v; want %v", name, info.Mode().Perm(), err, os.FileMode(fileMode))
		}
		names = append(names, name)
	}
	if names[0] == names[1] {
		t.Errorf("two CreateTemp calls both gave %s", names[0])
	}
}

// If CreateTemp made a file in a folder that is not there, or gave a name with its error, Keep would
// try to date and rename a file that does not exist: this goes red.
func TestCreateTempMissingFolderFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "stop-step")
	if name, err := (Files{}).CreateTemp(path, []byte("x\n")); err == nil || name != "" {
		t.Errorf("CreateTemp(%s) = %q, %v; want \"\" and an error", path, name, err)
	}
}

// If SetModTime set only the modification time, or set the link and not the file it names, lead-stop's
// kept step would carry the wrong date: this goes red.
func TestSetModTimeSetsBothTimesThroughALink(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "stop-step")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(file, []byte("story x\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	want := time.Unix(1700000000, 0)
	if err := (Files{}).SetModTime(link, want); err != nil {
		t.Fatalf("SetModTime(%s) = %v, want nil", link, err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	atime, err := accessTime(info)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(want) || !atime.Equal(want) {
		t.Errorf("after SetModTime the file's mtime is %v and atime %v; want both %v", info.ModTime(), atime, want)
	}
}

// If SetModTime made a missing file or hid the os error, keep_step's best effort would not see that
// it kept nothing: this goes red.
func TestSetModTimeMissingFileFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	if err := (Files{}).SetModTime(path, time.Unix(1700000000, 0)); !os.IsNotExist(err) {
		t.Errorf("SetModTime(%s) = %v, want a not-exist error", path, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("SetModTime made %s", path)
	}
}
