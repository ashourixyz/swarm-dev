package main

import "testing"

// If a moved entry names the wrong section or flags, stops ignoring its arguments, writes a file, or
// runs with no frame, this goes red. The lines are written out here, not taken from moved.go.
func TestMovedEntriesPrintTheirPointer(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"cost", "swarm.sh cost is now flow's cost section: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD]\n"},
		{"features", "swarm.sh features is now flow's features section: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD]\n"},
		{"review-yield", "swarm.sh review-yield is now flow's reviewers section: " +
			"swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>]\n"},
	} {
		for _, args := range [][]string{{}, {"--since", "2026-01-01"}, {"anything", ""}} {
			got := runFixture(t, handoff("", ""), "", append([]string{c.name}, args...)...)
			if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
				t.Errorf("%s %q: code %d, stdout %q, stderr %q, writes %q; want 0, %q, nothing and none",
					c.name, args, got.code, got.stdout, got.stderr, got.writes, c.want)
			}
		}
		if got := runFixture(t, []string{"PATH=/usr/bin"}, "", c.name); got.code != exitUsage || got.stdout != "" {
			t.Errorf("%s with no frame: code %d, stdout %q; want %d and nothing", c.name, got.code, got.stdout, exitUsage)
		}
	}
}

// If lessons stops pointing at outcomes' recurring block, refuses --all, takes another argument, or
// dies with another code or line, this goes red. The lines are written out here, not taken from moved.go.
func TestMovedLessonsPointsOrRefuses(t *testing.T) {
	want := "swarm.sh lessons is now outcomes' recurring block: swarm.sh outcomes [--since YYYY-MM-DD]\n"
	for _, args := range [][]string{{}, {"--all"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"lessons"}, args...)...)
		if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("lessons %q: code %d, stdout %q, stderr %q, writes %q; want 0, %q, nothing and none",
				args, got.code, got.stdout, got.stderr, got.writes, want)
		}
	}
	for _, args := range [][]string{{"x"}, {""}, {"--all", "--all"}, {"--since", "2026-01-01"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"lessons"}, args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: usage: swarm.sh lessons [--all]\n" {
			t.Errorf("lessons %q: code %d, stdout %q, stderr %q; want 1, nothing and the usage line",
				args, got.code, got.stdout, got.stderr)
		}
	}
	if got := runFixture(t, []string{"PATH=/usr/bin"}, "", "lessons"); got.code != exitUsage || got.stdout != "" {
		t.Errorf("lessons with no frame: code %d, stdout %q; want %d and nothing", got.code, got.stdout, exitUsage)
	}
}
