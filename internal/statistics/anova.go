package statistics

import (
	"math"
	"strings"

	"github.com/km/university-analytics/internal/models"
)

// Availability distinguishes a test with no evidence of an effect from a test
// which cannot be estimated. Keep numeric fields for legacy readers.
type Availability struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

const (
	notEnoughGroups = "Для сравнения нужны данные хотя бы двух групп."
	noVariation     = "Недостаточно вариации для расчёта статистики."
)

type AnovaResult struct {
	Availability
	GroupName   string              `json:"group_name"`
	FValue      float64             `json:"f_value"`
	PValue      float64             `json:"p_value"`
	Significant bool                `json:"significant"`
	Groups      []models.AnovaGroup `json:"groups"`
}

// ParseScore returns an importance rating (1–10), or 0 for missing/invalid data.
func ParseScore(s string) int {
	s = strings.TrimSpace(s)
	if s == "10" {
		return 10
	}
	if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
		return int(s[0] - '0')
	}
	return 0
}

// ParseExamScore accepts a whole CT/CE score. Zero is a valid observation.
func ParseExamScore(s string) (int, bool) {
	return models.ParseExamScore(s)
}

// ParseAvgScore is kept for callers that cannot distinguish missing from zero.
// New calculations use ParseExamScore.
func ParseAvgScore(s string) int {
	n, _ := ParseExamScore(s)
	return n
}

func Mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func StdDev(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	m := Mean(values)
	sum := 0.0
	for _, v := range values {
		sum += (v - m) * (v - m)
	}
	variance := sum / float64(len(values)-1)
	return math.Sqrt(variance)
}

func AnovaOnBudgetImportance(responses []map[string]string) *AnovaResult {
	return importanceANOVA("Средний балл в зависимости от важности бюджета", budgetGroupNames, budgetGroups(responses))
}

func AnovaOnDistanceImportance(responses []map[string]string) *AnovaResult {
	return importanceANOVA("Средний балл в зависимости от важности близости к дому",
		[]string{"Близость важна (8-10)", "Средне (4-7)", "Близость не важна (1-3)"}, importanceGroups(responses, distanceKey))
}

func AnovaOnDormitoryImportance(responses []map[string]string) *AnovaResult {
	return importanceANOVA("Средний балл в зависимости от важности общежития",
		[]string{"Общежитие важно (8-10)", "Средне (4-7)", "Общежитие не важно (1-3)"}, importanceGroups(responses, dormitoryKey))
}

func describeGroups(names []string, groups [][]float64) []models.AnovaGroup {
	out := make([]models.AnovaGroup, 0, len(groups))
	for i, g := range groups {
		if len(g) == 0 {
			continue
		}
		out = append(out, models.AnovaGroup{Name: names[i], Mean: Mean(g), StdDev: StdDev(g), Count: len(g)})
	}
	return out
}

func importanceANOVA(title string, names []string, groups [][]float64) *AnovaResult {
	r := &AnovaResult{GroupName: title, Groups: describeGroups(names, groups), PValue: 1}
	r.FValue, r.PValue, r.Availability = anovaTest(groups)
	r.Significant = r.Available && r.PValue < alpha
	return r
}

// ANOVA returns the one-way F statistic and its upper-tail probability.
// The survey endpoints also expose availability when an F test is undefined.
func ANOVA(groups ...[]float64) (float64, float64) {
	f, p, _ := anovaTest(groups)
	return f, p
}

func anovaTest(groups [][]float64) (float64, float64, Availability) {
	var n, k int
	var sum float64
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		k++
		n += len(g)
		for _, v := range g {
			sum += v
		}
	}
	if k < 2 {
		return 0, 1, Availability{Reason: notEnoughGroups}
	}
	if n <= k {
		return 0, 1, Availability{Reason: "Недостаточно данных для оценки внутригрупповой дисперсии."}
	}
	mean := sum / float64(n)
	var between, within float64
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		m := Mean(g)
		between += float64(len(g)) * (m - mean) * (m - mean)
		for _, v := range g {
			within += (v - m) * (v - m)
		}
	}
	if within == 0 {
		return 0, 1, Availability{Reason: noVariation}
	}
	d1, d2 := float64(k-1), float64(n-k)
	f := (between / d1) / (within / d2)
	return f, fUpperP(f, d1, d2), Availability{Available: true}
}
