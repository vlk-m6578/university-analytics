package statistics

import (
	"math"
	"math/rand"
	"sort"
)

const (
	chanceIterations = 1000
	chanceTarget     = 0.8
	calibrationBins  = 5
)

type ChanceGridPoint struct {
	Score  float64 `json:"score"`
	P      float64 `json:"p"`
	CILow  float64 `json:"ci_low"`
	CIHigh float64 `json:"ci_high"`
}

type CalibrationBin struct {
	Lo            float64 `json:"lo"`
	Hi            float64 `json:"hi"`
	Count         int     `json:"count"`
	MeanPredicted float64 `json:"mean_predicted"`
	ObservedRate  float64 `json:"observed_rate"`
}

// ChanceModel is P(budget | score) = 1/(1+exp(-(b0+b1*score))) fitted on the
// real respondents (budget 8-10 vs paid 1-3) plus 1000 bootstrap refits.
type ChanceModel struct {
	N          int     `json:"n"`
	Intercept  float64 `json:"intercept"`
	Slope      float64 `json:"slope"`
	Iterations int     `json:"iterations"`
	Valid      int     `json:"valid_iterations"`

	Grid []ChanceGridPoint `json:"grid"`

	// Brier is computed on the data the model was fitted on; BrierOOB on
	// out-of-bag bootstrap predictions (honest estimate). Skill is
	// 1 - BrierOOB/BrierBaseline, where the baseline always predicts the
	// overall share of budget respondents.
	Brier         float64 `json:"brier"`
	BrierOOB      float64 `json:"brier_oob"`
	BrierBaseline float64 `json:"brier_baseline"`
	BrierSkill    float64 `json:"brier_skill"`

	// Calibration is built from out-of-bag predictions.
	Calibration []CalibrationBin `json:"calibration"`

	// Score at which P(budget) reaches 80%; only defined for a positive slope.
	Score80Available bool    `json:"score80_available"`
	Score80          float64 `json:"score80"`
	Score80Low       float64 `json:"score80_ci_low"`
	Score80High      float64 `json:"score80_ci_high"`

	boots [][2]float64
}

type ChanceAnswer struct {
	Score  float64 `json:"score"`
	P      float64 `json:"p"`
	CILow  float64 `json:"ci_low"`
	CIHigh float64 `json:"ci_high"`
	// Points to add to reach 80% (0 if already there). Only if GainAvailable.
	GainAvailable bool    `json:"gain_available"`
	Gain80        float64 `json:"gain80"`
	Gain80Low     float64 `json:"gain80_ci_low"`
	Gain80High    float64 `json:"gain80_ci_high"`
}

func logistic(z float64) float64 { return 1 / (1 + math.Exp(-z)) }

func ChanceCalculator(responses []map[string]string) *ChanceModel {
	return chanceCalculator(newRNG(), budgetGroups(responses))
}

