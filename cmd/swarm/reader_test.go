package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerRun runs the binary's table with args, as main does, under a frame whose home is home, and
// gives the exit code, stdout and stderr.
func readerRun(home string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: home, project: "/proj", board: "/proj/docs"}}
	return run(entries, args, c), out.String(), errs.String()
}

// readerHome makes a plugin root whose .claude-plugin/plugin.json holds text, and returns it.
func readerHome(t *testing.T, text string) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude-plugin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude-plugin", "plugin.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// If the form stopped reading plugin.json under the frame's home, kept the owner's case, printed a
// line where plugin_repo printed none, or turned the exit codes round, a row goes red. Each row's
// exit code and stdout are what bash's plugin_repo gave on the same plugin.json, recorded before the
// port deleted its Python (internal/plugin/testdata/repo/answers holds the JSON texts' answers; the
// missing file and the folder were run the same day): bash's callers read only the exit code and
// stdout.
func TestReaderPluginRepo(t *testing.T) {
	missing := t.TempDir()
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, ".claude-plugin", "plugin.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, home, out string
		code            int
	}{
		{"naming the repo, in an object, mixed case", readerHome(t, `{"repository": {"type": "git", "url": "git+https://github.com/Acme/Widgets.git"}}`), "acme/widgets\n", 0},
		{"no plugin.json", missing, "", 1},
		{"a folder in plugin.json's place", folder, "", 1},
		{"not JSON", readerHome(t, `{"repository": "https://github.com/o/r"`), "", 1},
		{"no repository", readerHome(t, `{"name": "x"}`), "", 1},
		{"a URL that is not GitHub's", readerHome(t, `{"repository": "https://gitlab.com/o/r"}`), "", 1},
	} {
		code, out, errs := readerRun(tc.home, "_reader", "plugin-repo")
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// If a run with an argument after the form, or a frame with no home, read a plugin.json (the cwd's,
// for an empty home), or if _reader ran with no frame, a row goes red: each must stop in one line
// with exitUsage and print nothing on stdout.
func TestReaderRefusals(t *testing.T) {
	home := readerHome(t, `{"repository": "https://github.com/o/r"}`)
	var noFrame, noFrameErr strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &noFrame, stderr: &noFrameErr, store: store.Files{}}
	code := run(entries, []string{"_reader", "plugin-repo"}, c)
	// Written out here, not taken from the code, so a change there goes red.
	if want := "swarm: _reader needs the frame bin/swarm.sh sets up: run it through bin/swarm.sh\n"; code != exitUsage || noFrame.String() != "" || noFrameErr.String() != want {
		t.Errorf("no frame: code %d, stdout %q, stderr %q; want %d, nothing, %q", code, noFrame.String(), noFrameErr.String(), exitUsage, want)
	}
	// The forms the two lines list are the table's, each form registered from its own file, so a new
	// form edits no line here. They must be its names, sorted, joined by ", ".
	forms := readerFormNames()
	if names := strings.Split(forms, ", "); len(names) != len(readerForms) || !slices.IsSorted(names) {
		t.Errorf("readerFormNames() = %q; want the table's %d names, sorted, joined by \", \"", forms, len(readerForms))
	}
	for _, tc := range []struct {
		name, home string
		args       []string
		want       string
	}{
		{"no form", home, []string{"_reader"}, "swarm: _reader takes a form (epics-last, hld-due, hld-epics, hld-grants, hld-resuming, item-grants, item-hld, plugin-repo, pr-stories, repo-dir, stories-prs), and was given none\n"},
		{"an unknown form", home, []string{"_reader", "plugin-version"}, "swarm: _reader has no form 'plugin-version' (forms: epics-last, hld-due, hld-epics, hld-grants, hld-resuming, item-grants, item-hld, plugin-repo, pr-stories, repo-dir, stories-prs)\n"},
		{"an argument after plugin-repo", home, []string{"_reader", "plugin-repo", "x"}, "swarm: _reader plugin-repo takes no arguments, and was given 1\n"},
		{"no home", "", []string{"_reader", "plugin-repo"}, "swarm: _reader plugin-repo needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under\n"},
	} {
		code, out, errs := readerRun(tc.home, tc.args...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}

// If two files registered one form name, the table would keep whichever init ran last: registerReader
// must panic instead.
func TestReaderRegisterTwice(t *testing.T) {
	was := readerForms[readerPluginRepo]
	defer func() {
		if recover() == nil {
			t.Error("registerReader took plugin-repo a second time; want a panic")
		}
		readerForms[readerPluginRepo] = was
	}()
	registerReader(readerPluginRepo, readerForm{run: func(*call) int { return 0 }})
}
