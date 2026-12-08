// Package main has a variable with the allowed caller's name, which is not the function.
package main

import "example.com/m/internal/panes"

var tidyPanes = panes.AgentState("a", "n", nil)

func main() { _ = tidyPanes }
