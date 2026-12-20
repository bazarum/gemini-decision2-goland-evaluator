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
		wantCalls int // llamadas al primer modelo
	}{
		{"responde el primero", nil, 2, "a", nil, 1},
		{"reintenta y responde", []error{&Error{Class: ClassRateLimit}}, 2, "a", nil, 2},
		{"agota reintentos y pasa", []error{&Error{Class: ClassNetwork}, &Error{Class: ClassNetwork}, &Error{Class: ClassNetwork}}, 2, "b", nil, 3},
		{"modelo ausente pasa sin reintentar", []error{&Error{Class: ClassModelMissing}}, 2, "b", nil, 1},
		{"contexto pasa sin reintentar", []error{&Error{Class: ClassContext}}, 2, "b", nil, 1},
		{"auth para en seco", []error{&Error{Class: ClassAuth}}, 2, "", &Error{}, 1},
		{"safety para en seco", []error{&Error{Class: ClassSafety}}, 2, "", &Error{}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Fake{Errs: tc.firstErrs, Resp: ok}
			b := &Fake{Resp: ok}
			res, err := Chain{Targets: []Target{target("a", a, tc.retries), target("b", b, 0)}, Backoff: noWait}.Decide(context.Background(), Request{})
			if tc.wantErr != nil {
				var de *Error
				if !errors.As(err, &de) {
					t.Fatalf("esperaba *Error, obtuve %v", err)
				}
				if b.Calls != 0 {
					t.Fatalf("no debía llamar al segundo modelo")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if res.Response.Model != tc.wantModel {
				t.Fatalf("modelo = %q, quiero %q", res.Response.Model, tc.wantModel)
			}
			if a.Calls != tc.wantCalls {
				t.Fatalf("llamadas al primero = %d, quiero %d", a.Calls, tc.wantCalls)
			}
		})
	}
}

func TestChainAllFailed(t *testing.T) {
	a := &Fake{Errs: []error{&Error{Class: ClassOverloaded}}}
	b := &Fake{Errs: []error{&Error{Class: ClassModelMissing}}}
	res, err := Chain{Targets: []Target{target("a", a, 0), target("b", b, 0)}, Backoff: noWait}.Decide(context.Background(), Request{})
	if !errors.Is(err, ErrAllFailed) {
		t.Fatalf("esperaba ErrAllFailed, obtuve %v", err)
	}
	if len(res.Attempts) != 2 {
		t.Fatalf("intentos = %d, quiero 2", len(res.Attempts))
	}
}

func TestConfidence(t *testing.T) {
	if c := NoulConfidence(0.2); c != 0.8 {
		t.Fatalf("noul = %v", c)
	}
	v, c := ScoreConfidence(map[string]float64{"0": 0, "1": 1, "2": 0}, 3)
	if v != 1 || c != 1 {
		t.Fatalf("score concentrado: v=%v c=%v", v, c)
	}
	_, c = ScoreConfidence(map[string]float64{"0": 1.0 / 3, "1": 1.0 / 3, "2": 1.0 / 3}, 3)
	if c > 1e-9 {
		t.Fatalf("score uniforme debería dar 0, da %v", c)
	}
}
