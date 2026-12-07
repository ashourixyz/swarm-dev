// Package main holds tidyPanes, the one function that may call panes.AgentState with no session.
package main

import "example.com/m/internal/panes"

func tidyPanes() string { return panes.AgentState("a", "n", nil) }

func withSession(s *panes.Session) string { return panes.AgentState("a", "n", s) }

func main() { _, _ = tidyPanes(), withSession(nil) }
