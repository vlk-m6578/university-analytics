package statistics

import "math/rand"

const (
	// Use a local generator per simulation so repeated requests on the same
	// ordered input reproduce the same results, including the two bootstraps.
	simulationSeed      = 2026
	budgetImportanceKey = "Насколько для Вас важно поступление на бюджетную форму обучения?"
	scoreKey            = "Введите сумму баллов ЦТ и ЦЭ (0-300):"
)

type SimulationGroup struct {
	Name  string  `json:"name"`
	Count int     `json:"count"`
	Mean  float64 `json:"mean"`
}

type BootstrapSummary struct {
	Diff         float64 `json:"diff"`
	CILow        float64 `json:"ci_low"`
	CIHigh       float64 `json:"ci_high"`
	ProbPositive float64 `json:"prob_positive"`
	Stable       bool    `json:"stable"`
}

type PermutationSummary struct {
	Availability
	FValue      float64 `json:"f_value"`
	PValue      float64 `json:"p_value"`
	Significant bool    `json:"significant"`
}

type JackknifeSummary struct {
	Availability
	BaseP          float64   `json:"base_p"`
	BaseDiff       float64   `json:"base_diff"`
	PMin           float64   `json:"p_min"`
	PMax           float64   `json:"p_max"`
	PMean          float64   `json:"p_mean"`
	PStdDev        float64   `json:"p_std_dev"`
	SignificantCnt int       `json:"significant_count"`
	Total          int       `json:"total"`
	Robust         bool      `json:"robust"`
	PValues        []float64 `json:"p_values"`
}

type SimulationResult struct {
	Seed        int64              `json:"seed"`
	Title       string             `json:"title"`
	Groups      []SimulationGroup  `json:"groups"`
	Bootstrap   BootstrapSummary   `json:"bootstrap"`
	Permutation PermutationSummary `json:"permutation"`
	Jackknife   JackknifeSummary   `json:"jackknife"`
}

func SimulateBudgetImportance(responses []map[string]string) *SimulationResult {
	data := budgetGroups(responses)
	if !enoughForComparison(data) {
		return nil
	}

	var groups []SimulationGroup
	var nonEmpty [][]float64
	for i, g := range data {
		if len(g) == 0 {
			continue
		}
		groups = append(groups, SimulationGroup{Name: budgetGroupNames[i], Count: len(g), Mean: Mean(g)})
		nonEmpty = append(nonEmpty, g)
	}

	boot := bootstrapDiffMeans(simulationRNG(0), data[groupBudget], data[groupPaid])
	perm := permutationSummary(simulationRNG(1), nonEmpty)
	jk := JackknifeDiffMeans(data[groupBudget], data[groupPaid])

	return &SimulationResult{
		Seed:   simulationSeed,
		Title:  "Средний балл в зависимости от важности бюджета",
		Groups: groups,
		Bootstrap: BootstrapSummary{
			Diff:         Mean(data[0]) - Mean(data[2]),
			CILow:        boot.CILow,
			CIHigh:       boot.CIHigh,
			ProbPositive: boot.ProbPositive,
			Stable:       (boot.CILow > 0 || boot.CIHigh < 0) && boot.CILow != boot.CIHigh,
		},
		Permutation: perm,
		Jackknife:   jackknifeSummary(jk),
	}
}

func simulationRNG(stream int64) *rand.Rand {
	return rand.New(rand.NewSource(simulationSeed + stream))
}

func jackknifeSummary(jk JackknifeResult) JackknifeSummary {
	r := JackknifeSummary{Availability: jk.Availability, BaseDiff: jk.BaseDiff, BaseP: jk.BaseP,
		PValues: jk.PValues, Total: len(jk.PValues)}
	if !jk.Available {
		return r
	}
	r.PMin, r.PMax = minMax(jk.PValues)
	r.PMean = Mean(jk.PValues)
	r.PStdDev = StdDev(jk.PValues)
	r.Robust = true
	for _, p := range jk.PValues {
		if p < alpha {
			r.SignificantCnt++
		}
		if (p < alpha) != (jk.BaseP < alpha) {
			r.Robust = false
		}
	}
	return r
}
