// Package iface is the interfaces, held to the same names as a rules package.
package iface

import "fmt"

import "os"

// Show prints, which only wiring may do.
func Show() {
	fmt.Print("x")
}

// Files names os.File, which the interfaces alone may name beside a rules package's names, so it adds
// no finding.
type Files struct{ In *os.File }
