package finish

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// host answers each gh pr list by its --head branch and each gh pr view by its URL, and records each call.
type host struct {
	answers map[string]iface.GhResult
	calls   []string
}

func (h *host) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	if len(args) > 2 && args[1] == "view" {
		if r, ok := h.answers[args[2]]; ok {
			return r
		}
		return iface.GhResult{Stdout: []byte(`{"state":"MERGED"}`)}
	}
	for i, a := range args {
		if a == "--head" && i+1 < len(args) {
			if r, ok := h.answers[args[i+1]]; ok {
				return r
			}
		}
	}
	return iface.GhResult{Stdout: []byte("[]\n")}
}

func answer(s string) iface.GhResult { return iface.GhResult{Stdout: []byte(s)} }

// If someone drops the open-PR check, finish deletes an epic whose story PR the merge queue dropped:
// red, as Open then finds nothing.
func TestOpenNamesEachOpenStoryPR(t *testing.T) {
	h := &host{answers: map[string]iface.GhResult{
		"story/a": answer(`[{"url":"https://github.com/o/r/pull/1","headRefName":"story/a","isCrossRepository":false}]`),
		"story/c": answer(`[{"url":"https://github.com/o/other/pull/3","headRefName":"story/c","isCrossRepository":false}]`),
	}}
	got, err := Open(context.Background(), h, []Story{{Slug: "a", Repo: "o/r"}, {Slug: "b", Repo: "o/r"}, {Slug: "c", Repo: "o/other"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []OpenPR{{"a", "https://github.com/o/r/pull/1"}, {"c", "https://github.com/o/other/pull/3"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Open = %v, want %v", got, want)
	}
	wantCalls := []string{
		"pr list -R o/r --head story/a --state open --json url,headRefName,isCrossRepository",
		"pr list -R o/r --head story/b --state open --json url,headRefName,isCrossRepository",
		"pr list -R o/other --head story/c --state open --json url,headRefName,isCrossRepository",
	}
	if !reflect.DeepEqual(h.calls, wantCalls) {
		t.Fatalf("gh calls %q, want %q", h.calls, wantCalls)
	}
	line := "finish: epic e has open story PRs: https://github.com/o/r/pull/1 (a), https://github.com/o/other/pull/3 (c); " +
		"finish it once each has merged, or once the user closes one the epic no longer needs"
	if r := Refusal("e", got); r != line {
		t.Fatalf("Refusal = %q, want %q", r, line)
	}
	if r := Refusal("e", got[:1]); !strings.HasPrefix(r, "finish: epic e has an open story PR: https://github.com/o/r/pull/1 (a);") {
		t.Fatalf("one PR: Refusal = %q", r)
	}
}

// If someone drops the fork or branch test, a fork's PR on story/<slug>, or another story's branch that
// gh's --head matched, would hold the epic: red.
func TestOpenSkipsAForksPRAndAnotherBranch(t *testing.T) {
	h := &host{answers: map[string]iface.GhResult{
		"story/a": answer(`[{"url":"https://github.com/f/r/pull/1","headRefName":"story/a","isCrossRepository":true},` +
			`{"url":"https://github.com/o/r/pull/2","headRefName":"story/ab","isCrossRepository":false}]`),
	}}
	got, err := Open(context.Background(), h, []Story{{Slug: "a", Repo: "o/r"}})
	if err != nil || len(got) != 0 {
		t.Fatalf("Open = %v, %v; want none, nil", got, err)
	}
}

// If a failed read counted as no open PR, finish would delete an epic it could not check: red, as Open
// then gives no error.
func TestOpenFailsOnAReadItCannotTrust(t *testing.T) {
	for name, r := range map[string]iface.GhResult{
		"gh fails":    {Exit: 1, Stderr: []byte("gh: HTTP 502\n")},
		"cut short":   {Exit: -1, CutShort: true},
		"not JSON":    answer("oops"),
		"not a list":  answer(`{"url":"x"}`),
		"gh silently": {Exit: 4},
	} {
		h := &host{answers: map[string]iface.GhResult{"story/a": r}}
		got, err := Open(context.Background(), h, []Story{{Slug: "a", Repo: "o/r"}})
		if err == nil || got != nil || !strings.Contains(err.Error(), "story a in o/r") {
			t.Errorf("%s: Open = %v, %v; want an error naming story a in o/r", name, got, err)
		}
	}
}

// If someone drops the prs: reads, a story whose PR was combined into another PR, on a branch of its
// own, lets its epic finish while that PR is open: red. A PR both reads find is named once.
func TestOpenReadsEachPRTheStoryNames(t *testing.T) {
	const combined, own = "https://github.com/o/r/pull/20", "https://github.com/o/r/pull/1"
	h := &host{answers: map[string]iface.GhResult{
		"story/a": answer(`[{"url":"` + own + `","headRefName":"story/a","isCrossRepository":false}]`),
		combined:  answer(`{"state":"OPEN"}`),
		own:       answer(`{"state":"OPEN"}`),
	}}
	got, err := Open(context.Background(), h, []Story{
		{Slug: "a", Repo: "o/r", PRs: []string{own}},
		{Slug: "b", Repo: "o/r", PRs: []string{"https://github.com/o/r/pull/2", combined}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []OpenPR{{"a", own}, {"b", combined}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Open = %v, want %v", got, want)
	}
	if !slices.Contains(h.calls, "pr view "+combined+" --json state") {
		t.Fatalf("gh calls %q: no pr view of %s", h.calls, combined)
	}
	h.answers[combined] = iface.GhResult{Exit: 1, Stderr: []byte("gh: HTTP 502")}
	if _, err := Open(context.Background(), h, []Story{{Slug: "b", Repo: "o/r", PRs: []string{combined}}}); err == nil ||
		!strings.Contains(err.Error(), "story b in o/r") {
		t.Fatalf("a failed pr view: err = %v, want one naming story b in o/r", err)
	}
}
