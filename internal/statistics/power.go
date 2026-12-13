package statistics

import (
	"math"
	"math/rand"
)

const powerIterations = 1000

var powerSampleSizes = []int{50, 100, 168, 250, 400}

type PowerPoint struct {
	SampleSize int     `json:"sample_size"`
	Runs       int     `json:"runs"`
	Power      float64 `json:"power"`
}

type PowerResult struct {
	Groups []SimulationGroup `json:"groups"`
	Points []PowerPoint      `json:"points"`
}

type normalParams struct {
	mean, sd float64
	share    float64
}

func Power(groups [][]float64) *PowerResult {
	return power(newRNG(), groups)
}

func power(rng *rand.Rand, groups [][]float64) *PowerResult {
	if !enoughForComparison(groups) {
		return nil
	}

	total := len(flatten(groups))
	params := make([]normalParams, len(groups))
	res := &PowerResult{}
	for i, g := range groups {
		if len(g) == 0 {
			continue
		}
		params[i] = normalParams{Mean(g), StdDev(g), float64(len(g)) / float64(total)}
		res.Groups = append(res.Groups, SimulationGroup{Name: budgetGroupNames[i], Count: len(g), Mean: params[i].mean})
	}

	for _, n := range powerSampleSizes {
		sizes := splitSizes(n, params)
		sample := make([][]float64, len(groups))
		for i := range sample {
			sample[i] = make([]float64, sizes[i])
		}

		found, runs := 0, 0
		for it := 0; it < powerIterations; it++ {
			for i, g := range sample {
				for j := range g {
					g[j] = params[i].mean + params[i].sd*rng.NormFloat64()
				}
			}
			p, ok := keyPairTukeyP(sample)
			if !ok {
				continue
			}
			runs++
			if p < alpha {
				found++
			}
		}
		pt := PowerPoint{SampleSize: n, Runs: runs}
		if runs > 0 {
			pt.Power = float64(found) / float64(runs)
		}
		res.Points = append(res.Points, pt)
	}
	return res
}

// splitSizes divides n among groups proportionally to their real shares,
// keeping at least 2 per non-empty group so every group can be tested.
func splitSizes(n int, params []normalParams) []int {
	sizes := make([]int, len(params))
	assigned := 0
	largest := 0
	for i, p := range params {
		if p.share == 0 {
			continue
		}
		sizes[i] = int(math.Max(2, math.Round(p.share*float64(n))))
		assigned += sizes[i]
		if p.share > params[largest].share {
			largest = i
		}
	}
	sizes[largest] += n - assigned
	return sizes
}
