package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	runLocalKeyEnv  = "EVALUATOR_E2E_LOCAL_KEY"
	runGoogleKeyEnv = "EVALUATOR_E2E_GOOGLE_KEY"
	runFixtureName  = "fallback-e2e"
	runFixtureItem  = `{"id":"q1","context":"The customer asks for a refund.","question":{"id":"refund","kind":"noul","instructions":"Did the customer ask for a refund?"},"expected":"yes"}` + "\n"
	googleNoul      = `{"answers":{"q0":{"type":"noul","noul":0.9,"confidence":0.9}},"usage":{"total_input_tokens":12,"total_output_tokens":0,"total_tokens":12}}`
)

func TestRunMissingKeyConfig(t *testing.T) {
	var calls runRequests
	google := calls.server(t, "google", "", http.StatusOK, googleNoul)
	catalog := runProviderCatalog("google", "google-decisions", google.URL+"/v1beta", "", false)

	_, got := runFallbackFixture(t, catalog, "google", nil)
	calls.require(t)
	got.requireCode(t, "run", 4)
	for _, part := range []string{"google-provider", "api_key_env"} {
		if !strings.Contains(got.stderr, part) {
			t.Errorf("stderr does not identify %q: %q", part, got.stderr)
		}
	}
}

func TestRunMissingKeyEnv(t *testing.T) {
	var calls runRequests
	google := calls.server(t, "google", "", http.StatusOK, googleNoul)
	catalog := runProviderCatalog("google", "google-decisions", google.URL+"/v1beta", runGoogleKeyEnv, false)

	_, got := runFallbackFixture(t, catalog, "google", nil)
	calls.require(t)
	got.requireCode(t, "run", 5)
	if !strings.Contains(got.stderr, runGoogleKeyEnv) {
		t.Errorf("stderr does not identify %s: %q", runGoogleKeyEnv, got.stderr)
	}
}

func TestRunLocalOnlyExhausted(t *testing.T) {
	const (
		localKey  = "fake-private-systemone-key"
		googleKey = "fake-private-unused-google-key"
	)
	var calls runRequests
	local := calls.server(t, "local", localKey, 529, `{"error":"temporarily overloaded"}`)
	google := calls.server(t, "google", googleKey, http.StatusOK, googleNoul)
	catalog := runProviderCatalog("local", "typesafe-systemone", local.URL+"/v1", runLocalKeyEnv, true) +
		runProviderCatalog("google", "google-decisions", google.URL+"/v1beta", runGoogleKeyEnv, false) + `
[fallback.private]
models = ["local"]
local_only = true
`

	dir, got := runFallbackFixture(t, catalog, "private", map[string]string{
		runLocalKeyEnv: localKey, runGoogleKeyEnv: googleKey,
	})
	calls.require(t, "local")
	got.requireCode(t, "run", 1)
	requireFailedRunAnswer(t, readRunAnswer(t, dir, "private"), "local", "overloaded")
}

