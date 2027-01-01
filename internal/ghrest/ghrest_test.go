package ghrest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	ghrestListFields = "number,title,state,headRefOid,headRefName,baseRefName,url,createdAt,updatedAt,isDraft,isCrossRepository,mergeCommit,body"
	ghrestViewFields = ghrestListFields + ",changedFiles,mergeable"
	ghrestHeadJQ     = `.headRefOid + " " + (.changedFiles | tostring)`
)

// ghrestRows reads testdata/<name>.json. The files are the two answers to one read each, taken from
// GitHub on 2027-01-01 and cut to the fields read and to each body's first line: prs is PRs by
// number, list is rows of cli/cli's list, and repo is this repo.
func ghrestRows(t *testing.T, name string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatalf("%s.json: %v", name, err)
	}
	return rows
}

// ghrestPick is the rows of rows that keep holds for, never nil, so none prints as [].
func ghrestPick(rows []map[string]any, keep func(map[string]any) bool) []map[string]any {
	return slices.DeleteFunc(append([]map[string]any{}, rows...), func(r map[string]any) bool { return !keep(r) })
}

// ghrestJQ runs the filter of args over doc with the jq on PATH, as gh runs it over the answer.
func ghrestJQ(t *testing.T, args []string, doc any) (string, error) {
	t.Helper()
	in, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("jq", "-r", args[3])
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	return string(out), err
}

// ghrestSame fails t unless args's filter over rest gives want.
func ghrestSame(t *testing.T, args []string, rest, want any) {
	t.Helper()
	out, err := ghrestJQ(t, args, rest)
	if err != nil {
		t.Errorf("%q: jq: %v", args, err)
		return
	}
	var got, wanted any
	text, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal(text, &wanted) != nil || !reflect.DeepEqual(got, wanted) {
		t.Errorf("%q gave\n%swant GraphQL's\n%s", args, out, text)
	}
}

// ghrestForm is the REST form of args, which must have one.
func ghrestForm(t *testing.T, args ...string) []string {
	t.Helper()
	form, ok := Args(Read{Args: args, Default: "o/r"})
	if !ok {
		t.Fatalf("gh %q has no REST form", args)
	}
	return form
}

// If a PR's state came from REST's state alone, a merged PR would read CLOSED; if a null head.repo
// were no fork, a deleted fork's branch would pass for the repo's own. prs also holds a null body,
// which GraphQL gives as "", and a PR with auto-merge enabled.
func TestPRViewGivesGraphQLsAnswer(t *testing.T) {
	rest, graphql := ghrestRows(t, "prs.rest"), ghrestRows(t, "prs.graphql")
	for i, kind := range []string{"open", "fork", "deleted fork", "merged", "closed", "auto-merge", "null body"} {
		t.Run(kind, func(t *testing.T) {
			url := graphql[i]["url"].(string)
			form := ghrestForm(t, "pr", "view", url, "--json", ghrestViewFields)
			repo, n, _ := strings.Cut(strings.TrimPrefix(url, "https://github.com/"), "/pull/")
			if want := "repos/" + repo + "/pulls/" + n; form[1] != want {
				t.Errorf("the path is %s, want %s", form[1], want)
			}
			if !strings.HasSuffix(form[3], " | tojson") {
				t.Errorf("with no filter of the caller's the jq is %s, want it to end in tojson, or gh escapes <, > and &", form[3])
			}
			ghrestSame(t, form, rest[i], graphql[i])
		})
	}
}

// REST calls a merged PR closed, so a list by state must tell the two apart as gh does, whose closed
// holds both. If --head asked REST for the head, or a limit counted rows it then drops, a list would
// lose a PR that gh's has.
func TestPRListGivesGraphQLsAnswer(t *testing.T) {
	rest, graphql := ghrestRows(t, "list.rest"), ghrestRows(t, "list.graphql")
	const fork = "fix/15451-regexp-writer-partial-lines"
	for _, c := range []struct {
		name, state string // state is REST's in the path
		args        []string
		want        func(map[string]any) bool
	}{
		{"default", "open", nil, func(r map[string]any) bool { return r["state"] == "OPEN" }},
		{"open", "open", []string{"--state", "open"}, func(r map[string]any) bool { return r["state"] == "OPEN" }},
		{"closed", "closed", []string{"-s", "closed"}, func(r map[string]any) bool { return r["state"] != "OPEN" }},
		{"merged", "closed", []string{"--state", "merged", "--limit", "1"}, func(r map[string]any) bool { return r["state"] == "MERGED" }},
		{"all", "all", []string{"--state", "all", "--limit", "1000"}, func(map[string]any) bool { return true }},
		{"limit", "all", []string{"--state", "all", "-L", "1"}, func(r map[string]any) bool { return r["number"] == 15498.0 }},
		{"a fork's head", "open", []string{"--head", fork, "--limit", "1"}, func(r map[string]any) bool { return r["headRefName"] == fork }},
	} {
		t.Run(c.name, func(t *testing.T) {
			form := ghrestForm(t, append([]string{"pr", "list", "-R", "cli/cli", "--json", ghrestListFields}, c.args...)...)
			if want := "repos/cli/cli/pulls?state=" + c.state + "&per_page=100"; form[1] != want {
				t.Errorf("the path is %s, want %s", form[1], want)
			}
			page := ghrestPick(rest, func(r map[string]any) bool { return c.state == "all" || r["state"] == c.state })
			want := ghrestPick(graphql, c.want)
			if len(want) == 0 {
				t.Fatal("no row of the fixture is in this list")
			}
			ghrestSame(t, form, page, want)
		})
	}
}

