package merge

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// afterRecorded is what bash's end of merge_pr did on each case afterCases sets up, as the PR's
// record.sh printed it: `== <case>`, then each step's call (`call: <step> [<arg>]...`, in AfterSteps'
// names), each line merge printed, its die and `exit <code>`. record.sh lifts the wait (bin/lib/merge.sh:1457-1501)
// and the story route's tail (:1533-1565) out of merge_pr, sources merge.sh for merge_landed and
// queue_main, and stubs every step another package owns as afterRig does.
const afterRecorded = `
== ok
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== ok-notes
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok
warning: lint is red on main, which does not require it]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== red
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [red test (failure) https://x/1]
call: CIData [red test (failure) https://x/1]
main-ci: ci(red test (failure) https://x/1)
call: FixMain [my-story] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [test (failure) https://x/1] [the rerun failed too]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (red), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [red test (failure) https://x/1]
swarm: merge: CI on main at 1111111 is not green: ci(red test (failure) https://x/1)
exit 1
== red-no-note
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [red test (failure) https://x/1]
call: CIData [red test (failure) https://x/1]
main-ci: ci(red test (failure) https://x/1)
call: FixMain [my-story] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [test (failure) https://x/1] []
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (red), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [red test (failure) https://x/1]
swarm: merge: CI on main at 1111111 is not green: ci(red test (failure) https://x/1)
exit 1
== timeout
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [timeout (test)]
call: CIData [timeout (test)]
main-ci: ci(timeout (test))
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (timeout), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [timeout (test)]
swarm: merge: CI on main at 1111111 is not green: ci(timeout (test))
exit 1
== error-silent
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [error (exit 3)]
call: CIData [error (exit 3)]
main-ci: ci(error (exit 3))
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (error), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [error (exit 3)]
swarm: merge: CI on main at 1111111 is not green: ci(error (exit 3))
exit 1
== error
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [error gh: boom]
call: CIData [error gh: boom]
main-ci: ci(error gh: boom)
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (error), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [error gh: boom]
swarm: merge: CI on main at 1111111 is not green: ci(error gh: boom)
exit 1
== covered
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [covered by 2222222 (PR #57)]
call: CIData [covered by 2222222 (PR #57)]
main-ci: ci(covered by 2222222 (PR #57))
CI on main at 1111111 is left to the merge of 2222222 (PR #57), whose commit holds it: that merge prints its result, and its fix-main: line if it goes red
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== covered-other
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [error ci_gate main said covered by someone; second line]
call: CIData [error ci_gate main said covered by someone; second line]
main-ci: ci(error ci_gate main said covered by someone; second line)
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (error), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [error ci_gate main said covered by someone; second line]
swarm: merge: CI on main at 1111111 is not green: ci(error ci_gate main said covered by someone; second line)
exit 1
== covered-short
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [error ci_gate main said covered 2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 57]
call: CIData [error ci_gate main said covered 2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 57]
main-ci: ci(error ci_gate main said covered 2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 57)
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (error), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [error ci_gate main said covered 2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 57]
swarm: merge: CI on main at 1111111 is not green: ci(error ci_gate main said covered 2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 57)
exit 1
== wait--board
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [] both=false
call: MainNotes [acme/widget] [https://github.com/acme/widget/pull/42] [ok]
call: Record [main-ci] [https://github.com/acme/widget/pull/42] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
exit 0
== wait--release
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [] both=false
call: MainNotes [acme/widget] [https://github.com/acme/widget/pull/42] [ok]
call: Record [main-ci] [https://github.com/acme/widget/pull/42] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
exit 0
== wait--lead
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [] both=false
call: MainNotes [acme/widget] [https://github.com/acme/widget/pull/42] [ok]
call: Record [main-ci] [https://github.com/acme/widget/pull/42] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
exit 0
== clear-fails
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
main green, and clearing its red main failed (exit 2)
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== fix-main-fails
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [red test (failure) https://x/1]
call: CIData [red test (failure) https://x/1]
main-ci: ci(red test (failure) https://x/1)
call: FixMain [my-story] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [test (failure) https://x/1] []
main red, and fix_main failed (exit 1)
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (red), so start none of the stories waiting on it until it is. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
call: CIData [red test (failure) https://x/1]
swarm: merge: CI on main at 1111111 is not green: ci(red test (failure) https://x/1)
exit 1
== notes-stop
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
exit 1
== reconcile-dies
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: Record [reconcile] [-] [swarm: reconcile: the board lock timed out]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [reconcile failed after it (swarm: reconcile: the board lock timed out), so which stories it made ready is not known until swarm.sh reconcile succeeds]
call: Release
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== reconcile-silent
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: Record [reconcile] [-] [failed (exit 5)]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [reconcile failed after it (exit 5), so which stories it made ready is not known until swarm.sh reconcile succeeds]
call: Release
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== red-reconcile-dies
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [red test (failure) https://x/1]
call: CIData [red test (failure) https://x/1]
main-ci: ci(red test (failure) https://x/1)
call: FixMain [my-story] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [test (failure) https://x/1] []
call: Reconcile
call: Record [reconcile] [-] [reconcile: boom]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [CI on main at 1111111 is not green (red), so start none of the stories waiting on it until it is, and reconcile failed after it (reconcile: boom), so which stories it made ready is not known until swarm.sh reconcile succeeds. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== queue-bad
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [the merge queue merged a head nobody checked (#42 merged at 4444444, not its head 5555555: review what merged), so start none of the stories waiting on it until what merged is reviewed. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
swarm: merge: #42 merged at 4444444, not its head 5555555: review what merged
exit 1
== queue-bad-reconcile
call: Reconcile
call: Record [reconcile] [-] [failed (exit 1)]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [the merge queue merged a head nobody checked (#42 merged at 4444444, not its head 5555555: review what merged), so start none of the stories waiting on it until what merged is reviewed, and reconcile failed after it (exit 1), so which stories it made ready is not known until swarm.sh reconcile succeeds. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
call: Release
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== epic-no-note
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: Record [main-ci] [my-story] [timeout (test)]
call: CIData [timeout (test)]
main-ci: ci(timeout (test))
call: Reconcile
call: Release
call: CIData [timeout (test)]
swarm: merge: CI on main at 1111111 is not green: ci(timeout (test))
exit 1
== note-fails
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
warning: telling the conductor of my-story that https://github.com/acme/widget/pull/42 merged failed (exit 3)
call: Release
exit 0
== queue-ok
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
call: Record [main-ci] [my-story] [ok (queue run on 1111111)]
call: CIData [ok (queue run on 1111111)]
main-ci: ci(ok (queue run on 1111111))
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== queue-full
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== queue-error
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
call: CIData [error gh: boom]
warning: could not tell whether the merge queue's run on 1111111 stands for CI on main (exit 3: ci(error gh: boom)), so merge waits for CI there itself
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== queue-silent
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
warning: could not tell whether the merge queue's run on 1111111 stands for CI on main (exit 3), so merge waits for CI there itself
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== queue-other-sha
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
call: CIData [ok queue 9999999]
warning: could not tell whether the merge queue's run on 1111111 stands for CI on main (exit 0: ci(ok queue 9999999)), so merge waits for CI there itself
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== queue-full-other-exit
call: Gate [queue-main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [1800] [0.2] both=true
call: CIData [full red]
warning: could not tell whether the merge queue's run on 1111111 stands for CI on main (exit 3: ci(full red)), so merge waits for CI there itself
call: Gate [main] [acme/widget] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [main] [42] [3] [1800] [0.2] [60] [1.2] [/p/.swarm/main-waits] both=false
call: MainNotes [acme/widget] [my-story] [ok]
call: Record [main-ci] [my-story] [ok]
call: CIData [ok]
main-ci: ci(ok)
call: MainKey [acme/widget] [main]
call: ClearRed [key-acme/widget-main] [1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa] [CI on main is green at 1111111]
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] []
call: Release
exit 0
== landed
call: Record [merge] [my-story] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
call: Reconcile
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [this run did not make the merge, so it did not wait for CI on main; start none of the stories waiting on it until CI on main is green. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
exit 0
== landed-reconcile-dies
call: Record [merge] [my-story] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
call: Reconcile
call: Record [reconcile] [-] [reconcile: boom]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [this run did not make the merge, so it did not wait for CI on main; start none of the stories waiting on it until CI on main is green, and reconcile failed after it (reconcile: boom), so which stories it made ready is not known until swarm.sh reconcile succeeds. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== landed-reconcile-silent
call: Record [merge] [my-story] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
call: Reconcile
call: Record [reconcile] [-] [failed (exit 4)]
call: StoryNote [https://github.com/acme/widget/pull/42] [my-story] [my-epic] [this run did not make the merge, so it did not wait for CI on main; start none of the stories waiting on it until CI on main is green, and reconcile failed after it (exit 4), so which stories it made ready is not known until swarm.sh reconcile succeeds. This overrides the startable pass after this note: do not start any story whose depends_on names my-story]
swarm: merge: reconcile failed after the merge; run swarm.sh reconcile
exit 1
== landed-epic
call: Record [merge] [my-story] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
call: Reconcile
exit 0
== landed--board
call: Record [merge] [https://github.com/acme/widget/pull/42] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
exit 0
== landed--release
call: Record [merge] [https://github.com/acme/widget/pull/42] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
exit 0
== landed--lead
call: Record [merge] [https://github.com/acme/widget/pull/42] [merged elsewhere]
call: Release
already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling
exit 0`

