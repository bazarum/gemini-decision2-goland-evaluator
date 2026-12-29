//go:build ignore

// Run this verifier by file from the repository root.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type testRun struct {
	label, ref, commit string
	state              *os.ProcessState
}

func main() {
	base := flag.String("base", "", "baseline Git ref")
	revision := flag.String("revision", "", "Git ref under review")
	pkg := flag.String("package", "", "Go package containing the test")
	test := flag.String("test", "", "exact top-level Go test name")
	flag.Parse()
	if *base == "" || *revision == "" || *pkg == "" || *test == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if strings.HasPrefix(*pkg, "-") || strings.Contains(*test, "/") {
		fmt.Fprintln(os.Stderr, "provide a package path and a top-level test name")
		os.Exit(2)
	}

	runs := []testRun{{label: "base", ref: *base}, {label: "revision", ref: *revision}}
	err := compare(runs, *pkg, *test)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	for _, run := range runs {
		if run.state != nil {
			fmt.Printf("%s %s: go test exit %d\n", run.label, run.ref, run.state.ExitCode())
		}
	}
	if err != nil {
		os.Exit(1)
	}
}

func compare(runs []testRun, pkg, test string) (err error) {
	for i := range runs {
		run := &runs[i]
		output, err := git("rev-parse", "--verify", "--end-of-options", run.ref+"^{commit}")
		if err != nil {
			return fmt.Errorf("resolve %s %q: %w", run.label, run.ref, err)
		}
		run.commit = strings.TrimSpace(output)
	}

	root, err := os.MkdirTemp("", "verify-go-test-baseline-")
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(root))
	}()

	pattern := "^" + regexp.QuoteMeta(test) + "$"
	args := []string{"test", "-json", "-count=1", "-run", pattern, pkg}
	env := os.Environ()
	for i := range runs {
		run := &runs[i]
		dir := filepath.Join(root, run.label)
		if runErr := run.collect(dir, env, args, test); runErr != nil {
			err = errors.Join(err, fmt.Errorf("%s %s: %w", run.label, run.ref, runErr))
		}
	}
	return err
}

func (run *testRun) collect(dir string, env, args []string, test string) (err error) {
	if _, err := git("worktree", "add", "--detach", dir, run.commit); err != nil {
		return err
	}
	defer func() {
		// Tests may leave files in their temporary checkout.
		_, cleanupErr := git("worktree", "remove", "--force", dir)
		err = errors.Join(err, cleanupErr)
	}()

	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	fmt.Printf("%s %s (%s): go %s\n", run.label, run.ref, run.commit, strings.Join(args, " "))
	runErr := cmd.Run()
	run.state = cmd.ProcessState
	_, stdoutErr := os.Stdout.Write(stdout.Bytes())
	_, stderrErr := os.Stderr.Write(stderr.Bytes())

	// A failing test is a collected result if the selected test started
	// and the Go command returned an exit code.
	if run.state != nil && run.state.ExitCode() >= 0 {
		runErr = nil
	}
	if !testStarted(stdout.Bytes(), test) {
		runErr = errors.Join(runErr, fmt.Errorf("no run event for %q", test))
	}
	return errors.Join(runErr, stdoutErr, stderrErr)
}

func testStarted(output []byte, test string) bool {
	for line := range bytes.SplitSeq(output, []byte("\n")) {
		var event struct {
			Action string
			Test   string
		}
		if json.Unmarshal(line, &event) == nil && event.Action == "run" && event.Test == test {
			return true
		}
	}
	return false
}

func git(args ...string) (string, error) {
	output, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, output)
	}
	return string(output), nil
}
