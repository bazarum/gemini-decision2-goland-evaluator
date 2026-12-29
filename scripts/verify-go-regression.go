//go:build ignore

// Run this verifier by file from the module root.
package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	failed := false
	for _, action := range []string{"test", "vet", "build"} {
		cmd := exec.Command("go", action, "./...")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			failed = true
			if cmd.ProcessState == nil {
				fmt.Fprintf(os.Stderr, "go %s ./...: %v\n", action, err)
			}
		}
		// Start a fresh line even if the command's final output has no newline.
		fmt.Printf("\ngo %s ./... exit %d\n", action, cmd.ProcessState.ExitCode())
	}
	if failed {
		os.Exit(1)
	}
}
