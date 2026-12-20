package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	defaultCatalog    = "configs/decisions.toml"
	defaultEvaluation = "configs/evaluation.toml"
	alternateCatalog  = "catalog.toml"
	alternateEval     = "smoke.toml"
	contractDataset   = "input/tickets.jsonl"
	contractRun       = "contract-smoke"
	contractKeyEnv    = "EVALUATOR_CONTRACT_SYSTEM_ONE_KEY"
	contractKey       = "fake-contract-key"
	contractContext   = "Private context for the contract ticket."
	invalidTOML       = "[unfinished"
	unusedProviderURL = "http://127.0.0.1:1/v1"
)

const contractItem = `{"id":"ticket-1","context":"` + contractContext + `","question":{"id":"refund","kind":"noul","instructions":"Does the customer ask for a refund?"},"expected":"no"}` + "\n"

var evaluatorBinary string

func TestMain(m *testing.M) {
	os.Exit(runContractSuite(m))
}

func runContractSuite(m *testing.M) int {
	dir, err := os.MkdirTemp("", "evaluator-contract-bin-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "contract setup: create build directory: %v\n", err)
		return 1
	}
	defer os.RemoveAll(dir)

	evaluatorBinary = filepath.Join(dir, "evaluator")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "build", "-o", evaluatorBinary, ".").CombinedOutput()
	if ctx.Err() != nil {
		fmt.Fprintf(os.Stderr, "contract setup: build evaluator: %v\n%s", ctx.Err(), out)
		return 1
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "contract setup: build evaluator: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

type commandResult struct {
	stdout string
	stderr string
	code   int
}

func invokeEvaluator(t *testing.T, dir string, withKey bool, args ...string) commandResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, evaluatorBinary, args...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, contractKeyEnv+"=")
	})
	if withKey {
		cmd.Env = append(cmd.Env, contractKeyEnv+"="+contractKey)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("contract setup: evaluator %v timed out: %v\nstdout: %s\nstderr: %s", args, ctx.Err(), &stdout, &stderr)
	}

	result := commandResult{stdout: stdout.String(), stderr: stderr.String()}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() < 0 {
			t.Fatalf("contract setup: execute evaluator %v: %v\nstdout: %s\nstderr: %s", args, err, &stdout, &stderr)
		}
		result.code = exitErr.ExitCode()
	}
	if strings.Contains(result.stdout, contractKey) || strings.Contains(result.stderr, contractKey) {
		t.Fatal("evaluator exposed the provider key in process output")
	}
	return result
}

func (result commandResult) requireCode(t *testing.T, command string, want int) {
	t.Helper()
	if result.code != want {
		t.Fatalf("%s exit code: got %d, want %d\nstdout: %q\nstderr: %q", command, result.code, want, result.stdout, result.stderr)
	}
}

func writeContractFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("contract setup: create parent for %s: %v", name, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("contract setup: write %s: %v", name, err)
	}
}

func writeContractCatalog(t *testing.T, dir, name, baseURL string, retries int, twoModels bool) {
	t.Helper()
	catalog := fmt.Sprintf(`[providers.fixture]
api = "typesafe-systemone"
base_url = %q
api_key_env = %q
timeout = "2s"
retries = %d

[models.alpha]
provider = "fixture"
model = "fixture-alpha"
`, baseURL, contractKeyEnv, retries)
	if twoModels {
		catalog += `
[models.beta]
provider = "fixture"
model = "fixture-beta"

[fallback.both]
models = ["alpha", "beta"]
`
	}
	writeContractFile(t, dir, name, catalog)
}

func writeContractEvaluation(t *testing.T, dir, name, target, dataset string) {
	t.Helper()
	writeContractFile(t, dir, name, fmt.Sprintf(`targets = [%q]

[run]
name = %q
dataset = %q
`, target, contractRun, dataset))
}

