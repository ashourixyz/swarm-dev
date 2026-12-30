package sessions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// A session log that ends on a failed login but cannot be read is no expired login, and no error a wait
// would print. The same log reads as expired first, so its mode alone makes the difference.
func TestUnreadableLogIsNoExpiredLogin(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of any mode")
	}
	root := t.TempDir()
	log := filepath.Join(root, "p", "sess.jsonl")
	if err := os.Mkdir(filepath.Dir(log), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, []byte(`{"type":"assistant","error":"authentication_failed"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Sessions{Store: store.Files{}, Projects: root}
	for _, c := range []struct {
		mode os.FileMode
		want bool
	}{{0o600, true}, {0, false}} {
		if err := os.Chmod(log, c.mode); err != nil {
			t.Fatal(err)
		}
		if got, err := s.LoginExpired("sess"); got != c.want || err != nil {
			t.Errorf("mode %o: LoginExpired = %v, %v; want %v and no error", c.mode, got, err, c.want)
		}
	}
}
