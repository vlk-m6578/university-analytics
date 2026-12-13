package statistics

import (
	"math"
	"sort"
)

type SpearmanResult struct {
	Availability
	VariableX   string  `json:"variable_x"`
	VariableY   string  `json:"variable_y"`
	Rho         float64 `json:"rho"`
	PValue      float64 `json:"p_value"`
	Significant bool    `json:"significant"`
	Strength    string  `json:"strength"`
	Direction   string  `json:"direction"`
	Count       int     `json:"count"`
}

func SpearmanBudgetImportance(responses []map[string]string) *SpearmanResult {
	var x, y []float64

	for _, resp := range responses {
		score, ok := ParseExamScore(resp[scoreKey])
		importance := ParseScore(resp[budgetImportanceKey])
		if ok && importance > 0 {
			x = append(x, float64(score))
			y = append(y, float64(importance))
		}
	}
	result := &SpearmanResult{
		VariableX: "Сумма баллов (ЦТ/ЦЭ)", VariableY: "Важность бюджетного места",
		Count: len(x), PValue: 1, Strength: "недостаточно данных", Direction: "нет",
	}
	if len(x) < 3 {
		result.Reason = "Для корреляции нужны хотя бы три пары наблюдений."
		return result
	}
	if StdDev(x) == 0 || StdDev(y) == 0 {
		result.Reason = noVariation
		return result
	}
	rho := spearmanCorrelation(x, y)
	pValue := spearmanPValue(rho, len(x))

	absRho := math.Abs(rho)
	var strength string
	switch {
	case absRho >= 0.7:
		strength = "strong"
	case absRho >= 0.3:
		strength = "moderate"
	default:
		strength = "weak"
	}

	direction := "neutral"
	if rho > 0.1 {
		direction = "positive"
	} else if rho < -0.1 {
		direction = "negative"
	}

	result.Available = true
	result.Rho, result.PValue, result.Significant = rho, pValue, pValue < alpha
	result.Strength, result.Direction = strength, direction
	return result
}

// With tied observations Spearman's rho is Pearson's correlation of midranks.
// The shortcut based on squared rank differences assumes all ranks are unique.
func spearmanCorrelation(x, y []float64) float64 {
	n := len(x)
	if n != len(y) || n < 2 {
		return 0
	}

	rankX := ranks(x)
	rankY := ranks(y)

	center := float64(n+1) / 2
	var xy, xx, yy float64
	for i := range rankX {
		a, b := rankX[i]-center, rankY[i]-center
		xy += a * b
		xx += a * a
		yy += b * b
	}
	if xx == 0 || yy == 0 {
		return 0
	}
	return math.Max(-1, math.Min(1, xy/math.Sqrt(xx*yy)))
}

func ranks(values []float64) []float64 {
	n := len(values)
	ranks := make([]float64, n)

	type pair struct {
		value float64
		index int
	}
	pairs := make([]pair, n)
	for i, v := range values {
		pairs[i] = pair{value: v, index: i}
	}

	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].value < pairs[j].value
	})

	i := 0
	for i < n {
		j := i
		for j < n && pairs[j].value == pairs[i].value {
			j++
		}
		avgRank := float64(i+j+1) / 2
		for k := i; k < j; k++ {
			ranks[pairs[k].index] = avgRank
		}
		i = j
	}
	return ranks
}

func spearmanPValue(rho float64, n int) float64 {
	if n < 3 {
		return 1
	}
	// Two-sided Student t approximation, using the F(1,n-2) upper tail.
	if math.Abs(rho) >= 1 {
		return 0
	}
	df := float64(n - 2)
	return fUpperP(rho*rho*df/(1-rho*rho), 1, df)
}
