package main

import (
	"os"
	"path/filepath"
	"testing"
)

// readerPluginOwnHead is release_reader's head outside a report, with no non-fix wait.
var readerPluginOwnHead = []string{"_reader", readerPluginOwnForm, "", "-", "0"}

// readerPluginOwnArgv is the form's argv for repo, with no exclude line after the --.
func readerPluginOwnArgv(repo ...string) []string {
	return append(append(append([]string{}, readerPluginOwnHead...), repo...), "--")
}

// Each row but the last is what bash's plugin_own (plugin_repo, then tr's lower-casing) answered on the
// same plugin.json and repo, recorded before the port deleted it: own where it was true, foreign where
// it was false. The last is a frame binary_run never gives, read as plugin_repo's cannot answer. If
// the form kept the repo's case, compared it to plugin.json's in place of PluginRepo's answer, read a
// plugin.json that cannot answer as own, failed where bash's was false, or printed anything else, a
// row goes red. The repo with a trailing LF is own, as tr read a here-string whose newlines the
// command substitution took off.
func TestReaderPluginOwn(t *testing.T) {
	own := readerHome(t, `{"repository": {"type": "git", "url": "git+https://github.com/Acme/Widgets.git"}}`)
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, ".claude-plugin", "plugin.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, home, repo, out string
	}{
		{"the own repo, as plugin.json has it lower-cased", own, "acme/widgets", "own\n"},
		{"the own repo, its owner in upper case", own, "ACME/Widgets", "own\n"},
		{"the own repo with a trailing LF", own, "acme/widgets\n", "own\n"},
		{"another repo", own, "o/r", "foreign\n"},
		{"the own name under another owner", own, "acme-x/widgets", "foreign\n"},
		{"plugin.json with no repository", readerHome(t, `{"name": "swarm-dev", "version": "1.0.0"}`), "acme/widgets", "foreign\n"},
		{"no plugin.json", t.TempDir(), "acme/widgets", "foreign\n"},
		{"a folder in plugin.json's place", folder, "acme/widgets", "foreign\n"},
		{"a frame with no home", "", "acme/widgets", "foreign\n"},
	} {
		code, out, errs := readerRun(tc.home, readerPluginOwnArgv(tc.repo)...)
		if code != 0 || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.out)
		}
	}
}

// No repo, two repos, or a head with no --: each stops with exitUsage, one line on stderr and nothing
// on stdout, which plugin_own reads as foreign. If the form answered for one of them, a row goes red.
func TestReaderPluginOwnRefuses(t *testing.T) {
	home := readerHome(t, `{"repository": "https://github.com/acme/widgets"}`)
	for _, tc := range []struct {
		name string
		argv []string
		want string
	}{
		{"no repo", readerPluginOwnArgv(), "swarm: _reader plugin-own takes <owner/repo> after the release head, and was given 0 argument(s)\n"},
		{"two repos", readerPluginOwnArgv("acme/widgets", "o/r"), "swarm: _reader plugin-own takes <owner/repo> after the release head, and was given 2 argument(s)\n"},
		{"no --", append(append([]string{}, readerPluginOwnHead...), "acme/widgets"), ""},
	} {
		code, out, errs := readerRun(home, tc.argv...)
		if code != exitUsage || out != "" || errs == "" || (tc.want != "" && errs != tc.want) {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line (%q)", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}
