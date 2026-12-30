package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
)

// closeCutTestCut is herdr's cut of closeCutTestCut-one and closeCutTestCut-two.
var closeCutTestCut = strings.Repeat("c", closeagent.CutLen)

// closeCutTestCall is a dispatched command's call in a project under a temp folder that holds files, its
// stderr in the buffer.
func closeCutTestCall(t *testing.T, files map[string]string) (*call, *bytes.Buffer) {
	t.Helper()
	project, _ := mainLogProject(t)
	for name, text := range files {
		pullBoardWrite(t, filepath.Join(project, name), text)
	}
	errs := &bytes.Buffer{}
	return &call{stderr: errs, store: store.Files{}, dispatched: true, frame: frame{project: project, board: project + "/docs",
		eventsLog: project + "/.swarm/events.tsv", env: map[string]string{agentHerdrEnv: "1"}}}, errs
}

// A close reads each tab record, one named brief-e9 for its epic too, and the names of the briefs and of
// the board's stories. If it read a brief's dotted copy among the tab records, a pane line quoted in that
// brief's prose would put a name under a cut.
func TestCloseCutRecords(t *testing.T) {
	c, errs := closeCutTestCall(t, map[string]string{
		closeCutState + "/e1": "w:p1 conductor\n", closeCutState + "/brief-e9": "w:p2 a\n",
		closeCutState + "/brief-x.md": "w:p3 b\n", closeCutState + "/folder/f": "w:p4 c\n",
		closeCutBriefs + "/a-brief.md": "", closeCutBriefs + "/a-brief.txt": "", "docs/stories/a-story.md": "",
	})
	got, err := closeCutRecords(c)
	want := closeagent.Records{Tabs: []string{"w:p2 a\n", "w:p1 conductor\n"}, Files: []string{"a-brief", "a-story"}}
	if err != nil || !reflect.DeepEqual(got, want) || errs.Len() != 0 {
		t.Errorf("closeCutRecords = %q, %v, stderr %q; want %q and nothing", got, err, errs.String(), want)
	}
}

// A cut one recorded name has is said and stands for that name, a dotted copy that quotes another aside.
// If the line or the map went, the close would act on the cut, which no record holds.
func TestCloseCutNameSaysTheMap(t *testing.T) {
	name := closeCutTestCut + "-one"
	c, errs := closeCutTestCall(t, map[string]string{"docs/stories/" + name + ".md": "",
		closeCutState + "/brief-x.md": "w:p3 " + closeCutTestCut + "-two\n"})
	got, code := closeCutName(c, closeCutTestCut)
	if want := fmt.Sprintf(closeCutMapped, closeCutTestCut, name, name); got != name || code != 0 || errs.String() != want {
		t.Errorf("closeCutName = %q, %d, stderr %q; want %q, 0, %q", got, code, errs.String(), name, want)
	}
}

// A close by a cut that a brief and a tab record's pane share is refused naming both, before it asks for a
// pane, and its events.tsv line holds the refusal. If it were not logged, no report would count it.
func TestCloseCutSharedIsLogged(t *testing.T) {
	one, two := closeCutTestCut+"-one", closeCutTestCut+"-two"
	c, errs := closeCutTestCall(t, map[string]string{closeCutBriefs + "/" + one + ".md": "", closeCutState + "/e1": "w:p1 " + two + "\n"})
	panes := func(bool) (closeagent.Panes, error) {
		t.Error("the refused close asked for the panes")
		return closeagent.Panes{}, nil
	}
	table := map[string]entry{closeCommand: {run: func(c *call) int { return runClose(c, panes, closeagent.Builds{}) }}}
	code := run(table, []string{closeCommand, closeCutTestCut}, c)
	why := fmt.Sprintf(closeShared, closeCutTestCut, one+", "+two)
	if code != closeDied || errs.String() != "swarm: "+why+"\n" {
		t.Errorf("exit %d, stderr %q; want %d, %q", code, errs.String(), closeDied, why)
	}
	if got, want := mainLoggedLines(t, c.frame.project), []string{closeCommand + "|" + closeCutTestCut + "|" + why}; !slices.Equal(got, want) {
		t.Errorf("logged %q; want %q", got, want)
	}
}
