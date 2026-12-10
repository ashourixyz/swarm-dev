package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// If stdinLists split on anything but the NUL, dropped an empty list, or took a stdin with too few or
// too many lists as fine, a row goes red.
func TestStdinLists(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want []string
	}{
		{"a\x00b c\n", 2, []string{"a", "b c\n"}},
		{"\x00\x00{}", 3, []string{"", "", "{}"}},
		{"only one", 2, nil},
		{"", 2, nil},
		{"a\x00b\x00c", 2, nil},
	} {
		got, err := stdinLists(strings.NewReader(c.in), c.n)
		if c.want == nil {
			if err == nil {
				t.Errorf("stdinLists(%q, %d) = %q; want an error", c.in, c.n, got)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("stdinLists(%q, %d) = %q, %v; want %q", c.in, c.n, got, err, c.want)
		}
	}
	if _, err := stdinLists(iotest.ErrReader(errors.New("boom")), 1); err == nil {
		t.Error("stdinLists on a stdin that fails to read: no error")
	}
}
