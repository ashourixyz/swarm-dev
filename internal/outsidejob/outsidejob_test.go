package outsidejob

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	testID     = "swarm-dev@swarm-dev-pre"
	testRecord = "/r/installed_plugins.json"
)

// lookup is a Lookup over env.
func lookup(env map[string]string) Lookup {
	return func(name string) (string, bool) { v, ok := env[name]; return v, ok }
}

// texts are the job's files for one system, joined.
func texts(t *testing.T, mac bool, env map[string]string) string {
	t.Helper()
	files, err := Files(mac, lookup(env), testID, testRecord)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for i, f := range files {
		if want := JobFiles(mac, env["HOME"])[i]; f.Path != want {
			t.Errorf("file %d is %s, want %s", i, f.Path, want)
		}
		all += f.Text
	}
	return all
}

// If the environment were passed whole, or PATH kept a part it must not, this goes red.
func TestFilesEnvironment(t *testing.T) {
	env := map[string]string{
		"HOME": "/h", "GH_TOKEN": "s3cret", "MADE_UP": "m4de", "SWARM_PROJECTS": "", "DISPLAY": ":0",
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1/bus",
		"PATH": "/p/bin/gh-shim:/usr/bin::rel/bin:/h/.claude/plugins/cache/m/swarm-dev/1/bin:.:/q/gh-shim/:/h/gh-shims:/bin:" +
			"/h/.claude/plugins/cache/",
	}
	want := []string{"HOME=/h", "PATH=/usr/bin:/h/gh-shims:/bin", "SWARM_PROJECTS=", "DISPLAY=:0", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1/bus"}
	if got := Env(lookup(env)); !slices.Equal(got, want) {
		t.Errorf("Env:\n got %q\nwant %q", got, want)
	}
	if got, want := Env(lookup(map[string]string{"HOME": "/h", "PATH": "bin"})), []string{"HOME=/h", "PATH="}; !slices.Equal(got, want) {
		t.Errorf("Env with no part of PATH left: %q, want %q", got, want)
	}
	for _, mac := range []bool{true, false} {
		text := texts(t, mac, env)
		for _, not := range []string{"GH_TOKEN", "s3cret", "MADE_UP", "m4de", "gh-shim:", "gh-shim/", "plugins/cache", "rel/bin", "::"} {
			if strings.Contains(text, not) {
				t.Errorf("mac %t: the job's text holds %q:\n%s", mac, not, text)
			}
		}
		for _, v := range want {
			name, value, _ := strings.Cut(v, "=")
			if !strings.Contains(text, name) || !strings.Contains(text, value) {
				t.Errorf("mac %t: the job's text does not hold %s:\n%s", mac, v, text)
			}
		}
	}
}

// plistStrings is the text of each <string> in an XML text, as an XML parser reads it.
func plistStrings(t *testing.T, text string) []string {
	t.Helper()
	var doc struct {
		Strings []string `xml:"dict>string"`
		Args    []string `xml:"dict>array>string"`
		Env     []string `xml:"dict>dict>string"`
	}
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("no XML: %v\n%s", err, text)
	}
	return slices.Concat(doc.Strings, doc.Args, doc.Env)
}

