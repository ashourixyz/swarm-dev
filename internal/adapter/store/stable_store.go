package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.StableStore = Files{}

// The program ReleaseContract runs, the contract's script under the plugin root, and the flag that
// makes the script print the contract and build nothing.
const (
	stableStoreShell  = "bash"
	stableStoreScript = "scripts/build.sh"
	stableStoreList   = "--list"
)

// errStableStoreRoot is ReleaseContract's error for an empty root, which would make the script's path
// one under the cwd.
var errStableStoreRoot = errors.New("store: the release contract needs the plugin root")

// ReleaseContract runs bash from PATH on <root>/scripts/build.sh with --list, as bin/lib/binary.sh's
// binary_fetch_steps runs it, with stdin and stderr on the null device, and gives what it printed on
// stdout. bash is killed once bound passes, and its output is read for at most bound after that, so
// a program the script left running cannot hold the call. A bound that is not positive starts
// nothing. The error names the script: for a bash that could not start or that failed, it wraps exec's
// error, and for one that bound cut short, context.DeadlineExceeded.
func (Files) ReleaseContract(root string, bound time.Duration) ([]byte, error) {
	if root == "" {
		return nil, errStableStoreRoot
	}
	script := filepath.Join(root, filepath.FromSlash(stableStoreScript))
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, stableStoreShell, script, stableStoreList)
	cmd.WaitDelay = bound
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s %s %s: no answer within %s: %w", stableStoreShell, script, stableStoreList, bound, ctx.Err())
		}
		return nil, fmt.Errorf("%s %s %s: %w", stableStoreShell, script, stableStoreList, err)
	}
	return out.Bytes(), nil
}

// CreatePrivateDir makes the folder path with one mkdir(2) at 0700, which a umask can only narrow, so
// no other user can write in it from the moment it is there. Then MakePrivateDir sets it to 0700,
// for a umask that took the owner's own bits. The mkdir fails with an error wrapping fs.ErrExist when
// anything is at path, a dangling symlink too, so it never takes a folder another run made or left.
// It makes no parent, and returns the os error.
func (f Files) CreatePrivateDir(path string) error {
	if err := os.Mkdir(path, privateDirMode); err != nil {
		return err
	}
	return f.MakePrivateDir(path)
}