// The record's values: the commit CI on the base is read at, a newer merge's commit, a bad queue merge and
// a landed line.
const (
	afterTestOid   = "1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	afterTestNewer = "2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	afterTestBad   = "#42 merged at 4444444, not its head 5555555: review what merged"
	afterTestLine  = "already merged: https://github.com/acme/widget/pull/42 merged while this run waited on 3333333, by another swarm.sh merge or by hand; reconciling"
	afterTestRed   = "red test (failure) https://x/1"
)

// afterRig is one case's stub steps, answering as record.sh's stubs answer from its variables, and the
// transcript they write as record.sh's stubs write it.
type afterRig struct {
	gateOut                                string // ci_gate main's line (GATE_OUT)
	gateRC                                 int
	qmOut                                  string // queue-main's line (QM_OUT)
	qmRC                                   int
	notesRC, clearRC, fixRC, recRC, noteRC int
	recDie                                 string // reconcile's die line (REC_DIE)
	log                                    []string
}

// afterTestPR is record.sh's defaults.
func afterTestPR() AfterPR {
	return AfterPR{Repo: "acme/widget", N: "42", Base: "main", Changed: "3", Oid: afterTestOid, Target: "my-story",
		URL: "https://github.com/acme/widget/pull/42", Grp: "my-epic", Project: "/p",
		CISeconds: "1800", Poll: "0.2", Grace: "60", PollMax: "1.2"}
}