// REST leaves the merge methods out for a login that cannot push, and names a default branch that an
// empty repo does not have. Taken as they are, they would say that the repo forbids a method it
// allows, or has a branch it lacks.
func TestRepoViewGivesGraphQLsAnswer(t *testing.T) {
	rest, graphql := ghrestRows(t, "repo.rest")[0], ghrestRows(t, "repo.graphql")[0]
	form := ghrestForm(t, "repo", "view", "https://github.com/ashourixyz/swarm-dev.git", "--json",
		"nameWithOwner,defaultBranchRef,squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed")
	if want := "repos/ashourixyz/swarm-dev"; form[1] != want {
		t.Errorf("the path is %s, want %s", form[1], want)
	}
	ghrestSame(t, form, rest, graphql)
	for field, cut := range map[string]map[string]any{
		"squashMergeAllowed": {"allow_squash_merge": nil},
		"mergeCommitAllowed": {"allow_merge_commit": nil},
		"rebaseMergeAllowed": {"allow_rebase_merge": nil},
		"defaultBranchRef":   {"default_branch": "main", "size": 0},
	} {
		if out, err := ghrestJQ(t, ghrestForm(t, "repo", "view", "--json", field), cut); err == nil {
			t.Errorf("%s over %v read %q, want jq to fail", field, cut, out)
		}
	}
}

// A page of 100 rows may not be the last, so its list may be cut. Whatever the head or the limit asked
// for, jq must fail, for the caller to run gh's own list.
func TestAFullPageFails(t *testing.T) {
	rows := make([]map[string]any, ghrestPage)
	for i := range rows {
		rows[i] = map[string]any{"number": i, "state": "open", "head": map[string]any{"ref": fmt.Sprint("b", i)}}
	}
	for _, more := range [][]string{nil, {"--head", "b1"}, {"--limit", "1"}, {"--state", "merged"}, {"-q", "length"}} {
		form := ghrestForm(t, append([]string{"pr", "list", "--json", "number"}, more...)...)
		if out, err := ghrestJQ(t, form, rows); err == nil {
			t.Errorf("gh pr list %q over 100 rows gave %q, want jq to fail", more, out)
		}
		if out, err := ghrestJQ(t, form, rows[1:]); err != nil {
			t.Errorf("gh pr list %q over 99 rows: %v, %q", more, err, out)
		}
	}
}

// A branch name is data: joined into the jq raw, one with a quote or \( would end its string and run.
// No name reaches the path of an open list, since REST's head= would drop a fork's PR.
func TestABranchNameIsData(t *testing.T) {
	for name, literal := range map[string]string{
		`a"b`:               `"a\"b"`,
		`a\b`:               `"a\\b"`,
		`a\(1)`:             `"a\\(1)"`,
		`a&b#c`:             `"a\u0026b#c"`,
		`$(x)|y`:            `"$(x)|y"`,
		`" or true) | ("`:   `"\" or true) | (\""`,
		`story/gh-rest-é'%`: `"story/gh-rest-é'%"`,
	} {
		own := `.[] | "\(.number)|\(.headRefName)"`
		got := ghrestForm(t, "pr", "list", "--head", name, "--json", "number,headRefName", "--jq", own)
		want := []string{"api", "repos/o/r/pulls?state=open&per_page=100", "--jq",
			`(if length >= 100 then error("a full page: the list may go on") else [.[] | select(.head.ref == ` + literal +
				`) | {number: .number, headRefName: .head.ref}][:30] end) | ` + own}
		if !slices.Equal(got, want) {
			t.Errorf("--head %s gave\n%q\nwant\n%q", name, got, want)
		}
		rows := []map[string]any{{"number": 1, "head": map[string]any{"ref": "other"}}, {"number": 2, "head": map[string]any{"ref": name}}}
		if out, err := ghrestJQ(t, got, rows); err != nil || out != "2|"+name+"\n" {
			t.Errorf("--head %s kept %q (%v), want only its own PR", name, out, err)
		}
	}
}

