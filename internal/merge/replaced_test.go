package merge

import (
	"fmt"
	"slices"
	"testing"
)

// If any pair of checks lost a red that no newer run replaced, a commit red today would read green and
// merge. This walks every pair of an old check that is not green and another check over their names,
// workflow files, events, conclusions, order and the old run's attempt, on a PR's head and on a base,
// and goes red on a pair whose old check goes where the rule, written out here on its own, keeps it, or
// stays where the rule drops it.
func TestReplacedDropsARedOnlyForANewerRun(t *testing.T) {
	type side struct{ name, file, event, concl string }
	var sides []side
	for _, name := range []string{"test", "lint"} {
		for _, file := range []string{"ci.yml", "other.yml", ""} {
			for _, event := range []string{"pull_request", "push", "schedule"} {
				for _, concl := range []string{"success", "neutral", "skipped", "failure", "cancelled", "timed_out", ""} {
					sides = append(sides, side{name, file, event, concl})
				}
			}
		}
	}
	const oldID = 5
	pairs, dropped := 0, 0
	for _, concl := range []string{"failure", "cancelled", "timed_out", ""} {
		for _, now := range sides {
			for _, id := range []int{4, 6} {
				for _, attempt := range []int{1, 2} {
					for _, base := range []bool{false, true} {
						for _, laterCheck := range []bool{false, true} {
							was := side{"test", "ci.yml", "pull_request", concl}
							check := id * 100
							if !laterCheck {
								check = id
							}
							url := fmt.Sprintf("https://github.com/o/r/actions/runs/%d/job/1", id)
							checks := hdLoad(t, "["+newestCheck(was.name, concl, oldID)+","+newestCheckAt(now.name, now.concl, url, check)+"]")
							runs := hdLoad(t, "["+newestRunTry(oldID, was.file, was.event, "completed", attempt)+","+newestRun(id, now.file, now.event, "completed")+"]")
							left, _ := replacedCall{checks: checks, base: base, runs: func() ([]*Object, error) { return runs, nil }}.replaced()
							want := id > oldID && now.name == "test" && now.file == "ci.yml" && now.concl != "skipped" &&
								(base || now.event == "pull_request") && (attempt == 1 || check > oldID*100)
							pairs++
							if want {
								dropped++
							}
							if got := !slices.Contains(left, checks[0]); got != want {
								t.Errorf("%+v in run %d attempt %d, then %+v in run %d (check %d), a base %v: dropped %v; want %v",
									was, oldID, attempt, now, id, check, base, got, want)
							}
						}
					}
				}
			}
		}
	}
	if dropped == 0 || dropped == pairs {
		t.Errorf("the rule drops %d of %d pairs; want some and not all", dropped, pairs)
	}
}
