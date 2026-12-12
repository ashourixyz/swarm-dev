package prqueue

import (
	"slices"
	"testing"
)

// If MainRedChecks named other rows than MainRedLines prints (a row with no base kept, a LEAD_BASES row
// a logged red hides read, the rows out of order), _main-red-lines would read the wrong checks in its
// one ci_data read, and this goes red: over every recorded case, MainRedChecks is exactly the checks
// MainRedLines asks CIData of, in its order.
func TestMainRedChecksAreWhatMainRedLinesAsks(t *testing.T) {
	asked := 0
	for _, c := range mainredCases {
		t.Run(c.name, func(t *testing.T) {
			proj, board := mainredProject(t, t.TempDir(), c)
			r := mainredReads(proj, board)
			var got []string
			r.CIData = func(checks string) string {
				got = append(got, checks)
				return mainredCIData(checks)
			}
			if _, err := r.MainRedLines(c.reds, c.pick); err != nil {
				t.Errorf("MainRedLines: %v", err)
			}
			if want := r.MainRedChecks(c.reds); !slices.Equal(want, got) {
				t.Errorf("MainRedChecks() = %q; MainRedLines asked CIData of %q", want, got)
			}
			asked += len(got)
		})
	}
	// The cases must ask something, or the comparison above holds for an empty answer alone.
	if asked == 0 {
		t.Error("no case asked CIData of any checks")
	}
}
