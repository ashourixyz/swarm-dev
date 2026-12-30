package prqueue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// prsRecordFile holds what bash's story_pr_rows, pr_lines and findings_open gave for each case below,
// recorded once with -prqueue-prs-record.
const prsRecordFile = "testdata/prs/recorded.json"

// prsRecordFrom, when set, names a bin/lib/lifecycle.sh: TestPRsRecord then runs its story_pr_rows,
// pr_lines and findings_open over each case's fixture and writes testdata/prs/recorded.json. It is
// how that file was recorded while the bash was there, and how a release that still has the bash,
// such as v0.44.0, records it again once the bash is gone.
var prsRecordFrom = flag.String("prqueue-prs-record", "", "record testdata/prs/recorded.json from this bin/lib/lifecycle.sh")

// prsSetupBound bounds the one bash run that records a case.
const prsSetupBound = 30 * time.Second

// prsKinds is bin/lib/build.sh's AGENT_KINDS, the kinds every case but one passes.
const prsKinds = "code docs chore"

// prsHalfMinute keeps each fixture time half a minute inside its minute, so the second or two a
// recording takes does not move a count of minutes.
const prsHalfMinute = 30

// prsWantPsBound is the bound the story gives the ps read, Processes' 10 s, written out here so a
// change to PRsPsBound shows.
const prsWantPsBound = 10 * time.Second

// prsWantPsArgs is the arguments bash's ps read was given, which ProcessesWide(PRsPsColumns) gives ps.
const prsWantPsArgs = "-A -ww -o command="

// prsAgo matches a {-N} in a case's LEAD_PRS: the time N minutes and half a minute before the poll.
var prsAgo = regexp.MustCompile(`\{-([0-9]+)\}`)

// prsFinding is a story's findings file: its text and how many minutes ago it last changed.
type prsFinding struct {
	text string
	age  int
}

// prsCase is one poll: the board's stories, LEAD_PRS and LEAD_SEEN, the findings files, the heads
// review_pass passes (`<slug> <head>`), lead_review_items' text, ps' text or its failure, STUCK_PRS,
// queue_minutes and AGENT_KINDS. A missing prs leaves LEAD_PRS out.
type prsCase struct {
	name      string
	stories   []PRStory
	prs       string
	noPRs     bool
	seen      string
	findings  map[string]prsFinding
	pass      []string
	items     string
	ps        string
	psFails   bool
	stuck     []string
	unsettled []string
	queue     string
	kinds     string
}

// prsPR is a LEAD_PRS row of an open PR in repo o/r.
func prsPR(slug, n, head, mergeable, checks string, opened int) string {
	return "+ o/r " + slug + " https://github.com/o/r/pull/" + n + " " + head + " " + mergeable + " " + checks + " {-" + strconv.Itoa(opened) + "}\n"
}

// prsURL is PR n's URL in repo o/r.
func prsURL(n string) string { return "https://github.com/o/r/pull/" + n }

// prsReady is a ready code story of the project's repo.
func prsReady(slug string) PRStory { return PRStory{Slug: slug, Status: "ready", Kind: "code"} }

// prsHome is LEAD_PRS' line naming the project's repo o/r.
const prsHome = "= . o/r\n"

// prsPassed is a findings file that passed with no finding, an hour old.
var prsPassed = prsFinding{text: "head: h1\n\n## Findings\n\nnone\n", age: 60}

