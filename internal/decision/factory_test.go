package decision_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/decision"
)

func TestFactoryPreservesResolvedTarget(t *testing.T) {
	for _, api := range []string{config.APITypeSafe, config.APIGoogle} {
		t.Run(api, func(t *testing.T) {
			const keyEnv = "TEST_FACTORY_UNSET_KEY"
			unsetFactoryKey(t, keyEnv)

			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer server.Close()

			resolved := config.Resolved{
				Name:         "catalog-name",
				ProviderName: "catalog-provider",
				Model:        config.Model{Model: "provider-model-id"},
				Provider:     config.Provider{API: api, BaseURL: server.URL, APIKeyEnv: keyEnv},
				Timeout:      1700 * time.Millisecond,
				Retries:      2,
			}
			target, err := decision.TargetFromResolved(resolved)
			if err != nil {
				t.Fatalf("build target with an unset key: %v", err)
			}
			if target.Impl == nil {
				t.Error("factory returned a nil adapter")
			}
			if target.Name != resolved.Name || target.Provider != resolved.ProviderName ||
				target.Model != resolved.Model.Model || target.Timeout != resolved.Timeout ||
				target.Retries != resolved.Retries {
				t.Errorf("resolved target metadata changed: %+v", target)
			}
			if got := calls.Load(); got != 0 {
				t.Errorf("HTTP calls during target construction: got %d, want 0", got)
			}
		})
	}
}

func TestFactoryRejectsUnknownAPI(t *testing.T) {
	const unknown = "unsupported-fixture-api"
	_, err := decision.TargetFromResolved(config.Resolved{
		Provider: config.Provider{API: unknown},
	})
	if err == nil || !strings.Contains(err.Error(), unknown) {
		t.Errorf("factory error does not identify the unsupported API %q: %v", unknown, err)
	}
}

func TestFactoryChainRedactsAuthError(t *testing.T) {
	const (
		keyEnv = "TEST_FACTORY_CHAIN_KEY"
		key    = "fake-factory-chain-401-key"
	)
	unsetFactoryKey(t, keyEnv)

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/systemone" {
			t.Error("expected POST /v1/systemone")
		}
		authorization := r.Header.Get("Authorization")
		if authorization != "Bearer "+key {
			t.Error("Authorization header did not carry the key set after target construction")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		if err := json.NewEncoder(w).Encode(map[string]string{
			"detail": "Rejected credential " + strings.TrimPrefix(authorization, "Bearer "),
		}); err != nil {
			t.Error("write TypeSafe rejection fixture")
		}
	}))
	defer server.Close()

	target, err := decision.TargetFromResolved(config.Resolved{
		Name:         "local",
		ProviderName: "systemone",
		Model:        config.Model{Model: "local-fixture"},
		Provider:     config.Provider{API: config.APITypeSafe, BaseURL: server.URL + "/v1", APIKeyEnv: keyEnv},
		Timeout:      2 * time.Second,
		Retries:      0,
	})
	if err != nil {
		t.Fatal("construct TypeSafe target with an unset key")
	}
	t.Setenv(keyEnv, key)

	chain := decision.Chain{Targets: []decision.Target{target}}
	result, err := chain.Decide(t.Context(), decision.Request{
		State: "The customer asks for a refund.",
		Questions: []decision.Question{
			{ID: "refund", Kind: decision.KindNoul, Instructions: "Did the customer ask for a refund?"},
		},
	})
	if err != nil && strings.Contains(err.Error(), key) {
		t.Fatal("decision chain error exposed the provider key")
	}
	for i, attempt := range result.Attempts {
		if strings.Contains(fmt.Sprintf("%+v", attempt), key) {
			t.Fatalf("decision chain attempt %d exposed the provider key", i)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("TypeSafe received %d requests, want 1", got)
	}
	if err == nil || decision.ClassOf(err) != decision.ClassAuth {
		t.Errorf("decision chain error: got %v, want class auth", err)
	}
	if len(result.Attempts) != 1 {
		t.Fatalf("decision chain attempts: got %d, want 1", len(result.Attempts))
	}
	if got := result.Attempts[0]; got.Model != target.Name || got.Class != decision.ClassAuth {
		t.Errorf("decision chain attempt: got %+v, want model %q and class auth", got, target.Name)
	}
}

func unsetFactoryKey(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unset %s: %v", name, err)
	}
}
