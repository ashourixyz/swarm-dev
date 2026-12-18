package merge

import (
	"strings"
	"testing"
)

// unionHunksTestCase is one input to UnionHunks and what bash's union_hunks gave for it: its stdout
// on exit 0, else its stderr. Each want is union_hunks' own, recorded with the PR's commands.
type unionHunksTestCase struct {
	name, in   string
	want, stop string // the resolved file, or why it stops
}

// unionHunksTestBase is a hunk whose base part is line.
func unionHunksTestBase(line string) string {
	return "<<<<<<<\n|||||||\n" + line + "\n=======\n>>>>>>>\n"
}

// unionHunksTestStop is the stop for a hunk 1 whose base part holds a line, quoting quote.
func unionHunksTestStop(quote string) string {
	return `conflict hunk 1 is not only added lines: a side changed or deleted the base line "` + quote + `"`
}

var unionHunksTestCases = []unionHunksTestCase{
	{name: "two hunks, ours then theirs",
		in: "a\n<<<<<<< ours\no1\no2\n||||||| base\n=======\nt1\n>>>>>>> theirs\nb\n" +
			"<<<<<<<\no3\n|||||||\n=======\nt3\nt4\n>>>>>>>\nc\n",
		want: "a\no1\no2\nt1\nb\no3\nt3\nt4\nc\n"},
	{name: "no newline at the end", in: "a\n<<<<<<<\n|||||||\n=======\nt\n>>>>>>>\nb", want: "a\nt\nb\n"},
	{name: "marker-like line outside a hunk", in: "a\n<<<<<<<\n|||||||\n=======\n>>>>>>>\n=======x\nb\n",
		stop: "line 6 starts like a conflict marker outside a conflict hunk"},
	{name: "hunk with no base part", in: "<<<<<<< ours\no\n=======\nt\n>>>>>>> theirs\n",
		stop: "conflict hunk 1 has no base part, so what each side did there is unknown"},
	{name: "base part not empty",
		in:   "<<<<<<<\n|||||||\n=======\n>>>>>>>\n<<<<<<< ours\no\n||||||| base\nold\n=======\nt\n>>>>>>> theirs\n",
		stop: `conflict hunk 2 is not only added lines: a side changed or deleted the base line "old"`},
	{name: "stray marker", in: "<<<<<<< ours\no\n||||||| base\n=======\nt\n<<<<<<< x\n>>>>>>> theirs\n",
		stop: "conflict hunk 1 has a stray conflict marker on line 6"},
	{name: "hunk that does not end", in: "<<<<<<< ours\no\n||||||| base\n=======\nt\n",
		stop: "conflict hunk 1 does not end"},
	{name: "no hunk", in: "a\nb\n", stop: "no conflict hunk"},
	{name: "empty file", in: "", stop: "no conflict hunk"},
	{name: "CRLF lines kept whole", in: "a\r\n<<<<<<< ours\no\r\n||||||| base\n=======\nt\r\n>>>>>>> theirs\nb\r\n",
		want: "a\r\no\r\nt\r\nb\r\n"},
	{name: "CRLF split marker is a base line",
		in:   "<<<<<<< ours\r\no\r\n||||||| base\r\n=======\r\nt\r\n>>>>>>> theirs\r\n",
		stop: unionHunksTestStop("=======\r")},
	{name: "ASCII base line over 80 bytes", in: unionHunksTestBase(strings.Repeat("a", 100)),
		stop: unionHunksTestStop(strings.Repeat("a", 80))},
	{name: "multi-byte base line crossing byte 80", in: unionHunksTestBase(strings.Repeat("x", 79) + "\xc3\xa9yz"),
		stop: unionHunksTestStop(strings.Repeat("x", 79) + "\xc3")},
}

func TestUnionHunks(t *testing.T) {
	for _, c := range unionHunksTestCases {
		t.Run(c.name, func(t *testing.T) {
			got, err := UnionHunks(c.in)
			if c.stop != "" {
				if err == nil || err.Error() != c.stop {
					t.Errorf("UnionHunks(%q) = %q, %v; want the stop %q", c.in, got, err, c.stop)
				}
				return
			}
			if err != nil || got != c.want {
				t.Errorf("UnionHunks(%q) = %q, %v; want %q", c.in, got, err, c.want)
			}
		})
	}
}
