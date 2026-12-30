package sections

import (
	"fmt"
	"math"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// TestFlowPredictionsSort pins the predictions section's sort of its planner models to what
// python3 3.14's sorted() gave over the same keys, each answer checked there on 2026-12-10: the
// order, as each key's place among the distinct keys, or the TypeError text. It goes red if the
// sort makes its compares in another order, if a NaN or an int and a float equal in value are keyed
// another way, or if a float is compared with an int by anything but its exact value.
func TestFlowPredictionsSort(t *testing.T) {
	big30 := pyjson.BigInt("1000000000000000000000000000000")
	cases := []struct {
		keys []any
		want string
	}{
		{[]any{"b", "a", int64(5)}, "'<' not supported between instances of 'int' and 'str'"},
		{[]any{"a", "b", int64(5)}, "'<' not supported between instances of 'int' and 'str'"},
		{[]any{int64(1), "a"}, "'<' not supported between instances of 'str' and 'int'"},
		{[]any{int64(3), math.NaN(), int64(1), int64(2)}, "[0 1 2 3]"},
		{[]any{int64(2), 1.0, true, 0.5}, "[2 1 0]"},
		{[]any{big30, 1e30, int64(2)}, "[2 0 1]"},
	}
	for _, c := range cases {
		var groups []*flowPredictionsGroup
		place := map[*flowPredictionsGroup]int{}
		for _, k := range c.keys {
			d := pyjson.Object{{Key: "inputs", Value: pyjson.Object{{Key: "planner_model", Value: k}}}}
			var err error
			if groups, err = flowPredictionsAdd(groups, d); err != nil {
				t.Fatalf("%v: %v", c.keys, err)
			}
			if _, ok := place[groups[len(groups)-1]]; !ok {
				place[groups[len(groups)-1]] = len(place)
			}
		}
		got := ""
		if err := flowPredictionsSort(groups); err != nil {
			got = err.Error()
		} else {
			order := []int{}
			for _, g := range groups {
				order = append(order, place[g])
			}
			got = fmt.Sprint(order)
		}
		if got != c.want {
			t.Errorf("sorted(%v): got %s, want %s", c.keys, got, c.want)
		}
	}
}

// TestFlowPredictionsMedian pins the median of two ints to Python's exact (a + b) / 2, rounded
// once: 2^53+1 and 2^53+2 give 9007199254740994, where adding their floats gives ...992. It goes
// red if the median adds the ints as floats.
func TestFlowPredictionsMedian(t *testing.T) {
	a, _ := flowPredictionsIntOf(int64(1<<53 + 1))
	b, _ := flowPredictionsIntOf(int64(1<<53 + 2))
	m, err := flowPredictionsMedian([]flowPredictionsNum{b, a})
	if got := pyfmt.Fixed(m, 0); err != nil || got != "9007199254740994" {
		t.Errorf("median: got %s, %v; want 9007199254740994", got, err)
	}
}

// flowPredictionsStory is a dataset.jsonl line of a story in epic, planned by model as easy or not, with
// estimate lines, and merged at at with diff lines; an estimate of null is left out, as dataset does.
func flowPredictionsStory(model, epic, at, easy, wasEasy, estimate, diff string) string {
	if estimate != "null" {
		estimate = `"estimate_lines": ` + estimate + `, `
	} else {
		estimate = ""
	}
	return `{"slug": "s", "inputs": {"text": "---\nepic: ` + epic + `\n---\n", "easy": ` + easy + `, ` + estimate + `"planner_model": "` + model +
		`"}, "results": {"diff_lines": ` + diff + `, "merged_at": "` + at + `"}, "was_easy": ` + wasEasy + "}\n"
}

// Each case is a window over one dataset.jsonl and the section's whole text. Precision and recall that
// trade places, a story with a null label or size that is scored, an error that is not the median or
// mean, a story of another epic or from outside the window, or a line left out and not counted turns its
// case red.
func TestFlowPredictions(t *testing.T) {
	const (
		header = "planner_model\tstories\teasy_precision\teasy_recall\testimated\test_err_median\test_err_mean"
		opus   = "opus\t7\t2/4 50%\t2/2 100%\t5\t20\t57"
		left   = "3 of 11 lines in .swarm/dataset.jsonl left out: not JSON, or no inputs and results"
	)
	story := flowPredictionsStory
	// The sizes are off by 20, 80, 170, 10 and 3 for opus, and by 30 for sonnet.
	data := story("opus", "e1", "2026-09-02T12:00:00Z", "true", "true", "30", "10") +
		story("opus", "e1", "2026-09-03T12:00:00Z", "true", "false", "40", "120") +
		story("opus", "e1", "2026-09-05T12:00:00Z", "false", "false", "200", "30") +
		story("opus", "e1", "2026-09-11T10:00:00Z", "true", "true", "20", "10") +
		story("opus", "e1", "2026-09-12T12:00:00Z", "true", "false", "10", "7") +
		story("opus", "e1", "2026-09-13T00:00:00Z", "true", "null", "5", "null") +
		story("opus", "e1", "2026-09-13T12:00:00Z", "true", "null", "null", "null") +
		story("sonnet", "e2", "2026-08-03T00:00:00Z", "false", "true", "50", "80") +
		`{"results": {"merged_at": "2026-08-01T00:00:00Z"}, "slug": "ancient"}` + "\n" + `{"results": {}, "slug": "moved"}` + "\nnot JSON\n"
	for _, c := range []struct {
		name, since, epic, data string
		want                    []string
	}{
		{"per planner model, then all", "", "", data, []string{header, opus, "sonnet\t1\t-\t0/1 0%\t1\t30\t30", "all\t8\t2/4 50%\t2/3 67%\t6\t25\t52", left}},
		{"since", "2026-09-03", "", data, []string{header, "opus\t6\t1/3 33%\t1/1 100%\t4\t45\t66", "all\t6\t1/3 33%\t1/1 100%\t4\t45\t66", left}},
		{"epic e1", "", "e1", data, []string{header, opus, "all" + opus[len("opus"):], left}},
		{"epic e2", "", "e2", data, []string{header, "sonnet\t1\t-\t0/1 0%\t1\t30\t30", "all\t1\t-\t0/1 0%\t1\t30\t30", left}},
		{"no story in the window", "2030-01-01", "", data, []string{"no story in .swarm/dataset.jsonl merged in the window", left}},
		{"no dataset", "", "", "", []string{"no .swarm/dataset.jsonl: run swarm.sh dataset to score the planner's easy labels and size estimates"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"dataset.jsonl": c.data}
			if c.data == "" {
				files = nil
			}
			flowEventsCheck(t, flowEventsOut(t, flowPredictions, flowEventsRun{since: c.since, epic: c.epic, files: files}), c.want...)
		})
	}
}
