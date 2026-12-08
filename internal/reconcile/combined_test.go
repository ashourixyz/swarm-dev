package reconcile

import (
	"errors"
	"testing"
)

// If Combined stops reading the closer's marker, counts another login's, takes a later marker over the
// first, takes a marker with no number, or reopens on a failed read, the matching case goes red.
func TestCombined(t *testing.T) {
	const closer = "lead"
	cases := []struct {
		name     string
		comments []Comment
		readErr  error
		want     Result
	}{
		{"the closer's combined into #123", []Comment{{closer, "combined into #123"}}, nil, Result{Into, 123}},
		{"the marker in a longer sentence", []Comment{{closer, "Closing: combined into #45, which carries both."}}, nil, Result{Into, 45}},
		{"the same comment from another login", []Comment{{"someone", "combined into #123"}}, nil, Result{Outcome: None}},
		{"no comment", nil, nil, Result{Outcome: None}},
		{"combined into with no number", []Comment{{closer, "combined into #"}, {closer, "combined into the next PR"}}, nil, Result{Outcome: None}},
		{"a number run into a letter", []Comment{{closer, "combined into #12abc"}}, nil, Result{Outcome: None}},
		{"another case", []Comment{{closer, "Combined into #123"}}, nil, Result{Outcome: None}},
		{"two comments, the first counts", []Comment{{"someone", "combined into #9"}, {closer, "combined into #7"}, {closer, "combined into #8"}}, nil, Result{Into, 7}},
		{"an unreadable read", []Comment{{closer, "combined into #123"}}, errors.New("gh failed"), Result{Outcome: Unread}},
	}
	for _, c := range cases {
		if got := Combined(closer, c.comments, c.readErr); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	// No closer named (GitHub's closed_by is null): an author GitHub names no one for cannot match it.
	if got := Combined("", []Comment{{"", "combined into #5"}}, nil); got != (Result{Outcome: None}) {
		t.Errorf("no closer: got %+v, want None", got)
	}
}

// If Closer stops reading closed_by's login, or takes a null closed_by for a failure, this goes red.
func TestCloser(t *testing.T) {
	got, err := Closer([]byte(`{"number":5,"closed_by":{"login":"lead","id":1},"user":{"login":"author"}}`))
	if err != nil || got != "lead" {
		t.Errorf("closed_by lead: got %q, %v", got, err)
	}
	if got, err := Closer([]byte(`{"number":5,"closed_by":null}`)); err != nil || got != "" {
		t.Errorf("closed_by null: got %q, %v, want \"\" and no error", got, err)
	}
	if _, err := Closer([]byte("not json")); err == nil {
		t.Error("a read that is not JSON gave no error")
	}
}

// If Comments stops reading every page gh --paginate writes, keeps the wrong order, or takes a broken
// answer for no comments, this goes red.
func TestComments(t *testing.T) {
	pages := `[{"user":{"login":"a"},"body":"one"},{"user":null,"body":"two"}]` + "\n" + `[{"user":{"login":"b"},"body":"three"}]`
	got, err := Comments([]byte(pages))
	want := []Comment{{"a", "one"}, {"", "two"}, {"b", "three"}}
	if err != nil || len(got) != len(want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("comment %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if got, err := Comments(nil); err != nil || len(got) != 0 {
		t.Errorf("an empty answer: got %+v, %v, want no comments and no error", got, err)
	}
	if _, err := Comments([]byte(`[{"body":"x"}] {"message":"rate limit"}`)); err == nil {
		t.Error("an answer that is not arrays gave no error")
	}
}

// If ParsePR takes a URL that is not a GitHub PR's, or one whose owner or repo is a dot path that would
// climb out of the gh api path, or refuses a number with leading zeros that the board takes, this goes red.
func TestParsePR(t *testing.T) {
	got, err := ParsePR("https://github.com/o/r/pull/12")
	if err != nil || got != (PR{"o", "r", 12}) {
		t.Errorf("a PR URL: got %+v, %v", got, err)
	}
	// Leading zeros, as the board's pr_key takes them.
	if got, err := ParsePR("https://github.com/o/r/pull/0012"); err != nil || got != (PR{"o", "r", 12}) {
		t.Errorf("a PR URL with leading zeros: got %+v, %v", got, err)
	}
	for _, bad := range []string{"https://github.com/o/r/issues/12", "https://github.com/o/r/pull/0", "https://github.com/o/r/pull/000", "https://github.com/../r/pull/1",
		"https://github.com/o/../pull/1", "https://github.com/o/r/pull/1/files", "o/r#1"} {
		if _, err := ParsePR(bad); err == nil {
			t.Errorf("%q was taken as a PR URL", bad)
		}
	}
}
