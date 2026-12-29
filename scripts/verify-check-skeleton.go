//go:build ignore

// Run this verifier by file from the repository root.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	if err := verifyCheckSkeleton(); err != nil {
		fmt.Fprintln(os.Stderr, "check skeleton:", err)
		os.Exit(1)
	}
	fmt.Println("check skeleton: 4 cases passed")
}

func verifyCheckSkeleton() (err error) {
	dir, err := os.MkdirTemp("", "verify-check-skeleton-")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(dir); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()

	binary := filepath.Join(dir, "evaluator")
	build := exec.Command("go", "build", "-o", binary, "./cmd/evaluator")
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build ./cmd/evaluator: %w\n%s", err, output)
	}

	cases := []struct {
		args           []string
		wantExit       int
		wantStubStderr bool
	}{
		{args: []string{"check"}, wantExit: 8, wantStubStderr: true},
		{args: []string{"check", "jev"}, wantExit: 8, wantStubStderr: true},
		{args: []string{"check", "target-inexistente"}, wantExit: 4},
		{args: []string{"check", "jev", "nimble"}, wantExit: 2},
	}
	for _, check := range cases {
		name := strings.Join(check.args, " ")
		var stderr bytes.Buffer
		cmd := exec.Command(binary, check.args...)
		cmd.Stderr = &stderr
		var exitErr *exec.ExitError
		if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
			return fmt.Errorf("%s: %w", name, err)
		}
		if status := cmd.ProcessState.ExitCode(); status != check.wantExit {
			return fmt.Errorf("%s: exit status %d, want %d (stderr: %q)", name, status, check.wantExit, stderr.String())
		}
		if check.wantStubStderr && !slices.Contains(strings.Split(stderr.String(), "\n"), "not implemented") {
			return fmt.Errorf("%s: missing exact stderr line %q (stderr: %q)", name, "not implemented", stderr.String())
		}
	}
	return nil
}
