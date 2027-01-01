package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/redscaresu/swarm-dev/bin/settings"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/quiethours"
)

// path is the config path every test parses under; each message names it.
const path = "/p/.claude/swarm/config"

// codeSample is a value each `check: code` key's case arm passes, and codeRefused one it refuses. A
// code key with no entry in both fails TestEveryKeyHasAParseCase, so the test cannot skip it. A key
// with any other check needs none: its sample comes from the check.
var codeSample = map[string]string{
	"board_dir":              "board",
	"repos_dir":              "/r",
	"base_branches":          "dev main",
	"escalate_ladder":        "sonnet,opus,fable",
	"top_rung_rounds":        "3",
	"builder_subagent_model": "haiku",
	"goal":                   "20",
	"fallback_reviewer":      "opus[1m]",
	"demote_kinds":           "duplicate-code,efficiency",
	"commit_trailers":        "Co-Authored-By: A <a@b>; Signed-off-by: B <b@c>",
	"agent_env":              "FOO_KEY BAR",
	"usage_warn_percent":     "80",
	"wake_action_floor":      "25",
	"max_load":               "1.5",
	"quiet_hours":            "22:00-07:00",
	"bot_logins":             "qa-reviewer, ci[bot]",
}

var codeRefused = map[string]string{
	"board_dir":              "",
	"repos_dir":              "",
	"base_branches":          "dev;main",
	"escalate_ladder":        "Opus",
	"top_rung_rounds":        "1",
	"builder_subagent_model": "a b",
	"goal":                   "on",
	"fallback_reviewer":      "a b",
	"demote_kinds":           "Bad",
	"commit_trailers":        "no colon",
	"agent_env":              "lower",
	"usage_warn_percent":     "101",
	"wake_action_floor":      "on",
	"max_load":               "0.0",
	"quiet_hours":            "25:00-07:00",
	"bot_logins":             "qa reviewer!",
}

// sample is a value name's check passes, and a value it refuses, or false for a code key with no
// entry in codeSample and codeRefused.
func sample(k key) (string, string, bool) {
	switch {
	case k.check == checkPositive:
		return "7", "0", true
	case k.check == checkNonNegative:
		return "0", "-1", true
	case strings.HasPrefix(k.check, checkOneOf):
		words := strings.Fields(strings.TrimPrefix(k.check, checkOneOf))
		return words[len(words)-1], "not-" + words[0], true
	}
	good, ok := codeSample[k.name]
	refused, ok2 := codeRefused[k.name]
	return good, refused, ok && ok2
}

// If someone adds a `check: code` key without a case arm in check, or drops a key from an arm, its
// refused value loads and this goes red naming it. A key whose check passes nothing goes red too.
func TestEveryKeyHasAParseCase(t *testing.T) {
	if len(keys()) == 0 {
		t.Fatal("keys is empty")
	}
	for _, k := range keys() {
		name := k.name
		sample, refused, ok := sample(k)
		if !ok {
			t.Errorf("%s: check: code, and no value in codeSample and codeRefused; add both", name)
			continue
		}
		if _, _, err := Parse(path, []byte(name+" = "+refused+"\n"), "/home/u"); err == nil {
			t.Errorf("%s: %q loaded; its check should refuse it", name, refused)
		}
		cfg, warnings, err := Parse(path, []byte(name+" = "+sample+"\n"), "/home/u")
		if err != nil {
			t.Errorf("%s: %q did not load: %v", name, sample, err)
			continue
		}
		got, _ := cfg.Get(name)
		if got.Value != sample || got.Source != path+":1" || len(warnings) != 0 {
			t.Errorf("%s: got %+v, warnings %q; want value %q from %s:1", name, got, warnings, sample, path)
		}
	}
}

// settingsRowWords are the Default columns of the settings whose empty default stands for something the
// table names; any other empty default reads "empty".
var settingsRowWords = map[string]string{"repos_dir": "the project's parent", "base_branches": "origin's default branch"}

// If a setting's row in the settings table gives another Default than the setting's file, the docs tell a
// user a value the project does not get: this goes red naming the setting.
func TestSettingsRowDefaults(t *testing.T) {
	for _, k := range keys() {
		want := "`" + k.def + "`"
		if k.def == "" {
			want = "empty"
			if words := settingsRowWords[k.name]; words != "" {
				want = words
			}
		}
		if cols := strings.SplitN(k.row, " | ", 3); len(cols) != 3 || cols[1] != want {
			t.Errorf("%s: row %.80q; want its Default column %s", k.name, k.row, want)
		}
	}
}

