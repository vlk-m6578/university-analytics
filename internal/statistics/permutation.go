package statistics

import "math/rand"

const permutationIterations = 1000

func PermutationANOVA(groups [][]float64) (realF, pValue float64) {
	result := permutationSummary(newRNG(), groups)
	return result.FValue, result.PValue
}

func permutationSummary(rng *rand.Rand, groups [][]float64) PermutationSummary {
	realF, _, status := anovaTest(groups)
	res := PermutationSummary{Availability: status, FValue: realF, PValue: 1}
	if !res.Available {
		return res
	}

	pool := []float64{}
	for _, g := range groups {
		pool = append(pool, g...)
	}

	shuffled := make([][]float64, len(groups))
	count := 0

	for i := 0; i < permutationIterations; i++ {
		rng.Shuffle(len(pool), func(x, y int) {
			pool[x], pool[y] = pool[y], pool[x]
		})

		start := 0
		for j, g := range groups {
			shuffled[j] = pool[start : start+len(g)]
			start += len(g)
		}

		// Zero residual variation after reshuffling distinct observations
		// corresponds to perfect separation, more extreme than any finite F.
		f, _, status := anovaTest(shuffled)
		if !status.Available || f >= realF-1e-12 {
			count++
		}
	}

	// Count the observed arrangement, too. Random permutation p-values are never 0.
	res.PValue = float64(count+1) / float64(permutationIterations+1)
	res.Significant = res.PValue < alpha
	return res
}
