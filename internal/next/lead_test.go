package next

import (
	"reflect"
	"testing"
)

// leadExit is a lead line's end for the story slug.
func leadExit(slug string) string { return ", exit: do its steps, then swarm.sh finish " + slug }

// TestFrontLeadOrder is the order of the lead lines and the count each gives. If someone prints them in
// board order again, the story that holds up the most work is lost among the rest (issue 3426).
func TestFrontLeadOrder(t *testing.T) {
	lead := frontItem("status: ready", "kind: lead")
	cases := []struct {
		name string
		fs   frontFiles
		want []string
	}{
		{"the last in board order holds up the most agent stories: it comes first, with its count", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active"),
			frontEp + "c.md":  frontItem("status: active"),
			frontEp + "d.md":  frontItem("status: active", "depends_on: [l1]"),
			frontSt + "l1.md": frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "l2.md": frontItem("status: ready", "kind: lead", "epic: b"),
			frontSt + "l3.md": frontItem("status: ready", "kind: lead", "epic: c"),
			frontSt + "s1.md": frontItem("status: blocked", "kind: code", "epic: b", "depends_on: [l2]"),
			frontSt + "s2.md": frontItem("status: blocked", "kind: docs", "epic: c", "depends_on: [l3]"),
			frontSt + "s3.md": frontItem("status: blocked", "epic: c", "depends_on: [s2]"),
		}, []string{
			"lead l3 is ready and holds c (2 agent stories wait on it)" + leadExit("l3"),
			"lead l2 is ready and holds b (1 agent story waits on it)" + leadExit("l2"),
			"lead l1 is ready and holds a d" + leadExit("l1"),
		}},
		{"with the same agent stories, the one that holds more epics comes first", frontFiles{
			frontEp + "a.md":  frontItem("status: active", "depends_on: [l1]"),
			frontEp + "b.md":  frontItem("status: active", "depends_on: [l2]"),
			frontEp + "c.md":  frontItem("status: active", "depends_on: [l2]"),
			frontSt + "l1.md": lead,
			frontSt + "l2.md": lead,
		}, []string{
			"lead l2 is ready and holds b c" + leadExit("l2"),
			"lead l1 is ready and holds a" + leadExit("l1"),
		}},
		{"with the same counts, board order stays", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontEp + "b.md":  frontItem("status: active"),
			frontEp + "c.md":  frontItem("status: active"),
			frontSt + "l1.md": lead,
			frontSt + "l2.md": lead,
			frontSt + "l3.md": lead,
			frontSt + "s1.md": frontItem("status: blocked", "kind: code", "epic: c", "depends_on: [l1]"),
			frontSt + "s2.md": frontItem("status: blocked", "kind: code", "epic: b", "depends_on: [l2]"),
			frontSt + "s3.md": frontItem("status: blocked", "kind: code", "epic: a", "depends_on: [l3]"),
		}, []string{
			"lead l1 is ready and holds c (1 agent story waits on it)" + leadExit("l1"),
			"lead l2 is ready and holds b (1 agent story waits on it)" + leadExit("l2"),
			"lead l3 is ready and holds a (1 agent story waits on it)" + leadExit("l3"),
		}},
		{"a waiting lead story is not counted, and the agent story behind it is", frontFiles{
			frontEp + "a.md": frontItem("status: active"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "m.md": frontItem("status: blocked", "kind: lead", "epic: a", "depends_on: [l]"),
			frontSt + "s.md": frontItem("status: blocked", "kind: chore", "epic: a", "depends_on: [m]"),
		}, []string{"lead l is ready and holds a (1 agent story waits on it)" + leadExit("l")}},
		{"a done story is not counted", frontFiles{
			frontEp + "a.md": frontItem("status: active"),
			frontSt + "l.md": frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "d.md": frontItem("status: done", "kind: code", "epic: a", "depends_on: [l]"),
		}, []string{"lead l is ready and holds a" + leadExit("l")}},
		{"a decided one that holds no epic is sorted and counted the same way", frontFiles{
			frontEp + "a.md":  frontItem("status: active"),
			frontSt + "l1.md": frontItem("status: ready", "kind: lead", "epic: a"),
			frontSt + "l2.md": decidedStory(decidedBoth),
			frontSt + "s.md":  frontItem("status: blocked", "kind: code", "depends_on: [l2]"),
		}, []string{
			"lead l2 is ready (1 agent story waits on it), " + decidedText + leadExit("l2"),
			"lead l1 is ready and holds a" + leadExit("l1"),
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := frontRun(t, c.fs); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Front = %q\nwant %q", got, c.want)
			}
		})
	}
}
