package statistics

import (
	"math"
)

type ConfidenceInterval struct {
	FactorName string  `json:"factor_name"`
	Mean       float64 `json:"mean"`
	Lower      float64 `json:"lower"`
	Upper      float64 `json:"upper"`
	Level      float64 `json:"level"`
	Count      int     `json:"count"`
}

type ConfidenceResult struct {
	Intervals []ConfidenceInterval `json:"intervals"`
}

func ConfidenceIntervalsForFactors(responses []map[string]string) *ConfidenceResult {
	factors := []string{budgetImportanceKey, distanceKey, dormitoryKey}
	var intervals []ConfidenceInterval

	for _, factor := range factors {
		var values []float64

		for _, resp := range responses {
			score := float64(ParseScore(resp[factor]))
			if score > 0 {
				values = append(values, score)
			}
		}

		stdDev := StdDev(values)
		if len(values) < 2 || stdDev == 0 {
			continue
		}

		mean := Mean(values)
		n := float64(len(values))

		// For an estimated population variance use a Student t interval.
		// Its two-sided 5% critical value satisfies t² ~ F(1, n-1).
		lo, hi := 0.0, 13.0
		for i := 0; i < 48; i++ {
			mid := (lo + hi) / 2
			if fUpperP(mid*mid, 1, n-1) > alpha {
				lo = mid
			} else {
				hi = mid
			}
		}
		margin := hi * stdDev / math.Sqrt(n)

		intervals = append(intervals, ConfidenceInterval{
			FactorName: factorNames[factor],
			Mean:       mean,
			Lower:      mean - margin,
			Upper:      mean + margin,
			Level:      0.95,
			Count:      len(values),
		})
	}

	return &ConfidenceResult{
		Intervals: intervals,
	}
}
