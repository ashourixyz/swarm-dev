package prqueue

import (
	"errors"
	"strings"
	"testing"
)

// runTestFull is a memory in the forms bash leaves it after a few passes: LEAD_REPOS and LEAD_BASE_OF
// end in a newline, LEAD_PRS_FAILS starts with one, and LEAD_BASE_FAILS holds a tab.
var runTestFull = Memory{
	Repos:     ". o/proj\nsvc o/svc\n",
	PRsFails:  "\nsvc 2",
	BaseOf:    "o/proj main\n",
	BaseFails: "\no/svc dev\t1",
}

// If ReadMemory or Write moved, dropped or added a byte of any value, put the values in another
// order, or printed the memory before the entry's output, a row goes red. The bytes are written out
// here, not taken from the code.
func TestMemoryRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     Memory
		out      string
	}{
		{"an empty memory", "\x1e\x1e\x1e", Memory{}, "rows\n"},
		{"a full memory", ". o/proj\nsvc o/svc\n\x1e\nsvc 2\x1eo/proj main\n\x1e\no/svc dev\t1", runTestFull, "= . o/proj\n"},
		{"an entry with no output", ". o/proj\n\x1e\x1e\x1e", Memory{Repos: ". o/proj\n"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ReadMemory(strings.NewReader(tc.in))
			if err != nil {
				t.Fatal(err)
			}
			if m != tc.want {
				t.Fatalf("ReadMemory = %#v; want %#v", m, tc.want)
			}
			var b strings.Builder
			if err := m.Write(&b, []byte(tc.out)); err != nil {
				t.Fatal(err)
			}
			if want := tc.out + "\x1e" + tc.in; b.String() != want {
				t.Errorf("Write = %q; want %q", b.String(), want)
			}
		})
	}
}

// If the entry's own output could not hold the separator byte, which a gh answer can carry, this
// goes red: bash takes the memory from the end.
func TestMemoryOutputMayHoldTheSeparator(t *testing.T) {
	var b strings.Builder
	if err := runTestFull.Write(&b, []byte("+ o/proj a\x1eb\n")); err != nil {
		t.Fatal(err)
	}
	want := "+ o/proj a\x1eb\n\x1e. o/proj\nsvc o/svc\n\x1e\nsvc 2\x1eo/proj main\n\x1e\no/svc dev\t1"
	if b.String() != want {
		t.Errorf("Write = %q; want %q", b.String(), want)
	}
}

// If ReadMemory took a memory with a value missing or one too many, or an empty stdin, as an empty
// memory, or Write printed a memory a value of which holds the separator, which bash could not take
// back whole, a row goes red.
func TestMemoryShape(t *testing.T) {
	for _, in := range []string{"", "\x1e\x1e", "a\x1eb\x1ec\x1ed\x1ee"} {
		if _, err := ReadMemory(strings.NewReader(in)); !errors.Is(err, ErrMemoryShape) {
			t.Errorf("ReadMemory(%q) error = %v; want ErrMemoryShape", in, err)
		}
	}
	var b strings.Builder
	if err := (Memory{BaseFails: "a\x1eb"}).Write(&b, []byte("rows\n")); !errors.Is(err, ErrMemoryShape) {
		t.Errorf("Write error = %v; want ErrMemoryShape", err)
	}
	if b.Len() != 0 {
		t.Errorf("Write printed %q; want nothing", b.String())
	}
}
