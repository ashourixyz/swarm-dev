package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// stepCacheWorkForm is the bash form that works next's step out: bin/swarm.sh's _step-work arm, which
// runs next_step.
const stepCacheWorkForm = "step-work"

// stepCacheEnvNames names the settings of the caller's environment that change next's step: inside herdr
// or not, which herdr, and the PATH its herdr, gh and git come from.
var stepCacheEnvNames = []string{"HERDR_ENV", "HERDR_SOCKET_PATH", "PATH"}

// stepCacheSwarmPrefix starts the variables that tune swarm.sh: every one of them is in the key.
const stepCacheSwarmPrefix = "SWARM_"

func init() {
	// bin/swarm.sh's _step arm ran next_step in bash; the entry shares its answer between callers.
	register("_step", entry{needsFrame: true, run: stepCache})
}

// stepCache is the _step entry: next's step, without the gh calls next_report adds, as
// hooks/lead-stop.sh's Go form and /epic and /hld read it. It prints what next.StepCache's Step gives
// and exits with its code: the kept answer of a run that ended under next.StepCacheTTL ago on the same
// board, else what the bash form _step-work printed, waiting first for a run another caller has
// working. A stale lock it breaks gets one line on stderr. With any argument it exits exitUsage with
// one line.
func stepCache(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_step takes no argument, and was given "+strconv.Itoa(len(c.args))+": "+strconv.Quote(strings.Join(c.args, " ")))
	}
	s := next.StepCache{
		Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Pid: os.Getpid(),
		Project: c.frame.project, Board: c.frame.board, Env: c.stepCacheEnv(), Broke: c.stepCacheBroke,
	}
	out, code := s.Step(c.stepCacheWork)
	if _, err := c.stdout.Write(out); err != nil {
		return c.die(1, "_step: cannot write the step: "+err.Error())
	}
	return code
}

// stepCacheEnv is what of the caller's settings changes next's step, for the cache's key: each
// setting the frame hands over (the config file and its SWARM_<key> overrides, resolved), every
// SWARM_ variable (the tests' and the gh shim's knobs among them), sorted, and stepCacheEnvNames,
// each with whether it is set. Callers that differ in any one never share an answer.
func (c *call) stepCacheEnv() []string {
	env := make([]string, 0, len(c.frame.settings)+len(stepCacheEnvNames))
	for _, st := range c.frame.settings {
		env = append(env, "setting "+st.key+"="+strconv.Quote(st.value))
	}
	var swarm []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, stepCacheSwarmPrefix) {
			swarm = append(swarm, strconv.Quote(kv))
		}
	}
	slices.Sort(swarm)
	env = append(env, swarm...)
	for _, name := range stepCacheEnvNames {
		v, set := os.LookupEnv(name)
		env = append(env, name+"="+strconv.Quote(v)+" "+strconv.FormatBool(set))
	}
	return env
}

// stepCacheWork runs the bash form _step-work, its stdout kept to be shared, and gives what it
// printed and its exit code.
func (c *call) stepCacheWork() ([]byte, int) {
	var out bytes.Buffer
	code := c.swarm(&out, "_"+stepCacheWorkForm)
	return out.Bytes(), code
}

// stepCacheBroke says on stderr that the step broke the lock dir, which a killed caller left: its pid,
// or that it left no holder file.
func (c *call) stepCacheBroke(dir string, pid int, _ string) {
	why := "with no holder file"
	if pid > 0 {
		why = "left by pid " + strconv.Itoa(pid) + ", which no longer runs"
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: _step: removed "+dir+", "+why+", and took it")
}
