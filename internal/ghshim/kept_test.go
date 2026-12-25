package ghshim

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// keptCases are kept.tsv's cases: the two files keep_answer wrote (an answer, and a marked one of many
// pages), the answer's file read for another call, and three files made from it: one whose ETag is
// not of an ETag's form, one cut 3 bytes short, and one that ends after its ETag.
var keptCases = []string{"good", "marked", "wrong-key", "bad-etag", "short", "no-sum"}

// keptDir copies testdata/cond/kept/<name>.etag into a new folder as the kept file of key, and gives
// the folder.
func keptDir(t *testing.T, name, key string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cond", "kept", name+".etag"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(KeptPath(dir, key), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// If KeptRead trusted a file the shim does not (one kept for another call, an ETag GitHub would not
// send, an output cut short so its checksum no longer matches), the Go shim would send one call's ETag
// and serve another's or a broken output on a 304; if it refused one the shim trusts, it would pay
// for a read the bash gets free. Each case's verdict and what it takes are the bash's.
func TestKeptReadAsTheShim(t *testing.T) {
	for name, f := range condRows(t, "kept", keptCases) {
		trusted, etag, output, key := f[0] == "1", f[1], f[2], f[3]
		got, ok := KeptRead(store.Files{}, keptDir(t, name, key), key)
		if ok != trusted || got != (Kept{ETag: etag, Output: output}) {
			t.Errorf("%s: KeptRead = %+v, %v, want %+v, %v, as the shim read it", name, got, ok,
				Kept{ETag: etag, Output: output}, trusted)
		}
	}
}

// If KeptWrite wrote another layout (a line in another order, no checksum, a newline after the
// output) or named the file otherwise than the shim, the two shims would not read each other's files.
// It writes through <dir>/.<pid>.new.tmp and leaves no temp file.
func TestKeptWriteAsTheShim(t *testing.T) {
	rows := condRows(t, "kept", keptCases)
	for _, name := range []string{"good", "marked"} {
		f := rows[name]
		dir := t.TempDir()
		if err := KeptWrite(store.Files{}, dir, 123, f[3], Kept{ETag: f[1], Output: f[2]}); err != nil {
			t.Fatalf("%s: KeptWrite: %v", name, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != f[4] {
			t.Fatalf("%s: KeptWrite left %v in its folder, want only %s, as keep_answer named it", name, entries, f[4])
		}
		got, err := os.ReadFile(filepath.Join(dir, f[4]))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "cond", "kept", name+".etag"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s: KeptWrite wrote %q, want %q, as keep_answer wrote it", name, got, want)
		}
	}
}

// A write that cannot rename (the kept file's place is a folder) fails and removes its temp file, as
// keep_answer's rm -f does.
func TestKeptWriteRemovesItsTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	key := Key("", []string{"api", "repos/o/r"})
	if err := os.MkdirAll(filepath.Join(KeptPath(dir, key), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := KeptWrite(store.Files{}, dir, 123, key, Kept{ETag: `"e"`, Output: "x"}); err == nil {
		t.Error("KeptWrite over a folder returned no error")
	}
	if _, err := os.Lstat(filepath.Join(dir, ".123.new.tmp")); !os.IsNotExist(err) {
		t.Errorf("KeptWrite left its temp file after a failed rename: %v", err)
	}
}

// If the prune deleted a file younger than KeptMinutes, a poll would lose its kept answer early; if it
// kept an old one, or a temp file a killed shim left, or skipped a subfolder as find does not, the
// folder would grow. Each file's fate is the one the shim's find gave a file of its age; a name that is
// neither *.etag nor *.tmp stays whatever its age.
func TestKeptPruneAsTheShim(t *testing.T) {
	rows := condRows(t, "prune", []string{"young.etag", "old.etag", ".123.new.tmp", ".124.out.tmp", "old.txt", "sub/old.etag"})
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	for name, f := range rows {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		age, err := time.ParseDuration(f[0] + "m")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	KeptPrune(store.Files{}, dir, now)
	for name, f := range rows {
		_, err := os.Lstat(filepath.Join(dir, name))
		if kept := err == nil; kept != (f[1] == "1") {
			t.Errorf("%s, %s minutes old: kept = %v after KeptPrune, want %v, as the shim's find left it", name, f[0], kept, f[1] == "1")
		}
	}
}
