package release

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The push every case plans for: publishBase holds 1.0.0, and publishBump, the pushed commit, 1.1.0.
const (
	publishBase    = "ba5e000000000000000000000000000000000000"
	publishBump    = "b00b000000000000000000000000000000000000"
	publishZeros   = "0000000000000000000000000000000000000000"
	publishRoot    = "../.."
	publishBuild   = publishRoot + "/scripts/build.sh"
	publishListMax = 30 * time.Second

	publishRefPath = "repos/o/r/git/ref/heads/prerelease"
	publishCmpPath = "repos/o/r/compare/" + publishBase + "..." + publishBump
	publishTagPath = "repos/o/r/git/ref/tags/v1.1.0"
	publishRelPath = "--paginate repos/o/r/releases?per_page=100"
)

// publishReads is the four gh reads of a plan, in order: each plan makes the first few of them.
var publishReads = []string{publishRefPath, publishCmpPath, publishTagPath, publishRelPath}

// Real gh's answers: a 404, which exits 1 with its JSON body on stdout, and a read that failed.
var (
	publishAbsent = iface.GhResult{Exit: 1, Stdout: []byte(`{"message":"Not Found","status":"404"}`), Stderr: []byte("gh: Not Found (HTTP 404)\n")}
	publishBroken = iface.GhResult{Exit: 1, Stderr: []byte("gh: Bad Gateway (HTTP 502)\r\nmore\n")}
)

// publishHost answers each gh api call by its arguments after api, joined, and fails the test on a call
// it has no answer for.
type publishHost struct {
	t       *testing.T
	answers map[string]iface.GhResult
	calls   []string
}

func (h *publishHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args[1:], " ")
	h.calls = append(h.calls, call)
	r, ok := h.answers[call]
	if args[0] != "api" || !ok {
		h.t.Errorf("gh %s: no answer for this call", strings.Join(args, " "))
		return iface.GhResult{Exit: 1, Stderr: []byte("no answer for this call\n")}
	}
	return r
}

// publishRepo answers git show <commit>:.claude-plugin/plugin.json from its files, by commit, and
// fails as git does for a commit it does not hold.
type publishRepo struct {
	iface.Repo
	t     *testing.T
	files map[string]string
}

func (r publishRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if len(call.Args) != 2 || call.Args[0] != "show" || call.Dir != publishRoot {
		r.t.Errorf("git -C %s %q: want only a show in %s", call.Dir, call.Args, publishRoot)
	}
	commit, ok := strings.CutSuffix(call.Args[1], ":.claude-plugin/plugin.json")
	text, held := r.files[commit]
	if !ok || !held {
		return iface.GitResult{Code: 128, Stderr: "fatal: invalid object name\n"}, nil
	}
	return iface.GitResult{Stdout: text}, nil
}

func publishOK(body string) iface.GhResult { return iface.GhResult{Stdout: []byte(body + "\n")} }

func publishPlugin(version string) string { return `{"name": "p", "version": ` + version + `}` }

// publishRefJSON is gh's answer for a git ref: its object of kind at sha.
func publishRefJSON(ref, kind, sha string) iface.GhResult {
	return publishOK(`{"ref": "` + ref + `", "object": {"type": "` + kind + `", "sha": "` + sha + `"}}`)
}

func publishTagAt(kind, sha string) iface.GhResult {
	return publishRefJSON("refs/tags/v1.1.0", kind, sha)
}

func publishStatus(status string) iface.GhResult { return publishOK(`{"status": "` + status + `"}`) }

// publishRel is a release as the releases list has it, each file an asset in state uploaded, or in the
// state after its colon.
func publishRel(tag string, draft bool, target string, files ...string) string {
	assets := make([]map[string]string, len(files))
	for i, f := range files {
		name, state, ok := strings.Cut(f, ":")
		if !ok {
			state = "uploaded"
		}
		assets[i] = map[string]string{"name": name, "state": state}
	}
	b, err := json.Marshal(map[string]any{"tag_name": tag, "draft": draft, "target_commitish": target, "assets": assets})
	if err != nil {
		panic(err) // maps of strings and a bool always encode
	}
	return string(b)
}

// publishList is the releases list on two pages, one JSON list after another, with one and two added to
// the first and the second. Each page starts with releases only a loose match takes for v1.1.0.
func publishList(one, two []string) iface.GhResult {
	p1 := append([]string{publishRel("v1.1.0-rc1", true, ""), publishRel("v1.0.0", false, "")}, one...)
	p2 := append([]string{publishRel("v1.1.00", false, ""), publishRel("v1.1", false, "")}, two...)
	return publishOK("[" + strings.Join(p1, ",") + "]\n[" + strings.Join(p2, ",") + "]")
}

