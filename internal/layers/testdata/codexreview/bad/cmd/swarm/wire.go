package main

import (
	"example.com/m/internal/adapter/herdr"
	"example.com/m/internal/codexreview"
	"example.com/m/internal/iface"
)

// A second file that builds the herdr Codex adapter, as an iface.Codex.
var second iface.Codex = herdr.Runner{}

// review hands it to codexreview's Review.
func review() error {
	return codexreview.Review(herdr.Runner{})
}

// deps hands it through Deps.
var deps = codexreview.Deps{Codex: herdr.Runner{}}

// run hands it through Runner's method.
func run(c *iface.Codex) {
	codexreview.Runner{}.Run(c)
}
