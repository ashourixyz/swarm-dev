package ghenv

import (
	"maps"
	"testing"
)

// envOf is a lookup over env, as os.LookupEnv is over the process's own.
func envOf(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
}

// If Vars named another log, shim, via or cache folder than bin/swarm.sh's exports did, a run's gh calls
// would leave flow's gh_calls section, or its CI gate would read a cache of its own. If it kept a mode
// already set, a run in one project would read by another's gh_api.
func TestVarsSetsAllFive(t *testing.T) {
	got := Vars("/h", "/p", "wait-pr", "rest", envOf(map[string]string{"PATH": "/usr/bin:/bin", "SWARM_GH_API": "graphql"}))
	want := map[string]string{
		"PATH":                 "/h/bin/gh-shim:/usr/bin:/bin",
		"SWARM_GH_LOG":         "/p/.swarm/gh-calls.tsv",
		"SWARM_GH_VIA":         "swarm.sh wait-pr",
		"SWARM_GH_API":         "rest",
		"SWARM_WORKFLOW_CACHE": "/p/.swarm/workflow-cache",
	}
	if !maps.Equal(got, want) {
		t.Errorf("Vars = %q, want %q", got, want)
	}
}

// If Vars gave any with no project, version, update and a hook's direct entry would log to /.swarm.
func TestVarsNoProject(t *testing.T) {
	if got := Vars("/h", "", "version", "rest", envOf(map[string]string{"PATH": "/bin"})); len(got) != 0 {
		t.Errorf("Vars with no project = %q, want none", got)
	}
}

// If the shim were only present, or kept twice, a folder before it would take calls past it.
func TestVarsPath(t *testing.T) {
	const shim = "/h/bin/gh-shim"
	for _, c := range []struct{ name, path, want string }{
		{"absent", "/a:/b", shim + ":/a:/b"},
		{"first already", shim + ":/a", shim + ":/a"},
		{"in the middle", "/a:" + shim + ":/b", shim + ":/a:/b"},
		{"last", "/a:" + shim, shim + ":/a"},
		{"twice in a row", "/a:" + shim + ":" + shim + ":/b", shim + ":/a:/b"},
		{"alone", shim, shim},
		{"empty: no trailing colon, which would add the cwd", "", shim},
		{"another version's shim and an empty entry stay", "/old/bin/gh-shim::/a", shim + ":/old/bin/gh-shim::/a"},
	} {
		if got := Vars("/h", "/p", "next", "", envOf(map[string]string{"PATH": c.path}))["PATH"]; got != c.want {
			t.Errorf("%s: PATH = %q, want %q", c.name, got, c.want)
		}
	}
}

// If an inherited via were replaced, a merge's own wait would be logged as wait-pr's calls, not merge's;
// if a character outside a-z and - stayed, a tab in the command would break the log's columns.
func TestVarsVia(t *testing.T) {
	for _, c := range []struct {
		name, command string
		env           map[string]string
		want          string
	}{
		{"inherited", "wait-pr", map[string]string{"SWARM_GH_VIA": "swarm.sh merge"}, "swarm.sh merge"},
		{"empty counts as unset", "next", map[string]string{"SWARM_GH_VIA": ""}, "swarm.sh next"},
		{"characters dropped", "_Wait\t-pr2é", nil, "swarm.sh ait-pr"},
		{"no command", "", nil, "swarm.sh "},
	} {
		if got := Vars("/h", "/p", c.command, "", envOf(c.env))["SWARM_GH_VIA"]; got != c.want {
			t.Errorf("%s: via = %q, want %q", c.name, got, c.want)
		}
	}
}

// If an empty value were replaced by the default, every test that turns the cache off would write one.
func TestVarsWorkflowCache(t *testing.T) {
	for _, v := range []string{"", "/elsewhere"} {
		got, ok := Vars("/h", "/p", "next", "", envOf(map[string]string{"SWARM_WORKFLOW_CACHE": v}))["SWARM_WORKFLOW_CACHE"]
		if !ok || got != v {
			t.Errorf("cache set to %q = %q, %v; want it kept", v, got, ok)
		}
	}
}