func publishOne(releases ...string) iface.GhResult { return publishList(releases, nil) }

type publishCase struct {
	name string
	// push changes the push, files adds to the plugin.json at each commit and gh to gh's answers, over
	// a new release's: the branch behind, no tag and no release.
	push  func(*PublishIn)
	files map[string]string
	gh    map[string]iface.GhResult
	list  func() (string, bool) // build.sh --list, the real one's when nil
	reads int                   // how many of publishReads the plan makes
	steps string                // "" for a refusal
	line  string                // after publish-release: and, on a plan, the steps
}

func publishBefore(sha string) func(*PublishIn) { return func(in *PublishIn) { in.Before = sha } }

func publishLists(out string, ok bool) func() (string, bool) {
	return func() (string, bool) { return out, ok }
}

// publishContract is what the real scripts/build.sh --list prints, and the ten files it names.
func publishContract(t *testing.T) (list string, files []string) {
	t.Helper()
	b, err := store.Files{}.ReleaseContract(publishRoot, publishListMax)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		switch f := strings.Split(line, "\t"); f[0] {
		case "asset":
			files = append(files, f[2])
		case "checksums", "licences":
			files = append(files, f[1])
		}
	}
	if len(files) != 10 || files[8] != "SHA256SUMS" || files[9] != "THIRD-PARTY-LICENSES" {
		t.Fatalf("build.sh --list names %q; want ten files, SHA256SUMS and THIRD-PARTY-LICENSES last", files)
	}
	return string(b), files
}

const (
	publishNew     = "draft attach publish"
	publishNewWhy  = "v1.1.0 at b00b000 has no tag and no release; "
	publishBehind  = "prerelease at ba5e000 is behind it"
	publishAtIt    = "prerelease is at it already"
	publishPast    = "prerelease at ba5e000 is past it"
	publishLacks   = "v1.1.0's published release lacks "
	publishNoWrite = ", and plan never writes to a published release"
	publishNoRel   = "gh's answer for the releases is not a list of releases"
	publishNoSuch  = "), and plan publishes only a release whose tag does not exist yet"
)

// publishPushCases are the pushes decided from the push and the two versions, and the bumps that get
// past them.
func publishPushCases() []publishCase {
	version := func(name, v, line string) publishCase {
		return publishCase{name: name, files: map[string]string{publishBump: publishPlugin(v)}, line: line}
	}
	bump := func(name string, push func(*PublishIn), files map[string]string) publishCase {
		return publishCase{name: name, push: push, files: files, reads: 4, steps: publishNew + " move", line: publishNewWhy + publishBehind}
	}
	from := func(v string) map[string]string { return map[string]string{publishBase: publishPlugin(v)} }
	return []publishCase{
		{name: "no bump", files: from(`"1.1.0"`), steps: "none", line: `the version "1.1.0" at b00b000 is BEFORE's: no bump`},
		bump("a bump", nil, nil),
		bump("BEFORE all zeros", publishBefore(publishZeros), nil),
		bump("an empty BEFORE", publishBefore(""), nil),
		bump("BEFORE's version is not MAJOR.MINOR.PATCH", nil, from(`"9.9"`)),
		bump("BEFORE's plugin.json is not JSON", nil, from("{")),
		version("1.2", `"1.2"`, `the version "1.2" at b00b000 is not MAJOR.MINOR.PATCH`),
		version("lower", `"0.9.0"`, "the version 0.9.0 at b00b000 is not greater than BEFORE's 1.0.0"),
		version("the same number written another way", `"1.00.0"`, "the version 1.00.0 at b00b000 is not greater than BEFORE's 1.0.0"),
		version("a newline at its end", `"1.1.0\n"`, `the version "1.1.0\n" at b00b000 is not MAJOR.MINOR.PATCH`),
		{name: "an empty version with BEFORE all zeros", push: publishBefore(publishZeros), files: map[string]string{publishBump: publishPlugin(`""`)},
			line: `the version "" at b00b000 is not MAJOR.MINOR.PATCH`},
		{name: "lower as a number and higher as text", files: map[string]string{publishBase: publishPlugin(`"1.0.10"`), publishBump: publishPlugin(`"1.0.9"`)},
			line: "the version 1.0.9 at b00b000 is not greater than BEFORE's 1.0.10"},
		{name: "lower than a version past 2^63", // VersionGT wraps BEFORE's to a negative, so it would take this one
			files: map[string]string{publishBase: publishPlugin(`"9223372036854775808.0.0"`), publishBump: publishPlugin(`"9223372036854775807.0.0"`)},
			line:  "the version 9223372036854775807.0.0 at b00b000 is not greater than BEFORE's 9223372036854775808.0.0"},
		version("plugin.json is not JSON", "", "cannot read the version in .claude-plugin/plugin.json at b00b000"),
		version("a version that is no string", "1", "cannot read the version in .claude-plugin/plugin.json at b00b000"),
		{name: "no plugin.json at SHA", push: func(in *PublishIn) { in.SHA = "c" + publishZeros[1:] }, line: "cannot read the version in .claude-plugin/plugin.json at c000000"},
		{name: "a short SHA", push: func(in *PublishIn) { in.SHA = "b00b000" }, line: "SHA 'b00b000' is not a commit SHA"},
		{name: "a SHA with a newline after it", push: func(in *PublishIn) { in.SHA += "\n" }, line: "SHA '" + publishBump + " ' is not a commit SHA"},
		{name: "a REPO with no owner", push: func(in *PublishIn) { in.Repo = "r" }, line: "REPO 'r' is not owner/name"},
		{name: "a REPO with a path after it", push: func(in *PublishIn) { in.Repo = "o/r/x" }, line: "REPO 'o/r/x' is not owner/name"},
		{name: "a REF that is no branch name", push: func(in *PublishIn) { in.Ref = "a?b" }, line: "REF 'a?b' is not a branch name"},
	}
}