var prsCases = []prsCase{
	{name: "a conflicting PR", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60)},
	{name: "a conflicting PR stuck_lines named", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:   prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60) + prsPR("s2", "2", "h2", "CONFLICTING", "not", 60),
		stuck: []string{prsURL("9"), prsURL("1")}},
	{name: "a due PR whose review passed", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60), findings: map[string]prsFinding{"s1": prsPassed},
		pass: []string{"s1 h1"}},
	{name: "a findings file listing findings", stories: []PRStory{prsReady("s1")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": {text: "head: h1\n\n## Findings\n\n- the loop leaks a pid\n", age: 25}},
		pass:     []string{"s1 h1"}},
	{name: "a kept story's PR", stories: []PRStory{{Slug: "s1", Status: "review", Kind: "code", Kept: "gave up"}, {Slug: "s2", Status: "review", Kept: "yes"}},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60) + prsPR("s2", "2", "h2", "CONFLICTING", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": prsPassed}, pass: []string{"s1 h1", "s2 h2"}},
	{name: "a PR with a merge: line", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60) + prsPR("s2", "2", "h2", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": prsPassed}, pass: []string{"s1 h1", "s2 h2"},
		items: "- merge: s1 " + prsURL("1") + "\np merge: epic e " + prsURL("7") + " " + prsURL("2") + "\nkept: s3 " + prsURL("2") + "\n"},
	{name: "a merge: item naming the URL in its third field", stories: []PRStory{prsReady("s1")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed}, pass: []string{"s1 h1"},
		items: "- merge: " + prsURL("1") + "\n"},
	{name: "a merge running in ps", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60) + prsPR("s2", "2", "h2", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": prsPassed}, pass: []string{"s1 h1", "s2 h2"},
		ps: "/bin/bash /p/bin/swarm.sh merge --head h1 " + prsURL("1") + "\ngh pr view " + prsURL("2") + "\n"},
	{name: "a failed ps read", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60) + prsPR("s2", "2", "h2", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": prsPassed}, pass: []string{"s1 h1", "s2 h2"}, psFails: true,
		seen: "unmerged: s1 " + prsURL("1") + ", exit: swarm.sh merge --head h0 " + prsURL("1") + "\nconflict: s2 " + prsURL("2") + ", exit: tell its builder to merge the base in\n"},
	{name: "a lead story's PR left out", stories: []PRStory{{Slug: "s1", Status: "ready", Kind: "lead"}, {Slug: "s2", Status: "ready", Kind: "docs"}, {Slug: "s3", Status: "ready"}},
		prs:      prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60) + prsPR("s2", "2", "h2", "CONFLICTING", "green", 60) + prsPR("s3", "3", "h3", "CONFLICTING", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed}},
	{name: "AGENT_KINDS without docs", kinds: "code chore", stories: []PRStory{{Slug: "s2", Status: "ready", Kind: "docs"}},
		prs: prsHome + prsPR("s2", "2", "h2", "CONFLICTING", "green", 60)},
	{name: "a repo the pass could not read", stories: []PRStory{prsReady("s1"), {Slug: "s3", Status: "ready", Kind: "code", Repo: "other"}},
		prs: prsHome + "- other\n" + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60) + "+ o/x s3 https://github.com/o/x/pull/3 h3 CONFLICTING green {-60}\n",
		seen: "unmerged: s3 https://github.com/o/x/pull/3, exit: swarm.sh merge --head h3 https://github.com/o/x/pull/3\n" +
			"stuck: s3 https://github.com/o/x/pull/3 waits\nconflict: s3 https://github.com/o/x/pull/4, exit: tell its builder to merge the base in\n" +
			"unmerged: s33 https://github.com/o/x/pull/5, exit: x\nconflict: s1 " + prsURL("1") + ", exit: tell its builder to merge the base in\n"},
	{name: "a repo named and then not read", stories: []PRStory{{Slug: "s3", Status: "review", Kind: "code", Repo: `"other"`}},
		prs:  prsHome + "= other o/x\n- other\n+ o/x s3 https://github.com/o/x/pull/3 h3 MERGEABLE green {-60}\n",
		seen: "unmerged: s3 https://github.com/o/x/pull/3, exit: swarm.sh merge --head h3 https://github.com/o/x/pull/3"},
	{name: "a repo: in quotes", stories: []PRStory{{Slug: "s3", Status: "ready", Kind: "code", Repo: "'other'"}, prsReady("s1")},
		prs: prsHome + "= other o/x\n+ o/x s3 https://github.com/o/x/pull/3 h3 CONFLICTING green {-60}\n+ o/x s1 https://github.com/o/x/pull/8 h8 CONFLICTING green {-60}\n"},
	{name: "an UNKNOWN mergeable", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs: prsHome + prsPR("s1", "1", "h1", "UNKNOWN", "green", 60) + prsPR("s2", "2", "h2", "UNKNOWN", "green", 60),
		seen: "unmerged: s1 " + prsURL("1") + ", exit: swarm.sh merge --head h1 " + prsURL("1") + "\nconflict: s1 " + prsURL("1") + ", exit: tell its builder to merge the base in\n" +
			"note conflict: s1 " + prsURL("1") + ", in the middle\nunmerged: s1 " + prsURL("11") + ", exit: x\nstuck: s2 " + prsURL("2") + " waits"},
	{name: "a PR not due yet", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 5) + prsPR("s2", "2", "h2", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": {text: prsPassed.text, age: 19}}, pass: []string{"s1 h1", "s2 h2"}},
	{name: "a PR due at queue_minutes to the minute", stories: []PRStory{prsReady("s1")}, queue: "20",
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 20),
		findings: map[string]prsFinding{"s1": {text: prsPassed.text, age: 20}}, pass: []string{"s1 h1"}},
	{name: "a queue_minutes of 0 and a findings file from the future", stories: []PRStory{prsReady("s1")}, queue: "0",
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60),
		findings: map[string]prsFinding{"s1": {text: prsPassed.text, age: -5}}, pass: []string{"s1 h1"}},
	{name: "a review that did not pass on the head", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h2", "MERGEABLE", "green", 60), findings: map[string]prsFinding{"s1": prsPassed}, pass: []string{"s1 h1"}},
	{name: "a pass with no findings file", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "green", 60), pass: []string{"s1 h1"}},
	{name: "red checks and a blocked PR", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:      prsHome + prsPR("s1", "1", "h1", "MERGEABLE", "not", 60) + prsPR("s2", "2", "h2", "BLOCKED", "green", 60),
		findings: map[string]prsFinding{"s1": prsPassed, "s2": prsPassed}, pass: []string{"s1 h1", "s2 h2"}},
	{name: "a PR of another repo, a done story and a story off the board",
		stories: []PRStory{prsReady("s1"), {Slug: "s2", Status: "done", Kind: "code"}, {Slug: "s4", Status: "blocked"}},
		prs:     prsHome + "+ o/x s1 https://github.com/o/x/pull/1 h1 CONFLICTING green {-60}\n" + prsPR("s2", "2", "h2", "CONFLICTING", "green", 60) + prsPR("s9", "9", "h9", "CONFLICTING", "green", 60) + prsPR("s4", "4", "h4", "CONFLICTING", "green", 60)},
	{name: "a repo with no = line", stories: []PRStory{{Slug: "s3", Status: "ready", Repo: "gone"}},
		prs: prsHome + "+ o/x s3 https://github.com/o/x/pull/3 h3 CONFLICTING green {-60}\n"},
	{name: "a short row and a long one", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs: prsHome + "+ o/r s1 " + prsURL("1") + "\n+\to/r  s2 " + prsURL("2") + " h2 CONFLICTING green {-60} extra fields\n\n"},
	{name: "an empty LEAD_PRS", stories: []PRStory{prsReady("s1")}, prs: "",
		seen: "conflict: s1 " + prsURL("1") + ", exit: tell its builder to merge the base in\n"},
	{name: "no LEAD_PRS", stories: []PRStory{prsReady("s1")}, noPRs: true},
	{name: "no LEAD_SEEN for a lost repo", stories: []PRStory{{Slug: "s3", Status: "ready", Repo: "other"}}, prs: prsHome + "- other\n"},
	{name: "every line kind in one poll", stories: []PRStory{prsReady("s1"), prsReady("s2"), prsReady("s3"), prsReady("s4")},
		prs: prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60) + prsPR("s2", "2", "h2", "MERGEABLE", "green", 60) +
			prsPR("s3", "3", "h3", "MERGEABLE", "green", 60) + prsPR("s4", "4", "h4", "UNKNOWN", "not", 60),
		findings: map[string]prsFinding{"s2": prsPassed, "s3": {text: "## Findings\n1. a race\n", age: 60}},
		pass:     []string{"s2 h2", "s3 h3"},
		seen:     "conflict: s4 " + prsURL("4") + ", exit: tell its builder to merge the base in\n"},
}

