package ghcache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The two commits every case asks about.
const (
	nfFrom = "1111111111111111111111111111111111111111"
	nfTo   = "2222222222222222222222222222222222222222"
)

// nonFix is the case's answer name for the board at board.
func nonFix(board string) NonFix {
	return NonFix{Rule: "2", Repo: "Acme/Gate", Board: board, From: nfFrom, To: nfTo}
}

// nfCache points the cache at a new folder and returns it; with fresh, the run is fresh too.
func nfCache(t *testing.T, fresh bool) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(rootVar, dir)
	t.Setenv(freshVar, "")
	if fresh {
		t.Setenv(freshVar, "1")
	}
	return dir
}

// If Key stops writing a byte as %XX that the Python wrote so, writes one it kept, lower-cases the
// hex, or puts the parts in another order, a name changes and this goes red. Each want is the file
// the base tree's non_fix_cache, the inline Python, wrote for that board.
func TestNonFixKeyNamesTheFileThePythonNamed(t *testing.T) {
	const tail = "-" + nfFrom + "-" + nfTo + ".json"
	for _, c := range []struct{ name, board, want string }{
		{"the board in docs/", "docs/", "rule2-docs%2F"},
		{"a board at the root", "", "rule2-"},
		{"a space", "my board/", "rule2-my%20board%2F"},
		{"upper case", "Docs/", "rule2-%44ocs%2F"},
		{"non-ASCII", "tâches/", "rule2-t%C3%A2ches%2F"},
		{"a %", "50%/", "rule2-50%25%2F"},
		{"bytes 33 to 64: - and . kept", "!\"#$%&'()*+,-./0123456789:;<=>?@",
			"rule2-%21%22%23%24%25%26%27%28%29%2A%2B%2C-.%2F0123456789%3A%3B%3C%3D%3E%3F%40"},
		{"bytes 65 to 96: _ kept", "ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`",
			"rule2-%41%42%43%44%45%46%47%48%49%4A%4B%4C%4D%4E%4F%50%51%52%53%54%55%56%57%58%59%5A%5B%5C%5D%5E_%60"},
		{"bytes that are not UTF-8", "\x80\xff", "rule2-%80%FF"},
	} {
		dir := nfCache(t, false)
		got := Cache{}.path(nonFix(c.board).Key())
		if want := filepath.Join(dir, "acme--gate", "non-fix", c.want+tail); got != want {
			t.Errorf("%s: Path(%q's key) = %q, want %q", c.name, c.board, got, want)
		}
	}
}

// If GetNonFix prints a record that is not a string, one with a lone surrogate outside U+DC80 to
// U+DCFF, or one under a fresh run, or misses a string the Python printed (the empty one included),
// or prints U+DC80 to U+DCFF as anything but its byte, a row goes red. Each row is what the base
// tree's non_fix_cache get did with that file's bytes under LC_ALL=C, whose streams use
// surrogateescape; under a UTF-8 locale it missed every lone surrogate.
func TestGetNonFixReadsWhatThePythonRead(t *testing.T) {
	for _, c := range []struct {
		name, file string // file: the record's bytes; "" for no file
		fresh      bool
		want       string
		ok         bool
	}{
		{"an answer", `"abc1234 #3 x"`, false, "abc1234 #3 x", true},
		{"the empty answer", `""`, false, "", true},
		{"lines and escapes", `"a\nb \"q\" \\ \t"`, false, "a\nb \"q\" \\ \t", true},
		{"non-ASCII", `"é 😀"`, false, "é \U0001F600", true},
		{"no file", "", false, "", false},
		{"a number", `12`, false, "", false},
		{"null", `null`, false, "", false},
		{"a list", `["x"]`, false, "", false},
		{"not JSON", `"abc`, false, "", false},
		{"U+DC80 is the byte 0x80", `"a\udc80b"`, false, "a\x80b", true},
		{"U+DCFF is the byte 0xff", `"a\udcffb"`, false, "a\xffb", true},
		{"a pair, then U+DC80", `"\ud83d\ude00\udc80"`, false, "\U0001F600\x80", true},
		{"U+DC7F is no byte", `"a\udc7fb"`, false, "", false},
		{"U+DD00 is no byte", `"a\udd00b"`, false, "", false},
		{"a lone high surrogate", `"a\ud800b"`, false, "", false},
		{"a fresh run", `"abc"`, true, "", false},
	} {
		dir := nfCache(t, c.fresh)
		n := nonFix("docs/")
		if c.file != "" {
			p := Cache{}.path(n.Key())
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, ok := Cache{Store: store.Files{}}.GetNonFix(n)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: GetNonFix over %s = %q, %v; want %q, %v", c.name, dir, got, ok, c.want, c.ok)
		}
	}
	t.Setenv(rootVar, "")
	if got, ok := (Cache{Store: store.Files{}}).GetNonFix(nonFix("docs/")); ok {
		t.Errorf("GetNonFix with no cache = %q, true; want a miss", got)
	}
}

// If PutNonFix drops a byte where the Python dropped a character, drops more than one, turns \r\n
// into \n, writes a byte that is not UTF-8 as anything but U+DC00 plus the byte, or writes with no
// cache, a row goes red. Each want is the file the base tree's non_fix_cache put wrote from that
// stdin under LC_ALL=C, whose streams use surrogateescape; under a UTF-8 locale it wrote nothing
// from stdin that is not UTF-8.
func TestPutNonFixWritesWhatThePythonWrote(t *testing.T) {
	for _, c := range []struct{ name, input, want string }{
		{"an answer and <<<'s newline", "abc1234 #3 x\n", `"abc1234 #3 x"`},
		{"the empty answer", "\n", `""`},
		{"empty stdin", "", `""`},
		{"no newline: the last character goes", "abé", `"ab"`},
		{"\\r\\n keeps its \\r", "a\r\n", `"a\r"`},
		{"lines, escapes and non-ASCII", "a\nb \"q\" \\ \t é \U0001F600\n", `"a\nb \"q\" \\ \t \u00e9 \ud83d\ude00"`},
		{"a byte that is not UTF-8", "a\xffb\n", `"a\udcffb"`},
		{"no newline: an escaped byte is the last character", "a\x80", `"a"`},
		{"a cut character, each byte escaped", "\xe2\x82\n", `"\udce2\udc82"`},
		{"a cut character, then a whole one", "\xe2\x82\xe2\x82\xac\n", `"\udce2\udc82\u20ac"`},
		{"an encoded surrogate, each byte escaped", "\xed\xa0\x80\n", `"\udced\udca0\udc80"`},
	} {
		nfCache(t, false)
		n := nonFix("docs/")
		Cache{Store: store.Files{}}.PutNonFix(n, []byte(c.input))
		if got, err := os.ReadFile(Cache{}.path(n.Key())); err != nil || string(got) != c.want {
			t.Errorf("%s: PutNonFix(%q) wrote %q (%v); want %q", c.name, c.input, got, err, c.want)
		}
	}
	dir := nfCache(t, false)
	t.Setenv(rootVar, "")
	Cache{Store: store.Files{}}.PutNonFix(nonFix("docs/"), []byte("abc\n"))
	if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
		t.Errorf("PutNonFix with no cache left %v (%v) in the folder; want nothing", names, err)
	}
}
