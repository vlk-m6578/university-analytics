package statistics

import (
	"math"
	"sort"
)

const (
	directionKey   = "Какое IT-направление вас интересует?"
	priorStrength  = 4.0 // pseudo-observations carried by the prior
	lowSampleLimit = 10
	pairBins       = 2000
	looFloor       = 0.01
)

type BayesGroup struct {
	Name          string  `json:"name"`
	N             int     `json:"n"`
	Budget        int     `json:"budget"`
	NaiveRate     float64 `json:"naive_rate"`
	PosteriorMean float64 `json:"posterior_mean"`
	CILow         float64 `json:"ci_low"`
	CIHigh        float64 `json:"ci_high"`
	Alpha         float64 `json:"alpha"`
	Beta          float64 `json:"beta"`
	LowSample     bool    `json:"low_sample"`
}

type BayesPair struct {
	A            string  `json:"a"`
	B            string  `json:"b"`
	ProbAGreater float64 `json:"prob_a_greater"`
}

type LOOMethod struct {
	Method  string  `json:"method"`
	Brier   float64 `json:"brier"`
	LogLoss float64 `json:"log_loss"`
}

type BayesResult struct {
	GroupKey    string       `json:"group_key"`
	N           int          `json:"n"`
	PooledRate  float64      `json:"pooled_rate"`
	PriorAlpha  float64      `json:"prior_alpha"`
	PriorBeta   float64      `json:"prior_beta"`
	Groups      []BayesGroup `json:"groups"`
	Pairs       []BayesPair  `json:"pairs"`
	LeaveOneOut []LOOMethod  `json:"leave_one_out"`
	BestLOO     string       `json:"best_loo"`
}

type budgetObs struct {
	group string
	y     float64
}

// BayesianBudget estimates P(budget) per group (groupKey is a form question,
// e.g. the IT direction; empty means directionKey) with a Beta-Binomial model.
// Budget = importance 8-10, paid = 1-3; the middle group is left out.
// The prior is Beta centred on the pooled rate with priorStrength pseudo-counts.
func BayesianBudget(responses []map[string]string, groupKey string) *BayesResult {
	if groupKey == "" {
		groupKey = directionKey
	}
	var obs []budgetObs
	for _, r := range responses {
		name := r[groupKey]
		imp := ParseScore(r[budgetImportanceKey])
		if name == "" || imp == 0 {
			continue
		}
		switch {
		case imp >= 8:
			obs = append(obs, budgetObs{name, 1})
		case imp <= 3:
			obs = append(obs, budgetObs{name, 0})
		}
	}
	return bayesianBudget(obs, groupKey)
}

func bayesianBudget(obs []budgetObs, groupKey string) *BayesResult {
	counts := map[string][2]int{} // n, successes
	total, succ := 0, 0
	for _, o := range obs {
		c := counts[o.group]
		c[0]++
		c[1] += int(o.y)
		counts[o.group] = c
		total++
		succ += int(o.y)
	}
	if len(counts) < 2 || total < 2 {
		return nil
	}

	pooledRate := float64(succ) / float64(total)
	a0, b0 := priorStrength*pooledRate, priorStrength*(1-pooledRate)
	res := &BayesResult{GroupKey: groupKey, N: total, PooledRate: pooledRate, PriorAlpha: a0, PriorBeta: b0}

	for name, c := range counts {
		a, b := a0+float64(c[1]), b0+float64(c[0]-c[1])
		res.Groups = append(res.Groups, BayesGroup{
			Name: name, N: c[0], Budget: c[1],
			NaiveRate:     float64(c[1]) / float64(c[0]),
			PosteriorMean: a / (a + b),
			CILow:         betaQuantile(0.025, a, b),
			CIHigh:        betaQuantile(0.975, a, b),
			Alpha:         a, Beta: b,
			LowSample: c[0] < lowSampleLimit,
		})
	}
	sort.Slice(res.Groups, func(i, j int) bool {
		if res.Groups[i].PosteriorMean != res.Groups[j].PosteriorMean {
			return res.Groups[i].PosteriorMean > res.Groups[j].PosteriorMean
		}
		return res.Groups[i].Name < res.Groups[j].Name
	})

	for i := range res.Groups {
		for j := i + 1; j < len(res.Groups); j++ {
			gi, gj := res.Groups[i], res.Groups[j]
			res.Pairs = append(res.Pairs, BayesPair{gi.Name, gj.Name, probBetaGreater(gi.Alpha, gi.Beta, gj.Alpha, gj.Beta)})
		}
	}

	res.LeaveOneOut, res.BestLOO = leaveOneOut(obs, counts, total, succ)
	return res
}

// betaQuantile inverts the Beta CDF by bisection.
func betaQuantile(p, a, b float64) float64 {
	lo, hi := 0.0, 1.0
	for i := 0; i < 60; i++ {
		mid := (lo + hi) / 2
		if regIncBeta(mid, a, b) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// probBetaGreater is P(X > Y) = integral of f_X(x) F_Y(x) dx for independent
// X~Beta(a1,b1), Y~Beta(a2,b2), integrated over CDF increments of X.
func probBetaGreater(a1, b1, a2, b2 float64) float64 {
	p := 0.0
	prev := 0.0
	for i := 1; i <= pairBins; i++ {
		x := float64(i) / pairBins
		cur := regIncBeta(x, a1, b1)
		p += (cur - prev) * regIncBeta(x-0.5/pairBins, a2, b2)
		prev = cur
	}
	return math.Min(1, math.Max(0, p))
}

func leaveOneOut(obs []budgetObs, counts map[string][2]int, total, succ int) ([]LOOMethod, string) {
	type acc struct{ brier, ll float64 }
	var bayes, naive, pooled acc
	add := func(a *acc, p, y float64) {
		p = math.Min(1-1e-6, math.Max(1e-6, p))
		a.brier += (p - y) * (p - y)
		a.ll -= y*math.Log(p) + (1-y)*math.Log(1-p)
	}

	for _, o := range obs {
		c := counts[o.group]
		n, s := c[0]-1, c[1]-int(o.y)
		rate := float64(succ-int(o.y)) / float64(total-1)

		add(&bayes, (priorStrength*rate+float64(s))/(priorStrength+float64(n)), o.y)

		np := rate
		if n > 0 {
			np = math.Min(1-looFloor, math.Max(looFloor, float64(s)/float64(n)))
		}
		add(&naive, np, o.y)
		add(&pooled, rate, o.y)
	}

	cnt := float64(len(obs))
	out := []LOOMethod{
		{"beta-binomial", bayes.brier / cnt, bayes.ll / cnt},
		{"naive group rate", naive.brier / cnt, naive.ll / cnt},
		{"pooled rate", pooled.brier / cnt, pooled.ll / cnt},
	}
	best := out[0]
	for _, m := range out[1:] {
		if m.Brier < best.Brier {
			best = m
		}
	}
	return out, best.Method
}
