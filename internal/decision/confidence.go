package decision

import (
	"math"
	"strconv"
)

// NoulConfidence is max(p, 1-p).
func NoulConfidence(p float64) float64 { return math.Max(p, 1-p) }

// ChoiceConfidence returns the winning option and its probability (p_max).
func ChoiceConfidence(probs map[string]float64, order []Option) (string, float64) {
	best, pmax := "", -1.0
	for _, o := range order { // declared order: deterministic tie-break
		if p := probs[o.ID]; p > pmax {
			best, pmax = o.ID, p
		}
	}
	return best, pmax
}

// ScoreConfidence returns the value (probability-weighted mean of the level
// index) and 1 - MAD/MAD_uniform, the formula published by TypeSafe. probs is
// keyed by the level index as text ("0", "1", ...).
func ScoreConfidence(probs map[string]float64, nLevels int) (value, confidence float64) {
	if nLevels < 2 {
		return 0, 0
	}
	p := make([]float64, nLevels)
	for i := range p {
		p[i] = probs[strconv.Itoa(i)]
	}
	value = weightedMean(p)
	u := make([]float64, nLevels)
	for i := range u {
		u[i] = 1 / float64(nLevels)
	}
	madU := mad(u, weightedMean(u))
	if madU == 0 {
		return value, 0
	}
	return value, math.Max(0, 1-mad(p, value)/madU)
}

func weightedMean(p []float64) float64 {
	var s float64
	for i, pi := range p {
		s += float64(i) * pi
	}
	return s
}

func mad(p []float64, mean float64) float64 {
	var s float64
	for i, pi := range p {
		s += pi * math.Abs(float64(i)-mean)
	}
	return s
}