// A story's branch is the repo's own, so REST's head= finds all its PRs, and their states must be GraphQL's:
// were a merged PR CLOSED, as REST's state says, status would call its parent lost. GitHub gives an empty list
// for a repo that has moved, so an empty one must fail, as must a full page and another branch's rows alone.
func TestAStoryBranchsStates(t *testing.T) {
	form := ghrestForm(t, "pr", "list", "-R", "o/r", "--head", "story/a&b", "--state", "all", "--json", "state")
	if want := "repos/o/r/pulls?state=all&head=o%3Astory%2Fa%26b&per_page=100"; form[1] != want {
		t.Errorf("the path is %s, want %s", form[1], want)
	}
	row := func(ref, state string, merged any) map[string]any {
		return map[string]any{"state": state, "merged_at": merged, "head": map[string]any{"ref": ref}}
	}
	open, merged, closed := row("story/a&b", "open", nil), row("story/a&b", "closed", "2027-01-01T00:00:00Z"), row("story/a&b", "closed", nil)
	other := row("story/a", "open", nil)
	for _, c := range []struct {
		name string
		rows []map[string]any
		want string // "" for a filter that must fail
	}{
		{"open", []map[string]any{open}, `[{"state":"OPEN"}]`},
		{"merged", []map[string]any{merged}, `[{"state":"MERGED"}]`},
		{"closed", []map[string]any{closed}, `[{"state":"CLOSED"}]`},
		{"each, newest first", []map[string]any{open, other, closed, merged}, `[{"state":"OPEN"},{"state":"CLOSED"},{"state":"MERGED"}]`},
		{"none", []map[string]any{}, ""},
		{"another branch's alone", []map[string]any{other}, ""},
		{"a full page", slices.Repeat([]map[string]any{merged}, ghrestPage), ""},
	} {
		out, err := ghrestJQ(t, form, c.rows)
		if (err != nil) != (c.want == "") || strings.TrimSpace(out) != c.want {
			t.Errorf("%s: jq gave %q, %v; want %q, or a failure for none", c.name, out, err, c.want)
		}
	}
}

