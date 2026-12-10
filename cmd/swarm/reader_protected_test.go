package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerProtectedRun runs the binary's table with args, as main does, with stdin as its input, under a
// frame whose home is home and whose merge_protected setting is lift ("" hands none over). It gives
// the exit code, stdout, stderr and how much of stdin was left unread.
func readerProtectedRun(home, stdin, lift string, args ...string) (code int, out, errs string, unread int) {
	var o, e strings.Builder
	in := strings.NewReader(stdin)
	f := frame{home: home, project: "/proj", board: "/proj/docs"}
	if lift != "" {
		f.settings = []setting{{key: mergeProtKey, value: lift, source: "config"}}
	}
	c := &call{stdin: in, stdout: &o, stderr: &e, store: store.Files{}, frame: f}
	code = run(entries, args, c)
	return code, o.String(), e.String(), in.Len()
}

// readerProtectedPaths is every kind of path the forms tell apart, one a line, with no LF after the
// last, as a here-string's last line can come: an every-repo path in its own case and another, an
// own-repo directory in its own case and another, the plugin manifests, near misses, and an empty line.
const readerProtectedPaths = "hooks/x.sh\nHooks/y.sh\ninternal/merge/x.go\nInternal/Guard/x.go\n" +
	".claude-plugin/plugin.json\ninternal/guardian/x\nsub/Makefile\n\nbin/x.sh"

// If protected stopped reading plugin.json under the frame's home, read the repo in only one case of
// letters, held an own-repo path in another repo or let one go where plugin_repo cannot answer, ignored
// any-case or matched in any case without it, lost an empty line's place or a last line with no LF, or
// if own-repo turned its three exit codes round, a row goes red. Each want is written out: what bash's
// protected_paths and own_repo gave for the same plugin.json and paths before they asked the Go.
func TestReaderProtectedForms(t *testing.T) {
	own := readerHome(t, `{"repository": "https://github.com/Acme/Widgets"}`)
	none := readerHome(t, `{"name": "x"}`)
	missing := t.TempDir()
	for _, tc := range []struct {
		name, home, out string
		args            []string
		code            int
	}{
		{"own repo, in another case", own, "hooks/x.sh\ninternal/merge/x.go\n.claude-plugin/plugin.json\n",
			[]string{"protected", "ACME/widgets"}, 0},
		{"own repo, any-case", own, "hooks/x.sh\nHooks/y.sh\ninternal/merge/x.go\nInternal/Guard/x.go\n.claude-plugin/plugin.json\n",
			[]string{"protected", "acme/widgets", "any-case"}, 0},
		{"another repo", own, "hooks/x.sh\n", []string{"protected", "o/r"}, 0},
		{"another repo, any-case", own, "hooks/x.sh\nHooks/y.sh\n", []string{"protected", "o/r", "any-case"}, 0},
		{"plugin.json naming no repo: own dirs held in o/r", none, "hooks/x.sh\ninternal/merge/x.go\n.claude-plugin/plugin.json\n",
			[]string{"protected", "o/r"}, 0},
		{"no plugin.json: own dirs held in o/r, any-case", missing,
			"hooks/x.sh\nHooks/y.sh\ninternal/merge/x.go\nInternal/Guard/x.go\n.claude-plugin/plugin.json\n",
			[]string{"protected", "o/r", "any-case"}, 0},
		{"own-repo: the plugin's, in another case", own, "", []string{"own-repo", "Acme/WIDGETS"}, 0},
		{"own-repo: another", own, "", []string{"own-repo", "o/r"}, 1},
		{"own-repo: an empty repo is another", own, "", []string{"own-repo", ""}, 1},
		{"own-repo: plugin.json naming no repo", none, "", []string{"own-repo", "acme/widgets"}, 2},
		{"own-repo: no plugin.json", missing, "", []string{"own-repo", "acme/widgets"}, 2},
	} {
		code, out, errs, _ := readerProtectedRun(tc.home, readerProtectedPaths, "", append([]string{"_reader"}, tc.args...)...)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
	}
}

// If own-dir matched the own-repo directories in only their own case, kept a path outside them or
// an every-repo path, or --list printed other than the list with its trailing slashes; or if unlifted
// lifted a path under off or with no setting handed over, kept one under on, or under code lifted
// .claude-plugin/ or a path outside the code dirs, a row goes red. Each want is written out: what
// bash's own_unknown grep and protected_unlifted gave for the same paths and setting.
func TestReaderProtectedFilters(t *testing.T) {
	const stdin = "hooks/x.sh\nInternal/Merge/x.go\n.claude-plugin/plugin.json\ninternal/layersx/y\nINTERNAL/AGENTENV/x.go"
	for _, tc := range []struct {
		name, lift, out string
		args            []string
	}{
		{"own-dir", "", "Internal/Merge/x.go\n.claude-plugin/plugin.json\nINTERNAL/AGENTENV/x.go\n", []string{"own-dir"}},
		{"own-dir --list", "", "internal/guard/\ninternal/merge/\ninternal/release/\ninternal/agentenv/\ninternal/layers/\n.claude-plugin/\n",
			[]string{"own-dir", "--list"}},
		{"unlifted under off", "off", stdin + "\n", []string{"unlifted"}},
		{"unlifted with no setting", "", stdin + "\n", []string{"unlifted"}},
		{"unlifted under on", "on", "", []string{"unlifted"}},
		{"unlifted under code", "code", "hooks/x.sh\n.claude-plugin/plugin.json\ninternal/layersx/y\n", []string{"unlifted"}},
	} {
		code, out, errs, _ := readerProtectedRun(t.TempDir(), stdin, tc.lift, append([]string{"_reader"}, tc.args...)...)
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.out)
		}
	}
}