// If the keys stop following bin/settings/' file names in order, or the unknown-key message changes,
// this goes red. The first keys are named, so a sort that is not the files' order fails too.
func TestUnknownKeyListsKeysInOrder(t *testing.T) {
	_, _, err := Parse(path, []byte("# a comment\nnosuchkey = 1\n"), "/home/u")
	files, _ := fs.Glob(settings.Files, SettingGlob)
	var names []string
	for _, f := range files {
		names = append(names, f[strings.Index(f, "-")+1:])
	}
	if first := []string{"board_dir", "repos_dir", "base_branches", "sign_commits", "merge"}; !slices.Equal(names[:len(first)], first) {
		t.Fatalf("the first setting files name %q, want %q", names[:len(first)], first)
	}
	want := path + ":2: unknown key 'nosuchkey' (known: " + strings.Join(names, " ") + ")"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

// If a removed key stops warning, warns with other words or another line, or stops the load, this
// goes red. Each value would fail a live key's arm, a $ and a backtick among them, so a key that lost
// its removed status fails too. The names come from removedKeys: internal/layers/removed_names_test.go
// allows them in keys.go's list alone, and TestRemovedKeysMatchGolden checks that list against bash's REMOVED_KEYS.
func TestRemovedKeysWarnAndLoadOn(t *testing.T) {
	removed := removedKeys
	if len(removed) == 0 {
		t.Fatal("removedKeys is empty")
	}
	values := []string{"epic", "$x", "`y`", "whatever"}
	content := "# old settings\n"
	var want []string
	for i, name := range removed {
		content += name + " = " + values[i%len(values)] + "\n"
		want = append(want, fmt.Sprintf("swarm: warning: %s:%d: %s was removed and is ignored; delete the line", path, i+2, name))
	}
	content += "merge = agent\n"
	cfg, warnings, err := Parse(path, []byte(content), "/home/u")
	if err != nil {
		t.Fatalf("the config did not load: %v", err)
	}
	if !slices.Equal(warnings, want) {
		t.Errorf("warnings:\n got %q\nwant %q", warnings, want)
	}
	if got, _ := cfg.Get("merge"); got.Value != "agent" || got.Source != fmt.Sprintf("%s:%d", path, len(removed)+2) {
		t.Errorf("merge after the removed keys: got %+v", got)
	}
}

// If a warning before an error is lost, the user sees the error alone where bash showed both.
func TestWarningsBeforeAnErrorAreKept(t *testing.T) {
	name := removedKeys[0]
	_, warnings, err := Parse(path, []byte(name+" = 1\nmerge = auto\n"), "/home/u")
	wantErr := path + ":2: merge must be human or agent, not 'auto'"
	if err == nil || err.Error() != wantErr {
		t.Errorf("got %v, want %s", err, wantErr)
	}
	wantWarn := "swarm: warning: " + path + ":1: " + name + " was removed and is ignored; delete the line"
	if !slices.Equal(warnings, []string{wantWarn}) {
		t.Errorf("got warnings %q, want %q", warnings, wantWarn)
	}
}

// If lessons_file starts warning, failing or setting anything, an old config changes how it loads.
func TestLessonsFileIsSkippedSilently(t *testing.T) {
	cfg, warnings, err := Parse(path, []byte("lessons_file = $HOME/`x`\n"), "/home/u")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("got err %v, warnings %q; want neither", err, warnings)
	}
	if !slices.Equal(cfg.Settings, Defaults().Settings) {
		t.Errorf("got %+v, want the defaults", cfg.Settings)
	}
}

// If the $ or backtick refusal goes, or its words change, this goes red.
func TestDollarAndBacktickAreRefused(t *testing.T) {
	for content, want := range map[string]string{
		"board_dir = $HOME/b\n":  path + ":1: board_dir: $ and backticks are not expanded; write the value out",
		"agent_env = `whoami`\n": path + ":1: agent_env: $ and backticks are not expanded; write the value out",
	} {
		if _, _, err := Parse(path, []byte(content), "/home/u"); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", content, err, want)
		}
	}
}