func TestEvaluatorConfig(t *testing.T) {
	t.Run("default paths", func(t *testing.T) {
		dir := t.TempDir()
		writeContractCatalog(t, dir, defaultCatalog, unusedProviderURL, 0, false)
		writeContractEvaluation(t, dir, defaultEvaluation, "alpha", contractDataset)
		got := invokeEvaluator(t, dir, false, "config")
		got.requireCode(t, "config", 0)
		if !strings.Contains(got.stdout, "alpha: alpha(fixture/fixture-alpha,") {
			t.Errorf("config stdout does not show the resolved alpha target: %q", got.stdout)
		}
	})

	t.Run("alternate paths resolve a list", func(t *testing.T) {
		dir := t.TempDir()
		writeContractCatalog(t, dir, alternateCatalog, unusedProviderURL, 0, true)
		writeContractEvaluation(t, dir, alternateEval, "both", contractDataset)
		got := invokeEvaluator(t, dir, false, "config", "-decisions", alternateCatalog, "-eval", alternateEval)
		got.requireCode(t, "config", 0)
		if !strings.HasPrefix(got.stdout, "both:") ||
			!strings.Contains(got.stdout, "alpha(fixture/fixture-alpha,") ||
			!strings.Contains(got.stdout, "beta(fixture/fixture-beta,") {
			t.Errorf("config stdout does not show both resolved models: %q", got.stdout)
		}
	})

	for _, invalidFile := range []string{defaultCatalog, defaultEvaluation} {
		t.Run("invalid "+filepath.Base(invalidFile), func(t *testing.T) {
			dir := t.TempDir()
			writeContractCatalog(t, dir, defaultCatalog, unusedProviderURL, 0, false)
			writeContractEvaluation(t, dir, defaultEvaluation, "alpha", contractDataset)
			writeContractFile(t, dir, invalidFile, invalidTOML)
			invokeEvaluator(t, dir, false, "config").requireCode(t, "config", 4)
		})
	}
}

func TestEvaluatorDataset(t *testing.T) {
	for _, tc := range []struct {
		name       string
		evaluation string
		invalid    string
		want       int
	}{
		{name: "default path", evaluation: defaultEvaluation, want: 0},
		{name: "alternate evaluation", evaluation: alternateEval, want: 0},
		{name: "invalid JSONL", evaluation: defaultEvaluation, invalid: contractDataset, want: 4},
		{name: "invalid evaluation", evaluation: defaultEvaluation, invalid: defaultEvaluation, want: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeContractCatalog(t, dir, defaultCatalog, unusedProviderURL, 0, false)
			writeContractEvaluation(t, dir, tc.evaluation, "alpha", contractDataset)
			writeContractFile(t, dir, contractDataset, contractItem+strings.Replace(contractItem, "ticket-1", "ticket-2", 1))
			switch tc.invalid {
			case contractDataset:
				writeContractFile(t, dir, tc.invalid, contractItem+"{\n")
			case defaultEvaluation:
				writeContractFile(t, dir, tc.invalid, invalidTOML)
			}

			args := []string{"dataset"}
			if tc.evaluation != defaultEvaluation {
				args = append(args, "-eval", tc.evaluation)
			}
			got := invokeEvaluator(t, dir, false, args...)
			got.requireCode(t, "dataset", tc.want)
			if tc.want == 0 && !strings.Contains(got.stdout, contractDataset+": 2 valid items") {
				t.Errorf("dataset stdout does not show the configured JSONL and item count: %q", got.stdout)
			}
		})
	}
}

type systemOneRequest struct {
	Model     string `json:"model"`
	Questions map[string]struct {
		Type string `json:"type"`
	} `json:"questions"`
}

type modelTelemetry struct {
	version      string
	inputTokens  int
	outputTokens int
}

var contractTelemetry = map[string]modelTelemetry{
	"fixture-alpha": {version: "fixture-alpha-v2", inputTokens: 31, outputTokens: 2},
	"fixture-beta":  {version: "fixture-beta-v5", inputTokens: 47, outputTokens: 3},
}

type systemOneFixture struct {
	*httptest.Server
	mu       sync.Mutex
	requests []systemOneRequest
}