// If unlifted under on returned before it read its stdin, the protected_paths writing into its pipe
// could die on the closed pipe, and under pipefail pr_hld would put the PR under no HLD where on lifts
// every path: the run must read the whole of stdin, under on as under the rest.
func TestReaderProtectedUnliftedDrains(t *testing.T) {
	stdin := strings.Repeat("hooks/x.sh\n", 1000)
	for _, lift := range []string{"on", "code", "off"} {
		if code, _, errs, unread := readerProtectedRun(t.TempDir(), stdin, lift, "_reader", "unlifted"); code != 0 || unread != 0 || errs != "" {
			t.Errorf("unlifted under %s: code %d, stderr %q, %d bytes of stdin unread; want 0, nothing, 0", lift, code, errs, unread)
		}
	}
}

// If a form ran on with arguments it does not take, or protected or own-repo read a plugin.json from
// the cwd for a frame with no home, a row goes red: each must stop in one line on stderr with
// exitUsage, which own-repo's callers read as "cannot answer", and print nothing on stdout.
func TestReaderProtectedRefusals(t *testing.T) {
	home := readerHome(t, `{"repository": "https://github.com/o/r"}`)
	for _, tc := range []struct {
		name, home string
		args       []string
		want       string
	}{
		{"protected with no repo", home, []string{"protected"},
			"swarm: _reader protected takes an owner/repo, then any-case or nothing, and was given none\n"},
		{"protected with a word that is not any-case", home, []string{"protected", "o/r", "anycase"},
			"swarm: _reader protected takes an owner/repo, then any-case or nothing, and was given 2: \"o/r\" \"anycase\"\n"},
		{"protected with three arguments", home, []string{"protected", "o/r", "any-case", "x"},
			"swarm: _reader protected takes an owner/repo, then any-case or nothing, and was given 3: \"o/r\" \"any-case\" \"x\"\n"},
		{"protected with no home", "", []string{"protected", "o/r"},
			"swarm: _reader protected needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under\n"},
		{"own-repo with none", home, []string{"own-repo"}, "swarm: _reader own-repo takes one owner/repo, and was given none\n"},
		{"own-repo with two", home, []string{"own-repo", "o/r", ""}, "swarm: _reader own-repo takes one owner/repo, and was given 2: \"o/r\" \"\"\n"},
		{"own-repo with no home", "", []string{"own-repo", "o/r"},
			"swarm: _reader own-repo needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under\n"},
		{"own-dir with a word that is not --list", home, []string{"own-dir", "--all"},
			"swarm: _reader own-dir takes --list or nothing, and was given 1: \"--all\"\n"},
		{"unlifted with an argument", home, []string{"unlifted", "code"}, "swarm: _reader unlifted takes no arguments, and was given 1: \"code\"\n"},
	} {
		code, out, errs, _ := readerProtectedRun(tc.home, "hooks/x.sh\n", "", append([]string{"_reader"}, tc.args...)...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}

// readerProtectedBroken is a reader or writer that always fails.
type readerProtectedBroken struct{}

func (readerProtectedBroken) Read([]byte) (int, error)  { return 0, errors.New("broken") }
func (readerProtectedBroken) Write([]byte) (int, error) { return 0, errors.New("broken") }

// If a form that cannot read its stdin, or cannot print, exited 0, bash's protected_paths would hand
// its callers an empty list that says no path is protected, and the PR would merge unheld: each must
// exit 1, naming the form and the stream.
func TestReaderProtectedStreamFailures(t *testing.T) {
	home := readerHome(t, `{"repository": "https://github.com/o/r"}`)
	for _, args := range [][]string{{"protected", "o/r"}, {"own-dir"}, {"unlifted"}} {
		for _, broken := range []string{"stdin", "stdout"} {
			var o, e strings.Builder
			c := &call{stdin: strings.NewReader("hooks/x.sh\ninternal/merge/x.go\n"), stdout: &o, stderr: &e, store: store.Files{},
				frame: frame{home: home, project: "/proj", board: "/proj/docs"}}
			want := "swarm: _reader " + args[0] + ": cannot print: broken\n"
			if broken == "stdin" {
				c.stdin = readerProtectedBroken{}
				want = "swarm: _reader " + args[0] + ": cannot read the paths on stdin: broken\n"
			} else {
				c.stdout = readerProtectedBroken{}
			}
			if code := run(entries, append([]string{"_reader"}, args...), c); code != 1 || e.String() != want {
				t.Errorf("%s with a broken %s: code %d, stderr %q; want 1, %q", args[0], broken, code, e.String(), want)
			}
		}
	}
}

// If protected took a plugin.json it could open but not read (a folder in its place) as naming a
// repo, an own-repo path in o/r would go unheld: it must count as plugin_repo's "cannot answer".
func TestReaderProtectedUnreadablePlugin(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude-plugin", "plugin.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	code, out, errs, _ := readerProtectedRun(home, "internal/merge/x.go\n", "", "_reader", "protected", "o/r")
	if code != 0 || out != "internal/merge/x.go\n" || errs != "" {
		t.Errorf("a folder for plugin.json: code %d, stdout %q, stderr %q; want 0, %q, nothing", code, out, errs, "internal/merge/x.go\n")
	}
	if code, _, _, _ := readerProtectedRun(home, "", "", "_reader", "own-repo", "o/r"); code != readerProtectedExitUnknown {
		t.Errorf("a folder for plugin.json: own-repo exited %d, want %d", code, readerProtectedExitUnknown)
	}
}
