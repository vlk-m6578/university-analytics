package statistics

import (
	"math"
	"math/rand"
	"sort"
)

const (
	whatIfIterations = 1000
	perturbMin       = 0.01
	perturbMax       = 0.05
	topN             = 3
	robustShare      = 0.8
	scanStep         = 0.5  // points
	scanLimit        = 60.0 // points

	marginScale   = 10.0  // points per logistic unit of pass-score margin
	distanceDecay = 200.0 // km at which closeness falls to 1/e

	dormitoryKey = "Насколько для Вас важно наличие общежития?"
	distanceKey  = "Насколько для Вас важна близость ВУЗа к дому?"
)

// Candidate is a university/specialty the applicant is choosing between.
type Candidate struct {
	Name         string  `json:"name"`
	PassScore    float64 `json:"pass_score"`
	DistanceKm   float64 `json:"distance_km"`
	HasDormitory bool    `json:"has_dormitory"`
}

// Applicant carries the score and the importance weights (1-10 scale).
type Applicant struct {
	Score            float64 `json:"score"`
	BudgetImportance float64 `json:"budget_importance"`
	DormImportance   float64 `json:"dorm_importance"`
	DistImportance   float64 `json:"distance_importance"`
}

type WhatIfCandidate struct {
	Index       int     `json:"-"`
	Name        string  `json:"name"`
	BaseRank    int     `json:"base_rank"`
	BaseUtility float64 `json:"base_utility"`
	Top3Share   float64 `json:"top3_share"`
	Top1Share   float64 `json:"top1_share"`
	MeanRank    float64 `json:"mean_rank"`
}

type WhatIfResult struct {
	Runs            int               `json:"runs"`
	Candidates      []WhatIfCandidate `json:"candidates"`
	MeanSpearman    float64           `json:"mean_spearman"`
	MinSpearman     float64           `json:"min_spearman"`
	WinnerStability float64           `json:"winner_stability"`
	// Smallest score change (in points) that replaces the first place,
	// nil if none within the scan limit.
	ScoreFlipDown *float64 `json:"score_flip_down"`
	ScoreFlipUp   *float64 `json:"score_flip_up"`
	// Smallest perturbation magnitude seen in a run where the winner changed.
	MinFlipMagnitude float64 `json:"min_flip_magnitude"`
}

// utilities scores each candidate: a weighted sum of the chance to pass
// (logistic of the margin over the pass score), closeness to home
// (exp(-km/200)) and the dormitory, with weights normalised to sum to 1.
func utilities(score, wb, wd, wm float64, cands []Candidate) []float64 {
	sum := wb + wd + wm
	if sum <= 0 {
		wb, wd, wm, sum = 1, 1, 1, 3
	}
	wb, wd, wm = wb/sum, wd/sum, wm/sum

	u := make([]float64, len(cands))
	for i, c := range cands {
		dorm := 0.0
		if c.HasDormitory {
			dorm = 1
		}
		u[i] = wb*logistic((score-c.PassScore)/marginScale) + wd*math.Exp(-c.DistanceKm/distanceDecay) + wm*dorm
	}
	return u
}

func applicantUtilities(a Applicant, cands []Candidate) []float64 {
	return utilities(a.Score, a.BudgetImportance, a.DistImportance, a.DormImportance, cands)
}

func argmax(v []float64) int {
	best := 0
	for i, x := range v {
		if x > v[best] {
			best = i
		}
	}
	return best
}

// orderOf returns candidate indexes from best to worst.
func orderOf(u []float64) []int {
	idx := make([]int, len(u))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return u[idx[a]] > u[idx[b]] })
	return idx
}

func signedShift(rng *rand.Rand) float64 {
	d := perturbMin + rng.Float64()*(perturbMax-perturbMin)
	if rng.Intn(2) == 0 {
		return -d
	}
	return d
}

func WhatIf(a Applicant, cands []Candidate) *WhatIfResult {
	return whatIf(newRNG(), a, cands, whatIfIterations)
}