func newSystemOneFixture(t *testing.T, rateLimitedModel string) *systemOneFixture {
	t.Helper()
	fixture := &systemOneFixture{}
	fixture.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/systemone" {
			t.Errorf("System One request: got %s %s, want POST /v1/systemone", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+contractKey {
			t.Error("System One request is missing the fixture bearer credential")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req systemOneRequest
		fixture.mu.Lock()
		decodeErr := json.NewDecoder(r.Body).Decode(&req)
		fixture.requests = append(fixture.requests, req)
		fixture.mu.Unlock()
		if decodeErr != nil {
			t.Errorf("decode System One request: %v", decodeErr)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		model, ok := contractTelemetry[req.Model]
		if !ok {
			t.Errorf("System One request used an unknown model: %q", req.Model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Model == rateLimitedModel {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"detail":"Fixture rate limit"}`)
			return
		}

		answers := make(map[string]map[string]any)
		for key := range req.Questions {
			answers[key] = map[string]any{"type": "noul", "noul": 0.25}
		}
		err := json.NewEncoder(w).Encode(map[string]any{
			"model":   model.version,
			"answers": answers,
			"usage":   map[string]int{"input_tokens": model.inputTokens, "output_tokens": model.outputTokens},
		})
		if err != nil {
			t.Errorf("write System One response: %v", err)
		}
	}))
	t.Cleanup(fixture.Close)
	return fixture
}

func (fixture *systemOneFixture) requestedModels(t *testing.T) []string {
	t.Helper()
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	var models []string
	for i, req := range fixture.requests {
		models = append(models, req.Model)
		if len(req.Questions) != 1 {
			t.Errorf("System One request %d for %s: got %d questions, want one", i+1, req.Model, len(req.Questions))
		}
		for _, question := range req.Questions {
			if question.Type != "noul" {
				t.Errorf("System One request %d for %s: got question type %q, want noul", i+1, req.Model, question.Type)
			}
		}
	}
	return models
}

func TestEvaluatorRunSuccess(t *testing.T) {
	dir := t.TempDir()
	fixture := newSystemOneFixture(t, "")
	writeContractCatalog(t, dir, alternateCatalog, fixture.URL+"/v1", 0, false)
	writeContractEvaluation(t, dir, alternateEval, "alpha", contractDataset)
	writeContractFile(t, dir, contractDataset, contractItem)

	got := invokeEvaluator(t, dir, true, "run", "-decisions", alternateCatalog, "-eval", alternateEval)
	got.requireCode(t, "run", 0)
	if models := fixture.requestedModels(t); !slices.Equal(models, []string{"fixture-alpha"}) {
		t.Errorf("run requested models: got %v, want [fixture-alpha]", models)
	}

	parent := filepath.Join(dir, "results", contractRun)
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatalf("read run results: %v", err)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("run results: want one timestamped directory, got %v", entries)
	}
	stamp := entries[0].Name()
	const timestampLayout = "20060102-150405"
	if parsed, err := time.Parse(timestampLayout, stamp); err != nil || parsed.Format(timestampLayout) != stamp {
		t.Fatalf("run directory name %q does not match YYYYMMDD-HHMMSS", stamp)
	}

	bundle := filepath.Join(parent, stamp)
	answers := readRunArtifact(t, bundle, "answers.jsonl")
	rows := strings.Split(strings.TrimSuffix(string(answers), "\n"), "\n")
	if len(rows) != 1 {
		t.Fatalf("answers.jsonl: got %d rows, want one item-target pair", len(rows))
	}
	var row map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rows[0]), &row); err != nil {
		t.Fatalf("decode answers.jsonl row: %v", err)
	}
	for field, want := range map[string]string{"item_id": "ticket-1", "target": "alpha", "model": "alpha"} {
		var actual string
		if err := json.Unmarshal(row[field], &actual); err != nil || actual != want {
			t.Errorf("answers.jsonl %s: got %s, want %q", field, row[field], want)
		}
	}
	if _, found := row["context"]; found {
		t.Error("answers.jsonl includes a context field")
	}

	var summary struct {
		Targets map[string]json.RawMessage `json:"targets"`
	}
	if err := json.Unmarshal(readRunArtifact(t, bundle, "summary.json"), &summary); err != nil {
		t.Fatalf("decode summary.json: %v", err)
	}
	if _, ok := summary.Targets["alpha"]; !ok {
		t.Error("summary.json is missing target alpha")
	}
	if len(bytes.TrimSpace(readRunArtifact(t, bundle, "report.md"))) == 0 {
		t.Error("report.md is empty")
	}
}

func readRunArtifact(t *testing.T, bundle, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if bytes.Contains(data, []byte(contractContext)) {
		t.Errorf("%s contains the private item context", name)
	}
	if bytes.Contains(data, []byte(contractKey)) {
		t.Errorf("%s contains the provider key", name)
	}
	return data
}

func TestEvaluatorRunErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		want int
	}{
		{name: "unanswered item", want: 1},
		{name: "invalid configuration", want: 4},
		{name: "missing key", want: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fixture := newSystemOneFixture(t, "fixture-alpha")
			writeContractCatalog(t, dir, defaultCatalog, fixture.URL+"/v1", 0, false)
			writeContractEvaluation(t, dir, defaultEvaluation, "alpha", contractDataset)
			writeContractFile(t, dir, contractDataset, contractItem)
			if tc.want == 4 {
				writeContractFile(t, dir, defaultEvaluation, invalidTOML)
			}
			got := invokeEvaluator(t, dir, tc.want != 5, "run")
			got.requireCode(t, "run", tc.want)
			models := fixture.requestedModels(t)
			if tc.want == 1 {
				if !slices.Equal(models, []string{"fixture-alpha"}) {
					t.Errorf("unanswered run requested models: got %v, want [fixture-alpha]", models)
				}
			} else if len(models) != 0 {
				t.Errorf("run sent requests with invalid prerequisites: %v", models)
			}
			if tc.want == 5 && !strings.Contains(got.stderr, contractKeyEnv) {
				t.Errorf("run stderr does not name the missing key variable: %q", got.stderr)
			}
		})
	}
}

func TestEvaluatorCheckSuccess(t *testing.T) {
	dir := t.TempDir()
	requireResultsUntouched(t, dir, false)
	fixture := newSystemOneFixture(t, "")
	writeContractCatalog(t, dir, alternateCatalog, fixture.URL+"/v1", 0, true)
	writeContractEvaluation(t, dir, alternateEval, "alpha", contractDataset)

	got := invokeEvaluator(t, dir, true, "check", "-decisions", alternateCatalog, "-eval", alternateEval, "both")
	got.requireCode(t, "check", 0)
	models := fixture.requestedModels(t)
	slices.Sort(models)
	if !slices.Equal(models, []string{"fixture-alpha", "fixture-beta"}) {
		t.Errorf("check requested models: got %v, want one request each for fixture-alpha and fixture-beta", models)
	}
	requireProbeOutput(t, got.stdout, map[string]string{"alpha": "ok", "beta": "ok"})
}

func TestEvaluatorCheckRetryExhausted(t *testing.T) {
	dir := t.TempDir()
	requireResultsUntouched(t, dir, true)
	fixture := newSystemOneFixture(t, "fixture-alpha")
	writeContractCatalog(t, dir, defaultCatalog, fixture.URL+"/v1", 1, true)
	writeContractEvaluation(t, dir, defaultEvaluation, "both", contractDataset)

	got := invokeEvaluator(t, dir, true, "check")
	got.requireCode(t, "check", 1)
	want := []string{"fixture-alpha", "fixture-alpha", "fixture-beta"}
	if models := fixture.requestedModels(t); !slices.Equal(models, want) {
		t.Errorf("check retry sequence: got %v, want %v", models, want)
	}
	requireProbeOutput(t, got.stdout, map[string]string{"alpha": "rate_limit", "beta": "ok"})
}

func TestEvaluatorCheckSelection(t *testing.T) {
	for _, tc := range []struct {
		name, evaluationTarget, explicitTarget string
	}{
		{name: "explicit model outside evaluation", evaluationTarget: "alpha", explicitTarget: "beta"},
		{name: "evaluation target without argument", evaluationTarget: "beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			requireResultsUntouched(t, dir, true)
			fixture := newSystemOneFixture(t, "")
			writeContractCatalog(t, dir, defaultCatalog, fixture.URL+"/v1", 0, true)
			writeContractEvaluation(t, dir, alternateEval, tc.evaluationTarget, contractDataset)

			args := []string{"check", "-eval", alternateEval}
			if tc.explicitTarget != "" {
				args = append(args, tc.explicitTarget)
			}
			got := invokeEvaluator(t, dir, true, args...)
			got.requireCode(t, "check", 0)
			if models := fixture.requestedModels(t); !slices.Equal(models, []string{"fixture-beta"}) {
				t.Errorf("check requested models: got %v, want [fixture-beta]", models)
			}
			requireProbeOutput(t, got.stdout, map[string]string{"beta": "ok"})
		})
	}
}

func TestEvaluatorCheckErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		targets []string
		invalid string
		want    int
	}{
		{name: "extra positional argument", targets: []string{"alpha", "beta"}, want: 2},
		{name: "unknown target", targets: []string{"unknown"}, want: 4},
		{name: "invalid decisions", invalid: defaultCatalog, want: 4},
		{name: "invalid evaluation", invalid: defaultEvaluation, want: 4},
		{name: "missing key", targets: []string{"alpha"}, want: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			requireResultsUntouched(t, dir, false)
			fixture := newSystemOneFixture(t, "")
			writeContractCatalog(t, dir, defaultCatalog, fixture.URL+"/v1", 0, true)
			writeContractEvaluation(t, dir, defaultEvaluation, "alpha", contractDataset)
			if tc.invalid != "" {
				writeContractFile(t, dir, tc.invalid, invalidTOML)
			}

			got := invokeEvaluator(t, dir, tc.want != 5, append([]string{"check"}, tc.targets...)...)
			got.requireCode(t, "check", tc.want)
			if models := fixture.requestedModels(t); len(models) != 0 {
				t.Errorf("check sent requests with invalid prerequisites: %v", models)
			}
		})
	}
}

func requireProbeOutput(t *testing.T, stdout string, outcomes map[string]string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != len(outcomes) {
		t.Fatalf("check stdout: got %d lines, want one per model (%d): %q", len(lines), len(outcomes), stdout)
	}
	seen := make(map[string]bool)
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			t.Errorf("check stdout line is missing model identity or outcome: %q", line)
			continue
		}
		key := fields[0]
		wantOutcome, ok := outcomes[key]
		if !ok || seen[key] {
			t.Errorf("check stdout line has an unexpected or duplicate model: %q", line)
			continue
		}
		seen[key] = true
		id := "fixture-" + key
		if fields[1] != "fixture/"+id || fields[2] != wantOutcome {
			t.Errorf("check stdout for %s: want provider/model fixture/%s and outcome %s, got %q", key, id, wantOutcome, line)
		}
		if wantOutcome != "ok" {
			continue
		}

		telemetry := contractTelemetry[id]
		for _, want := range []string{
			"version=" + telemetry.version,
			fmt.Sprintf("input_tokens=%d", telemetry.inputTokens),
			fmt.Sprintf("output_tokens=%d", telemetry.outputTokens),
		} {
			if !slices.Contains(fields, want) {
				t.Errorf("check stdout for %s: missing %s in %q", key, want, line)
			}
		}
		var latency string
		for _, field := range fields[3:] {
			if value, ok := strings.CutPrefix(field, "latency="); ok {
				latency = value
				break
			}
		}
		if duration, err := time.ParseDuration(latency); err != nil || duration < 0 {
			t.Errorf("check stdout for %s: invalid or missing latency in %q", key, line)
		}
	}
}

func requireResultsUntouched(t *testing.T, dir string, existing bool) {
	t.Helper()
	results := filepath.Join(dir, "results")
	if !existing {
		t.Cleanup(func() {
			if _, err := os.Lstat(results); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("check should leave results absent: stat error = %v", err)
			}
		})
		return
	}

	const filename = "existing.txt"
	const contents = "Existing run output\n"
	writeContractFile(t, dir, "results/"+filename, contents)
	path := filepath.Join(results, filename)
	oldTime := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatalf("contract setup: set existing results timestamp: %v", err)
	}
	t.Cleanup(func() {
		entries, err := os.ReadDir(results)
		if err != nil || len(entries) != 1 || entries[0].Name() != filename {
			t.Fatalf("check changed the results directory: entries = %v, error = %v", entries, err)
		}
		info, err := entries[0].Info()
		if err != nil {
			t.Fatalf("inspect existing results after check: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != contents || !info.ModTime().Equal(oldTime) || !info.Mode().IsRegular() {
			t.Errorf("check changed the existing results file: info = %v, read error = %v", info, err)
		}
	})
}