// call logs a step's call as record.sh's call does.
func (r *afterRig) call(step string, args ...string) {
	line := "call: " + step
	if len(args) > 0 {
		line += " [" + strings.Join(args, "] [") + "]"
	}
	r.log = append(r.log, line)
}

func (r *afterRig) steps() AfterSteps {
	return AfterSteps{
		Gate: func(args []string, both bool) (string, int) {
			r.call("Gate", args...)
			r.log[len(r.log)-1] += " both=" + strconv.FormatBool(both)
			if args[0] == "queue-main" {
				return r.qmOut, r.qmRC
			}
			return r.gateOut, r.gateRC
		},
		MainNotes: func(repo, target, why string) int { r.call("MainNotes", repo, target, why); return r.notesRC },
		MainKey: func(repo, base string) string {
			r.call("MainKey", repo, base)
			return "key-" + repo + "-" + base
		},
		ClearRed: func(key, sha, why string) int { r.call("ClearRed", key, sha, why); return r.clearRC },
		FixMain: func(target, repo, sha, base, checks, note string) int {
			r.call("FixMain", target, repo, sha, base, checks, note)
			return r.fixRC
		},
		CIData:    func(text string) string { r.call("CIData", text); return "ci(" + text + ")" },
		Reconcile: func() (int, string) { r.call("Reconcile"); return r.recRC, r.recDie },
		StoryNote: func(url, target, grp, caveat string) int {
			r.call("StoryNote", url, target, grp, caveat)
			return r.noteRC
		},
		Release: func() { r.call("Release") },
		Record:  func(command, target, outcome string) { r.call("Record", command, target, outcome) },
		Say:     func(line string) { r.log = append(r.log, line) },
	}
}

// afterCase is one of record.sh's runs: run is tail (its tail_: AfterWait, then AfterStory), wait
// (after_wait alone) or landed (merge_landed with afterTestLine).
type afterCase struct {
	name, run string
	pr        func(*AfterPR)
	rig       afterRig
}

