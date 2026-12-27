package agentenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// RestoreData is what RestoreText bakes into a session's <session>.py, as data: the values a restore
// needs beside the restored pane's own environment. No value of the pane's is in it.
type RestoreData struct {
	Keep     []string `json:"keep"`      // the names kept of the pane's environment (Lists.Keep)
	Prefixes []string `json:"prefixes"`  // and every name that starts with one of these
	Pane     []string `json:"pane"`      // herdr's names for a pane, each dropped when the pane left it empty
	Project  string   `json:"project"`   // SwarmProject's value
	Resume   string   `json:"resume"`    // SwarmResume's value
	Shell    string   `json:"shell"`     // SHELL's value
	Zdotdir  string   `json:"zdotdir"`   // ZDOTDIR's value, the folder ZdotFiles' files go in
	Zshenv   string   `json:"zshenv"`    // the .zshenv there, with no newline at its end
	Zprofile string   `json:"zprofile"`  // and its .zprofile
	GhCaller string   `json:"gh_caller"` // SwarmGhCaller's value
	GhLog    string   `json:"gh_log"`    // SwarmGhLog's value, empty when swarm.sh has none
	GhShim   string   `json:"gh_shim"`   // gh-shim's folder, first on PATH
}

// RestoreData is x as the data RestoreText bakes in for it.
func (l Lists) RestoreData(x Restore) RestoreData {
	keep, prefixes := l.Keep(x.Names)
	shell, _, _ := strings.Cut(x.Shell, " ")
	return RestoreData{Keep: keep, Prefixes: prefixes, Pane: l.HerdrPaneEnv, Project: x.Project, Resume: x.Resume,
		Shell: shell, Zdotdir: x.Zdotdir, Zshenv: l.ZdotEnv, Zprofile: l.ZdotProfile,
		GhCaller: x.Name, GhLog: x.GhLog, GhShim: x.GhShim}
}

// EncodeRestore is d as one JSON object, which DecodeRestore reads back as it was. It refuses what
// DecodeRestore would refuse, so a start fails and not the restore after it.
//
// ponytail: it refuses a value that is not UTF-8 too, which JSON cannot hold and RestoreText could; a
// byte escape of our own if a project's path ever holds one.
func EncodeRestore(d RestoreData) ([]byte, error) {
	for _, s := range slices.Concat(d.Keep, d.Prefixes, d.Pane, []string{d.Project, d.Resume, d.Shell, d.Zdotdir,
		d.Zshenv, d.Zprofile, d.GhCaller, d.GhLog, d.GhShim}) {
		if !utf8.ValidString(s) {
			return nil, fmt.Errorf("restore data: %q is not UTF-8", s)
		}
	}
	text, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if _, err := DecodeRestore(text); err != nil {
		return nil, err
	}
	return text, nil
}

// DecodeRestore reads EncodeRestore's JSON. It fails closed: text that is not one JSON object in
// UTF-8, a key missing, null, unknown or in another case, and a name or prefix that is not a
// variable's are each an error, and give no data. An empty prefix would keep every variable.
func DecodeRestore(text []byte) (RestoreData, error) {
	if !utf8.Valid(text) {
		return RestoreData{}, errors.New("restore data: not UTF-8")
	}
	var got, want map[string]json.RawMessage
	if err := json.Unmarshal(text, &got); err != nil {
		return RestoreData{}, fmt.Errorf("restore data: %w", err)
	}
	keys, err := json.Marshal(RestoreData{})
	if err == nil {
		err = json.Unmarshal(keys, &want)
	}
	if err != nil {
		return RestoreData{}, err
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if v, ok := got[key]; !ok || string(v) == "null" {
			return RestoreData{}, fmt.Errorf("restore data: %s is missing", key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[key]; !ok {
			return RestoreData{}, fmt.Errorf("restore data: unknown key %q", key)
		}
	}
	var d RestoreData
	if err := json.Unmarshal(text, &d); err != nil {
		return RestoreData{}, fmt.Errorf("restore data: %w", err)
	}
	for _, n := range slices.Concat(d.Keep, d.Prefixes, d.Pane) {
		if !launchName.MatchString(n) {
			return RestoreData{}, fmt.Errorf("restore data: %q is not a variable's name", n)
		}
	}
	return d, nil
}

// RestoreEnv is the environment RestoreText's wrapper gives claude in a pane whose environment is
// environ, as NAME=value strings sorted. It keeps d.Keep's names and d.Prefixes', with the pane's
// values, the first entry for a name as Python reads it; sets SwarmProject, SwarmResume, SHELL,
// ZDOTDIR, SwarmGhLog and SwarmGhCaller to d's; puts d.GhShim first on PATH, with no colon when either
// is empty; drops SwarmGhVia and SwarmRunTimed, the starting command's; sets GPG_TTY to tty, the
// pane's terminal, when it has one; and drops each d.Pane name whose value is empty.
//
// One thing the wrapper does that this does not: in a pane whose locale is C, python3 itself adds
// LC_CTYPE to its environment (PEP 538), and the LC_ prefix keeps it. LaunchText's agent has none either.
func RestoreEnv(environ []string, d RestoreData, tty string) []string {
	env := map[string]string{}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if _, seen := env[k]; ok && !seen && restoreEnvKeeps(d, k) {
			env[k] = v
		}
	}
	path := slices.DeleteFunc([]string{d.GhShim, env["PATH"]}, func(p string) bool { return p == "" })
	maps.Copy(env, map[string]string{SwarmProject: d.Project, SwarmResume: d.Resume, "SHELL": d.Shell, "ZDOTDIR": d.Zdotdir,
		SwarmGhLog: d.GhLog, SwarmGhCaller: d.GhCaller, "PATH": strings.Join(path, ":")})
	delete(env, SwarmGhVia)
	delete(env, SwarmRunTimed)
	if tty != "" {
		env["GPG_TTY"] = tty
	}
	for _, n := range d.Pane {
		if env[n] == "" {
			delete(env, n)
		}
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	slices.Sort(out)
	return out
}

// restoreEnvKeeps reports whether a restore keeps the pane's variable name.
func restoreEnvKeeps(d RestoreData, name string) bool {
	return slices.Contains(d.Keep, name) ||
		slices.ContainsFunc(d.Prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

// ZdotFiles is what d.Zdotdir holds once a restore has made it afresh: each file's name and text.
func ZdotFiles(d RestoreData) map[string]string {
	return map[string]string{".zshenv": d.Zshenv + "\n", ".zprofile": d.Zprofile + "\n"}
}

// ZdotNotOwned is why a restore stops when zdotdir is not a folder, or is another user's.
func ZdotNotOwned(zdotdir string) string {
	return "swarm: " + zdotdir + " is not a folder of this user's, so the agent is not restored"
}

// ZdotHoldsMore is why a restore stops when zdotdir, made afresh, holds more than ZdotFiles' two.
func ZdotHoldsMore(zdotdir string) string {
	return "swarm: " + zdotdir + " holds more than its two files, so the agent is not restored"
}
