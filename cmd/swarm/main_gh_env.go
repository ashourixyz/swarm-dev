package main

import (
	"fmt"
	"os"

	"github.com/redscaresu/swarm-dev/internal/ghenv"
)

// mainGhEnv sets the gh shim's and the workflow-file cache's variables (internal/ghenv) in this process,
// from the frame's home and project and the command args[0] names, so every gh, agent and nested swarm.sh
// the entry starts gets them. With no project in the frame it sets none. A set that fails ends the run
// with one line and exit 1.
func mainGhEnv(args []string) {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	for name, value := range ghenv.Vars(os.Getenv(envHome), os.Getenv(envProject), command, os.LookupEnv) {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, "swarm: "+err.Error())
			os.Exit(1)
		}
	}
}