// publishReadCases are the branch's states and each gh read's failures.
func publishReadCases() []publishCase {
	at := func(name string, reads int, path string, r iface.GhResult, line string) publishCase {
		return publishCase{name: name, reads: reads, gh: map[string]iface.GhResult{path: r}, line: line}
	}
	drops := func(name, status, why string) publishCase {
		c := at(name, 4, publishCmpPath, publishStatus(status), publishNewWhy+why)
		c.steps = publishNew
		return c
	}
	const (
		noCommit = "gh's answer for the branch prerelease names no commit"
		noObject = "gh's answer for the tag v1.1.0 names no object"
		noStatus = "gh's compare of prerelease with b00b000 has no status a release knows: "
		noCmp    = "gh cannot read prerelease compared with b00b000: exit 1, gh: "
		noRels   = "gh cannot read the releases: exit "
	)
	return []publishCase{
		drops("the branch at the commit drops move", "identical", publishAtIt),
		drops("the branch past the commit drops move", "behind", publishPast),
		at("a missing branch", 1, publishRefPath, publishAbsent, "the branch prerelease does not exist, and a release never creates it"),
		at("a diverged branch", 2, publishCmpPath, publishStatus("diverged"), "the branch prerelease at ba5e000 has diverged from b00b000, and a release only moves it forward"),
		at("a branch answer for another branch", 1, publishRefPath, publishRefJSON("refs/heads/prerelease2", "commit", publishBase), noCommit),
		at("a branch at no commit", 1, publishRefPath, publishRefJSON("refs/heads/prerelease", "tag", publishBase), noCommit),
		at("a branch with a short SHA", 1, publishRefPath, publishRefJSON("refs/heads/prerelease", "commit", "ba5e000"), noCommit),
		at("a branch answer that is not JSON", 1, publishRefPath, publishOK("<html>"), noCommit),
		at("a compare status it does not know", 2, publishCmpPath, publishStatus("sideways"), noStatus+"'sideways'"),
		at("a compare with no status", 2, publishCmpPath, publishOK("{}"), noStatus+"''"),
		at("a tag answer for another tag", 3, publishTagPath, publishRefJSON("refs/tags/v1.1.0-rc1", "commit", publishBump), noObject),
		at("a tag answer that is a list", 3, publishTagPath, publishOK("[]"), noObject),
		at("a tag whose object is no object", 3, publishTagPath, publishOK(`{"ref": "refs/tags/v1.1.0", "object": "x"}`), noObject),
		at("a failed read of the branch", 1, publishRefPath, publishBroken, "gh cannot read the branch prerelease: exit 1, gh: Bad Gateway (HTTP 502)"),
		at("a failed read of the compare", 2, publishCmpPath, publishBroken, noCmp+"Bad Gateway (HTTP 502)"),
		at("a 404 on the compare", 2, publishCmpPath, publishAbsent, noCmp+"Not Found (HTTP 404)"),
		at("a failed read of the tag", 3, publishTagPath, publishBroken, "gh cannot read the tag v1.1.0: exit 1, gh: Bad Gateway (HTTP 502)"),
		at("a 404 on the tag with another exit", 3, publishTagPath, iface.GhResult{Exit: 4, Stderr: publishAbsent.Stderr}, "gh cannot read the tag v1.1.0: exit 4, gh: Not Found (HTTP 404)"),
		at("a failed read of the releases", 4, publishRelPath, publishBroken, noRels+"1, gh: Bad Gateway (HTTP 502)"),
		at("a 404 on the releases", 4, publishRelPath, publishAbsent, noRels+"1, gh: Not Found (HTTP 404)"),
		at("a gh that says nothing", 4, publishRelPath, iface.GhResult{Exit: 2}, noRels+"2"),
		at("a gh a signal ended", 4, publishRelPath, iface.GhResult{Exit: -1, Signal: 9}, noRels+"137"),
		at("a gh that could not start", 1, publishRefPath, iface.GhResult{Exit: -1, NoStart: errors.New("no gh on PATH")}, "gh cannot read the branch prerelease: exit 127, no gh on PATH"),
		at("a releases answer that is no list", 4, publishRelPath, publishOK("{}"), publishNoRel),
		at("a releases answer with an object after its list", 4, publishRelPath, publishOK("[]{}"), publishNoRel),
		at("an empty releases answer", 4, publishRelPath, publishOK(""), publishNoRel),
		at("a release with no draft flag", 4, publishRelPath, publishOK(`[{"tag_name": "v1.1.0", "draft": null}]`), publishNoRel),
	}
}

