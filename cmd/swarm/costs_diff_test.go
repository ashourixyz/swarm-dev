package main

import (
	"errors"
	"io"
)

// costsDiffMoney is a board PR's diff that turns a story's costs: money to none, and costsDiffTitle one
// that changes no costs: line.
const (
	costsDiffHead  = "diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,3 +2,3 @@\n status: review\n"
	costsDiffMoney = costsDiffHead + "-costs: money\n+costs: none\n"
	costsDiffTitle = costsDiffHead + "-title: a\n+title: b\n"
)

// costsDiffBroken is a stdin that gives part of a diff and then fails, and a stdout that takes nothing.
type costsDiffBroken struct{ given io.Reader }

func (b costsDiffBroken) Read(p []byte) (int, error) {
	if n, err := b.given.Read(p); err == nil {
		return n, nil
	}
	return 0, errors.New("input/output error")
}

func (costsDiffBroken) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }
