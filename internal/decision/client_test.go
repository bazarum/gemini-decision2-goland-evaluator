package decision

import (
	"context"
	"errors"
	"testing"
	"time"
)

func noWait(int, time.Duration) time.Duration { return 0 }

func target(name string, f *Fake, retries int) Target {
	return Target{Name: name, Provider: "p-" + name, Model: name + "-v1", Impl: f, Retries: retries}
}

func TestChainFallback(t *testing.T) {
	ok := Response{Answers: map[string]Answer{"q": {Kind: KindNoul, Noul: 0.9}}}
	cases := []struct {
		name      string
		firstErrs []error
		retries   int
		wantModel string
		wantErr   error
		wantCalls int // calls to the first model
	}{
		{"first model answers", nil, 2, "a", nil, 1},
		{"retries then answers", []error{&Error{Class: ClassRateLimit}}, 2, "a", nil, 2},
		{"exhausts retries and falls back", []error{&Error{Class: ClassNetwork}, &Error{Class: ClassNetwork}, &Error{Class: ClassNetwork}}, 2, "b", nil, 3},
		{"missing model falls back without retry", []error{&Error{Class: ClassModelMissing}}, 2, "b", nil, 1},
		{"context falls back without retry", []error{&Error{Class: ClassContext}}, 2, "b", nil, 1},
		{"auth stops", []error{&Error{Class: ClassAuth}}, 2, "", &Error{}, 1},
		{"safety stops", []error{&Error{Class: ClassSafety}}, 2, "", &Error{}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Fake{Errs: tc.firstErrs, Resp: ok}
			b := &Fake{Resp: ok}
			res, err := Chain{Targets: []Target{target("a", a, tc.retries), target("b", b, 0)}, Backoff: noWait}.Decide(context.Background(), Request{})
			if tc.wantErr != nil {
				var de *Error
				if !errors.As(err, &de) {
					t.Fatalf("want *Error, got %v", err)
				}
				if b.Calls != 0 {
					t.Fatalf("must not call the second model")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if res.Response.Model != tc.wantModel {
				t.Fatalf("model = %q, want %q", res.Response.Model, tc.wantModel)
			}
			if a.Calls != tc.wantCalls {
				t.Fatalf("calls to first = %d, want %d", a.Calls, tc.wantCalls)
			}
		})
	}
}

func TestChainAllFailed(t *testing.T) {
	a := &Fake{Errs: []error{&Error{Class: ClassOverloaded}}}
	b := &Fake{Errs: []error{&Error{Class: ClassModelMissing}}}
	res, err := Chain{Targets: []Target{target("a", a, 0), target("b", b, 0)}, Backoff: noWait}.Decide(context.Background(), Request{})
	if !errors.Is(err, ErrAllFailed) {
		t.Fatalf("want ErrAllFailed, got %v", err)
	}
	if len(res.Attempts) != 2 {
		t.Fatalf("attempts = %d, want 2", len(res.Attempts))
	}
}

func TestConfidence(t *testing.T) {
	if c := NoulConfidence(0.2); c != 0.8 {
		t.Fatalf("noul = %v", c)
	}
	v, c := ScoreConfidence(map[string]float64{"0": 0, "1": 1, "2": 0}, 3)
	if v != 1 || c != 1 {
		t.Fatalf("concentrated score: v=%v c=%v", v, c)
	}
	_, c = ScoreConfidence(map[string]float64{"0": 1.0 / 3, "1": 1.0 / 3, "2": 1.0 / 3}, 3)
	if c > 1e-9 {
		t.Fatalf("uniform score should give 0, got %v", c)
	}
}