// afterOff is a case's PR off the story route, its target the URL as merge_pr sets it there.
func afterOff(route string) func(*AfterPR) {
	return func(p *AfterPR) { p.Route, p.Target = route, p.URL }
}

// afterQueued is a PR through the merge queue, and afterQueueBad one whose queue merged another head.
func afterQueued(p *AfterPR)   { p.Queue = true }
func afterQueueBad(p *AfterPR) { p.Queue, p.Oid, p.QueueBad = true, "", afterTestBad }

func afterCases() []afterCase {
	ok := afterRig{gateOut: "ok"}
	return []afterCase{
		{name: "ok", run: "tail", rig: ok},
		{name: "ok-notes", run: "tail", rig: afterRig{gateOut: "ok\nwarning: lint is red on main, which does not require it"}},
		{name: "red", run: "tail", rig: afterRig{gateOut: afterTestRed + "\nnote: the rerun failed too", gateRC: 1}},
		{name: "red-no-note", run: "tail", rig: afterRig{gateOut: afterTestRed, gateRC: 1}},
		{name: "timeout", run: "tail", rig: afterRig{gateOut: "timeout (test)", gateRC: 2}},
		{name: "error-silent", run: "tail", rig: afterRig{gateRC: 3}},
		{name: "error", run: "tail", rig: afterRig{gateOut: "error gh: boom", gateRC: 3}},
		{name: "covered", run: "tail", rig: afterRig{gateOut: "covered " + afterTestNewer + " 57", gateRC: 4}},
		{name: "covered-other", run: "tail", rig: afterRig{gateOut: "covered by someone\nsecond line", gateRC: 4}},
		{name: "covered-short", run: "tail", rig: afterRig{gateOut: "covered " + afterTestNewer[:39] + " 57", gateRC: 4}},
		{name: "wait--board", run: "wait", pr: afterOff("--board"), rig: ok},
		{name: "wait--release", run: "wait", pr: afterOff("--release"), rig: ok},
		{name: "wait--lead", run: "wait", pr: afterOff("--lead"), rig: ok},
		{name: "clear-fails", run: "tail", rig: afterRig{gateOut: "ok", clearRC: 2}},
		{name: "fix-main-fails", run: "tail", rig: afterRig{gateOut: afterTestRed, gateRC: 1, fixRC: 1}},
		{name: "notes-stop", run: "tail", rig: afterRig{gateOut: "ok", notesRC: 1}},
		{name: "reconcile-dies", run: "tail", rig: afterRig{gateOut: "ok", recRC: 1, recDie: "swarm: reconcile: the board lock timed out"}},
		{name: "reconcile-silent", run: "tail", rig: afterRig{gateOut: "ok", recRC: 5}},
		{name: "red-reconcile-dies", run: "tail", rig: afterRig{gateOut: afterTestRed, gateRC: 1, recRC: 1, recDie: "reconcile: boom"}},
		{name: "queue-bad", run: "tail", pr: afterQueueBad, rig: ok},
		{name: "queue-bad-reconcile", run: "tail", pr: afterQueueBad, rig: afterRig{gateOut: "ok", recRC: 1}},
		{name: "epic-no-note", run: "tail", pr: func(p *AfterPR) { p.Grp = "" }, rig: afterRig{gateOut: "timeout (test)", gateRC: 2}},
		{name: "note-fails", run: "tail", rig: afterRig{gateOut: "ok", noteRC: 3}},
		{name: "queue-ok", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmOut: "ok queue 1111111"}},
		{name: "queue-full", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmOut: "full red: test (failure)", qmRC: 5}},
		{name: "queue-error", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmOut: "warning: x\nerror gh: boom", qmRC: 3}},
		{name: "queue-silent", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmRC: 3}},
		{name: "queue-other-sha", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmOut: "ok queue 9999999"}},
		{name: "queue-full-other-exit", run: "tail", pr: afterQueued, rig: afterRig{gateOut: "ok", qmOut: "full red", qmRC: 3}},
		{name: "landed", run: "landed", rig: ok},
		{name: "landed-reconcile-dies", run: "landed", rig: afterRig{recRC: 1, recDie: "reconcile: boom"}},
		{name: "landed-reconcile-silent", run: "landed", rig: afterRig{recRC: 4}},
		{name: "landed-epic", run: "landed", pr: func(p *AfterPR) { p.Grp = "" }, rig: ok},
		{name: "landed--board", run: "landed", pr: afterOff("--board"), rig: ok},
		{name: "landed--release", run: "landed", pr: afterOff("--release"), rig: ok},
		{name: "landed--lead", run: "landed", pr: afterOff("--lead"), rig: ok},
	}
}

