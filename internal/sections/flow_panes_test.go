package sections

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// flowPanesNow is the instant each case reads as now, 2026-10-02T12:00:00Z.
const flowPanesNow = 1790942400

// flowPanesLine is an events.tsv line min minutes before flowPanesNow, its outcome with a version=
// field of 0.30.1 unless it names one.
func flowPanesLine(min int, command, target, pane, outcome string) string {
	if !strings.Contains(outcome, " ~~ ") {
		outcome += " ~~"
	}
	if !strings.Contains(outcome, "version=") {
		outcome += " version=0.30.1"
	}
	at := time.Unix(flowPanesNow-int64(min)*60, 0).UTC().Format(time.RFC3339)
	return strings.Join([]string{at, command, target, pane, outcome}, "\t") + "\n"
}

// flowPanesHand is the two lines of a handover of slug's PR n from pane.
func flowPanesHand(min int, slug, pane string, n int, fields string) string {
	return flowPanesLine(min, "review-finished", slug, pane, "ok ~~ verdict=pass "+fields) +
		flowPanesLine(min, "review", slug, pane, "ok (https://github.com/o/r/pull/"+strconv.Itoa(n)+") ~~ "+fields)
}

// flowPanesShutLine is swarm.sh's line for the pane of an agent of slug it closed.
func flowPanesShutLine(min int, agent, pane, slug, role string) string {
	return flowPanesLine(min, "pane-closed", agent, "w1:p0", "ok ~~ pane="+pane+" slug="+slug+" role="+role)
}

// Each case is an events.tsv in time order, the rows it prints and over_30. A row out of start order, a
// start from the wrong line, a close paired with another pane, a pane with no handover, an unlogged pane
// counted in over_30 or an open one left out of it turns its case red.
func TestFlowPanes(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", strconv.Itoa(flowPanesNow))
	const old = "version=0.30.0" // it logged no pane-closed lines
	hand, line, shut := flowPanesHand, flowPanesLine, flowPanesShutLine
	for _, c := range []struct {
		name, until string
		events      []string
		rows        []string
		over        int
	}{
		{"from its merge or handover to its close, in start order", "", []string{
			hand(150, "s-b", "w1:p3", 2, ""), hand(130, "s-a", "w1:p2", 1, ""),
			line(125, "merge", "s-a", "w1:p2", "the head abc1234 is not green: test failed"), line(120, "merge", "s-a", "w1:p2", "ok"),
			shut(110, "review-s-a", "w1:p2", "s-a", "review"), shut(105, "review-s-b", "w1:p3", "s-b", "review"),
		}, []string{"s-b\thandover\t45\tclosed", "s-a\tmerge\t10\tclosed"}, 1},
		{"an open pane counts in a log with no close line", "", []string{hand(60, "s-c", "w1:p1", 3, "")},
			[]string{"s-c\thandover\t60\topen"}, 1},
		{"a builder's close ends no review pane", "", []string{hand(60, "s-c", "w1:p1", 3, ""), shut(30, "s-c", "w1:p1", "s-c", "builder")},
			[]string{"s-c\thandover\t60\topen"}, 1},
		{"at 30 minutes a pane is not over", "", []string{hand(30, "s-c", "w1:p1", 3, "")}, []string{"s-c\thandover\t30\topen"}, 0},
		{"a merge by PR URL, and a close under a retired name", "", []string{
			hand(95, "s-dee-long-story-slug", "w1:p4", 4, ""), line(90, "merge", "https://github.com/o/r/pull/4", "w1:p0", "ok"),
			shut(85, "review-s-dee-long-st-done", "w1:p4", "s-dee-long-story-slug", "review"),
		}, []string{"s-dee-long-story-slug\tmerge\t5\tclosed"}, 0},
		{"the first merge stays the start", "", []string{
			hand(160, "s-m", "w1:p12", 12, ""), line(140, "merge", "s-m", "w1:p12", "ok"), line(100, "merge", "s-m", "w1:p0", "merged elsewhere"),
		}, []string{"s-m\tmerge\t140\topen"}, 1},
		{"a later handover in the pane is the start", "", []string{
			hand(100, "s-h", "w1:p5", 8, ""), hand(50, "s-h", "w1:p5", 8, ""), shut(40, "review-s-h", "w1:p5", "s-h", "review"),
		}, []string{"s-h\thandover\t10\tclosed"}, 0},
		{"two panes of one story each end at their own close", "", []string{
			hand(100, "s-r", "w1:p7", 9, ""), hand(88, "s-r", "w1:p8", 9, ""), shut(80, "review-s-r-done", "w1:p7", "s-r", "review"),
			hand(75, "s-k", "w1:p10", 11, ""), hand(72, "s-k", "w1:p11", 11, ""), shut(65, "review-s-k", "w1:p11", "s-k", "review"),
			line(65, "close", "review-s-k", "w1:p0", "ok"),
		}, []string{"s-r\thandover\t20\tclosed", "s-r\thandover\t88\topen", "s-k\thandover\t75\topen", "s-k\thandover\t7\tclosed"}, 2},
		{"a handover from before close lines is unlogged and never over", "", []string{
			hand(400, "s-g", "w1:p1", 7, old), hand(200, "s-u", "w1:p14", 14, old), line(190, "merge", "s-u", "w1:p0", "ok"),
		}, []string{"s-g\thandover\t-\tunlogged", "s-u\tmerge\t-\tunlogged"}, 0},
		{"a close command's line from before close lines ends the pane", "", []string{
			hand(80, "s-e", "w1:p6", 5, ""), line(60, "close", "review-s-e", "w1:p0", "ok ~~ "+old),
		}, []string{"s-e\thandover\t20\tclosed"}, 0},
		{"no review pane without a handover from a pane", "", []string{
			line(200, "review-agent", "s-f", "w1:p0", "ok"), shut(190, "review-s-f", "w1:p13", "s-f", "review"),
			line(70, "review", "s-f", "w1:p0", "ok (https://github.com/o/r/pull/6)"), hand(55, "s-l", "-", 13, ""),
		}, nil, 0},
		{"a window with no rows", "2020-01-01", []string{hand(60, "s-c", "w1:p1", 3, "")}, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := flowEventsOut(t, flowPanes, flowEventsRun{until: c.until, files: map[string]string{"events.tsv": strings.Join(c.events, "")}})
			want := append([]string{"story\tfrom\tminutes\tpane"}, c.rows...)
			flowEventsCheck(t, got, append(want, "", "over_30", strconv.Itoa(c.over))...)
		})
	}
}
