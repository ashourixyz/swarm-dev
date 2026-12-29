package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// This file checks Parse, Defaults and RemovedKeys against testdata/golden/: what bash's load_config, in
// bin/lib/config.sh until the Go replaced it, gave for the same text, recorded from its last run.
//
// A fixture is one file in testdata/: its first line is a comment, `# <where the text comes from>; loads`
// or `# <where>; site: <site>`, and the rest of the file is the config text. Its golden file has the same
// name, which is also the config path in each message and source. It holds the warnings, then `swarm: `
// and the error, or the CFG_ and SRC_ lines of each setting the text sets, then `exit <status>`.
// A setting it leaves out is at its default, and an unknown key's error says <keys> for the known ones.
// So only noFile holds the defaults: a changed default changes that one file, and a new setting changes none.

const (
	fixtureDir = "testdata"
	goldenDir  = "testdata/golden"
	// goldenHome is $HOME for a leading ~ in board_dir and repos_dir, as it was in the recording.
	goldenHome = "/home/swarm-compare"
	// goldenNoFile is the golden file of a project with no config file: every setting's default.
	goldenNoFile = "no-file"
	// goldenRemovedKeys is the golden file of bash's REMOVED_KEYS, one to a line.
	goldenRemovedKeys = "removed-keys"
	// goldenKeys stands for the known keys in an unknown key's error.
	goldenKeys = "<keys>"
)

// site is one of the refusals and warnings bash's load_config had: the name a fixture's comment gives it,
// and words its message always prints.
type site struct {
	name  string
	words string
}

// sites lists every one. TestParseMatchesGolden fails when a site has no fixture, and when a fixture's
// golden file lacks the words of the site it names.
var sites = []site{
	{"key-value", "expected 'key = value'"},
	{"removed", "was removed and is ignored; delete the line"},
	{"expansion", "$ and backticks are not expanded"},
	{"empty-path", " is empty"},
	{"board_dir-quotes", `board_dir: " and \ are refused`},
	{"base_branches", "base_branches must be branch names"},
	{"positive", "must be a positive whole number"},
	{"top_rung_rounds", "top_rung_rounds must be a whole number of 2 or more"},
	{"non-negative", "must be a non-negative whole number"},
	{"one-of", " or "},
	{"escalate_ladder", "escalate_ladder must be models separated by commas"},
	{"model-name", "must be a model name such as haiku"},
	{"goal", "goal must be off or a positive whole number of turns"},
	{"demote_kinds", "is not a finding kind"},
	{"commit_trailers", "commit_trailers must be trailers"},
	{"usage_warn_percent", "usage_warn_percent must be a whole number from 1 to 100"},
	{"wake_action_floor", "wake_action_floor must be off or a whole number from 1 to 100"},
	{"max_load", "max_load must be off or a positive number"},
	{"bot_logins", "bot_logins must be logins separated by commas"},
	{"agent_env", "is not a variable name"},
	{"unknown-key", "unknown key '"},
}

// fixture is one testdata file: its name, its comment and its config text.
type fixture struct {
	name, comment string
	body          []byte
}

const loadsSuffix = "; loads"

var siteSuffixRE = regexp.MustCompile(`; site: (\S+)$`)

// expectation reads a fixture's comment: the site it names, or "" when it says the text loads.
func (f fixture) expectation() (string, error) {
	if strings.HasSuffix(f.comment, loadsSuffix) {
		return "", nil
	}
	if m := siteSuffixRE.FindStringSubmatch(f.comment); m != nil {
		return m[1], nil
	}
	return "", fmt.Errorf("%s: its comment ends neither %q nor \"; site: <site>\": %q", f.name, loadsSuffix, f.comment)
}

