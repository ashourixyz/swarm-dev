package agentenv

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// restoreEnvRecord is testdata/restore_env.json: what the .py an agent's restore ran before _restore did, run once by
// python3 -I (3.9, macOS) before the port with /usr/bin/env -0 as its program, over lists.txt's lines
// as they were then. Each case has the Restore that .py was made from, the pane's environment, the
// terminal on stdin ("" for /dev/null) and the environment env printed, sorted. Every case sets a
// UTF-8 LANG, as python3 adds an LC_CTYPE of its own in a C locale. Files is what the run of the case
// with Zdotdir as its own left there. NotOwned and HoldsMore are its stderr, exit 1 each, with a symlink
// at Zdotdir and with a folder in it that could not be emptied.
type restoreEnvRecord struct {
	Lists string `json:"lists"`
	Cases []struct {
		Case    string   `json:"case"`
		Restore Restore  `json:"restore"`
		Environ []string `json:"environ"`
		Tty     string   `json:"tty"`
		Want    []string `json:"want"`
	} `json:"cases"`
	Zdotdir   string            `json:"zdotdir"`
	Files     map[string]string `json:"files"`
	NotOwned  string            `json:"not_owned"`
	HoldsMore string            `json:"holds_more"`
}

// restoreEnvRead is the record and its lists.
func restoreEnvRead(t *testing.T) (restoreEnvRecord, Lists) {
	t.Helper()
	raw, err := os.ReadFile("testdata/restore_env.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec restoreEnvRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	l, err := agentenvParse(rec.Lists)
	if err != nil {
		t.Fatal(err)
	}
	return rec, l
}

// TestRestoreEnvIsTheWrappers: each case's data comes back from EncodeRestore and DecodeRestore as it
// was, and RestoreEnv over it gives the environment the .py gave.
func TestRestoreEnvIsTheWrappers(t *testing.T) {
	rec, l := restoreEnvRead(t)
	if len(rec.Cases) != 14 {
		t.Fatalf("testdata/restore_env.json holds %d cases, want 14", len(rec.Cases))
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) {
			data := l.RestoreData(c.Restore)
			text, err := EncodeRestore(data)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeRestore(text)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, data) {
				t.Errorf("DecodeRestore gave back\n%q\nwant\n%q", got, data)
			}
			if env := RestoreEnv(c.Environ, got, c.Tty); !slices.Equal(env, c.Want) {
				t.Errorf("RestoreEnv =\n%q\nwant\n%q", env, c.Want)
			}
		})
	}
}

// TestZdotFilesAreTheWrappers: the two files' names and texts, and the two refusals, as the .py gave them.
func TestZdotFilesAreTheWrappers(t *testing.T) {
	rec, l := restoreEnvRead(t)
	if got := ZdotFiles(l.RestoreData(Restore{})); !maps.Equal(got, rec.Files) {
		t.Errorf("ZdotFiles = %q, want %q", got, rec.Files)
	}
	if got := ZdotNotOwned(rec.Zdotdir) + "\n"; got != rec.NotOwned {
		t.Errorf("ZdotNotOwned = %q, want %q", got, rec.NotOwned)
	}
	if got := ZdotHoldsMore(rec.Zdotdir) + "\n"; got != rec.HoldsMore {
		t.Errorf("ZdotHoldsMore = %q, want %q", got, rec.HoldsMore)
	}
}

// restoreEnvData is a RestoreData with every value set, each unlike the others.
func restoreEnvData() RestoreData {
	return RestoreData{Keep: []string{"PATH", "FX_TOKEN"}, Prefixes: []string{"LC_"}, Pane: []string{"HERDR_PANE_ID"},
		Project: "/w/it's \"q\"\n<é>\u2028\x01\\", Resume: "/r/s.argv", Shell: "/bin/zsh", Zdotdir: "/r/s.zdotdir",
		Zshenv: "env", Zprofile: "profile", GhCaller: "a1", GhLog: "/w/gh.tsv", GhShim: "/plug/gh-shim"}
}