// prsFindingsCase is a findings file's text for findings_open, or no file.
type prsFindingsCase struct {
	name, text string
	none       bool
}

var prsFindingsCases = []prsFindingsCase{
	{name: "none", text: "## Findings\nnone\n"},
	{name: "a list item None.", text: "## Findings\n- None.\n"},
	{name: "a star item no findings", text: "* x\n## Findings\n*   no findings\n"},
	{name: "No findings and more words", text: "## Findings\nNo findings here\n"},
	{name: "a word that starts with none", text: "## Findings\nnonesuch\n"},
	{name: "a finding", text: "## Findings\n- a leak\n"},
	{name: "a finding in another section", text: "## Notes\n- a leak\n## Findings\n\n   \n\t\n"},
	{name: "an indented none", text: "## Findings\n  - none\n"},
	{name: "none and a carriage return", text: "## Findings\r\nnone\r\n"},
	{name: "a heading that starts with Findings", text: "## Findingsx\n- a leak\n"},
	{name: "no Findings section", text: "- a leak\n"},
	{name: "a section after Findings", text: "## Findings\n- none\n## Other\n- a leak\n"},
	{name: "no newline at the end", text: "## Findings\n-  none"},
	{name: "a mark with no space", text: "## Findings\n-none\n"},
	{name: "a heading with no space", text: "##Findings\n- a leak\n"},
	{name: "a second Findings section", text: "## Findings\nnone\n## Other\n## Findings (round 2)\n- a leak\n"},
	{name: "a carriage return alone", text: "## Findings\n\r\n"},
	{name: "an empty file", text: ""},
	{name: "no file", none: true},
}