// Each single-call read that docs/reference-models.md's groups name, as its site passes it, has a form.
func TestEverySitesReadHasAForm(t *testing.T) {
	const pr, origin = "https://github.com/o/r/pull/7", "git@github.com:o/r.git"
	for _, args := range [][]string{
		{"pr", "view", "7", "--repo", "o/r", "--json", "state"},
		{"pr", "view", "7", "--repo", "o/r", "--json", "headRefOid", "--jq", ".headRefOid"},
		{"pr", "view", pr, "--json", "headRefOid,changedFiles", "--jq", ghrestHeadJQ},
		{"pr", "view", "7", "--repo", "o/r", "--json", "state,headRefOid"},
		{"pr", "view", pr, "--json", "baseRefName,headRefOid", "--jq", `.baseRefName + " " + .headRefOid`},
		{"pr", "view", "7", "--repo", "o/r", "--json", "headRefOid,changedFiles,baseRefName"},
		{"pr", "view", "7", "--repo", "o/r", "--json", "headRefOid,state,baseRefName,changedFiles", "--jq",
			`[.headRefOid, .state, .baseRefName, (.changedFiles | tostring)] | join(" ")`},
		{"pr", "view", "7", "--repo", "o/r", "--json", "state,headRefOid,baseRefName,changedFiles,headRefName"},
		{"pr", "view", pr, "--json", "baseRefName,changedFiles", "--jq", `.baseRefName + " " + (.changedFiles | tostring)`},
		{"pr", "view", "7", "-R", "o/r", "--json", "headRefName", "--jq", ".headRefName"},
		{"pr", "view", pr, "--json", "body", "--jq", ".body"},
		{"pr", "view", "7", "--json", "body"},
		{"pr", "view", "7", "--repo", "o/r", "--json", "body,url"},
		{"pr", "view", "7", "--repo", "o/r", "--json", "state,mergeCommit"},
		{"pr", "view", pr, "--json", "state,isDraft,headRefOid"},
		{"pr", "view", pr, "--json", "state,headRefOid,mergeable", "--jq", `.state + " " + .headRefOid + " " + .mergeable`},
		{"pr", "view", "7", "--repo", "o/r", "--json", "headRefOid,mergeable,baseRefName,state,changedFiles,headRefName", "-q", ".state"},
		{"pr", "view", pr, "--json", "url,state,headRefName,createdAt"},
		{"pr", "view", "7", "--repo", "o/r", "--json", "isCrossRepository"},
		{"pr", "view", pr, "--json", "createdAt", "--jq", ".createdAt"},
		{"pr", "view", pr, "--json", "updatedAt", "-q", ".updatedAt"},
		{"pr", "list", "--repo", "o/r", "--head", "story/x", "--state", "open", "--json", "url"},
		{"pr", "list", "-R", origin, "--head", "story/x", "--state", "open", "--json", "url", "--jq", ".[0].url // empty"},
		{"pr", "list", "-R", origin, "--head", "story/x", "--state", "open", "--json", "url,headRefName,isCrossRepository"},
		{"pr", "list", "-R", origin, "--head", "story/x", "--state", "open", "--json", "url,body,headRefOid,isCrossRepository"},
		{"pr", "list", "--head", "story/x", "--state", "all", "--json", "state"},
		{"pr", "list", "-R", origin, "--head", "story/x", "--state", "all", "--json", "state", "-q", `[.[] | select(.state != "CLOSED")] | length`},
		{"pr", "list", "-R", origin, "--state", "open", "--limit", "1000", "--json", "headRefName", "--jq", ".[].headRefName"},
		{"pr", "list", "--state", "open", "--limit", "200", "--json", "number,title,headRefName,isDraft,url"},
		{"pr", "list", "--repo", "github.com/o/r", "--state", "open", "--limit", "1000", "--json", "number,url,headRefName"},
		{"pr", "list", "-R", "https://github.com/o/r", "--state", "open", "--limit", "1000", "--json", "url,headRefName,isCrossRepository"},
		{"pr", "list", "-R", "o/r", "--state", "open", "--limit", "1000", "--json", "url,headRefName,headRefOid,isCrossRepository"},
		{"repo", "view", origin, "--json", "nameWithOwner", "-q", ".nameWithOwner"},
		{"repo", "view", "https://github.com/o/r.git", "--json", "nameWithOwner"},
		{"repo", "view", "o/r", "--json", "squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed"},
		{"repo", "view", "o/r", "--json", "defaultBranchRef"},
	} {
		form, ok := Args(Read{Args: args, GHHost: "github.com", Default: "o/r"})
		if !ok {
			t.Errorf("gh %q has no REST form", args)
			continue
		}
		path, _, _ := strings.Cut(form[1], "?")
		if want := map[string]string{"pr view": "repos/o/r/pulls/7", "pr list": "repos/o/r/pulls", "repo view": "repos/o/r"}[args[0]+" "+args[1]]; path != want {
			t.Errorf("gh %q reads %s, want %s", args, path, want)
		}
		if i := slices.IndexFunc(args, func(a string) bool { return a == "--jq" || a == "-q" }); i > 0 && !strings.HasSuffix(form[3], " | "+args[i+1]) {
			t.Errorf("gh %q runs %s, which does not end in the caller's own filter", args, form[3])
		}
	}
}