func whatIf(rng *rand.Rand, a Applicant, cands []Candidate, runs int) *WhatIfResult {
	if len(cands) < topN || runs <= 0 || a.Score < 0 || a.Score > maxScore {
		return nil
	}
	base := applicantUtilities(a, cands)
	baseOrder := orderOf(base)
	baseWinner := baseOrder[0]

	top3 := make([]int, len(cands))
	top1 := make([]int, len(cands))
	rankSum := make([]float64, len(cands))
	var rhoSum float64
	minRho := 1.0
	same := 0
	minFlip := 0.0

	for it := 0; it < runs; it++ {
		ds, db, dd, dm := signedShift(rng), signedShift(rng), signedShift(rng), signedShift(rng)
		u := utilities(a.Score*(1+ds),
			a.BudgetImportance*(1+db), a.DistImportance*(1+dd), a.DormImportance*(1+dm), cands)
		order := orderOf(u)

		for pos, c := range order {
			rankSum[c] += float64(pos + 1)
			if pos < topN {
				top3[c]++
			}
		}
		top1[order[0]]++

		rho := spearmanCorrelation(base, u)
		rhoSum += rho
		minRho = math.Min(minRho, rho)

		if order[0] == baseWinner {
			same++
		} else {
			mag := math.Max(math.Max(math.Abs(ds), math.Abs(db)), math.Max(math.Abs(dd), math.Abs(dm)))
			if minFlip == 0 || mag < minFlip {
				minFlip = mag
			}
		}
	}

	res := &WhatIfResult{
		Runs:             runs,
		MeanSpearman:     rhoSum / float64(runs),
		MinSpearman:      minRho,
		WinnerStability:  float64(same) / float64(runs),
		MinFlipMagnitude: minFlip,
	}
	for pos, c := range baseOrder {
		res.Candidates = append(res.Candidates, WhatIfCandidate{
			Index: c, Name: cands[c].Name, BaseRank: pos + 1, BaseUtility: base[c],
			Top3Share: float64(top3[c]) / float64(runs),
			Top1Share: float64(top1[c]) / float64(runs),
			MeanRank:  rankSum[c] / float64(runs),
		})
	}

	scan := func(sign float64) *float64 {
		for d := scanStep; d <= scanLimit; d += scanStep {
			s := a.Score + sign*d
			if s < 0 || s > maxScore {
				break
			}
			if argmax(utilities(s, a.BudgetImportance, a.DistImportance, a.DormImportance, cands)) != baseWinner {
				return &d
			}
		}
		return nil
	}
	res.ScoreFlipDown, res.ScoreFlipUp = scan(-1), scan(1)
	return res
}

type WhatIfPopulationCandidate struct {
	Name          string  `json:"name"`
	RealTop3      float64 `json:"real_top3_share"`
	SimulatedTop3 float64 `json:"simulated_top3_share"`
	Difference    float64 `json:"difference"`
}

type WhatIfPopulationResult struct {
	Students            int                         `json:"students"`
	MeanWinnerStability float64                     `json:"mean_winner_stability"`
	MedianStability     float64                     `json:"median_winner_stability"`
	RobustShare         float64                     `json:"robust_share"`
	MeanSpearman        float64                     `json:"mean_spearman"`
	Candidates          []WhatIfPopulationCandidate `json:"candidates"`
}

// WhatIfPopulation runs the simulation for every real respondent and compares
// the real top-3 shares (unperturbed answers) with the simulated ones.
// Candidate distances are fixed, as responses carry no per-student distance.
func WhatIfPopulation(responses []map[string]string, cands []Candidate) *WhatIfPopulationResult {
	return whatIfPopulation(newRNG(), responses, cands, whatIfIterations)
}

func whatIfPopulation(rng *rand.Rand, responses []map[string]string, cands []Candidate, runs int) *WhatIfPopulationResult {
	if len(cands) < topN {
		return nil
	}
	realTop3 := make([]float64, len(cands))
	simTop3 := make([]float64, len(cands))
	var stab []float64
	var rho float64
	robust := 0

	for _, r := range responses {
		score, ok := ParseExamScore(r[scoreKey])
		if !ok {
			continue
		}
		a := Applicant{
			Score:            float64(score),
			BudgetImportance: float64(ParseScore(r[budgetImportanceKey])),
			DormImportance:   float64(ParseScore(r[dormitoryKey])),
			DistImportance:   float64(ParseScore(r[distanceKey])),
		}
		if a.BudgetImportance == 0 || a.DormImportance == 0 || a.DistImportance == 0 {
			continue
		}
		res := whatIf(rng, a, cands, runs)
		if res == nil {
			continue
		}
		stab = append(stab, res.WinnerStability)
		rho += res.MeanSpearman
		if res.WinnerStability >= robustShare {
			robust++
		}
		for _, wc := range res.Candidates {
			simTop3[wc.Index] += wc.Top3Share
			if wc.BaseRank <= topN {
				realTop3[wc.Index]++
			}
		}
	}
	if len(stab) == 0 {
		return nil
	}

	n := float64(len(stab))
	sorted := append([]float64(nil), stab...)
	sort.Float64s(sorted)
	out := &WhatIfPopulationResult{
		Students:            len(stab),
		MeanWinnerStability: Mean(stab),
		MedianStability:     percentile(sorted, 50),
		RobustShare:         float64(robust) / n,
		MeanSpearman:        rho / n,
	}
	for i, c := range cands {
		out.Candidates = append(out.Candidates, WhatIfPopulationCandidate{
			Name: c.Name, RealTop3: realTop3[i] / n, SimulatedTop3: simTop3[i] / n,
			Difference: simTop3[i]/n - realTop3[i]/n,
		})
	}
	return out
}
