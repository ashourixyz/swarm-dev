package release

import (
	"encoding/json"
	"os"
	"testing"
)

// versionJSON holds version_gt's and stage_of's cases, each want recorded from bin/lib/board.sh
// under bash 3.2 with swarm.sh's set -euo pipefail. bash_compare_test.go checks every want against
// the bash while the bash is there; this test needs none.
const versionJSON = "testdata/version.json"

// versionCase is one VersionGT case: a above b gives want. Bash, when set, is the one bash version
// whose version_gt gives want; the others answer otherwise, so bash_compare_test.go passes the case
// over on them.
type versionCase struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Want bool   `json:"want"`
	Why  string `json:"why"`
	Bash string `json:"bash,omitempty"`
}

// stageCase is one StageOf case: in gives want.
type stageCase struct {
	In   string `json:"in"`
	Want string `json:"want"`
	Why  string `json:"why"`
}

// versionCases is the file's two lists.
type versionCases struct {
	VersionGT []versionCase `json:"version_gt"`
	StageOf   []stageCase   `json:"stage_of"`
}

// readVersionCases reads versionJSON, failing the test when either list is empty, so a file that
// lost its cases cannot pass.
func readVersionCases(t *testing.T) versionCases {
	t.Helper()
	b, err := os.ReadFile(versionJSON)
	if err != nil {
		t.Fatal(err)
	}
	var c versionCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("%s: %v", versionJSON, err)
	}
	if len(c.VersionGT) == 0 || len(c.StageOf) == 0 {
		t.Fatalf("%s has %d version_gt and %d stage_of cases; want some of each", versionJSON, len(c.VersionGT), len(c.StageOf))
	}
	return c
}

// TestVersionGT goes red when VersionGT stops answering as bash's version_gt did on a recorded case:
// comparing the fields as text (0.10.0 over 0.9.0), reading a missing field as 0 (1.2.1 over 1.2),
// reading a fourth field, or letting a field that is not digits decide.
func TestVersionGT(t *testing.T) {
	for _, c := range readVersionCases(t).VersionGT {
		if got := VersionGT(c.A, c.B); got != c.Want {
			t.Errorf("VersionGT(%q, %q) = %v, want %v (%s)", c.A, c.B, got, c.Want, c.Why)
		}
	}
}

// TestStageOf goes red when StageOf stops answering as bash's stage_of did on a recorded case: a
// comment, a trailing blank or a matching pair of quotes left on, a mismatched pair taken off, or a
// value that is not v<x.y.z> passed as a stage.
func TestStageOf(t *testing.T) {
	for _, c := range readVersionCases(t).StageOf {
		if got := StageOf(c.In); got != c.Want {
			t.Errorf("StageOf(%q) = %q, want %q (%s)", c.In, got, c.Want, c.Why)
		}
	}
}