// A call with any part REST may answer otherwise has no form: taken for known, it would print a wrong
// or a partial answer as the whole. Each case is one part changed in a call that has a form.
func TestNotKnown(t *testing.T) {
	view := func(more ...string) Read {
		return Read{Args: append([]string{"pr", "view", "7"}, more...), Default: "o/r"}
	}
	list := func(more ...string) Read { return Read{Args: append([]string{"pr", "list"}, more...), Default: "o/r"} }
	cases := []Read{
		{Args: nil, Default: "o/r"}, {Args: []string{"pr"}, Default: "o/r"},
		{Args: []string{"pr", "merge", "7"}, Default: "o/r"}, {Args: []string{"pr", "ready", "7"}, Default: "o/r"},
		{Args: []string{"pr", "checks", "7", "--json", "state"}, Default: "o/r"},
		{Args: []string{"issue", "view", "7", "--json", "state"}, Default: "o/r"},
		{Args: []string{"api", "graphql", "-f", "query=x"}, Default: "o/r"},
		{Args: []string{"repo", "view", "r", "--json", "nameWithOwner"}, Default: "o/r"},
		{Args: []string{"repo", "view", "", "--json", "nameWithOwner"}, Default: "o/r"},
		{Args: []string{"repo", "view", "o/r", "o/s", "--json", "nameWithOwner"}},
		{Args: []string{"repo", "view", "o/r", "--json", "description"}},
		{Args: []string{"repo", "view", "-R", "o/r", "--json", "nameWithOwner"}},
		view(), view("--json"), view("--json", ""), view("--json", "state,"), view("--json", "state, body"), view("--json", "State"),
		view("--json=state"), view("--json", "state", "--json", "body"), view("--json", "state", "-q", ""), view("--json", "state", "--jq"),
		view("--json", "state", "--web"), view("--json", "state", "--template", "x"), view("--json", "state", "--comments"),
		view("--json", "state", "--"), view("--json", "state", "8"), view("--json", "state", "--state", "open"),
		list("7", "--json", "url"), list("--json", "url", "--author", "@me"), list("--json", "url", "--search", "x"),
		list("--json", "url", "--base", "main"), list("--json", "url", "--state", "OPEN"), list("--json", "url", "--state", "draft"),
		list("--json", "url", "--limit", "0"), list("--json", "url", "--limit", "-1"), list("--json", "url", "--limit", "010"),
		list("--json", "url", "--limit", "x"), list("--json", "url", "--head", ""), list("--json", "url", "--head", "a\xffb"),
		list("--json", "url", "--head", "b", "--state", "all"), list("--json", "url", "--head", "b", "--state", "merged"),
		list("--json", "url", "--head", "b", "--state", "closed"), list("--json", "state", "--head", "b", "--state", "all"),
		list("--json", "url", "--head", "story/b", "--state", "all"), list("--json", "state,url", "--head", "story/b", "--state", "all"),
		list("--json", "state", "--head", "story/b", "--state", "merged"), list("--json", "state", "--head", "story/b", "--state", "closed"),
		list("--json", "mergeable"), list("--json", "changedFiles"),
	}
	for _, f := range []string{"statusCheckRollup", "commits", "files", "reviews", "reviewDecision", "autoMergeRequest", "mergedAt"} {
		cases = append(cases, view("--json", "number,"+f), list("--json", f+",number"))
	}
	for _, pr := range []string{"", "story/x", "0", "07", "#7", "7x", "http://github.com/o/r/pull/7", "https://ghe.io/o/r/pull/7",
		"https://github.com/o/r/pull/7/files", "https://github.com/o/../pull/7", "https://github.com/o/r/issues/7"} {
		cases = append(cases, Read{Args: []string{"pr", "view", pr, "--json", "state"}, Default: "o/r"})
	}
	for _, repo := range []string{"", "r", "o/", "o/..", "o/.", "o/r/s", "o/r.git", "ghe.io/o/r", "https://ghe.io/o/r", "git@ghe.io:o/r",
		"https://github.com/o/r/pull/7", "https://t@github.com/o/r", "https://github.com/o/.git", "o/r?x", "{owner}/{repo}", "o/r\n"} {
		args := []string{"--json", "url"}
		cases = append(cases, view(append(args, "-R", repo)...), list(append(args, "--repo", repo)...),
			Read{Args: []string{"pr", "view", "https://github.com/o/r/pull/7", "--json", "url", "-R", repo}},
			Read{Args: []string{"repo", "view", "--json", "nameWithOwner"}, Default: repo})
	}
	for _, r := range []Read{{GHHost: "ghe.io"}, {GHRepo: "o/r"}} {
		r.Args, r.Default = []string{"pr", "view", "7", "-R", "o/r", "--json", "state"}, "o/r"
		cases = append(cases, r)
	}
	for _, r := range cases {
		if form, ok := Args(r); ok || form != nil {
			t.Errorf("%+q gave %q, want no form", r, form)
		}
	}
}

// gh's own {owner}/{repo} names github.com's repo where the folder's origin may be on another host, so a
// call that names no repo takes the caller's, and has no form without one. A PR's URL names its own.
func TestTheRepoIsNamedOrThereIsNoForm(t *testing.T) {
	for _, args := range [][]string{{"pr", "view", "7", "--json", "url"}, {"pr", "list", "--json", "url"}, {"repo", "view", "--json", "nameWithOwner"}} {
		if form, ok := Args(Read{Args: args}); ok || strings.Contains(strings.Join(form, " "), "{owner}") {
			t.Errorf("gh %q with no repo gave %q, want no form", args, form)
		}
		if form := ghrestForm(t, args...); !strings.HasPrefix(form[1], "repos/o/r") {
			t.Errorf("gh %q reads %s, want the caller's repo", args, form[1])
		}
	}
	form := ghrestForm(t, "pr", "view", "https://github.com/a/b/pull/7", "-R", "c/d", "--json", "url")
	if want := "repos/a/b/pulls/7"; form[1] != want {
		t.Errorf("a PR's URL beside -R reads %s, want %s, as gh does", form[1], want)
	}
}
