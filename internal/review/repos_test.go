package review

import (
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// If Repos stops counting the story's own repo: line, drops the repo a touches entry's prefix names,
// counts one repo twice, or reads the project's own name as a second repo, a row goes red. If
// SpanLine refuses a story that names one repo, or stops naming each repo it names, a row goes red.
func TestReposAndSpanLine(t *testing.T) {
	const project = "swarm-dev"
	for _, tc := range []struct {
		name    string
		fm      map[string]string
		entries []touchesrows.Entry
		repos   []string
		line    string
	}{
		{"the project's own files", map[string]string{}, []touchesrows.Entry{{File: "a.go"}, {File: "b.go"}},
			[]string{project}, ""},
		{"a repo: and its own files", map[string]string{"repo": "app"}, []touchesrows.Entry{{Repo: "app", File: "main.go"}},
			[]string{"app"}, ""},
		{"a repo: that names the project", map[string]string{"repo": project}, []touchesrows.Entry{{File: "a.go"}},
			[]string{project}, ""},
		{"a template repo beside the app", map[string]string{"repo": "app"},
			[]touchesrows.Entry{{Repo: "app", File: "main.go"}, {Repo: "template", File: "base.tf"}, {Repo: "template", File: "vars.tf"}},
			[]string{"app", "template"},
			"s names app and template in its repo: and touches, but a story builds in one repo and its review agent reviews only that repo's PR; split it into one story per repo, each with its own repo: line"},
		{"touches only in another repo", map[string]string{}, []touchesrows.Entry{{Repo: "app", File: "main.go"}},
			[]string{project, "app"},
			"s names swarm-dev and app in its repo: and touches, but a story builds in one repo and its review agent reviews only that repo's PR; split it into one story per repo, each with its own repo: line"},
		{"three repos", map[string]string{"repo": "app"}, []touchesrows.Entry{{Repo: "lib", File: "x"}, {File: "y"}},
			[]string{"app", "lib", project},
			"s names app, lib and swarm-dev in its repo: and touches, but a story builds in one repo and its review agent reviews only that repo's PR; split it into one story per repo, each with its own repo: line"},
	} {
		repos := Repos(tc.fm, tc.entries, project)
		if !slices.Equal(repos, tc.repos) {
			t.Errorf("%s: Repos gave %q; want %q", tc.name, repos, tc.repos)
		}
		if got := SpanLine("s", repos); got != tc.line {
			t.Errorf("%s: SpanLine gave %q; want %q", tc.name, got, tc.line)
		}
	}
}
