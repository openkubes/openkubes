// Command ok-control-plane will host the ADR-Platform-036 control plane.
//
// Step 3 scaffold: it has no behavior yet and refuses to start, so nothing can
// mistake it for a working authority.
package main

import (
	"fmt"
	"os"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.0.0-scaffold"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	fmt.Fprintln(os.Stderr, "ok-control-plane: not implemented yet (productization Step 3 scaffold); refusing to start")
	os.Exit(2)
}
