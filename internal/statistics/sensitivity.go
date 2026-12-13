package statistics

import "math/rand"

const sensitivityIterations = 1000

var noiseLevels = []float64{0.01, 0.02, 0.05, 0.10}

type SensitivityLevel struct {
	NoiseShare       float64 `json:"noise_share"`
	NoiseSD          float64 `json:"noise_sd"`
	Runs             int     `json:"runs"`
	SignificantShare float64 `json:"significant_share"`
}

type SensitivityResult struct {
	BaseP           float64            `json:"base_p"`
	BaseSignificant bool               `json:"base_significant"`
	OverallSD       float64            `json:"overall_sd"`
	Levels          []SensitivityLevel `json:"levels"`
}

func Sensitivity(groups [][]float64) *SensitivityResult {
	return sensitivity(newRNG(), groups)
}

func sensitivity(rng *rand.Rand, groups [][]float64) *SensitivityResult {
	if !enoughForComparison(groups) {
		return nil
	}

	baseP, _ := keyPairTukeyP(groups)
	sd := StdDev(flatten(groups))
	res := &SensitivityResult{BaseP: baseP, BaseSignificant: baseP < alpha, OverallSD: sd}

	noisy := make([][]float64, len(groups))
	for i, g := range groups {
		noisy[i] = make([]float64, len(g))
	}

	for _, share := range noiseLevels {
		noiseSD := share * sd
		kept := 0
		for it := 0; it < sensitivityIterations; it++ {
			for i, g := range groups {
				for j, v := range g {
					noisy[i][j] = v + noiseSD*rng.NormFloat64()
				}
			}
			if p, _ := keyPairTukeyP(noisy); p < alpha {
				kept++
			}
		}
		res.Levels = append(res.Levels, SensitivityLevel{
			NoiseShare:       share,
			NoiseSD:          noiseSD,
			Runs:             sensitivityIterations,
			SignificantShare: float64(kept) / float64(sensitivityIterations),
		})
	}
	return res
}
