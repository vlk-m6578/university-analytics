package statistics

import (
	"sort"

	"github.com/km/university-analytics/internal/models"
)

type KruskalWallisResult struct {
	Availability
	GroupName   string              `json:"group_name"`
	HValue      float64             `json:"h_value"`
	PValue      float64             `json:"p_value"`
	Significant bool                `json:"significant"`
	Groups      []models.AnovaGroup `json:"groups"`
}

// KruskalWallisByDirection проверяет связь между баллами и IT-направлением
func KruskalWallisByDirection(responses []map[string]string) *KruskalWallisResult {
	names, groups := directionGroups(responses)
	r := &KruskalWallisResult{GroupName: "Связь суммы баллов ЦТ/ЦЭ и выбранного IT-направления", PValue: 1, Groups: describeGroups(names, groups)}
	if len(groups) < 2 {
		r.Reason = notEnoughGroups
		return r
	}
	if StdDev(flatten(groups)) == 0 {
		r.Reason = noVariation
		return r
	}
	r.Available = true
	r.HValue, r.PValue = KruskalWallis(groups...)
	r.Significant = r.PValue < alpha
	return r
}

// KruskalWallis выполняет тест Краскела-Уоллиса
func KruskalWallis(groups ...[]float64) (hValue, pValue float64) {
	var nonEmpty [][]float64
	for _, g := range groups {
		if len(g) > 0 {
			nonEmpty = append(nonEmpty, g)
		}
	}
	groups = nonEmpty
	if len(groups) < 2 {
		return 0, 1
	}

	type rankedValue struct {
		value float64
		group int
		rank  float64
	}

	var all []rankedValue
	for i, g := range groups {
		for _, v := range g {
			all = append(all, rankedValue{
				value: v,
				group: i,
			})
		}
	}

	sort.Slice(all, func(i, j int) bool {
		return all[i].value < all[j].value
	})

	n := len(all)
	for i := 0; i < n; {
		j := i
		for j < n && all[j].value == all[i].value {
			j++
		}
		rank := float64(i+j+1) / 2
		for k := i; k < j; k++ {
			all[k].rank = rank
		}
		i = j
	}

	rankSums := make([]float64, len(groups))
	counts := make([]int, len(groups))
	for _, v := range all {
		rankSums[v.group] += v.rank
		counts[v.group]++
	}

	totalN := float64(n)
	h := 0.0
	for i := 0; i < len(groups); i++ {
		if counts[i] > 0 {
			h += float64(rankSums[i]*rankSums[i]) / float64(counts[i])
		}
	}
	h = (12 / (totalN * (totalN + 1))) * h
	h = h - 3*(totalN+1)

	t := 0.0
	for i := 0; i < n; {
		j := i
		for j < n && all[j].value == all[i].value {
			j++
		}
		m := float64(j - i)
		t += m*m*m - m
		i = j
	}
	correction := 1 - t/(totalN*totalN*totalN-totalN)
	if correction <= 0 {
		return 0, 1
	}
	h = h / correction
	if h <= 0 {
		return 0, 1
	}
	// The reference distribution has k-1 degrees of freedom after tie correction.
	return h, gammaQ(float64(len(groups)-1)/2, h/2)
}
