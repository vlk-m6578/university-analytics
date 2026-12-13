package statistics

import (
	"math"
	"math/rand"
)

const thresholdIterations = 1000

type ThresholdResult struct {
	Threshold  float64 `json:"threshold"`
	Intercept  float64 `json:"intercept"`
	Slope      float64 `json:"slope"`
	CILow      float64 `json:"ci_low"`
	CIHigh     float64 `json:"ci_high"`
	Iterations int     `json:"iterations"`
	Valid      int     `json:"valid_iterations"`
	N          int     `json:"n"`
}

// Threshold fits P(budget | score) by logistic regression on the budget (8-10)
// vs paid (1-3) respondents and returns the score at which P = 50%, with a
// bootstrap 95% interval.
func Threshold(groups [][]float64) *ThresholdResult {
	return threshold(newRNG(), groups)
}

func threshold(rng *rand.Rand, groups [][]float64) *ThresholdResult {
	if !enoughForComparison(groups) {
		return nil
	}

	var x []float64
	var y []float64
	for _, v := range groups[groupBudget] {
		x, y = append(x, v), append(y, 1)
	}
	for _, v := range groups[groupPaid] {
		x, y = append(x, v), append(y, 0)
	}

	b0, b1, ok := fitLogistic(x, y)
	if !ok {
		return nil
	}

	res := &ThresholdResult{
		Threshold:  -b0 / b1,
		Intercept:  b0,
		Slope:      b1,
		Iterations: thresholdIterations,
		N:          len(x),
	}

	bx := make([]float64, len(x))
	by := make([]float64, len(x))
	var thresholds []float64
	for it := 0; it < thresholdIterations; it++ {
		for i := range bx {
			j := rng.Intn(len(x))
			bx[i], by[i] = x[j], y[j]
		}
		c0, c1, ok := fitLogistic(bx, by)
		if !ok {
			continue
		}
		thresholds = append(thresholds, -c0/c1)
	}
	res.Valid = len(thresholds)
	if len(thresholds) > 0 {
		res.CILow, res.CIHigh = percentiles95(thresholds)
	}
	return res
}

// fitLogistic fits logit(p) = b0 + b1*x by Newton-Raphson on standardised x.
// ok is false when the fit is degenerate: one class only, no spread in x,
// non-convergence, or a slope too close to zero to give a threshold.
func fitLogistic(x, y []float64) (b0, b1 float64, ok bool) {
	n := float64(len(x))
	pos := 0.0
	for _, v := range y {
		pos += v
	}
	if pos == 0 || pos == n {
		return 0, 0, false
	}
	m, sd := Mean(x), StdDev(x)
	if sd == 0 {
		return 0, 0, false
	}

	const ridge = 1e-6
	var a, b float64
	converged := false
	for iter := 0; iter < 100; iter++ {
		var g0, g1, h00, h01, h11 float64
		for i := range x {
			z := (x[i] - m) / sd
			p := 1 / (1 + math.Exp(-(a + b*z)))
			w := p * (1 - p)
			g0 += y[i] - p
			g1 += (y[i] - p) * z
			h00 += w
			h01 += w * z
			h11 += w * z * z
		}
		g0 -= ridge * a
		g1 -= ridge * b
		h00 += ridge
		h11 += ridge
		det := h00*h11 - h01*h01
		if det == 0 || math.IsNaN(det) {
			return 0, 0, false
		}
		d0 := (h11*g0 - h01*g1) / det
		d1 := (h00*g1 - h01*g0) / det
		a += d0
		b += d1
		if math.Abs(d0) < 1e-9 && math.Abs(d1) < 1e-9 {
			converged = true
			break
		}
	}
	if !converged || math.Abs(b) < 1e-6 || math.IsNaN(a) || math.IsNaN(b) {
		return 0, 0, false
	}

	// back to the original scale: a + b*(x-m)/sd
	b1 = b / sd
	b0 = a - b*m/sd
	return b0, b1, true
}
