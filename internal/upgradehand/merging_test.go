package upgradehand_test

import "testing"

// TestMergingIsBashs: each case of testdata/merging.json (Merging, PaneMerging and MergeWhy) gives,
// reads and calls what the bash did.
func TestMergingIsBashs(t *testing.T) {
	for _, c := range holdLoad(t, "merging.json") {
		t.Run(c.ID, func(t *testing.T) {
			r := holdSetup(t, c)
			out, rc := holdCall(t, r, c)
			holdCheck(t, r, c, out, rc)
		})
	}
}