// If the key = value regex loosens or its message changes, this goes red.
func TestExpectedKeyValue(t *testing.T) {
	for _, content := range []string{"\n\nmerge agent\n", "\n\nMerge = agent\n", "\n\n= agent\n"} {
		_, _, err := Parse(path, []byte(content), "/home/u")
		if want := path + ":3: expected 'key = value'"; err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", content, err, want)
		}
	}
}

// If top_rung_rounds' test stops wrapping as bash 3.2's arithmetic does, one of these flips.
func TestTopRungRoundsWrapsAsBash(t *testing.T) {
	cfg, _, err := Parse(path, []byte("top_rung_rounds = 18446744073709551618\n"), "/home/u")
	if got, _ := cfg.Get("top_rung_rounds"); err != nil || got.Value != "18446744073709551618" {
		t.Errorf("2^64+2: got %+v, %v; want it to load", got, err)
	}
	_, _, err = Parse(path, []byte("top_rung_rounds = 9223372036854775808\n"), "/home/u")
	want := path + ":1: top_rung_rounds must be a whole number of 2 or more, not '9223372036854775808': " +
		"at 1, every findings round after the lead lifts a top-rung hold would hold it again"
	if err == nil || err.Error() != want {
		t.Errorf("2^63: got %v, want %s", err, want)
	}
}

