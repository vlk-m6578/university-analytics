package statistics

import "math/rand"

const subsamplingIterations = 1000

var subsampleSizes = []int{50, 80, 120}

type SubsamplingSize struct {
	Size             int     `json:"size"`
	Runs             int     `json:"runs"`
	Skipped          int     `json:"skipped"`
	PMin             float64 `json:"p_min"`
	PMax             float64 `json:"p_max"`
	PMean            float64 `json:"p_mean"`
	PStdDev          float64 `json:"p_std_dev"`
	SignificantShare float64 `json:"significant_share"`
}

type SubsamplingResult struct {
	Total int               `json:"total"`
	Sizes []SubsamplingSize `json:"sizes"`
	// Sizes larger than the dataset are listed here and not computed.
	TooLarge []int `json:"too_large,omitempty"`
}

type respondent struct {
	group int
	score float64
}

func Subsampling(groups [][]float64) *SubsamplingResult {
	return subsampling(newRNG(), groups)
}

func subsampling(rng *rand.Rand, groups [][]float64) *SubsamplingResult {
	if !enoughForComparison(groups) {
		return nil
	}

	var people []respondent
	for gi, g := range groups {
		for _, s := range g {
			people = append(people, respondent{gi, s})
		}
	}

	res := &SubsamplingResult{Total: len(people)}
	for _, size := range subsampleSizes {
		if size > len(people) {
			res.TooLarge = append(res.TooLarge, size)
			continue
		}

		var ps []float64
		skipped := 0
		sub := make([][]float64, len(groups))
		for it := 0; it < subsamplingIterations; it++ {
			for i := range sub {
				sub[i] = sub[i][:0]
			}
			for _, idx := range rng.Perm(len(people))[:size] {
				r := people[idx]
				sub[r.group] = append(sub[r.group], r.score)
			}
			p, ok := keyPairTukeyP(sub)
			if !ok {
				skipped++
				continue
			}
			ps = append(ps, p)
		}

		row := SubsamplingSize{Size: size, Runs: len(ps), Skipped: skipped}
		if len(ps) > 0 {
			row.PMin, row.PMax = minMax(ps)
			row.PMean = Mean(ps)
			row.PStdDev = StdDev(ps)
			sig := 0
			for _, p := range ps {
				if p < alpha {
					sig++
				}
			}
			row.SignificantShare = float64(sig) / float64(len(ps))
		}
		res.Sizes = append(res.Sizes, row)
	}
	return res
}
