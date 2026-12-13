package pathhash

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// pathhashCases names each testdata case: <name>.path holds the path's bytes, with no newline, and
// <name>.cksum what `cksum < <name>.path` printed for it, its CRC and its length. A test that runs the
// testdata it finds would pass with a case deleted, so the names are written out.
var pathhashCases = []string{"empty", "short", "long", "utf8", "zeros"}

// pathhashCase reads one case: the path, and cksum's CRC and length for it.
func pathhashCase(t *testing.T, name string) (string, uint64, int) {
	t.Helper()
	path, err := os.ReadFile(filepath.Join("testdata", name+".path"))
	if err != nil {
		t.Fatal(err)
	}
	line, err := os.ReadFile(filepath.Join("testdata", name+".cksum"))
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(line))
	if len(fields) != 2 {
		t.Fatalf("%s.cksum is %q, not cksum's <crc> <length>", name, line)
	}
	crc, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil {
		t.Fatalf("%s.cksum's CRC %q: %v", name, fields[0], err)
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatalf("%s.cksum's length %q: %v", name, fields[1], err)
	}
	return string(path), crc, n
}

// If the testdata stopped being the cases this file says it holds (an empty path, a short one, one of
// 4 KB, whose length takes two bytes in the CRC, one with UTF-8 bytes past ASCII, and one whose hash
// starts with zeros), the checks below would cover less than they claim, and this goes red.
func TestPathHashTestdataCoversItsCases(t *testing.T) {
	path := map[string]string{}
	for _, name := range pathhashCases {
		p, _, n := pathhashCase(t, name)
		if len(p) != n {
			t.Errorf("%s.path is %d bytes, but %s.cksum's length is %d", name, len(p), name, n)
		}
		path[name] = p
	}
	if path["empty"] != "" || len(path["long"]) != 4096 || !strings.HasPrefix(path["short"], "/") || len(path["short"]) >= 256 {
		t.Errorf("empty is %d bytes, long %d, short %q; want 0, 4096 and a short absolute path",
			len(path["empty"]), len(path["long"]), path["short"])
	}
	if u := path["utf8"]; !utf8.ValidString(u) || utf8.RuneCountInString(u) == len(u) {
		t.Errorf("utf8.path %q holds no valid UTF-8 past ASCII", u)
	}
	if _, crc, _ := pathhashCase(t, "zeros"); crc%(1<<24) >= 1<<16 {
		t.Errorf("zeros.cksum's CRC %d is no hash with two leading zeros", crc)
	}
}

// If someone changed the CRC (left out the length bytes, bit-reversed the polynomial as hash/crc32
// does, or dropped the final complement), the CRC would no longer be the one cksum printed for some
// case, and this goes red.
func TestCksumIsPosixCksum(t *testing.T) {
	for _, name := range pathhashCases {
		path, crc, _ := pathhashCase(t, name)
		if got := cksum(path); uint64(got) != crc {
			t.Errorf("cksum(%s.path) = %d, want %d, as cksum printed", name, got, crc)
		}
	}
}

// If PathHash took another modulus, printed upper case or more or fewer digits, or dropped the
// leading zeros (the zeros case's), the conductor names and workspace labels bash made would change,
// and this goes red. Each want is the case's recorded CRC as bash's printf '%06x' $((crc % 16777216))
// prints it, worked out here from the testdata, not from PathHash.
func TestPathHashIsPathHashOfBash(t *testing.T) {
	for _, name := range pathhashCases {
		path, crc, _ := pathhashCase(t, name)
		want := strconv.FormatUint(crc%(1<<24), 16)
		want = strings.Repeat("0", 6-len(want)) + want
		if got := PathHash(path); got != want {
			t.Errorf("PathHash(%s.path) = %q, want %q", name, got, want)
		}
	}
}