func readFixtures(t *testing.T) []fixture {
	t.Helper()
	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []fixture
	for _, e := range entries {
		if e.IsDir() {
			continue // goldenDir
		}
		data, err := os.ReadFile(filepath.Join(fixtureDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		comment, body, ok := strings.Cut(string(data), "\n")
		if !ok || !strings.HasPrefix(comment, "# ") {
			t.Fatalf("%s: the first line must be a comment, `# <where it comes from>; ...`", e.Name())
		}
		fixtures = append(fixtures, fixture{name: e.Name(), comment: comment[2:], body: []byte(body)})
	}
	if len(fixtures) == 0 {
		t.Fatalf("no fixtures in %s", fixtureDir)
	}
	return fixtures
}

// goldenRead returns the golden file name's text.
func goldenRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// goldenSettings prints each setting's CFG_ and SRC_ line, in order, leaving out those skip names.
func goldenSettings(settings []Setting, skip func(Setting) bool) string {
	var b strings.Builder
	for _, s := range settings {
		if !skip(s) {
			fmt.Fprintf(&b, "CFG_%s=%s\nSRC_%s=%s\n", s.Name, s.Value, s.Name, s.Source)
		}
	}
	return b.String()
}

// goldenRender prints Parse's result as a fixture's golden file holds load_config's.
func goldenRender(cfg Config, warnings []string, err error) string {
	var b strings.Builder
	for _, w := range warnings {
		b.WriteString(w + "\n")
	}
	if err != nil {
		known := "(known: " + strings.Join(Keys(), " ") + ")"
		b.WriteString("swarm: " + strings.ReplaceAll(err.Error(), known, "(known: "+goldenKeys+")") + "\nexit 1\n")
		return b.String()
	}
	defaults := Defaults().Settings
	b.WriteString(goldenSettings(cfg.Settings, func(s Setting) bool { return slices.Contains(defaults, s) }))
	b.WriteString("exit 0\n")
	return b.String()
}

// If a recorded setting goes, moves or gets another default, this goes red with both lists. A setting
// added since the recording need not be in the golden file.
func TestDefaultsMatchGolden(t *testing.T) {
	want := goldenRead(t, goldenNoFile)
	added := func(s Setting) bool { return !strings.Contains("\n"+want, "\nCFG_"+s.Name+"=") }
	if got := goldenSettings(Defaults().Settings, added) + "exit 0\n"; got != want {
		t.Errorf("Defaults():\n%s\n%s/%s:\n%s", got, goldenDir, goldenNoFile, want)
	}
}

// If Parse prints any byte other than bash's load_config did for a fixture (a message, a warning, a
// value, a source, the exit status), this goes red naming the fixture and both outputs. It also goes red
// when a fixture's comment names a site its golden file does not reach, a site has no fixture, or a
// golden file has none.
func TestParseMatchesGolden(t *testing.T) {
	fixtures := readFixtures(t)
	// The comments and the site coverage are checked over every fixture, outside the subtests, so a -run
	// that picks one fixture still checks them all.
	reached := map[string]bool{}
	named := []string{goldenNoFile, goldenRemovedKeys}
	for _, f := range fixtures {
		named = append(named, f.name)
		expect, err := f.expectation()
		if err != nil {
			t.Error(err)
			continue
		}
		checkSite(t, f, expect, goldenRead(t, f.name), reached)
	}
	for _, s := range sites {
		if !reached[s.name] {
			t.Errorf("no fixture names site %s (%q)", s.name, s.words)
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !slices.Contains(named, e.Name()) {
			t.Errorf("%s/%s has no fixture in %s", goldenDir, e.Name(), fixtureDir)
		}
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			want := goldenRead(t, f.name)
			cfg, warnings, err := Parse(f.name, f.body, goldenHome)
			if got := goldenRender(cfg, warnings, err); got != want {
				t.Errorf("Parse:\n%s\n%s/%s:\n%s", got, goldenDir, f.name, want)
			}
		})
	}
}

// checkSite fails a fixture whose comment says it loads when its golden file says load_config stopped, or
// names a site whose words the file lacks, and records the site it reaches.
func checkSite(t *testing.T, f fixture, expect, out string, reached map[string]bool) {
	t.Helper()
	if expect == "" {
		if !strings.HasSuffix("\n"+out, "\nexit 0\n") {
			t.Errorf("%s: its comment says it loads, and its golden file is:\n%s", f.name, out)
		}
		return
	}
	i := slices.IndexFunc(sites, func(s site) bool { return s.name == expect })
	if i < 0 {
		t.Errorf("%s: its comment names site %q, which sites does not list", f.name, expect)
		return
	}
	if !strings.Contains(out, sites[i].words) {
		t.Errorf("%s: its comment names site %s, and its golden file has no %q:\n%s", f.name, expect, sites[i].words, out)
		return
	}
	reached[expect] = true
}

// If someone adds, drops or reorders a key in RemovedKeys, this goes red with both lists: a config that
// sets a dropped one would no longer load.
func TestRemovedKeysMatchGolden(t *testing.T) {
	if want := strings.Fields(goldenRead(t, goldenRemovedKeys)); !slices.Equal(RemovedKeys(), want) {
		t.Errorf("RemovedKeys():\n%q\n%s/%s:\n%q", RemovedKeys(), goldenDir, goldenRemovedKeys, want)
	}
}
