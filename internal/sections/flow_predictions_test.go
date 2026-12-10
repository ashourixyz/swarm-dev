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
