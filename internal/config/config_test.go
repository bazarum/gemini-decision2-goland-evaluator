package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const base = `
[providers.cloud]
api = "typesafe-systemone"
base_url = "https://example.invalid/v1"
api_key_env = "TEST_DECISION_KEY_DOES_NOT_EXIST"
[providers.local]
api = "typesafe-systemone"
base_url = "http://localhost:11434/v1"
local = true
[models.jev]
provider = "cloud"
model = "jev-1.14.0"
[models.nimble]
provider = "local"
model = "nimble:9b-q4_K_M"
`

func load(t *testing.T, extra string) (*Decisions, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "decisions.toml")
	if err := os.WriteFile(p, []byte(base+extra), 0o600); err != nil {
		t.Fatal(err)
	}
	return LoadDecisions(p)
}

func TestMixedListNeedsAllowCloud(t *testing.T) {
	if _, err := load(t, "[fallback.mix]\nmodels = [\"nimble\", \"jev\"]\n"); err == nil || !strings.Contains(err.Error(), "allow_cloud") {
		t.Fatalf("want allow_cloud rejection, got %v", err)
	}
	if _, err := load(t, "[fallback.mix]\nmodels = [\"nimble\", \"jev\"]\nallow_cloud = true\n"); err != nil {
		t.Fatal(err)
	}
}

func TestLocalOnlyRejectsCloud(t *testing.T) {
	if _, err := load(t, "[fallback.priv]\nmodels = [\"nimble\", \"jev\"]\nlocal_only = true\n"); err == nil {
		t.Fatal("want rejection of local_only with a cloud model")
	}
}

func TestResolveDefaults(t *testing.T) {
	d, err := load(t, "[fallback.priv]\nmodels = [\"nimble\"]\nlocal_only = true\n")
	if err != nil {
		t.Fatal(err)
	}
	r, err := d.Resolve("priv")
	if err != nil {
		t.Fatal(err)
	}
	if r[0].Retries != 1 || r[0].Timeout.Seconds() != 60 {
		t.Fatalf("wrong local defaults: %+v", r[0])
	}
}

func TestAPIKeyErrorNamesVariable(t *testing.T) {
	d, err := load(t, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Providers["cloud"].APIKey()
	if err == nil || !strings.Contains(err.Error(), "TEST_DECISION_KEY_DOES_NOT_EXIST") {
		t.Fatalf("the error must name the variable: %v", err)
	}
}