func TestRunHTTP529Fallback(t *testing.T) {
	const (
		localKey  = "fake-mixed-systemone-key"
		googleKey = "fake-mixed-google-key"
	)
	var calls runRequests
	local := calls.server(t, "local", localKey, 529, `{"error":"temporarily overloaded"}`)
	google := calls.server(t, "google", googleKey, http.StatusOK, googleNoul)
	catalog := runProviderCatalog("local", "typesafe-systemone", local.URL+"/v1", runLocalKeyEnv, true) +
		runProviderCatalog("google", "google-decisions", google.URL+"/v1beta", runGoogleKeyEnv, false) + `
[fallback.mixed]
models = ["local", "google"]
allow_cloud = true
`

	dir, got := runFallbackFixture(t, catalog, "mixed", map[string]string{
		runLocalKeyEnv: localKey, runGoogleKeyEnv: googleKey,
	})
	calls.require(t, "local", "google")
	got.requireCode(t, "run", 0)

	row := readRunAnswer(t, dir, "mixed")
	if row.Model == nil || *row.Model != "google" || row.Fallback == nil || !*row.Fallback || row.TerminalError != nil {
		t.Error("mixed row must show google as the winner, fallback true and no terminal error")
	}
	if len(row.Attempts) != 2 {
		t.Fatalf("mixed attempts: got %d, want 2", len(row.Attempts))
	}
	requireRunAttempt(t, row.Attempts[0], "local", "error", "overloaded")
	requireRunAttempt(t, row.Attempts[1], "google", "answered", "")

	var summary struct {
		Targets map[string]struct {
			TotalItems int `json:"total_items"`
			Answered   int `json:"answered"`
			Fallback   struct {
				Count   int            `json:"count"`
				Rate    float64        `json:"rate"`
				ByModel map[string]int `json:"by_model"`
			} `json:"fallback"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(readFallbackArtifact(t, dir, "summary.json"), &summary); err != nil {
		t.Fatalf("decode summary.json: %v", err)
	}
	mixed := summary.Targets["mixed"]
	if mixed.TotalItems != 1 || mixed.Answered != 1 {
		t.Errorf("mixed summary: got %d total items and %d answered, want 1 each", mixed.TotalItems, mixed.Answered)
	}
	if f := mixed.Fallback; f.Count != 1 || f.Rate != 1 || len(f.ByModel) != 1 || f.ByModel["google"] != 1 {
		t.Errorf("mixed fallback summary: got %+v, want count 1, rate 1, and google 1", f)
	}
}

func TestRunRedactsAuthFailure(t *testing.T) {
	const googleKey = "fake-cli-rejected-google-key"
	var calls runRequests
	google := calls.server(t, "google", googleKey, http.StatusUnauthorized, "")
	catalog := runProviderCatalog("google", "google-decisions", google.URL+"/v1beta", runGoogleKeyEnv, false)

	dir, got := runFallbackFixture(t, catalog, "google", map[string]string{runGoogleKeyEnv: googleKey})
	calls.require(t, "google")
	got.requireCode(t, "run", 1)
	requireFailedRunAnswer(t, readRunAnswer(t, dir, "google"), "google", "auth")
}

type runRequests struct {
	mu     sync.Mutex
	models []string
}

func (calls *runRequests) server(t *testing.T, model, key string, status int, body string) *httptest.Server {
	t.Helper()
	path, header, prefix := "/v1beta/decisions", "x-goog-api-key", ""
	if model == "local" {
		path, header, prefix = "/v1/systemone", "Authorization", "Bearer "
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.mu.Lock()
		calls.models = append(calls.models, model)
		calls.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != path {
			t.Errorf("%s server expected POST %s", model, path)
		}
		credential := r.Header.Get(header)
		if key != "" && credential != prefix+key {
			t.Errorf("%s request did not carry the fixture credential in %s", model, header)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		var err error
		if status == http.StatusUnauthorized {
			err = json.NewEncoder(w).Encode(map[string]map[string]string{
				"error": {"code": "authentication", "message": "Rejected credential " + credential},
			})
		} else {
			_, err = io.WriteString(w, body)
		}
		if err != nil {
			t.Errorf("write %s provider fixture", model)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func (calls *runRequests) require(t *testing.T, want ...string) {
	t.Helper()
	calls.mu.Lock()
	defer calls.mu.Unlock()
	if !slices.Equal(calls.models, want) {
		t.Errorf("HTTP request order and counts: got %v, want %v", calls.models, want)
	}
}

func runProviderCatalog(model, api, baseURL, keyEnv string, local bool) string {
	var keyLine string
	if keyEnv != "" {
		keyLine = fmt.Sprintf("api_key_env = %q\n", keyEnv)
	}
	return fmt.Sprintf(`[providers.%[1]s-provider]
api = %[2]q
base_url = %[3]q
local = %[4]t
timeout = "2s"
retries = 0
%[5]s
[models.%[1]s]
provider = "%[1]s-provider"
model = "%[1]s-fixture"
`, model, api, baseURL, local, keyLine)
}

func runFallbackFixture(t *testing.T, catalog, target string, credentials map[string]string) (string, commandResult) {
	t.Helper()
	dir := t.TempDir()
	writeContractFile(t, dir, "catalog.toml", catalog)
	writeContractFile(t, dir, "evaluation.toml", fmt.Sprintf(`targets = [%q]

[run]
name = %q
dataset = "items.jsonl"
concurrency = 1
timeout = "5s"
`, target, runFixtureName))
	writeContractFile(t, dir, "items.jsonl", runFixtureItem)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, evaluatorBinary, "run", "-decisions", "catalog.toml", "-eval", "evaluation.toml")
	cmd.Dir = dir
	cmd.Env = make([]string, 0, len(credentials))
	for name, value := range credentials {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	requireRunSecretsAbsent(t, "stdout", stdout.Bytes(), credentials)
	requireRunSecretsAbsent(t, "stderr", stderr.Bytes(), credentials)
	// Scan the fixture directory even on failure so partial and unexpected outputs are covered.
	if walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		relative, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		requireRunSecretsAbsent(t, "an output path", []byte(relative), credentials)
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			requireRunSecretsAbsent(t, relative, data, credentials)
		}
		return err
	}); walkErr != nil {
		t.Fatalf("scan run files for provider keys: %v", walkErr)
	}

	if ctx.Err() != nil {
		t.Fatalf("evaluator run timed out: %v", ctx.Err())
	}
	result := commandResult{stdout: stdout.String(), stderr: stderr.String()}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() < 0 {
			t.Fatalf("execute evaluator run: %v", err)
		}
		result.code = exitErr.ExitCode()
	}
	return dir, result
}

func requireRunSecretsAbsent(t *testing.T, source string, data []byte, credentials map[string]string) {
	t.Helper()
	for name, value := range credentials {
		if bytes.Contains(data, []byte(value)) {
			t.Fatalf("%s exposed the provider key from %s", source, name)
		}
	}
}

type runAttempt struct {
	Model      string  `json:"model"`
	Outcome    string  `json:"outcome"`
	ErrorClass *string `json:"error_class"`
}

type runAnswer struct {
	ItemID        string       `json:"item_id"`
	Target        string       `json:"target"`
	Model         *string      `json:"model"`
	Fallback      *bool        `json:"fallback"`
	TerminalError *string      `json:"terminal_error_class"`
	Attempts      []runAttempt `json:"attempts"`
}

func readFallbackArtifact(t *testing.T, dir, name string) []byte {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "results", runFixtureName, "*", name))
	if err != nil {
		t.Fatalf("find %s: %v", name, err)
	}
	if len(matches) != 1 {
		t.Fatalf("found %d copies of %s, want 1", len(matches), name)
	}
	return readRunArtifact(t, filepath.Dir(matches[0]), name)
}

func readRunAnswer(t *testing.T, dir, target string) runAnswer {
	t.Helper()
	line := bytes.TrimSuffix(readFallbackArtifact(t, dir, "answers.jsonl"), []byte("\n"))
	if bytes.ContainsRune(line, '\n') {
		t.Fatal("answers.jsonl must contain exactly one row")
	}
	var row runAnswer
	if err := json.Unmarshal(line, &row); err != nil {
		t.Fatalf("decode answers.jsonl: %v", err)
	}
	if row.ItemID != "q1" || row.Target != target {
		t.Errorf("answers.jsonl row: got item %q and target %q, want q1 and %q", row.ItemID, row.Target, target)
	}
	return row
}

func requireFailedRunAnswer(t *testing.T, row runAnswer, model, class string) {
	t.Helper()
	if row.Model != nil || row.Fallback != nil || row.TerminalError == nil || *row.TerminalError != class {
		t.Errorf("row for %s must be failed with terminal class %q", row.Target, class)
	}
	if len(row.Attempts) != 1 {
		t.Fatalf("failed row attempts: got %d, want 1", len(row.Attempts))
	}
	requireRunAttempt(t, row.Attempts[0], model, "error", class)
}

func requireRunAttempt(t *testing.T, attempt runAttempt, model, outcome, class string) {
	t.Helper()
	if attempt.Model != model || attempt.Outcome != outcome {
		t.Errorf("attempt: got model %q and outcome %q, want %q and %q", attempt.Model, attempt.Outcome, model, outcome)
	}
	if class == "" {
		if attempt.ErrorClass != nil {
			t.Errorf("%s attempt error class: got %q, want null", model, *attempt.ErrorClass)
		}
	} else if attempt.ErrorClass == nil || *attempt.ErrorClass != class {
		t.Errorf("%s attempt error class: want %q", model, class)
	}
}
