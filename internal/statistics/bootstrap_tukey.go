package statistics

import "math/rand"

// BootstrapTukeyResult is the bootstrap of the budget vs paid mean difference
// together with the Tukey p-value on the original data.
type BootstrapTukeyResult struct {
	Diff         float64 `json:"diff"`
	ProbPositive float64 `json:"prob_positive"`
	CILow        float64 `json:"ci_low"`
	CIHigh       float64 `json:"ci_high"`
	TukeyP       float64 `json:"tukey_p"`
	Iterations   int     `json:"iterations"`
}

func BootstrapTukey(groups [][]float64) *BootstrapTukeyResult {
	return bootstrapTukey(newRNG(), groups)
}

func bootstrapTukey(rng *rand.Rand, groups [][]float64) *BootstrapTukeyResult {
	if !enoughForComparison(groups) {
		return nil
	}
	a, b := groups[groupBudget], groups[groupPaid]
	p, ok := keyPairTukeyP(groups)
	if !ok {
		return nil
	}
	boot := bootstrapDiffMeans(rng, a, b)

	return &BootstrapTukeyResult{
		Diff:         Mean(a) - Mean(b),
		ProbPositive: boot.ProbPositive,
		CILow:        boot.CILow,
		CIHigh:       boot.CIHigh,
		TukeyP:       p,
		Iterations:   bootstrapIterations,
	}
}
