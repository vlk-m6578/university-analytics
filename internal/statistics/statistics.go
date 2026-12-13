package statistics

import "strings"

// ScoreCounts describes the exam field alone. Individual tests also need
// a valid answer to their own grouping question.
type ScoreCounts struct {
	Total   int `json:"total"`
	Valid   int `json:"valid"`
	Missing int `json:"missing"`
	Invalid int `json:"invalid"`
}

func countScores(responses []map[string]string) ScoreCounts {
	out := ScoreCounts{Total: len(responses)}
	for _, r := range responses {
		value := r[scoreKey]
		if strings.TrimSpace(value) == "" {
			out.Missing++
		} else if _, ok := ParseExamScore(value); ok {
			out.Valid++
		} else {
			out.Invalid++
		}
	}
	return out
}

type FullStatistics struct {
	Counts              ScoreCounts  `json:"counts"`
	Ranking             interface{}  `json:"ranking"`
	AnovaBudget         *AnovaResult `json:"anova_budget"`
	AnovaDistance       *AnovaResult `json:"anova_distance"`
	AnovaDormitory      *AnovaResult `json:"anova_dormitory"`
	KruskalWallis       interface{}  `json:"kruskal_wallis"`
	Spearman            interface{}  `json:"spearman"`
	Tukey               interface{}  `json:"tukey"`
	ConfidenceIntervals interface{}  `json:"confidence_intervals"`
}

func CalculateAll(responses []map[string]string) *FullStatistics {
	return &FullStatistics{
		Counts:              countScores(responses),
		Ranking:             RankFactors(responses),
		AnovaBudget:         AnovaOnBudgetImportance(responses),
		AnovaDistance:       AnovaOnDistanceImportance(responses),
		AnovaDormitory:      AnovaOnDormitoryImportance(responses),
		KruskalWallis:       KruskalWallisByDirection(responses),
		Spearman:            SpearmanBudgetImportance(responses),
		Tukey:               TukeyHSDByDirection(responses),
		ConfidenceIntervals: ConfidenceIntervalsForFactors(responses),
	}
}
