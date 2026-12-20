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
api_key_env = "TEST_DECISION_KEY_NO_EXISTE"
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
		t.Fatalf("esperaba rechazo por allow_cloud, obtuve %v", err)
	}
	if _, err := load(t, "[fallback.mix]\nmodels = [\"nimble\", \"jev\"]\nallow_cloud = true\n"); err != nil {
		t.Fatal(err)
	}
}

func TestLocalOnlyRejectsCloud(t *testing.T) {
	if _, err := load(t, "[fallback.priv]\nmodels = [\"nimble\", \"jev\"]\nlocal_only = true\n"); err == nil {
		t.Fatal("esperaba rechazo de local_only con nube")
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
		t.Fatalf("defaults locales incorrectos: %+v", r[0])
	}
}

func TestAPIKeyErrorNamesVariable(t *testing.T) {
	d, err := load(t, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Providers["cloud"].APIKey()
	if err == nil || !strings.Contains(err.Error(), "TEST_DECISION_KEY_NO_EXISTE") {
		t.Fatalf("el error debe nombrar la variable: %v", err)
	}
}