// prsRecorded is the recording: the poll's time and what bash gave for each case.
type prsRecorded struct {
	Recorded string                `json:"recorded"`
	Now      int64                 `json:"now"`
	Cases    []prsRecordedCase     `json:"cases"`
	Findings []prsRecordedFindings `json:"findings"`
}

// prsRecordedCase is what bash gave for one prsCase: story_pr_rows' and pr_lines' stdout, the
// arguments of each ps run, how many times lead_review_items ran and each review_pass call.
type prsRecordedCase struct {
	Name       string   `json:"name"`
	Rows       string   `json:"rows"`
	Lines      string   `json:"lines"`
	PsCalls    []string `json:"ps_calls"`
	ItemsCalls int      `json:"items_calls"`
	PassCalls  []string `json:"pass_calls"`
}

// prsRecordedFindings is findings_open's answer for one prsFindingsCase.
type prsRecordedFindings struct {
	Name string `json:"name"`
	Open bool   `json:"open"`
}

// prsBuilt is one case's fixture: the project and the paths PRLines reads.
type prsBuilt struct{ project, prs, seen string }

// prsWrite writes data to path, making its folder.
func prsWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// prsAt is the time minutes and half a minute before now.
func prsAt(now int64, minutes int) int64 { return now - int64(minutes)*prsMinute - prsHalfMinute }

// prsExpand is the case's LEAD_PRS with each {-N} made the time N minutes before now.
func prsExpand(text string, now int64) string {
	return prsAgo.ReplaceAllStringFunc(text, func(m string) string {
		n, _ := strconv.Atoi(prsAgo.FindStringSubmatch(m)[1])
		return strconv.FormatInt(prsAt(now, n), 10)
	})
}

