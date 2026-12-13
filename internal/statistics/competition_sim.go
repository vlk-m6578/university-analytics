package statistics

import (
	"math"
	"math/rand"
	"sort"
)

const (
	competitionIterations = 1000
	maxScore              = 300.0
)

type CompetitionParams struct {
	Seats      int `json:"seats"`
	Applicants int `json:"applicants"`
}

type ChiSquareFit struct {
	Bins     int     `json:"bins"`
	Observed []int   `json:"observed"`
	Expected float64 `json:"expected"`
	Stat     float64 `json:"stat"`
	DF       int     `json:"df"`
	// PValue is from the chi-square distribution, PValueMC from 1000 parametric
	// bootstrap samples that refit the normal each time.
	PValue   float64 `json:"p_value"`
	PValueMC float64 `json:"p_value_mc"`
	Fits     bool    `json:"fits"`
}

type CompetitionResult struct {
	Seats      int     `json:"seats"`
	Applicants int     `json:"applicants"`
	Mean       float64 `json:"mean"`
	SD         float64 `json:"sd"`
	Runs       int     `json:"runs"`

	PassMean     float64 `json:"pass_mean"`
	PassMedian   float64 `json:"pass_median"`
	PassLow      float64 `json:"pass_low_p10"`
	PassHigh     float64 `json:"pass_high_p90"`
	PassAnalytic float64 `json:"pass_analytic"`

	// Same seats/applicants ratio applied to the real respondents.
	RealN          int     `json:"real_n"`
	RealPassScore  float64 `json:"real_pass_score"`
	RealInInterval bool    `json:"real_in_interval"`

	Fit ChiSquareFit `json:"fit"`

	passScores []float64
}

// CompetitionSim simulates a competition for a number of seats: applicants'
// scores are drawn from a normal distribution fitted to the real scores, the
// pass score is the score of the last admitted applicant.
func CompetitionSim(responses []map[string]string, p CompetitionParams) *CompetitionResult {
	return competitionSim(newRNG(), allScores(responses), p)
}

func allScores(responses []map[string]string) []float64 {
	var out []float64
	for _, r := range responses {
		if s, ok := ParseExamScore(r[scoreKey]); ok {
			out = append(out, float64(s))
		}
	}
	return out
}

func clampScore(v float64) float64 { return math.Max(0, math.Min(maxScore, math.Round(v))) }

func competitionSim(rng *rand.Rand, scores []float64, p CompetitionParams) *CompetitionResult {
	n := len(scores)
	if n < 10 || p.Seats < 1 || p.Applicants <= p.Seats {
		return nil
	}
	mu, sd := Mean(scores), StdDev(scores)
	if sd == 0 {
		return nil
	}

	res := &CompetitionResult{Seats: p.Seats, Applicants: p.Applicants, Mean: mu, SD: sd, Runs: competitionIterations, RealN: n}

	pool := make([]float64, p.Applicants)
	for it := 0; it < competitionIterations; it++ {
		for i := range pool {
			pool[i] = clampScore(mu + sd*rng.NormFloat64())
		}
		sort.Float64s(pool)
		res.passScores = append(res.passScores, pool[p.Applicants-p.Seats])
	}
	sort.Float64s(res.passScores)
	res.PassMean = Mean(res.passScores)
	res.PassMedian = percentile(res.passScores, 50)
	res.PassLow, res.PassHigh = percentile(res.passScores, 10), percentile(res.passScores, 90)
	res.PassAnalytic = clampScore(mu + sd*normalQuantile(1-float64(p.Seats)/float64(p.Applicants)))

	sorted := append([]float64(nil), scores...)
	sort.Float64s(sorted)
	k := int(math.Max(1, math.Round(float64(p.Seats)/float64(p.Applicants)*float64(n))))
	res.RealPassScore = sorted[n-k]
	res.RealInInterval = res.RealPassScore >= res.PassLow && res.RealPassScore <= res.PassHigh

	res.Fit = normalFit(rng, scores)
	return res
}

// ChanceToPass is the share of simulated competitions in which the score
// would have been enough (ties at the pass score count as admitted).
func (r *CompetitionResult) ChanceToPass(score float64) float64 {
	idx := sort.Search(len(r.passScores), func(i int) bool { return r.passScores[i] > score })
	return float64(idx) / float64(len(r.passScores))
}

func normalQuantile(p float64) float64 {
	lo, hi := -10.0, 10.0
	for i := 0; i < 80; i++ {
		mid := (lo + hi) / 2
		if normalCDF(mid) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// chiSquareStat bins values into equal-probability bins of a normal fitted to
// the same values.
func chiSquareStat(values []float64, bins int) (stat float64, observed []int) {
	mu, sd := Mean(values), StdDev(values)
	edges := make([]float64, bins-1)
	for i := range edges {
		edges[i] = mu + sd*normalQuantile(float64(i+1)/float64(bins))
	}
	observed = make([]int, bins)
	for _, v := range values {
		observed[sort.SearchFloat64s(edges, v)]++
	}
	exp := float64(len(values)) / float64(bins)
	for _, o := range observed {
		stat += (float64(o) - exp) * (float64(o) - exp) / exp
	}
	return stat, observed
}

func normalFit(rng *rand.Rand, scores []float64) ChiSquareFit {
	n := len(scores)
	bins := int(math.Max(4, math.Min(8, float64(n/5))))
	stat, observed := chiSquareStat(scores, bins)
	df := bins - 1 - 2

	fit := ChiSquareFit{Bins: bins, Observed: observed, Expected: float64(n) / float64(bins), Stat: stat, DF: df}
	fit.PValue = gammaQ(float64(df)/2, stat/2)

	mu, sd := Mean(scores), StdDev(scores)
	sample := make([]float64, n)
	exceed := 0
	for it := 0; it < competitionIterations; it++ {
		for i := range sample {
			sample[i] = clampScore(mu + sd*rng.NormFloat64())
		}
		if s, _ := chiSquareStat(sample, bins); s >= stat {
			exceed++
		}
	}
	fit.PValueMC = float64(exceed+1) / (competitionIterations + 1)
	fit.Fits = fit.PValue >= alpha
	return fit
}

// gammaP is the regularised lower incomplete gamma function P(a, x).
func gammaP(a, x float64) float64 {
	return 1 - gammaQ(a, x)
}

// Evaluate the upper tail directly for large test statistics.
func gammaQ(a, x float64) float64 {
	if x <= 0 {
		return 1
	}
	lg, _ := math.Lgamma(a)
	if x < a+1 {
		sum, term := 1/a, 1/a
		for n := 1; n < 500; n++ {
			term *= x / (a + float64(n))
			sum += term
			if math.Abs(term) < math.Abs(sum)*1e-14 {
				break
			}
		}
		return 1 - sum*math.Exp(-x+a*math.Log(x)-lg)
	}
	const tiny = 1e-300
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i < 500; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-14 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lg) * h
}
