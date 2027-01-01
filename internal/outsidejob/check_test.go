package outsidejob

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If CheckScheduler made a folder, took one that WriteFiles refuses, or called a symlink that leads nowhere
// a folder that is only missing, a case goes red.
func TestCheckScheduler(t *testing.T) {
	const level = ".config/systemd"
	for _, c := range []struct {
		name string
		set  func(dir string) error
		want string // in the error; "" is none
		gone bool   // the error wraps fs.ErrNotExist
	}{
		{"every folder there", func(dir string) error { return os.MkdirAll(filepath.Join(dir, "user"), 0o755) }, "", false},
		{"a folder missing", func(dir string) error { return os.Mkdir(dir, 0o755) }, level + "/user", true},
		{"others can write one", func(dir string) error {
			return errors.Join(os.MkdirAll(filepath.Join(dir, "user"), 0o755), os.Chmod(dir, 0o777))
		}, level + " is not safe to use: other users can write", false},
		{"a symlink to nowhere", func(dir string) error { return os.Symlink("nowhere", dir) }, level + " is not safe to use", false},
		{"a file", func(dir string) error { return os.WriteFile(dir, nil, 0o600) }, level + " is not safe to use", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, err := filepath.EvalSymlinks(t.TempDir())
			must(t, err, os.Mkdir(filepath.Join(home, ".config"), 0o755), c.set(filepath.Join(home, level)))
			before := state(t, home)
			err = CheckScheduler(store.Files{}, home, JobFiles(false, home)[0])
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), filepath.Join(home, c.want)) {
				t.Errorf("CheckScheduler gave %v, want %q", err, c.want)
			}
			if gone := errors.Is(err, fs.ErrNotExist); gone != c.gone {
				t.Errorf("%v wraps fs.ErrNotExist: %t, want %t", err, gone, c.gone)
			}
			if after := state(t, home); !slices.Equal(after, before) {
				t.Errorf("the check changed\n %q\nto\n %q", before, after)
			}
		})
	}
}

// If JobLinks named another folder than the one systemd links a timers.target unit in, this goes red.
func TestJobLinks(t *testing.T) {
	want := []string{"/h/.config/systemd/user/timers.target.wants/swarm-dev.outside-check.timer"}
	if got := JobLinks(false, "/h"); !slices.Equal(got, want) {
		t.Errorf("JobLinks for systemd: %q, want %q", got, want)
	}
	if got := JobLinks(true, "/h"); got != nil {
		t.Errorf("JobLinks for launchd: %q, want none", got)
	}
}