// publishStateCases are the tag's and the releases' states. files are the contract's ten.
func publishStateCases(files []string) []publishCase {
	const twoMore = ", and plan cannot tell which to finish"
	tagged := func(name, steps, line string, releases ...string) publishCase {
		return publishCase{name: name, reads: 4, steps: steps, line: line,
			gh: map[string]iface.GhResult{publishTagPath: publishTagAt("commit", publishBump), publishRelPath: publishOne(releases...)}}
	}
	listed := func(name, steps, line string, r iface.GhResult) publishCase {
		return publishCase{name: name, reads: 4, steps: steps, line: line, gh: map[string]iface.GhResult{publishRelPath: r}}
	}
	at := func(c publishCase, status string) publishCase { c.gh[publishCmpPath] = publishStatus(status); return c }
	lists := func(c publishCase, out string, ok bool) publishCase { c.list = publishLists(out, ok); return c }
	// but is the published release without the file named, and with more in its place.
	but := func(name string, more ...string) string {
		kept := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return f == name })
		return publishRel("v1.1.0", false, publishBump, append(kept, more...)...)
	}
	all := publishRel("v1.1.0", false, publishBump, files...)
	two := publishRel("v1.1.0", true, publishBump, files[:2]...)
	const (
		whole    = "v1.1.0 at b00b000 is published with every file; "
		finish   = "v1.1.0 has a draft at b00b000 and no tag; " + publishBehind
		notDraft = ", not b00b000, and plan finishes only a draft of the pushed commit"
	)
	diverged := at(listed("a draft with the branch diverged", "",
		"the branch prerelease at ba5e000 has diverged from b00b000, and a release only moves it forward", publishOne(two)), "diverged")
	diverged.reads = 2
	return []publishCase{
		{name: "an annotated tag", reads: 3, gh: map[string]iface.GhResult{publishTagPath: publishTagAt("tag", publishBump)},
			line: "the tag v1.1.0 is an annotated tag (its object is a tag), and a release tags the commit itself"},
		{name: "a tag on another commit", reads: 3, gh: map[string]iface.GhResult{publishTagPath: publishTagAt("commit", publishBase)},
			line: "the tag v1.1.0 is on ba5e000, not b00b000: that version was released from another commit"},
		tagged("the tag with no release", "", "the tag v1.1.0 is at b00b000 with no published release (no release"+publishNoSuch),
		tagged("the tag with only a draft", "", "the tag v1.1.0 is at b00b000 with no published release (a draft"+publishNoSuch, two),
		tagged("published with all ten files, the branch behind", "move", whole+publishBehind, all),
		at(tagged("published with all ten files, the branch at the commit", "none", whole+publishAtIt, all), "identical"),
		at(tagged("published with all ten files, the branch past it", "none", whole+publishPast, all), "behind"),
		tagged("published with no checksum file", "", publishLacks+"SHA256SUMS"+publishNoWrite, but("SHA256SUMS")),
		tagged("published with the checksum file not uploaded", "", publishLacks+"SHA256SUMS"+publishNoWrite, but("SHA256SUMS", "SHA256SUMS:open")),
		tagged("published with no licences file", "", publishLacks+"THIRD-PARTY-LICENSES"+publishNoWrite, but("THIRD-PARTY-LICENSES")),
		tagged("published with the licences file not uploaded", "", publishLacks+"THIRD-PARTY-LICENSES"+publishNoWrite,
			but("THIRD-PARTY-LICENSES", "THIRD-PARTY-LICENSES:open")),
		tagged("published with assets it cannot read", "", "cannot read the files of v1.1.0's release", `{"tag_name": "v1.1.0", "draft": false, "assets": "x"}`),
		lists(tagged("build.sh --list failing", "", publishBuild+" --list failed", all), "", false),
		lists(tagged("build.sh --list naming no asset", "", publishBuild+" --list has no asset line", all), "checksums\tSHA256SUMS\tsha256\n", true),
		listed("published with no tag", "", "v1.1.0 has a published release but no tag"+publishNoWrite, publishOne(all)),
		listed("a draft of the commit on the first page", "attach publish move", finish, publishOne(two)),
		listed("a draft of the commit on the second page", "attach publish move", finish, publishList(nil, []string{two})),
		listed("a draft at another commit", "", "v1.1.0 has a draft at 'ba5e000'"+notDraft, publishOne(publishRel("v1.1.0", true, publishBase))),
		listed("a draft at a branch", "", "v1.1.0 has a draft at 'main'"+notDraft, publishOne(publishRel("v1.1.0", true, "main"))),
		listed("two drafts, one on each page", "", "v1.1.0 has two or more releases (a draft, a draft)"+twoMore, publishList([]string{two}, []string{two})),
		tagged("the tag with a published release and a draft", "", "v1.1.0 has two or more releases (a published release, a draft)"+twoMore, all, two),
		diverged,
	}
}