// If a value lost an escape, a HOME with a character that the format gives a meaning goes red. The
// systemd lines are written out as systemd's load-fragment.c reads them: the program's path unquoted
// with no variable in it, the arguments with $$ for $, and WorkingDirectory as it is but for %%.
func TestFilesEscape(t *testing.T) {
	for _, c := range []struct{ home, dir, word string }{
		{"/h/a b & <c>", "/h/a b & <c>", "/h/a b & <c>"},
		{`/h/%h $x "q" \`, `/h/%%h $x "q" \`, `/h/%%h $x \"q\" \\`},
	} {
		env := map[string]string{"HOME": c.home, "PATH": "/bin"}
		want := []string{Label, c.home, c.home + "/.swarm/outside-check/swarm", "_outside-run", testID, testRecord, c.home, "/bin"}
		if got := plistStrings(t, texts(t, true, env)); !slices.Equal(got, want) {
			t.Errorf("the plist's strings:\n got %q\nwant %q", got, want)
		}
		unit := "[Unit]\nDescription=swarm-dev's check outside any session\n\n[Service]\nType=oneshot\n" +
			"WorkingDirectory=" + c.dir + "/\n" +
			`Environment="HOME=` + c.word + "\"\nEnvironment=\"PATH=/bin\"\n" +
			`ExecStart="` + c.word + `/.swarm/outside-check/swarm" "_outside-run" "` + testID + `" "` + testRecord + "\"\n"
		if got := texts(t, false, env); got != unit+timer {
			t.Errorf("the units:\n got %s\nwant %s", got, unit+timer)
		}
	}
	files, err := Files(false, lookup(map[string]string{"HOME": "/h", "PATH": "/bin"}), testID, `/r/$x ${y} %z "\`)
	if err != nil {
		t.Fatal(err)
	}
	if want := ` "/r/$$x $${y} %%z \"\\"` + "\n"; !strings.HasSuffix(files[0].Text, want) {
		t.Errorf("ExecStart's last word is not %q:\n%s", want, files[0].Text)
	}
}

// If Files dropped its refusal of a control character, or named the value, a case goes red.
func TestFilesRefuse(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		id   string
		want string
	}{
		{"a newline in HOME", map[string]string{"HOME": "/s3cret\nExecStart=/x"}, testID, "the program's path holds"},
		{"a newline in a variable", map[string]string{"HOME": "/h", "DISPLAY": "s3cret\n"}, testID, "DISPLAY holds"},
		{"another control character", map[string]string{"HOME": "/h", "PATH": "/s3cret\x1b"}, testID, "PATH holds"},
		{"bytes that are not UTF-8", map[string]string{"HOME": "/h", "GH_CONFIG_DIR": "/s3cret\xff"}, testID, "GH_CONFIG_DIR holds"},
		{"a newline in the id", map[string]string{"HOME": "/h"}, "s3cret\n", "the plugin's id holds"},
		{"no PATH", map[string]string{"HOME": "/h"}, testID, "PATH names no folder"},
		{"a PATH with no part left", map[string]string{"HOME": "/h", "PATH": "/s3cret/gh-shim::bin"}, testID, "PATH names no folder"},
		{"no HOME", nil, testID, "HOME is not an absolute path"},
		{"a relative HOME", map[string]string{"HOME": "s3cret"}, testID, "HOME is not an absolute path"},
	} {
		for _, mac := range []bool{true, false} {
			files, err := Files(mac, lookup(c.env), c.id, testRecord)
			if files != nil || err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s, mac %t: %v, %v; want no file and %q alone", c.name, mac, files, err, c.want)
			}
		}
	}
}

// state is each path under root with its mode, and its text or its symlink's target.
func state(t *testing.T, root string) []string {
	t.Helper()
	var all []string
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		holds := ""
		switch {
		case e.Type() == fs.ModeSymlink:
			holds, err = os.Readlink(path)
		case e.Type().IsRegular():
			var b []byte
			b, err = os.ReadFile(path)
			holds = string(b)
		}
		all = append(all, info.Mode().String()+" "+strings.TrimPrefix(path, root)+" "+holds)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// must fails the test on any error.
func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// writes are this package's writes, by name.
var writes = map[string]func(home string) error{
	"the program":       func(home string) error { return WriteProgram(store.Files{}, home, []byte("new")) },
	"the last-run file": func(home string) error { return WriteRun(store.Files{}, home, Run{}) },
	"the job's files": func(home string) error {
		return WriteFiles(store.Files{}, home, []File{{Path: JobFiles(true, home)[0], Text: "new"}})
	},
}

// If a write followed a symlink, took an unsafe folder or changed its mode, a case goes red.
func TestWritesKeepOutside(t *testing.T) {
	for _, c := range []struct {
		name   string
		set    func(home, outside string) error
		unsafe string // the folder below home that each write refuses
	}{
		{"~/.swarm is a symlink", func(home, outside string) error { return os.Symlink(outside, filepath.Join(home, ".swarm")) }, ".swarm"},
		{"its folder is a symlink", func(home, outside string) error {
			return errors.Join(os.Mkdir(filepath.Join(home, ".swarm"), 0o755), os.Symlink(outside, Folder(home)))
		}, ".swarm/outside-check"},
		{"~/.swarm is a file", func(home, _ string) error { return os.WriteFile(filepath.Join(home, ".swarm"), nil, 0o600) }, ".swarm"},
		{"others can write ~/.swarm", func(home, _ string) error {
			return errors.Join(os.Mkdir(filepath.Join(home, ".swarm"), 0o755), os.Chmod(filepath.Join(home, ".swarm"), 0o757))
		}, ".swarm"},
		{"the group can write its folder", func(home, _ string) error {
			return errors.Join(os.MkdirAll(Folder(home), 0o755), os.Chmod(Folder(home), 0o770))
		}, ".swarm/outside-check"},
	} {
		for name, write := range writes {
			t.Run(c.name+", "+name, func(t *testing.T) {
				root := t.TempDir()
				home, outside := filepath.Join(root, "home"), filepath.Join(root, "outside")
				must(t, os.Mkdir(home, 0o755), os.Mkdir(outside, 0o755), os.WriteFile(filepath.Join(outside, "swarm"), []byte("old"), 0o644), c.set(home, outside))
				before := state(t, root)
				err := write(home)
				if unsafe := filepath.Join(home, c.unsafe) + " is not safe"; err == nil || !strings.Contains(err.Error(), unsafe) {
					t.Errorf("the write gave %v, want %q", err, unsafe)
				}
				if after := state(t, root); !slices.Equal(after, before) {
					t.Errorf("the write changed\n %q\nto\n %q", before, after)
				}
				if _, err := ReadRun(store.Files{}, home); err == nil || !strings.Contains(err.Error(), "not safe") {
					t.Errorf("ReadRun gave %v, want the same refusal", err)
				}
			})
		}
	}
}

// If WriteFiles made a scheduler's folder that others can write, or took one, a case goes red. Each
// system's files go below home, whatever machine this runs on.
func TestSchedulerFolders(t *testing.T) {
	files := func(mac bool, home string) []File {
		got, err := Files(mac, lookup(map[string]string{"HOME": home, "PATH": "/bin"}), testID, testRecord)
		must(t, err)
		return got
	}
	for _, c := range []struct {
		mac    bool
		levels []string
	}{{true, []string{"Library", "Library/LaunchAgents"}}, {false, []string{".config", ".config/systemd", ".config/systemd/user"}}} {
		home := t.TempDir()
		must(t, WriteFiles(store.Files{}, home, files(c.mac, home)))
		for _, level := range c.levels {
			dir := filepath.Join(home, level)
			if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("%s: %v, %v; want it made at 0700", dir, info, err)
			}
			must(t, os.Chmod(dir, 0o775))
			before := state(t, home)
			if err := WriteFiles(store.Files{}, home, files(c.mac, home)); err == nil || !strings.Contains(err.Error(), level+" is not safe to use: other users can write") {
				t.Errorf("WriteFiles with %s at 0775: %v, want it refused and named", level, err)
			}
			if after := state(t, home); !slices.Equal(after, before) {
				t.Errorf("a refusal changed\n %q\nto\n %q", before, after)
			}
			must(t, os.Chmod(dir, 0o755))
		}
		must(t, WriteFiles(store.Files{}, home, files(c.mac, home)))
	}
	home, dotfiles := t.TempDir(), t.TempDir()
	must(t, os.Symlink(dotfiles, filepath.Join(home, ".config")), os.Chmod(dotfiles, 0o755), WriteFiles(store.Files{}, home, files(false, home)))
	must(t, os.Chmod(dotfiles, 0o777))
	if err := WriteFiles(store.Files{}, home, files(false, home)); err == nil || !strings.Contains(err.Error(), "not safe") {
		t.Errorf("WriteFiles through a symlink to a folder others can write: %v, want it refused", err)
	}
}

// otherOwner is the store, with path owned by another user.
type otherOwner struct {
	store.Files
	path string
}

func (s otherOwner) Owned(path string) (bool, error) { return path != s.path, nil }

// If CheckFolder took a folder another user owns, or a write did not ask it, this goes red.
func TestAnotherUsersFolder(t *testing.T) {
	home := t.TempDir()
	must(t, WriteRun(store.Files{}, home, Run{}), CheckFolder(store.Files{}, home))
	before := state(t, home)
	for _, dir := range folders(home) {
		st := otherOwner{path: dir}
		for name, err := range map[string]error{"CheckFolder": CheckFolder(st, home), "WriteProgram": WriteProgram(st, home, nil)} {
			if err == nil || !strings.Contains(err.Error(), dir+" is not safe to use: another user owns it") {
				t.Errorf("%s with another user's %s: %v, want it refused and named", name, dir, err)
			}
		}
	}
	if after := state(t, home); !slices.Equal(after, before) {
		t.Errorf("a refusal changed\n %q\nto\n %q", before, after)
	}
}

// If a write went through a symlink at its path, or left another mode or a temp file, this goes red.
func TestWritesReplaceASymlink(t *testing.T) {
	root := t.TempDir()
	home, outside := filepath.Join(root, "home"), filepath.Join(root, "outside")
	must(t, os.Mkdir(home, 0o755), os.WriteFile(outside, []byte("old"), 0o644))
	must(t, WriteProgram(store.Files{}, home, []byte("first")))
	for path, want := range map[string]string{filepath.Dir(Folder(home)): "drwx------", Folder(home): "drwx------"} {
		if info, err := os.Lstat(path); err != nil || info.Mode().String() != want {
			t.Errorf("%s: %v, %v; want the mode %s", path, info, err, want)
		}
	}
	job := JobFiles(true, home)[0]
	must(t, os.MkdirAll(filepath.Dir(job), 0o755), os.Remove(Program(home)))
	for _, path := range []string{Program(home), RunFile(home), job} {
		must(t, os.Symlink(outside, path))
	}
	must(t, WriteProgram(store.Files{}, home, []byte("new")), WriteRun(store.Files{}, home, Run{}),
		WriteFiles(store.Files{}, home, []File{{job, "new"}}))
	for path, want := range map[string]string{outside: "-rw-r--r--", Program(home): "-rwx------", RunFile(home): "-rw-------", job: "-rw-------"} {
		if info, err := os.Lstat(path); err != nil || info.Mode().String() != want {
			t.Errorf("%s: %v, %v; want the mode %s", path, info, err, want)
		}
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "old" {
		t.Errorf("the symlinks' target holds %q, %v; want it as it was", b, err)
	}
	for dir, want := range map[string]int{Folder(home): 2, filepath.Dir(job): 1} {
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != want {
			t.Errorf("%s holds %v, %v; want %d files", dir, entries, err, want)
		}
	}
}

// If a run read back another than the one written, or none read as a run, this goes red.
func TestRunRoundTrip(t *testing.T) {
	home := t.TempDir()
	if _, err := ReadRun(store.Files{}, home); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadRun with no file: %v, want fs.ErrNotExist", err)
	}
	began := time.Date(2026, 12, 31, 23, 59, 0, 0, time.FixedZone("", 3600))
	for _, c := range []struct{ whole, wantWhole time.Time }{{}, {began.Add(-time.Hour), began.Add(-time.Hour)}} {
		must(t, WriteRun(store.Files{}, home, Run{Began: began, Whole: c.whole, Missed: []string{"/a: gone", "/b\n: \x1b[1mtimed out"}}))
		got, err := ReadRun(store.Files{}, home)
		if err != nil || !got.Began.Equal(began) || !got.Whole.Equal(c.wantWhole) || got.Whole.IsZero() != c.whole.IsZero() ||
			!slices.Equal(got.Missed, []string{"/a: gone", "/b :  [1mtimed out"}) {
			t.Errorf("ReadRun = %+v, %v", got, err)
		}
	}
	must(t, WriteRun(store.Files{}, home, Run{Began: began}))
	if got, err := ReadRun(store.Files{}, home); err != nil || len(got.Missed) != 0 {
		t.Errorf("ReadRun = %+v, %v; want nothing missed", got, err)
	}
	for _, text := range []string{"", "2026-12-31T00:00:00Z\n", "x\tnone\n"} {
		must(t, os.WriteFile(RunFile(home), []byte(text), 0o600))
		if got, err := ReadRun(store.Files{}, home); err == nil || !strings.Contains(err.Error(), RunFile(home)) {
			t.Errorf("ReadRun of %q = %+v, %v; want an error that names the file", text, got, err)
		}
	}
}
