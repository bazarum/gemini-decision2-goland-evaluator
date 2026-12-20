package decision_test

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/decision"
)

func TestTypeSafeContract(t *testing.T) {
	const (
		keyEnv = "TEST_TYPESAFE_API_KEY"
		key    = "fake-typesafe-key"
		jev    = "jev"
		nimble = "nimble:9b-q4_K_M"
	)

	req := decision.Request{
		State: "I was charged twice. Please fix it this week.",
		Questions: []decision.Question{
			{
				ID: "z", Kind: decision.KindNoul,
				Instructions: "Did the customer request a refund?",
				True:         "Requests money back.",
				False:        "Requests another correction.",
			},
			{
				ID: "a", Kind: decision.KindChoice,
				Instructions: "Which team owns this?",
				Options: []decision.Option{
					{ID: "billing", Description: "Payment issues."},
					{ID: "support", Description: "Software problems."},
				},
			},
			{
				ID: "m", Kind: decision.KindScore,
				Instructions: "When is action requested?",
				Levels:       []string{"Any time", "This week", "Today"},
			},
		},
	}

	t.Run("TypeSafe request and normalized response", func(t *testing.T) {
		wantBody := readTypeSafeFixture(t, "typesafe_request.json")
		responseBody := readTypeSafeFixture(t, "typesafe_response.json")
		headers := map[string]string{"X-Client": "decision-evaluator", "X-Request-Tag": "contract-test"}
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1/systemone" {
				t.Errorf("request = %s %s, want POST /v1/systemone", r.Method, r.URL.RequestURI())
			}
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer "+key {
				t.Errorf("Authorization = %q, want Bearer %s", got, key)
			}
			for name, want := range headers {
				if got := r.Header.Get(name); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read request body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !bytes.Equal(body, wantBody) {
				t.Errorf("request body = %q, want %q", body, wantBody)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(responseBody)
		}))
		defer server.Close()

		t.Setenv(keyEnv, "fake-key-before-Decide")
		provider := decision.NewTypeSafe(config.Provider{
			API: config.APITypeSafe, BaseURL: server.URL + "/v1", APIKeyEnv: keyEnv, Headers: headers,
		})
		t.Setenv(keyEnv, key)
		got, err := provider.Decide(t.Context(), jev, req)
		if err != nil {
			t.Fatalf("Decide: %v", err)
		}
		if count := requests.Load(); count != 1 {
			t.Errorf("requests = %d, want 1", count)
		}
		if got.ProviderModel != "jev-1.14.0" {
			t.Errorf("ProviderModel = %q, want jev-1.14.0", got.ProviderModel)
		}
		if want := (decision.Usage{InputTokens: 240, OutputTokens: 12}); got.Usage != want {
			t.Errorf("Usage = %+v, want %+v", got.Usage, want)
		}
		if len(got.Answers) != len(req.Questions) {
			t.Errorf("answer count = %d, want %d", len(got.Answers), len(req.Questions))
		}

		choiceConfidence, scoreConfidence := 0.53, 0.27
		for _, tc := range []struct {
			id   string
			want decision.Answer
		}{
			{"z", decision.Answer{
				Kind: decision.KindNoul, Noul: 0.25, Confidence: 0.75,
				Probabilities: map[string]float64{"yes": 0.25, "no": 0.75},
			}},
			{"a", decision.Answer{
				Kind: decision.KindChoice, Choice: "billing", Confidence: 0.9,
				Probabilities:      map[string]float64{"billing": 0.9, "support": 0.1},
				ProviderConfidence: &choiceConfidence,
			}},
			{"m", decision.Answer{
				Kind: decision.KindScore, Score: 1.1, Confidence: 0.46,
				Probabilities:      map[string]float64{"0": 0.1, "1": 0.7, "2": 0.2},
				ProviderConfidence: &scoreConfidence,
			}},
		} {
			t.Run(string(tc.want.Kind), func(t *testing.T) {
				answer, ok := got.Answers[tc.id]
				if !ok {
					t.Fatalf("missing answer for question %q", tc.id)
				}
				if answer.Kind != tc.want.Kind || answer.Noul != tc.want.Noul || answer.Choice != tc.want.Choice {
					t.Errorf("kind, noul, choice = %q, %v, %q, want %q, %v, %q",
						answer.Kind, answer.Noul, answer.Choice, tc.want.Kind, tc.want.Noul, tc.want.Choice)
				}
				if !(math.Abs(answer.Score-tc.want.Score) <= 1e-9) {
					t.Errorf("Score = %v, want %v", answer.Score, tc.want.Score)
				}
				if !maps.Equal(answer.Probabilities, tc.want.Probabilities) {
					t.Errorf("Probabilities = %v, want %v", answer.Probabilities, tc.want.Probabilities)
				}
				if !(math.Abs(answer.Confidence-tc.want.Confidence) <= 1e-9) {
					t.Errorf("Confidence = %v, want %v", answer.Confidence, tc.want.Confidence)
				}
				want := tc.want.ProviderConfidence
				if want == nil {
					if answer.ProviderConfidence != nil {
						t.Errorf("ProviderConfidence = %v, want nil", *answer.ProviderConfidence)
					}
				} else if answer.ProviderConfidence == nil {
					t.Errorf("ProviderConfidence = nil, want %v", *want)
				} else if *answer.ProviderConfidence != *want {
					t.Errorf("ProviderConfidence = %v, want %v", *answer.ProviderConfidence, *want)
				}
			})
		}
	})

	t.Run("missing required key", func(t *testing.T) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer server.Close()

		t.Setenv(keyEnv, key)
		provider := decision.NewTypeSafe(config.Provider{
			API: config.APITypeSafe, BaseURL: server.URL + "/v1", APIKeyEnv: keyEnv,
		})
		if err := os.Unsetenv(keyEnv); err != nil {
			t.Fatal(err)
		}

		_, err := provider.Decide(t.Context(), jev, req)
		if count := requests.Load(); count != 0 {
			t.Errorf("requests = %d, want 0", count)
		}
		checkTypeSafeError(t, err, decision.ClassAuth, 0, "", 0)
		if !strings.Contains(err.Error(), keyEnv) || strings.Contains(err.Error(), key) {
			t.Errorf("Decide error = %q, want the name %s with no key value", err, keyEnv)
		}
	})

	t.Run("error classification", func(t *testing.T) {
		modelMissingBody := readTypeSafeFixture(t, "typesafe_ollama_model_missing.json")
		t.Setenv(keyEnv, key)
		for _, tc := range []struct {
			name       string
			status     int
			body       string
			local      bool
			retryAfter string
			wantClass  decision.Class
			wantCode   string
			wantDelay  time.Duration
		}{
			{name: "invalid request", status: 400, body: `{"detail":"invalid request"}`, wantClass: decision.ClassInvalid},
			{name: "validation", status: 422, body: `{"detail":[{"loc":["body","state"],"msg":"Field required","type":"missing"}]}`, wantClass: decision.ClassInvalid, wantCode: "missing"},
			{name: "rejected key", status: 401, body: `{"detail":"Invalid API key: ` + key + `"}`, wantClass: decision.ClassAuth},
			{name: "exhausted credits", status: 402, wantClass: decision.ClassAuth},
			{name: "context code", status: 400, body: `{"detail":{"error_type":"max_tokens_exceeded"}}`, wantClass: decision.ClassContext, wantCode: "max_tokens_exceeded"},
			{name: "request too large", status: 413, wantClass: decision.ClassContext},
			{name: "Ollama model missing", status: 404, body: string(modelMissingBody), local: true, wantClass: decision.ClassModelMissing},
			{name: "Ollama route missing", status: 404, body: `{"error":"route not found"}`, local: true, wantClass: decision.ClassInvalid},
			{name: "rate limit with Retry-After", status: 429, retryAfter: "3", wantClass: decision.ClassRateLimit, wantDelay: 3 * time.Second},
			{name: "TypeSafe overloaded", status: 529, wantClass: decision.ClassOverloaded},
			{name: "Ollama overloaded", status: 503, body: `{"error":"server busy, please try again.  maximum pending requests exceeded"}`, local: true, wantClass: decision.ClassOverloaded},
			{name: "connection closed before response", wantClass: decision.ClassNetwork},
		} {
			t.Run(tc.name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tc.local {
						if got := r.Header.Values("Authorization"); len(got) != 0 {
							t.Errorf("Ollama Authorization = %q, want no header", got)
						}
					}
					if tc.status == 0 {
						conn, _, err := http.NewResponseController(w).Hijack()
						if err != nil {
							t.Errorf("hijack connection: %v", err)
							w.WriteHeader(http.StatusInternalServerError)
							return
						}
						_ = conn.Close()
						return
					}

					w.Header().Set("Content-Type", "application/json")
					if tc.retryAfter != "" {
						w.Header().Set("Retry-After", tc.retryAfter)
					}
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
				}))
				defer server.Close()

				cfg := config.Provider{API: config.APITypeSafe, BaseURL: server.URL + "/v1", Local: tc.local}
				model := nimble
				if !tc.local {
					cfg.APIKeyEnv = keyEnv
					model = jev
				}

				provider := decision.NewTypeSafe(cfg)
				_, err := provider.Decide(t.Context(), model, req)
				checkTypeSafeError(t, err, tc.wantClass, tc.status, tc.wantCode, tc.wantDelay)
				if tc.wantClass == decision.ClassAuth && strings.Contains(err.Error(), key) {
					t.Errorf("Decide error exposes the key: %q", err)
				}
			})
		}
	})
}

func readTypeSafeFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func checkTypeSafeError(t *testing.T, err error, class decision.Class, status int, code string, retryAfter time.Duration) {
	t.Helper()
	var got *decision.Error
	if !errors.As(err, &got) {
		t.Fatalf("Decide error = %v, want *decision.Error", err)
	}
	if got.Class != class || got.Status != status || got.Code != code || got.RetryAfter != retryAfter {
		t.Errorf("error fields = (%s, %d, %q, %v), want (%s, %d, %q, %v) (class, status, code, RetryAfter)",
			got.Class, got.Status, got.Code, got.RetryAfter, class, status, code, retryAfter)
	}
}