// TestPublishPlan plans a push for each state and refusal, and checks the steps, the tag, the one line
// and the gh calls. It goes red when a state that must refuse gives steps, when a line changes, when a
// push with no bump calls gh, and when a read is added, dropped, moved or taken past a refusal.
func TestPublishPlan(t *testing.T) {
	contract, files := publishContract(t)
	for _, c := range slices.Concat(publishPushCases(), publishReadCases(), publishStateCases(files)) {
		t.Run(c.name, func(t *testing.T) {
			host := &publishHost{t: t, answers: map[string]iface.GhResult{
				publishRefPath: publishRefJSON("refs/heads/prerelease", "commit", publishBase),
				publishCmpPath: publishStatus("ahead"), publishTagPath: publishAbsent, publishRelPath: publishOne(),
			}}
			for path, r := range c.gh {
				host.answers[path] = r
			}
			repo := publishRepo{t: t, files: map[string]string{publishBase: publishPlugin(`"1.0.0"`), publishBump: publishPlugin(`"1.1.0"`)}}
			for commit, text := range c.files {
				repo.files[commit] = text
			}
			in := PublishIn{Repo: "o/r", SHA: publishBump, Before: publishBase, Build: publishBuild, List: c.list}
			if c.list == nil {
				in.List = publishLists(contract, true)
			}
			if c.push != nil {
				c.push(&in)
			}
			got, err := Deps{Repo: repo, Host: host, Store: store.Files{}, ProjectDir: publishRoot}.PublishPlan(in)
			publishJudge(t, c, got, err)
			if want := publishReads[:c.reads]; !slices.Equal(host.calls, want) {
				t.Errorf("gh calls %q; want %q", host.calls, want)
			}
		})
	}
}

// publishJudge checks a plan, or a refusal and that it came with no steps, against c.
func publishJudge(t *testing.T, c publishCase, got PublishOut, err error) {
	t.Helper()
	if c.steps == "" {
		if want := "publish-release: " + c.line; err == nil || err.Error() != want || got != (PublishOut{}) {
			t.Errorf("plan %+v, refusal %v; want no plan, and %q", got, err, want)
		}
		return
	}
	want := PublishOut{Steps: c.steps, Tag: "v1.1.0", Line: "publish-release: steps=" + c.steps + " (" + c.line + ")"}
	if c.steps == "none" {
		want.Tag = ""
	}
	if err != nil || got != want {
		t.Errorf("plan %+v, refusal %v; want %+v and none", got, err, want)
	}
}
