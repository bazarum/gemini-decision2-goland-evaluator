package main_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestEvaluatorRunOutputDirIsFile(t *testing.T) {
	dir := t.TempDir()
	fixture := newSystemOneFixture(t, "")
	const catalog = "catalog.toml"
	const evaluation = "evaluacion.toml"
	const output = "output-file"
	writeContractFile(t, dir, output, "A regular file\n")
	writeContractCatalog(t, dir, catalog, fixture.URL+"/v1", 0, false)
	writeContractFile(t, dir, contractDataset, contractItem)
	writeContractFile(t, dir, evaluation, fmt.Sprintf(`targets = ["alpha"]

[run]
name = %q
dataset = %q
output_dir = %q
`, contractRun, contractDataset, filepath.Join(dir, output)))

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, evaluatorBinary, "run", "-decisions", catalog, "-eval", evaluation)
	cmd.Dir = dir
	cmd.Env = []string{contractKeyEnv + "=" + contractKey}
	diagnostic, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 5 {
		t.Fatalf("evaluator run returned %v, want exit code 5\n%s", err, diagnostic)
	}
}
