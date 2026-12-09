package rules

import "os/exec"

type rawCmd exec.Cmd

var _ = exec.Cmd(rawCmd{Path: "gh"})
var _ = (*exec.Cmd)(&rawCmd{Path: "gh"})
var _ = []exec.Cmd{{Path: "gh"}}
var _ = []*exec.Cmd{{Path: "gh"}}
var _ = map[string]exec.Cmd{"gh": {Path: "gh"}}
var _ = map[*exec.Cmd]bool{{Path: "gh"}: true}
var _ = [][]exec.Cmd{{{Path: "gh"}}}
