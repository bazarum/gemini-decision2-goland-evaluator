package decision_test

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/juantomas/decision-evaluator/internal/config"
	"github.com/juantomas/decision-evaluator/internal/decision"
)

func TestGoogleContract(t *testing.T) {
	const (
		keyEnv = "TEST_GOOGLE_API_KEY"
		key    = "fake-google-key"
		model  = "gemini-decision-2"
	)
	t.Setenv(keyEnv, key)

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

	requestBody := readGoogleFixture(t, "google_request.json")
	var wantRequest any
	if err := json.Unmarshal(requestBody, &wantRequest); err != nil {
		t.Fatalf("decode request fixture: %v", err)
	}

	decide := func(t *testing.T, status int, fixture string) (decision.Response, error) {
		t.Helper()
		responseBody := readGoogleFixture(t, fixture)
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1beta/decisions" {
				t.Errorf("request = %s %s, want POST /v1beta/decisions", r.Method, r.URL.RequestURI())
			}
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := r.Header.Get("x-goog-api-key"); got != key {
				t.Errorf("x-goog-api-key = %q, want %q", got, key)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read request body: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var gotRequest any
			if err := json.Unmarshal(body, &gotRequest); err != nil {
				t.Errorf("decode request body: %v", err)
			} else if !reflect.DeepEqual(gotRequest, wantRequest) {
				t.Errorf("request JSON = %s, want %s", body, requestBody)
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write(responseBody)
		}))
		defer server.Close()

		provider := decision.NewGoogle(config.Provider{
			API: config.APIGoogle, BaseURL: server.URL + "/v1beta", APIKeyEnv: keyEnv,
		})
		got, err := provider.Decide(t.Context(), model, req)
		if count := requests.Load(); count != 1 {
			t.Errorf("requests = %d, want 1", count)
		}
		return got, err
	}

	t.Run("respuesta", func(t *testing.T) {
		got, err := decide(t, http.StatusOK, "google_response.json")
		if err != nil {
			t.Fatalf("Decide: %v", err)
		}
		if got.ProviderModel != "" {
			t.Errorf("ProviderModel = %q, want empty", got.ProviderModel)
		}
		// The fixture uses synthetic output tokens to detect a dropped counter.
		if want := (decision.Usage{InputTokens: 12, OutputTokens: 3}); got.Usage != want {
			t.Errorf("Usage = %+v, want %+v", got.Usage, want)
		}
		if len(got.Answers) != len(req.Questions) {
			t.Errorf("answer count = %d, want %d", len(got.Answers), len(req.Questions))
		}

		for _, tc := range []struct {
			id                 string
			want               decision.Answer
			providerConfidence float64
		}{
			{"z", decision.Answer{
				Kind: decision.KindNoul, Noul: 0.25, Confidence: 0.75,
				Probabilities: map[string]float64{"yes": 0.25, "no": 0.75},
			}, 0.6},
			{"a", decision.Answer{
				Kind: decision.KindChoice, Choice: "billing", Confidence: 0.9,
				Probabilities: map[string]float64{"billing": 0.9, "support": 0.1},
			}, 0.8},
			{"m", decision.Answer{
				Kind: decision.KindScore, Score: 1.1, Confidence: 0.46,
				Probabilities: map[string]float64{"0": 0.1, "1": 0.7, "2": 0.2},
			}, 0.59},
		} {
			answer, ok := got.Answers[tc.id]
			if !ok {
				t.Errorf("missing answer for question %q", tc.id)
				continue
			}
			if answer.Kind != tc.want.Kind || answer.Noul != tc.want.Noul || answer.Choice != tc.want.Choice {
				t.Errorf("answer %q kind, noul, choice = %q, %v, %q, want %q, %v, %q",
					tc.id, answer.Kind, answer.Noul, answer.Choice, tc.want.Kind, tc.want.Noul, tc.want.Choice)
			}
			if !(math.Abs(answer.Score-tc.want.Score) <= 1e-9) {
				t.Errorf("answer %q Score = %v, want %v", tc.id, answer.Score, tc.want.Score)
			}
			if !maps.Equal(answer.Probabilities, tc.want.Probabilities) {
				t.Errorf("answer %q Probabilities = %v, want %v", tc.id, answer.Probabilities, tc.want.Probabilities)
			}
			if !(math.Abs(answer.Confidence-tc.want.Confidence) <= 1e-9) {
				t.Errorf("answer %q Confidence = %v, want %v", tc.id, answer.Confidence, tc.want.Confidence)
			}
			if answer.ProviderConfidence == nil {
				t.Errorf("answer %q ProviderConfidence = nil, want %v", tc.id, tc.providerConfidence)
			} else if *answer.ProviderConfidence != tc.providerConfidence {
				t.Errorf("answer %q ProviderConfidence = %v, want %v", tc.id, *answer.ProviderConfidence, tc.providerConfidence)
			}
		}
	})

	t.Run("safety", func(t *testing.T) {
		got, err := decide(t, http.StatusBadRequest, "google_safety.json")
		var googleErr *decision.Error
		if !errors.As(err, &googleErr) {
			t.Fatalf("Decide error = %v, want *decision.Error", err)
		}
		if googleErr.Class != decision.ClassSafety || googleErr.Status != http.StatusBadRequest || googleErr.Code != "safety" {
			t.Errorf("error class, status, code = %q, %d, %q, want safety, 400, safety",
				googleErr.Class, googleErr.Status, googleErr.Code)
		}
		if len(got.Answers) != 0 {
			t.Errorf("Answers = %+v, want no normalized answers", got.Answers)
		}
	})
}

func readGoogleFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}
