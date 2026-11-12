// SPDX-License-Identifier: MIT
// Copyright (c) 2026 regnoz202

// Command tradio-cli exercises the download engine without the GUI.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tradio-cli <url>")
		os.Exit(2)
	}
	fmt.Fprintln(os.Stderr, "tradio-cli: engine not implemented yet")
	os.Exit(1)
}
