package herdr

import "testing"

// If Agents dropped list or agent from herdr's arguments, or gave stderr in place of stdout, the
// stub's echo would differ: session_for_pane and every other reader would parse the wrong text.
func TestAgentsGivesHerdrOutput(t *testing.T) {
	stub(t, "herdr", `echo "args: $*"; echo '{"result":{"agents":[]}}'; echo noise >&2`)
	got, err := Runner{}.Agents(runBound)
	if want := "args: agent list\n{\"result\":{\"agents\":[]}}\n"; err != nil || string(got) != want {
		t.Errorf("Agents() = %q, %v; want %q, nil", got, err, want)
	}
}

// If Agents took a failed herdr as a good read, a caller would read a list herdr never finished.
func TestAgentsFailsOnFailedHerdr(t *testing.T) {
	stub(t, "herdr", `echo '{"result":{"agents":[]}}'; exit 1`)
	if _, err := (Runner{}).Agents(runBound); err == nil {
		t.Error("Agents() on a herdr that exits 1 gave no error")
	}
}

// If Agents ran herdr without its bound, a hung herdr would hang session_for_pane and upgrade's
// resume, and _require-claude's read of the caller's session (internal/startcheck), and with it every
// agent start.
func TestAgentsFailsPastBound(t *testing.T) {
	stub(t, "herdr", "exec sleep "+sleepSecs)
	timed(t, "Agents", func() {
		if _, err := (Runner{}).Agents(cutBound); err == nil {
			t.Error("Agents() on a herdr past its bound gave no error")
		}
	})
}