// TestDecodeRestoreRefuses: DecodeRestore takes EncodeRestore's text, and refuses it with any one key
// gone, null, or in upper case, with a key more, or with a name no variable has; and refuses text that
// is not one JSON object in UTF-8. Each error says why, and no refusal gives any data.
func TestDecodeRestoreRefuses(t *testing.T) {
	data := restoreEnvData()
	text, err := EncodeRestore(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeRestore(text); err != nil || !reflect.DeepEqual(got, data) {
		t.Fatalf("DecodeRestore = %q, %v, want %q", got, err, data)
	}
	refuses := func(name, text, why string) {
		t.Helper()
		got, err := DecodeRestore([]byte(text))
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: DecodeRestore's error is %v, want one with %q", name, err, why)
		}
		if !reflect.DeepEqual(got, RestoreData{}) {
			t.Errorf("%s: DecodeRestore gave %q with its error", name, got)
		}
	}
	// edited is text with edit made to its keys.
	edited := func(edit func(map[string]any)) string {
		var m map[string]any
		if err := json.Unmarshal(text, &m); err != nil {
			t.Fatal(err)
		}
		edit(m)
		out, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	keys := []string{"keep", "prefixes", "pane", "project", "resume", "shell", "zdotdir", "zshenv", "zprofile",
		"gh_caller", "gh_log", "gh_shim"}
	for _, key := range keys {
		refuses("no "+key, edited(func(m map[string]any) { delete(m, key) }), key+" is missing")
		refuses("null "+key, edited(func(m map[string]any) { m[key] = nil }), key+" is missing")
		refuses("upper-case "+key, edited(func(m map[string]any) { m[strings.ToUpper(key)] = m[key]; delete(m, key) }), key+" is missing")
	}
	refuses("a key more", edited(func(m map[string]any) { m["run"] = "x" }), `unknown key "run"`)
	refuses("a key in two cases", edited(func(m map[string]any) { m["Project"] = "/other" }), `unknown key "Project"`)
	refuses("a number for a text", edited(func(m map[string]any) { m["shell"] = 1 }), "shell")
	for _, key := range keys[:3] {
		refuses("an empty name in "+key, edited(func(m map[string]any) { m[key] = []string{"LC_", ""} }), `"" is not a variable's name`)
		refuses("a null name in "+key, edited(func(m map[string]any) { m[key] = []any{nil} }), `"" is not a variable's name`)
		refuses("a = in "+key, edited(func(m map[string]any) { m[key] = []string{"A=B"} }), `"A=B" is not a variable's name`)
	}
	for name, text := range map[string]string{"an empty file": "", "the .py": "import os\n", "a list": "[]",
		"cut short": string(text[:len(text)-1]), "text after it": string(text) + "{}"} {
		refuses(name, text, "restore data: ")
	}
	refuses("JSON null", "null", "is missing")
	refuses("bytes that are not UTF-8", strings.Replace(string(text), "a1", "a\xff", 1), "not UTF-8")
}

// TestEncodeRestoreRefuses: EncodeRestore writes nothing DecodeRestore would refuse or read back
// changed: a value that is not UTF-8, an empty prefix, and lists nobody set.
func TestEncodeRestoreRefuses(t *testing.T) {
	for _, c := range []struct {
		name, why string
		edit      func(*RestoreData)
	}{
		{"a project that is not UTF-8", `"/w/\xff" is not UTF-8`, func(d *RestoreData) { d.Project = "/w/\xff" }},
		{"an empty prefix", `"" is not a variable's name`, func(d *RestoreData) { d.Prefixes = []string{""} }},
		{"no names", "keep is missing", func(d *RestoreData) { d.Keep = nil }},
	} {
		d := restoreEnvData()
		c.edit(&d)
		if text, err := EncodeRestore(d); err == nil || !strings.Contains(err.Error(), c.why) || text != nil {
			t.Errorf("%s: EncodeRestore = %q, %v, want no text and an error with %q", c.name, text, err, c.why)
		}
	}
}