func chanceCalculator(rng *rand.Rand, groups [][]float64) *ChanceModel {
	if !enoughForComparison(groups) {
		return nil
	}
	var x, y []float64
	for _, v := range groups[groupBudget] {
		x, y = append(x, v), append(y, 1)
	}
	for _, v := range groups[groupPaid] {
		x, y = append(x, v), append(y, 0)
	}
	n := len(x)

	b0, b1, ok := fitLogistic(x, y)
	if !ok {
		return nil
	}
	m := &ChanceModel{N: n, Intercept: b0, Slope: b1, Iterations: chanceIterations}

	rate := Mean(y)
	var brier float64
	for i := range x {
		d := logistic(b0+b1*x[i]) - y[i]
		brier += d * d
	}
	m.Brier = brier / float64(n)

	bx, by := make([]float64, n), make([]float64, n)
	oobSum, oobCnt := make([]float64, n), make([]int, n)
	inBag := make([]bool, n)
	for it := 0; it < chanceIterations; it++ {
		for i := range inBag {
			inBag[i] = false
		}
		for i := 0; i < n; i++ {
			j := rng.Intn(n)
			bx[i], by[i] = x[j], y[j]
			inBag[j] = true
		}
		c0, c1, ok := fitLogistic(bx, by)
		if !ok {
			continue
		}
		m.boots = append(m.boots, [2]float64{c0, c1})
		for i := range x {
			if !inBag[i] {
				oobSum[i] += logistic(c0 + c1*x[i])
				oobCnt[i]++
			}
		}
	}
	m.Valid = len(m.boots)
	if m.Valid == 0 {
		return nil
	}

	// out-of-bag Brier, baseline and calibration
	type calAcc struct {
		pred, obs float64
		n         int
	}
	cal := make([]calAcc, calibrationBins)
	var oobBrier, baseBrier float64
	used := 0
	for i := range x {
		if oobCnt[i] == 0 {
			continue
		}
		p := oobSum[i] / float64(oobCnt[i])
		oobBrier += (p - y[i]) * (p - y[i])
		baseBrier += (rate - y[i]) * (rate - y[i])
		used++
		b := int(math.Min(float64(calibrationBins-1), math.Floor(p*calibrationBins)))
		cal[b].pred += p
		cal[b].obs += y[i]
		cal[b].n++
	}
	if used > 0 {
		m.BrierOOB = oobBrier / float64(used)
		m.BrierBaseline = baseBrier / float64(used)
		if m.BrierBaseline > 0 {
			m.BrierSkill = 1 - m.BrierOOB/m.BrierBaseline
		}
	}
	for i, c := range cal {
		if c.n == 0 {
			continue
		}
		m.Calibration = append(m.Calibration, CalibrationBin{
			Lo: float64(i) / calibrationBins, Hi: float64(i+1) / calibrationBins,
			Count: c.n, MeanPredicted: c.pred / float64(c.n), ObservedRate: c.obs / float64(c.n),
		})
	}

	// probability curve with bootstrap band
	lo, hi := minMax(x)
	step := 10.0
	for s := math.Floor(lo/step) * step; s <= math.Ceil(hi/step)*step; s += step {
		a := m.At(s)
		m.Grid = append(m.Grid, ChanceGridPoint{Score: s, P: a.P, CILow: a.CILow, CIHigh: a.CIHigh})
	}

	// score for the target probability
	if b1 > 0 {
		m.Score80Available = true
		m.Score80 = scoreForP(b0, b1, chanceTarget)
		var s80 []float64
		for _, b := range m.boots {
			if b[1] > 0 {
				s80 = append(s80, scoreForP(b[0], b[1], chanceTarget))
			}
		}
		if len(s80) > 0 {
			m.Score80Low, m.Score80High = percentiles95(s80)
		}
	}
	return m
}

func scoreForP(b0, b1, p float64) float64 { return (math.Log(p/(1-p)) - b0) / b1 }

// At returns the probability of budget at a given score with its 95%
// bootstrap interval and the gain needed to reach an 80% chance.
func (m *ChanceModel) At(score float64) ChanceAnswer {
	a := ChanceAnswer{Score: score, P: logistic(m.Intercept + m.Slope*score)}
	ps := make([]float64, len(m.boots))
	var gains []float64
	for i, b := range m.boots {
		ps[i] = logistic(b[0] + b[1]*score)
		if b[1] > 0 {
			gains = append(gains, math.Max(0, scoreForP(b[0], b[1], chanceTarget)-score))
		}
	}
	a.CILow, a.CIHigh = percentiles95(ps)
	if m.Slope > 0 {
		a.GainAvailable = true
		a.Gain80 = math.Max(0, scoreForP(m.Intercept, m.Slope, chanceTarget)-score)
		if len(gains) > 0 {
			sort.Float64s(gains)
			a.Gain80Low, a.Gain80High = percentile(gains, 2.5), percentile(gains, 97.5)
		}
	}
	return a
}
