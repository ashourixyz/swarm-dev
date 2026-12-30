package main

// The cases only the bash test of an epic's wait checked, moved from it: whose PR stops an idle builder's
// nudges when its story is in a repo of its own.

import (
	"maps"
	"testing"
)

// movedWaitRepoGh is gh for `pr list`: story/a has the PRs in prs.json in the repo whose origin pr-in
// names, and none in another. The call's own -q runs over them through jq.
const movedWaitRepoGh = `prs='[]'
case "$*" in "pr list -R $(cat "$R/pr-in") --head story/a --state all "*) prs="$(cat "$R/prs.json")" ;; esac
q=.; while [ $# -gt 0 ]; do [ "$1" != -q ] || q="$2"; shift; done
echo "$prs" | jq -r "$q"
`

// An idle builder of a story in repos_dir's svc is nudged until svc's origin has a PR of its branch that is
// open. A PR in another repo is not its own, and a closed one is an earlier attempt's. If wait asks another
// repo than the story's, or counts a closed PR, a case goes red.
func TestMovedWaitRepoNudges(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	const svc, open, closed = "https://github.com/o/svc.git", `{"state":"OPEN"}`, `{"state":"CLOSED"}`
	repos := movedWaitFx{root: t.TempDir()}
	movedWaitGit(t, repos, repos.root, "init", "-q", "svc")
	movedWaitGit(t, repos, repos.root+"/svc", "remote", "add", "origin", svc)

	base := maps.Clone(movedWaitBuilder)
	maps.Copy(base, files{
		"claude.json":               movedWaitSessions("sess=idle"),
		"proj/.claude/swarm/config": "repos_dir = " + repos.root + "\n",
		"proj/docs/stories/a.md":    "---\nstatus: ready\nkind: code\nrepo: svc\n---\n\n# a\n",
		"on/gh pr list":             movedWaitRepoGh,
		"pr-in":                     svc + "\n",
	})
	nudges := func(name string, n int, f files) movedWaitCase {
		return movedWaitCase{name: name, files: f, args: []string{"wait", "a", "40000"}, want: "idle|0",
			calls:  map[string]int{"herdr agent prompt": n, "herdr agent prompt w:9 From swarm: you are idle and story/a has no PR.": n},
			events: map[string]int{"\tnudge\ta\t": n}}
	}
	movedWaitCases(t, base, []movedWaitCase{
		nudges("an open PR in the story's repo", 0, files{"prs.json": "[" + open + "]"}),
		nudges("an open PR only in another repo", 3, files{"prs.json": "[" + open + "]", "pr-in": "https://github.com/o/other.git\n"}),
		nudges("a retry whose only PR is closed", 3, files{"prs.json": "[" + closed + "]"}),
		nudges("a retry with an open PR beside the closed one", 0, files{"prs.json": "[" + closed + "," + open + "]"}),
	})
}
