package main

import "testing"

// If the entry stops reading the body from gh pr view's JSON, stops leaving out the PR's own URL,
// drops a newline or writes a file, fail_lines reads the wrong parents, and this goes red.
func TestStackParentsPrintsEachParent(t *testing.T) {
	in := `{"body":"Merge after https://github.com/o/r/pull/1, https://github.com/o/r/pull/9 and https://github.com/o/r/pull/2.","url":"https://github.com/o/r/pull/9"}`
	got := runFixture(t, nil, in, "_stack-parents")
	want := "https://github.com/o/r/pull/1\nhttps://github.com/o/r/pull/2\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("_stack-parents: code %d, stdout %q, stderr %q, writes %v; want 0, %q", got.code, got.stdout, got.stderr, got.writes, want)
	}
	plain := runFixture(t, nil, `{"body":"Built it.","url":"https://github.com/o/r/pull/9"}`, "_stack-parents")
	if plain.code != 0 || plain.stdout != "" || plain.stderr != "" {
		t.Errorf("_stack-parents on a PR that is not stacked: code %d, stdout %q, stderr %q; want 0 and nothing", plain.code, plain.stdout, plain.stderr)
	}
}

// If the entry takes an argument bash never gives, or reads a stdin that is not JSON as a PR with no
// parents, fail_lines would count a parent's tests as the PR's own without a word, and this goes red.
func TestStackParentsRefusesBadInput(t *testing.T) {
	for _, c := range []struct {
		name, stdin string
		args        []string
		line        string
	}{
		{"an argument", `{"body":"","url":""}`, []string{"x"}, "swarm: _stack-parents takes no arguments, and was given 1\n"},
		{"stdin that is not JSON", "not json", nil, "swarm: _stack-parents: stdin is not gh pr view's body and url JSON: invalid character 'o' in literal null (expecting 'u')\n"},
	} {
		got := runFixture(t, nil, c.stdin, append([]string{"_stack-parents"}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != c.line {
			t.Errorf("_stack-parents with %s: code %d, stdout %q, stderr %q; want %d, nothing, %q", c.name, got.code, got.stdout, got.stderr, exitUsage, c.line)
		}
	}
}