// If a line rule drifts from load_config's (the # cut, blank lines, CRLF, a last line with no
// newline, a later line winning, ~ made home), the value or source here changes.
func TestLineRules(t *testing.T) {
	content := "  # only a comment\n\t\r\nmerge = human\r\nboard_dir\t=\t~/b # a comment\nrepos_dir = ~\nmerge = agent"
	cfg, warnings, err := Parse(path, []byte(content), "/home/u")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("got err %v, warnings %q", err, warnings)
	}
	for _, want := range []Setting{
		{Name: "merge", Value: "agent", Source: path + ":6"},
		{Name: "board_dir", Value: "/home/u/b", Source: path + ":4"},
		{Name: "repos_dir", Value: "/home/u", Source: path + ":5"},
		{Name: "goal", Value: "off", Source: "default"},
	} {
		if got, _ := cfg.Get(want.Name); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

// If tidy_minutes loses its file, its default or its whole-number check, a project with no line gets
// no 30, or a 0 or a word loads, and this goes red. If the default wins over a project's line, its 60
// is lost and this goes red too. Each refusal names the file and the line.
func TestTidyMinutes(t *testing.T) {
	if s, ok := Defaults().Get("tidy_minutes"); !ok || s != (Setting{Name: "tidy_minutes", Value: "30", Source: "default"}) {
		t.Errorf("default: got %+v, %v; want 30 from default", s, ok)
	}
	if cfg, _, err := Parse(path, []byte("# no tidy_minutes line\n"), "/home/u"); err != nil {
		t.Errorf("no tidy_minutes line: %v", err)
	} else if got, _ := cfg.Get("tidy_minutes"); got != (Setting{Name: "tidy_minutes", Value: "30", Source: "default"}) {
		t.Errorf("no tidy_minutes line: got %+v; want 30 from default", got)
	}
	if cfg, _, err := Parse(path, []byte("tidy_minutes = 60\n"), "/home/u"); err != nil {
		t.Errorf("tidy_minutes = 60: %v", err)
	} else if got, _ := cfg.Get("tidy_minutes"); got != (Setting{Name: "tidy_minutes", Value: "60", Source: path + ":1"}) {
		t.Errorf("tidy_minutes = 60: got %+v; want 60 from %s:1", got, path)
	}
	for value, want := range map[string]string{
		"0":    path + ":2: tidy_minutes must be a positive whole number, not '0'",
		"soon": path + ":2: tidy_minutes must be a positive whole number, not 'soon'",
	} {
		if _, _, err := Parse(path, []byte("# a comment\ntidy_minutes = "+value+"\n"), "/home/u"); err == nil || err.Error() != want {
			t.Errorf("%q: got %v\nwant %s", value, err, want)
		}
	}
	cfg, _, err := Parse(path, []byte("tidy_minutes = 1\n"), "/home/u")
	if got, _ := cfg.Get("tidy_minutes"); err != nil || got.Value != "1" || got.Source != path+":1" {
		t.Errorf("1: got %+v, %v; want 1 from %s:1", got, err, path)
	}
}

// If the quiet_hours arm is dropped from check, or Parse takes a form it should refuse, a bad value
// loads and this goes red. Each refusal names the file, the line and the form wanted.
func TestQuietHours(t *testing.T) {
	for _, ok := range []string{"22:00-07:00", ""} {
		if _, _, err := Parse(path, []byte("quiet_hours = "+ok+"\n"), "/home/u"); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"22:00", "25:00-07:00", "7:00-8:00", "07:00-07:00", "off"} {
		want := path + ":2: quiet_hours must be " + quiethours.Form + ", not '" + bad + "'"
		if _, _, err := Parse(path, []byte("# a comment\nquiet_hours = "+bad+"\n"), "/home/u"); err == nil || err.Error() != want {
			t.Errorf("%q: got %v\nwant %s", bad, err, want)
		}
	}
}

// If demote_kinds or agent_env split their lists differently from bash's read, the word the error
// names changes.
func TestListSplits(t *testing.T) {
	for content, want := range map[string]string{
		"demote_kinds = a,b,\n": path + ":1: demote_kinds: '' is not a finding kind; name kinds separated by commas, " +
			"each short kebab-case (32 characters at most), such as duplicate-code,efficiency, not 'a,b,'",
		"demote_kinds = a, b\n": path + ":1: demote_kinds: ' b' is not a finding kind; name kinds separated by commas, " +
			"each short kebab-case (32 characters at most), such as duplicate-code,efficiency, not 'a, b'",
		"agent_env = A \t b\n": path + ":1: agent_env: 'b' is not a variable name ([A-Z_][A-Z0-9_]*)",
		"agent_env = A,B\n":    path + ":1: agent_env: 'A,B' is not a variable name ([A-Z_][A-Z0-9_]*)",
	} {
		if _, _, err := Parse(path, []byte(content), "/home/u"); err == nil || err.Error() != want {
			t.Errorf("%q: got %v\nwant %s", content, err, want)
		}
	}
}

// If Defaults stops reading each setting file's default line as it is written (an empty one, a
// space after the colon), a no-file project gets another value. The keys listed are the ones there
// were when the defaults moved to bin/settings/; a key added since need not be listed.
func TestDefaults(t *testing.T) {
	want := map[string]string{
		"board_dir": "docs", "sign_commits": "false", "merge": "human", "stall_minutes": "30",
		"queue_minutes": "30", "question_minutes": "60", "sonnet_share": "0", "risky_effort": "xhigh", "escalate_after": "2",
		"step_up_findings": "3", "top_rung_rounds": "2", "goal": "off", "codex": "on", "codex_minutes": "10",
		"lead": "off", "merge_admin": "off", "merge_protected": "off", "merge_costs": "off",
		"review_verify": "ci", "lead_epics": "off", "lead_stop": "on", "plan_parallel": "3",
		"tidy_minutes": "30",
	}
	empty := []string{"repos_dir", "base_branches", "escalate_ladder", "builder_subagent_model", "fallback_reviewer",
		"demote_kinds", "commit_trailers", "agent_env", "usage_warn_percent"}
	for _, name := range empty {
		want[name] = ""
	}
	cfg := Defaults()
	for name, v := range want {
		if s, ok := cfg.Get(name); !ok || s.Value != v || s.Source != "default" {
			t.Errorf("%s: got %+v, want %q from default", name, s, v)
		}
	}
}

// If the setting files stop being read in the order of their numbers, files with one number in the order of
// their keys, `swarm.sh config` lists the settings in another order and this goes red.
func TestParseKeysOrder(t *testing.T) {
	files := fstest.MapFS{}
	for _, name := range []string{"999-zz_new", "999-aa_new", "010-m", "000-z_first"} {
		_, key, _ := strings.Cut(name, "-")
		files[name] = &fstest.MapFile{Data: []byte("check: code\nrow: | `" + key + "` | x | x |\n")}
	}
	ks, err := parseKeys(files)
	var got []string
	for _, k := range ks {
		got = append(got, k.name)
	}
	if want := []string{"z_first", "m", "aa_new", "zz_new"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("parseKeys: got %q, %v; want %q", got, err, want)
	}
}

// If the setting files' reader stops refusing a bad file, or reads one other than bash's load_settings did,
// this goes red naming the case.
func TestParseKeys(t *testing.T) {
	good := "default: on\ncheck: one of off on\nrow: | `a` | `on` | x |\n"
	got, err := parseKeys(fstest.MapFS{
		"020-b_key":   {Data: []byte("default:\ncheck: code\nrow: | `b_key` | empty | b |")},
		"010-a":       {Data: []byte(good)},
		"README.md":   {Data: []byte("not a setting")},
		"030-c":       {Data: []byte("row: | `c` | old |\ncheck: positive\ndefault:  2\nrow: | `c` | `2` | c |\n")},
		"settings.go": {Data: []byte("package settings")},
	})
	want := []key{
		{"a", "on", "one of off on", "| `a` | `on` | x |"},
		{"b_key", "", "code", "| `b_key` | empty | b |"},
		{"c", " 2", "positive", "| `c` | `2` | c |"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("parseKeys: got %+v, %v; want %+v", got, err, want)
	}
	for name, c := range map[string]struct {
		files fstest.MapFS
		msg   string
	}{
		"no files":       {fstest.MapFS{}, "bin/settings: no settings: each is a file <NNN>-<key>"},
		"bad name":       {fstest.MapFS{"010-Bad": {Data: []byte(good)}}, "bin/settings/010-Bad: a setting's name is lowercase letters and _, not 'Bad'"},
		"two for a key":  {fstest.MapFS{"010-a": {Data: []byte(good)}, "020-a": {Data: []byte(good)}}, "bin/settings/020-a: a has another file in bin/settings"},
		"unknown check":  {fstest.MapFS{"010-a": {Data: []byte("check: maybe\nrow: | `a` | x |\n")}}, "bin/settings/010-a: check must be positive, non-negative, one of <words> or code, not 'maybe'"},
		"no check":       {fstest.MapFS{"010-a": {Data: []byte("default: x\nrow: | `a` | x |\n")}}, "not ''"},
		"one of none":    {fstest.MapFS{"010-a": {Data: []byte("check: one of \nrow: | `a` | x |\n")}}, "not 'one of '"},
		"no row":         {fstest.MapFS{"010-a": {Data: []byte("check: code\n")}}, "bin/settings/010-a: its row must be the table's line for a: | `a` | <default> | <what it does> |"},
		"another's row":  {fstest.MapFS{"010-a": {Data: []byte("check: code\nrow: | `b` | x |\n")}}, "its row must be the table's line for a"},
		"row's end gone": {fstest.MapFS{"010-a": {Data: []byte("check: code\nrow: | `a` | x\n")}}, "its row must be the table's line for a"},
		"overlapping":    {fstest.MapFS{"010-a": {Data: []byte("check: code\nrow: | `a` |\n")}}, "its row must be the table's line for a"},
	} {
		if _, err := parseKeys(c.files); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: parseKeys gave %v, want an error with %q", name, err, c.msg)
		}
	}
}

// If ReadSettings stops giving four lines a setting in the files' name order, reads a file that is no
// setting, takes a folder for a setting file, or names another folder than the one it was given in an
// error, this goes red naming the case. `swarm.sh config` prints its list from it.
func TestReadSettings(t *testing.T) {
	good := map[string]string{
		"020-b_key": "default:\ncheck: code\nrow: | `b_key` | empty | b |",
		"010-a":     "default: on\ncheck: one of off on\nrow: | `a` | `on` | a \\ b |\n",
		"README.md": "not a setting",
	}
	for _, c := range []struct {
		name, extra, text string // extra is one more entry: a file holding text, or a folder when text is empty
		want, msg         string // msg is the error after the folder's path
	}{
		{name: "in name order", want: "a\non\none of off on\n| `a` | `on` | a \\ b |\nb_key\n\ncode\n| `b_key` | empty | b |\n"},
		{name: "a bad check", extra: "030-c", text: "check: maybe\nrow: | `c` | x |\n",
			msg: "/030-c: check must be positive, non-negative, one of <words> or code, not 'maybe'"},
		{name: "a key's folder", extra: "040-d", msg: ": no settings: each is a file <NNN>-<key>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range good {
				readSettingsWrite(t, filepath.Join(dir, name), text)
			}
			if c.text != "" {
				readSettingsWrite(t, filepath.Join(dir, c.extra), c.text)
			} else if c.extra != "" {
				if err := os.Mkdir(filepath.Join(dir, c.extra), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ReadSettings(store.Files{}, dir)
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if c.msg == "" && err != nil || c.msg != "" && (err == nil || err.Error() != dir+c.msg) {
				t.Errorf("got error %v, want %q", err, c.msg)
			}
		})
	}
}

// readSettingsWrite writes text to the file at path.
func readSettingsWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
