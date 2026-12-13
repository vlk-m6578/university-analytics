package statistics

import (
	"math"
)

type TukeyPair struct {
	Group1      string  `json:"group1"`
	Group2      string  `json:"group2"`
	MeanDiff    float64 `json:"mean_diff"`
	Significant bool    `json:"significant"`
	PValue      float64 `json:"p_value"`
}

type TukeyResult struct {
	Availability
	Groups     []string           `json:"groups"`
	GroupMeans map[string]float64 `json:"group_means"`
	Pairs      []TukeyPair        `json:"pairs"`
}

// попарные сравнения между направлениями
func TukeyHSDByDirection(responses []map[string]string) *TukeyResult {
	names, data := directionGroups(responses)
	r := &TukeyResult{Groups: names, GroupMeans: map[string]float64{}, Pairs: []TukeyPair{}}
	for i, g := range data {
		r.GroupMeans[names[i]] = Mean(g)
	}
	if len(data) < 2 {
		r.Reason = notEnoughGroups
		return r
	}
	stats := pooled(data)
	if stats.df <= 0 || stats.msw == 0 {
		r.Reason = noVariation
		return r
	}
	r.Available = true
	// Tukey-Kramer uses the within-group variance and df from *all* groups.
	for i := range data {
		for j := i + 1; j < len(data); j++ {
			p := stats.tukeyKramerP(i, j)
			r.Pairs = append(r.Pairs, TukeyPair{
				Group1: names[i], Group2: names[j],
				MeanDiff: math.Abs(stats.means[i] - stats.means[j]), PValue: p, Significant: p < alpha,
			})
		}
	}
	return r
}

func variance(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	m := Mean(values)
	sum := 0.0
	for _, v := range values {
		sum += (v - m) * (v - m)
	}
	return sum / float64(len(values)-1)
}
