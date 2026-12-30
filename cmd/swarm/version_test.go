package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// versionRoot is a plugin root whose plugin.json names have.
func versionRoot(t *testing.T, have string) string {
	t.Helper()
	root := t.TempDir()
	versionWriteJSON(t, filepath.Join(root, versionPluginJSON), have)
	return root
}

// versionWriteJSON writes a plugin.json naming v at path, making its folder.
func versionWriteJSON(t *testing.T, path, v string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"name": "swarm-dev", "version": "`+v+`"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// If version stops running with no frame, stops printing the WARNING for a newer published version,
// prints one for the same or an older one or for a failed lookup, or takes the wrong number of
// arguments, this goes red. TestMovedVersionArm (moved_version_test.go) holds what swarm.sh gives it.
func TestVersionEntry(t *testing.T) {
	root := versionRoot(t, "1.0.0")
	served := filepath.Join(t.TempDir(), "served.json")
	url := "file://" + served
	warning := fmt.Sprintf(versionWarning, "1.0.0.1", "1.0.0")
	for _, c := range []struct{ why, served, want string }{
		{"a fourth field is newer", "1.0.0.1", warning},
		{"the same version", "1.0.0", ""},
		{"an older version", "0.9.9", ""},
		{"a version int() refuses", "x", ""},
	} {
		versionWriteJSON(t, served, c.served)
		if got := runFixture(t, nil, "", "version", root, "swarm-dev", url); got.code != 0 || got.stdout != c.want || got.stderr != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q and nothing", c.why, got.code, got.stdout, got.stderr, c.want)
		}
	}
	if got := runFixture(t, nil, "", "version", root, "swarm-dev", url+".missing"); got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("a failed lookup: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
	if got := runFixture(t, nil, "", "version", root); got.code != exitUsage || got.stdout != "" || got.stderr == "" {
		t.Errorf("one argument: code %d, stdout %q, stderr %q; want %d and a line on stderr", got.code, got.stdout, got.stderr, exitUsage)
	}
}

// versionSlowWait is how long TestVersionLookupBound waits for the entry before it calls the lookup
// unbounded: past versionLookupBound, short of a hang.
const versionSlowWait = versionLookupBound + 3*time.Second

// If the lookup loses its versionLookupBound (curl's --max-time 5), a server that answers later than
// that holds version until the server gives up, and this goes red.
func TestVersionLookupBound(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	root := versionRoot(t, "1.0.0")
	done := make(chan result, 1)
	start := time.Now()
	go func() { done <- runFixture(t, nil, "", "version", root, "swarm-dev", srv.URL) }()
	select {
	case got := <-done:
		if got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Errorf("a lookup cut at the bound: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
		}
		if took := time.Since(start); took < versionLookupBound {
			t.Errorf("version returned after %s, before the server answered or the bound passed", took)
		}
	case <-time.After(versionSlowWait):
		t.Fatalf("version still waits on a server slower than %s after %s: the lookup has no bound", versionLookupBound, versionSlowWait)
	}
}
