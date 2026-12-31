//go:build !darwin

// Command ol only runs on macOS; this stub keeps the module buildable (and
// documented) elsewhere.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "ol: macOS only")
	os.Exit(1)
}