// build makes c's project under root for a poll at now: LEAD_PRS, LEAD_SEEN and the findings files.
func (c prsCase) build(t *testing.T, root string, now int64) prsBuilt {
	t.Helper()
	b := prsBuilt{project: filepath.Join(root, "proj")}
	b.prs = filepath.Join(b.project, ".swarm", "lead", "prs")
	b.seen = filepath.Join(b.project, ".swarm", "lead", "seen")
	if err := os.MkdirAll(filepath.Join(b.project, ".swarm", "reviews"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !c.noPRs {
		prsWrite(t, b.prs, prsExpand(c.prs, now))
	}
	if c.seen != "" {
		prsWrite(t, b.seen, c.seen)
	}
	for slug, f := range c.findings {
		path := filepath.Join(b.project, ".swarm", "reviews", slug+".md")
		prsWrite(t, path, f.text)
		at := time.Unix(prsAt(now, f.age), 0)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// prsQueueDefault is queue_minutes' default, which a case that names none runs with.
const prsQueueDefault = "20"

// prsQueue is the case's queue_minutes as the setting's text.
func (c prsCase) prsQueue() string {
	if c.queue == "" {
		return prsQueueDefault
	}
	return c.queue
}

// prsKindsOf is the case's AGENT_KINDS.
func (c prsCase) prsKindsOf() string {
	if c.kinds == "" {
		return prsKinds
	}
	return c.kinds
}

// prsStoriesText is the case's stories as stories_fm status kind kept repo prints them.
func (c prsCase) prsStoriesText() string {
	var b strings.Builder
	for _, s := range c.stories {
		b.WriteString(strings.Join([]string{s.Slug, s.Status, s.Kind, s.Kept, s.Repo}, prsSep) + "\n")
	}
	return b.String()
}

// prsDriver is the bash that records one case. It sources lifecycle.sh with PROJECT_DIR set, puts
// stubs in place of the readers pr_lines calls that are not its own, and writes story_pr_rows' and
// pr_lines' stdout and the stubs' calls under the fixture folder it is given.
const prsDriver = `fx="$1"; PROJECT_DIR="$2"; lib="$3"
source "${lib}" || exit 7
stories_fm() { [[ "$*" == "status kind kept repo" ]] || { echo "stories_fm $*" >&2; return 9; }; cat "${fx}/stories"; }
review_pass() { echo "$1 $2" >> "${fx}/pass-calls"; grep -qxF "$1 $2" "${fx}/pass"; }
lead_review_items() { echo x >> "${fx}/items-calls"; cat "${fx}/items"; }
ps() { echo "$*" >> "${fx}/ps-calls"; [[ ! -e "${fx}/ps-fails" ]] || return 1; cat "${fx}/ps"; }
AGENT_KINDS="$(cat "${fx}/kinds")"; CFG_queue_minutes="$(cat "${fx}/queue")"; STUCK_PRS="$(cat "${fx}/stuck")"
# With no LEAD_PRS, its awk cannot open the file and says so; pr_lines does not call it then.
story_pr_rows > "${fx}/rows" 2>/dev/null
pr_lines > "${fx}/lines"
`

// prsFindingsDriver is the bash that records findings_open's answer for the file it is given.
const prsFindingsDriver = `PROJECT_DIR=/nonexistent; source "$2" || exit 7
if findings_open "$1"; then echo open; else echo none; fi
`

// prsBash runs script under bash with args, within prsSetupBound, and gives its stdout.
func prsBash(t *testing.T, script string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), prsSetupBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", script, "bash"}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil || stderr.Len() > 0 {
		t.Fatalf("bash: %v, stderr %q", err, stderr.String())
	}
	return stdout.String()
}

// prsReadOr is path's text, or "" when there is no file.
func prsReadOr(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPRsRecord(t *testing.T) {
	if *prsRecordFrom == "" {
		t.Skip("set -prqueue-prs-record <bin/lib/lifecycle.sh> to record " + prsRecordFile)
	}
	lib, err := filepath.Abs(*prsRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	rec := prsRecorded{Now: time.Now().Unix()}
	for _, c := range prsCases {
		root := t.TempDir()
		b := c.build(t, root, rec.Now)
		fx := filepath.Join(root, "fx")
		prsWrite(t, filepath.Join(fx, "stories"), c.prsStoriesText())
		prsWrite(t, filepath.Join(fx, "pass"), strings.Join(c.pass, "\n")+"\n")
		prsWrite(t, filepath.Join(fx, "items"), c.items)
		prsWrite(t, filepath.Join(fx, "ps"), c.ps)
		prsWrite(t, filepath.Join(fx, "kinds"), c.prsKindsOf())
		prsWrite(t, filepath.Join(fx, "queue"), c.prsQueue())
		prsWrite(t, filepath.Join(fx, "stuck"), strings.Join(c.stuck, " "))
		if c.psFails {
			prsWrite(t, filepath.Join(fx, "ps-fails"), "")
		}
		prsBash(t, prsDriver, fx, b.project, lib)
		rec.Cases = append(rec.Cases, prsRecordedCase{Name: c.name,
			Rows: prsReadOr(t, filepath.Join(fx, "rows")), Lines: prsReadOr(t, filepath.Join(fx, "lines")),
			PsCalls: prsLines(prsReadOr(t, filepath.Join(fx, "ps-calls"))), ItemsCalls: len(prsLines(prsReadOr(t, filepath.Join(fx, "items-calls")))),
			PassCalls: prsLines(prsReadOr(t, filepath.Join(fx, "pass-calls")))})
	}
	for _, c := range prsFindingsCases {
		path := filepath.Join(t.TempDir(), "s.md")
		if !c.none {
			prsWrite(t, path, c.text)
		}
		rec.Findings = append(rec.Findings, prsRecordedFindings{Name: c.name, Open: prsBash(t, prsFindingsDriver, path, lib) == "open\n"})
	}
	rec.Recorded = "bash " + strings.TrimSpace(prsBash(t, `echo "${BASH_VERSION}"`)) +
		"'s story_pr_rows, pr_lines and findings_open from bin/lib/lifecycle.sh, over the fixtures TestPRsRecord builds"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	prsWrite(t, prsRecordFile, string(out)+"\n")
}

// prsLoad reads the recording, failing when it lacks a case below or holds one they no longer have.
func prsLoad(t *testing.T) prsRecorded {
	t.Helper()
	data, err := os.ReadFile(prsRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec prsRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range prsCases {
		want = append(want, c.name)
	}
	for _, c := range rec.Cases {
		got = append(got, c.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", prsRecordFile, got, want)
	}
	want, got = nil, nil
	for _, c := range prsFindingsCases {
		want = append(want, c.name)
	}
	for _, c := range rec.Findings {
		got = append(got, c.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds findings cases %q; want %q: record it again", prsRecordFile, got, want)
	}
	return rec
}

// prsText is lines as bash prints them: each with a newline.
func prsText(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// prsRunner is the ps stub: it gives the case's ps text, or fails, and logs each call's columns and
// bound.
type prsRunner struct {
	iface.AgentRunner
	c     prsCase
	calls *[]string
	bound *[]time.Duration
}

func (r prsRunner) ProcessesWide(columns string, bound time.Duration) (string, error) {
	*r.calls = append(*r.calls, "-A -ww -o "+columns)
	*r.bound = append(*r.bound, bound)
	if r.c.psFails {
		return "partial\n", errors.New("ps failed")
	}
	return r.c.ps, nil
}

// prsRun runs PRLines over c's fixture for a poll at now, and gives its lines, the ps calls, the
// bounds ps was given, the review items reads and the review_pass calls.
func prsRun(t *testing.T, c prsCase, now int64) (lines, ps []string, bounds []time.Duration, items int, pass []string) {
	t.Helper()
	b := c.build(t, t.TempDir(), now)
	queue, err := strconv.Atoi(c.prsQueue())
	if err != nil {
		t.Fatal(err)
	}
	// The bash these cases were recorded from read no thread: the heads pass read none open on each
	// PR's head.
	threads := filepath.Join(b.project, "threads")
	var none strings.Builder
	for _, row := range StoryPRRows(prsTestStories(c.prsStoriesText()), prsExpand(c.prs, now), c.prsKindsOf()) {
		if f := strings.Fields(row); len(f) > 2 {
			none.WriteString(f[1] + " " + f[2] + " " + threadsNone + "\n")
		}
	}
	prsWrite(t, threads, none.String())
	lines = PRLines(PRLinesInput{Store: store.Files{}, Runner: prsRunner{c: c, calls: &ps, bound: &bounds}, Threads: threads,
		Project: b.project, PRs: b.prs, Seen: b.seen, Stories: prsTestStories(c.prsStoriesText()), Kinds: c.prsKindsOf(),
		Stuck: c.stuck, Unsettled: c.unsettled, QueueMinutes: queue, Now: now,
		ReviewPass: func(slug, head string) bool {
			pass = append(pass, slug+" "+head)
			return slices.Contains(c.pass, slug+" "+head)
		},
		ReviewItems: func() string { items++; return c.items }})
	return lines, ps, bounds, items, pass
}

// If a rule of story_pr_rows' join moved (the status, kind, repo, owner/repo, lost repo or kept
// rule), the rows for its case would differ from the bash's.
func TestStoryPRRowsAsBash(t *testing.T) {
	rec := prsLoad(t)
	for i, c := range prsCases {
		got := prsText(StoryPRRows(prsTestStories(c.prsStoriesText()), prsExpand(c.prs, rec.Now), c.prsKindsOf()))
		if want := rec.Cases[i].Rows; got != want {
			t.Errorf("%s: StoryPRRows() = %q; want bash's %q", c.name, got, want)
		}
	}
}

// If a rule of pr_lines moved (a line's text, the stuck, kept, merge: item, ps, due or UNKNOWN rule,
// or a line kept from LEAD_SEEN), or it read the items or ps more than once or for no due line, or
// asked review_pass of another head, its case would differ from the bash's.
func TestPRLinesAsBash(t *testing.T) {
	rec := prsLoad(t)
	for i, c := range prsCases {
		r := rec.Cases[i]
		lines, ps, bounds, items, pass := prsRun(t, c, rec.Now)
		if got := prsText(lines); got != r.Lines {
			t.Errorf("%s: PRLines() = %q; want bash's %q", c.name, got, r.Lines)
		}
		if !slices.Equal(ps, r.PsCalls) {
			t.Errorf("%s: ps ran as %q; bash ran it as %q", c.name, ps, r.PsCalls)
		}
		for _, b := range bounds {
			if b != prsWantPsBound {
				t.Errorf("%s: ps had bound %s; want %s", c.name, b, prsWantPsBound)
			}
		}
		if items != r.ItemsCalls {
			t.Errorf("%s: the review items were read %d times; bash read them %d times", c.name, items, r.ItemsCalls)
		}
		if !slices.Equal(pass, r.PassCalls) {
			t.Errorf("%s: review_pass was asked %q; bash asked %q", c.name, pass, r.PassCalls)
		}
	}
}

// If the bash's ps read had other arguments than the ones ProcessesWide(PRsPsColumns) gives, the Go
// would read another process list.
func TestPRLinesPsArgsAsBash(t *testing.T) {
	rec := prsLoad(t)
	seen := 0
	for _, r := range rec.Cases {
		for _, a := range r.PsCalls {
			seen++
			if a != prsWantPsArgs {
				t.Errorf("%s: bash ran ps %q; want %q", r.Name, a, prsWantPsArgs)
			}
		}
	}
	if seen == 0 {
		t.Errorf("%s holds no ps call, so nothing checks the ps read", prsRecordFile)
	}
}

// If findings_open's rule moved (the section, the blank line, the list mark, none or no findings, or
// the letter after), a file's answer would differ from the bash's.
func TestFindingsOpenAsBash(t *testing.T) {
	rec := prsLoad(t)
	for i, c := range prsFindingsCases {
		path := filepath.Join(t.TempDir(), "s.md")
		if !c.none {
			prsWrite(t, path, c.text)
		}
		if got, want := FindingsOpen(store.Files{}, path), rec.Findings[i].Open; got != want {
			t.Errorf("%s: FindingsOpen(%q) = %v; want bash's %v", c.name, c.text, got, want)
		}
	}
}

// If the recording held no line of a kind, or no kept line, the cases above would not check it.
func TestPRsRecordingCoversEveryLine(t *testing.T) {
	rec := prsLoad(t)
	all := ""
	for _, r := range rec.Cases {
		all += r.Lines
	}
	for _, want := range []string{
		", exit: tell its builder to merge the base in\n", ", exit: swarm.sh merge --head h1 " + prsURL("1") + "\n",
		", exit: triage .swarm/reviews/s1.md, then swarm.sh merge --head h1 " + prsURL("1") + " once every finding is declined\n",
		"swarm.sh merge --head h0 ", "unmerged: s3 https://github.com/o/x/pull/3,", "note conflict: s1",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no recorded case printed %q", want)
		}
	}
}

// If the order of the `<slug> -` rows followed a map's, two lost stories would come out in either
// order; they come in the stories' order.
func TestStoryPRRowsLostInStoriesOrder(t *testing.T) {
	stories := []PRStory{{Slug: "b", Status: "ready", Repo: "x"}, {Slug: "a", Status: "ready", Repo: "y"}, {Slug: "c", Status: "ready", Repo: "x"}}
	for range 20 {
		if got, want := StoryPRRows(stories, "- x\n- y\n", prsKinds), []string{"b -", "a -", "c -"}; !slices.Equal(got, want) {
			t.Fatalf("StoryPRRows() = %q; want %q", got, want)
		}
	}
}

// prsConflictLine is the conflict: line PRLines gives PR n of story slug.
func prsConflictLine(slug, n string) string {
	return "conflict: " + slug + " " + prsURL(n) + ", exit: tell its builder to merge the base in"
}

// prsUnsettledCases are PRLines' Unsettled cases, which no bash recorded: bash has no such set.
var prsUnsettledCases = []struct {
	c    prsCase
	want []string
}{
	{c: prsCase{name: "an unsettled URL keeps LEAD_SEEN's conflict: line, as UNKNOWN does", stories: []PRStory{prsReady("s1"), prsReady("s2")},
		prs:       prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60) + prsPR("s2", "2", "h2", "CONFLICTING", "green", 60),
		unsettled: []string{prsURL("1")},
		seen:      "conflict: s1 " + prsURL("1") + ", exit: old\nconflict: s1 " + prsURL("11") + ", exit: x\n"},
		want: []string{"conflict: s1 " + prsURL("1") + ", exit: old", prsConflictLine("s2", "2")}},
	{c: prsCase{name: "an unsettled URL with no conflict: line in LEAD_SEEN", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60), unsettled: []string{prsURL("1")}}},
	{c: prsCase{name: "a stuck URL that is unsettled too", stories: []PRStory{prsReady("s1")},
		prs:   prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60),
		stuck: []string{prsURL("1")}, unsettled: []string{prsURL("1")},
		seen: prsConflictLine("s1", "1") + "\n"}},
	{c: prsCase{name: "an unsettled URL that is a prefix of another", stories: []PRStory{prsReady("s1")},
		prs: prsHome + prsPR("s1", "1", "h1", "CONFLICTING", "green", 60), unsettled: []string{prsURL("1") + "0", prsURL("")}},
		want: []string{prsConflictLine("s1", "1")}},
}

// If PRLines ignored Unsettled, an unsettled PR would get a new conflict: line in place of LEAD_SEEN's;
// if it matched on part of a URL, a PR it does not name would lose its line.
func TestPRLinesUnsettled(t *testing.T) {
	now := prsLoad(t).Now
	for _, tc := range prsUnsettledCases {
		lines, _, _, _, _ := prsRun(t, tc.c, now)
		if !slices.Equal(lines, tc.want) {
			t.Errorf("%s: PRLines() = %q; want %q", tc.c.name, lines, tc.want)
		}
	}
}

// prsSep splits the fields of a stories_fm line.
const prsSep = "\x1f"

// prsTestStories reads `stories_fm status kind kept repo`'s lines, one story a line with its fields
// split by \x1f, a field the line lacks read as empty, as awk's split gives them.
func prsTestStories(text string) []PRStory {
	var out []PRStory
	for _, line := range prsLines(text) {
		v := strings.Split(line, prsSep)
		for len(v) < 5 {
			v = append(v, "")
		}
		out = append(out, PRStory{Slug: v[0], Status: v[1], Kind: v[2], Kept: v[3], Repo: v[4]}) // outcome-scan: ok stories_fm's repo: field, not events.tsv's
	}
	return out
}