// afterSections is afterRecorded by case name.
func afterSections(t *testing.T) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, sec := range strings.Split(strings.TrimSpace(afterRecorded), "== ")[1:] {
		name, body, _ := strings.Cut(strings.TrimRight(sec, "\n"), "\n")
		if _, dup := got[name]; dup {
			t.Fatalf("afterRecorded has two sections named %s", name)
		}
		got[name] = body
	}
	return got
}

// afterRun runs c as record.sh ran it and gives the transcript.
func afterRun(c afterCase) string {
	pr := afterTestPR()
	if c.pr != nil {
		c.pr(&pr)
	}
	r := c.rig
	s := r.steps()
	var e AfterEnd
	switch c.run {
	case "tail":
		e = AfterStory(pr, AfterWait(pr, s), s)
	case "wait":
		e = AfterEnd{Exit: AfterWait(pr, s).Stop}
	case "landed":
		e = AfterLanded(pr, afterTestLine, s)
	}
	if e.Die != "" {
		r.log = append(r.log, "swarm: "+e.Die)
	}
	r.log = append(r.log, "exit "+strconv.Itoa(e.Exit))
	return strings.Join(r.log, "\n")
}

// TestAfterAgainstBash runs each case through the Go, with the steps stubbed as record.sh stubs them, and
// wants bash's transcript of it: the same steps called with the same arguments in the same order, the same
// lines, the same die and exit. Every recorded case is run.
func TestAfterAgainstBash(t *testing.T) {
	want := afterSections(t)
	for _, c := range afterCases() {
		t.Run(c.name, func(t *testing.T) {
			w, ok := want[c.name]
			if !ok {
				t.Fatalf("afterRecorded has no section %s", c.name)
			}
			delete(want, c.name)
			if got := afterRun(c); got != w {
				t.Errorf("Go's transcript:\n%s\n\nbash's:\n%s", got, w)
			}
		})
	}
	for name := range want {
		t.Errorf("afterRecorded's section %s has no case", name)
	}
}

// afterGateHost fails every gh call, so main's wait warns on stderr that the base's required checks
// could not be read, and with no seconds to wait it ends in a timeout on stdout.
type afterGateHost struct{}

func (afterGateHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Exit: 1, Stderr: []byte("gh: boom\n")}
}

// TestAfterGateInProcess runs ci_gate main through AfterGate in this process: its stdout with no trailing
// newline and its exit, stderr left on Deps' Stderr unless both is set, which puts it in the answer
// first, as queue_main's 2>&1 does.
func TestAfterGateInProcess(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	args := []string{"main", "acme/widget", afterTestOid, "main", "42", "3", "0", "0.1", "0", "", ""}
	for _, both := range []bool{false, true} {
		t.Run("both="+strconv.FormatBool(both), func(t *testing.T) {
			var stderr bytes.Buffer
			d := Deps{Host: afterGateHost{}, Now: func() time.Time { return now }, Sleep: func(time.Duration) {},
				Stdout: &bytes.Buffer{}, Stderr: &stderr}
			out, rc := AfterGate(d)(args, both)
			const warn = "warning: could not read main's required checks"
			if rc != ciTimeout || !strings.HasPrefix(out[strings.LastIndex(out, "\n")+1:], "timeout (") || strings.HasSuffix(out, "\n") {
				t.Fatalf("AfterGate gave exit %d and %q; want exit %d and a last line `timeout (...)` with no newline after it", rc, out, ciTimeout)
			}
			if inOut := strings.HasPrefix(out, warn); inOut != both {
				t.Errorf("with both=%v the answer %q starts with the stderr warning: %v", both, out, inOut)
			}
			if onErr := strings.HasPrefix(stderr.String(), warn); onErr == both {
				t.Errorf("with both=%v Deps' Stderr holds %q", both, stderr.String())
			}
		})
	}
}
