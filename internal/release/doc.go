// Package release holds the release gate's rules, ported from bin/lib/board.sh and bin/lib/merge.sh
// one rule at a time: what a version is, when a release or a stage is due, and what a release PR
// must carry. It is one of the four protected packages (internal/layers/protected_test.go), so the
// user merges every PR that changes it, and it imports no package of the module but the other three,
// internal/iface and internal/clock.
//
// version.go has the rules every gate reads versions with: VersionGT, StageOf and HighestTag, and the
// two parts they share, VersionField (one field's number) and TagVersion (a v<x.y.z> name). Other
// packages call these and keep no copy of their own. origintag.go reads the release tags as origin has
// them, which ReleaseDue and next's stage step read.
package release
