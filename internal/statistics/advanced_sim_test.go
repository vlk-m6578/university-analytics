package statistics

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func syntheticResponses(rng *rand.Rand, n int) []map[string]string {
	dirs := []string{"Backend", "Frontend", "DataScience"}
	var out []map[string]string
	for i := 0; i < n; i++ {
		imp, base := 9, 235.0
		if i%2 == 1 {
			imp, base = 2, 165
		}
		out = append(out, map[string]string{
			budgetImportanceKey: fmt.Sprint(imp),
			scoreKey:            fmt.Sprint(clampScore(base + 30*rng.NormFloat64())),
			dormitoryKey:        fmt.Sprint(1 + rng.Intn(10)),
			distanceKey:         fmt.Sprint(1 + rng.Intn(10)),
			directionKey:        dirs[i%3],
		})
	}
	return out
}

func TestChanceCalculator(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	m := chanceCalculator(rng, budgetGroups(syntheticResponses(rng, 168)))
	if m == nil || m.Valid < 900 {
		t.Fatalf("%+v", m)
	}
	lo, mid, hi := m.At(150), m.At(200), m.At(250)
	if !(lo.P < mid.P && mid.P < hi.P) {
		t.Errorf("not monotone: %v %v %v", lo.P, mid.P, hi.P)
	}
	if !(hi.CILow <= hi.P && hi.P <= hi.CIHigh) {
		t.Errorf("ci: %+v", hi)
	}
	if m.BrierOOB >= m.BrierBaseline || m.BrierSkill <= 0.2 {
		t.Errorf("brier %v baseline %v", m.BrierOOB, m.BrierBaseline)
	}
	if !m.Score80Available || m.Score80Low > m.Score80 || m.Score80 > m.Score80High+1 {
		t.Errorf("score80: %+v", m)
	}
	// gain is consistent with the curve: at score80 the chance is 80%
	if p := m.At(m.Score80).P; math.Abs(p-0.8) > 1e-6 {
		t.Errorf("p at score80=%v", p)
	}
	if g := m.At(m.Score80 + 20); g.Gain80 != 0 {
		t.Errorf("gain should be 0 above score80: %+v", g)
	}
	if g := m.At(m.Score80 - 15); math.Abs(g.Gain80-15) > 1e-6 {
		t.Errorf("gain: %+v", g)
	}
	for _, b := range m.Calibration {
		if b.Count > 15 && math.Abs(b.MeanPredicted-b.ObservedRate) > 0.25 {
			t.Errorf("calibration off: %+v", b)
		}
	}
	if len(m.Grid) < 5 {
		t.Errorf("grid: %d", len(m.Grid))
	}
}

func TestCompetitionSim(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	scores := make([]float64, 168)
	for i := range scores {
		scores[i] = clampScore(200 + 30*rng.NormFloat64())
	}
	r := competitionSim(rng, scores, CompetitionParams{Seats: 20, Applicants: 100})
	if r == nil {
		t.Fatal("nil")
	}
	if r.PassLow > r.PassMedian || r.PassMedian > r.PassHigh {
		t.Errorf("%+v", r)
	}
	if math.Abs(r.PassMean-r.PassAnalytic) > 8 {
		t.Errorf("mc %v analytic %v", r.PassMean, r.PassAnalytic)
	}
	if !r.Fit.Fits || r.Fit.PValueMC < 0.01 || math.Abs(r.Fit.PValue-r.Fit.PValueMC) > 0.35 {
		t.Errorf("normal data should fit: %+v", r.Fit)
	}
	if c := r.ChanceToPass(r.PassHigh + 30); c < 0.99 {
		t.Errorf("chance %v", c)
	}
	if c := r.ChanceToPass(r.PassLow - 30); c > 0.01 {
		t.Errorf("chance %v", c)
	}

	// strongly bimodal scores must be rejected by the chi-square test
	bi := make([]float64, 168)
	for i := range bi {
		bi[i] = clampScore(130 + float64(i%2)*140 + 5*rng.NormFloat64())
	}
	if r := competitionSim(rng, bi, CompetitionParams{Seats: 20, Applicants: 100}); r.Fit.Fits || r.Fit.PValueMC > 0.05 {
		t.Errorf("bimodal should not fit: %+v", r.Fit)
	}
	if competitionSim(rng, scores, CompetitionParams{Seats: 100, Applicants: 100}) != nil {
		t.Error("seats >= applicants must be rejected")
	}
}

func TestGammaP(t *testing.T) {
	// chi-square(5) 95th percentile is 11.0705; chi-square(1) is 3.8415
	if p := gammaP(2.5, 11.0705/2); math.Abs(p-0.95) > 1e-4 {
		t.Errorf("%v", p)
	}
	if p := gammaP(0.5, 3.8415/2); math.Abs(p-0.95) > 1e-4 {
		t.Errorf("%v", p)
	}
}

func TestBayesianBudget(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	var obs []budgetObs
	add := func(name string, n, k int) {
		for i := 0; i < n; i++ {
			y := 0.0
			if i < k {
				y = 1
			}
			obs = append(obs, budgetObs{name, y})
		}
	}
	add("A", 60, 48) // 80%
	add("B", 60, 18) // 30%
	add("C", 3, 3)   // tiny sample, 100% naive
	rng.Shuffle(len(obs), func(i, j int) { obs[i], obs[j] = obs[j], obs[i] })

	r := bayesianBudget(obs, "test")
	g := map[string]BayesGroup{}
	for _, x := range r.Groups {
		g[x.Name] = x
	}
	if !(g["A"].CILow < g["A"].PosteriorMean && g["A"].PosteriorMean < g["A"].CIHigh) {
		t.Errorf("%+v", g["A"])
	}
	if g["C"].PosteriorMean >= 0.95 || !g["C"].LowSample || g["C"].NaiveRate != 1 {
		t.Errorf("small group must shrink: %+v", g["C"])
	}
	if (g["C"].CIHigh - g["C"].CILow) < (g["A"].CIHigh - g["A"].CILow) {
		t.Error("small group interval should be wider")
	}
	probs := map[string]float64{}
	for _, p := range r.Pairs {
		probs[p.A+p.B] = p.ProbAGreater
	}
	if probs["AB"] < 0.999 {
		t.Errorf("A>B: %v", probs)
	}
	// complementary probabilities: P(X>Y)+P(Y>X)=1
	ab := probBetaGreater(g["A"].Alpha, g["A"].Beta, g["B"].Alpha, g["B"].Beta)
	ba := probBetaGreater(g["B"].Alpha, g["B"].Beta, g["A"].Alpha, g["A"].Beta)
	if math.Abs(ab+ba-1) > 1e-3 {
		t.Errorf("sum %v", ab+ba)
	}
	// symmetric case
	if p := probBetaGreater(5, 5, 5, 5); math.Abs(p-0.5) > 1e-3 {
		t.Errorf("symmetric: %v", p)
	}
	// exact value 53/70, confirmed independently by Monte Carlo
	if p := probBetaGreater(3, 2, 2, 3); math.Abs(p-53.0/70) > 1e-3 {
		t.Errorf("%v", p)
	}
	if len(r.LeaveOneOut) != 3 {
		t.Fatalf("%+v", r.LeaveOneOut)
	}
	byName := map[string]LOOMethod{}
	for _, m := range r.LeaveOneOut {
		byName[m.Method] = m
	}
	if byName["beta-binomial"].Brier > byName["pooled rate"].Brier {
		t.Errorf("groups differ, bayes must beat pooled: %+v", r.LeaveOneOut)
	}

	// many tiny groups with the same true rate: shrinkage must beat the raw group rate
	var small []budgetObs
	for g := 0; g < 25; g++ {
		for i := 0; i < 4; i++ {
			y := 0.0
			if rng.Float64() < 0.6 {
				y = 1
			}
			small = append(small, budgetObs{fmt.Sprint("g", g), y})
		}
	}
	rs := bayesianBudget(small, "small")
	if rs.BestLOO != "beta-binomial" && rs.BestLOO != "pooled rate" {
		t.Errorf("tiny groups: naive should not win: %+v", rs.LeaveOneOut)
	}
	for _, m := range rs.LeaveOneOut {
		if m.Method == "beta-binomial" && m.Brier > rs.LeaveOneOut[1].Brier {
			t.Errorf("bayes should beat naive on tiny groups: %+v", rs.LeaveOneOut)
		}
	}
	if BayesianBudget(nil, "") != nil {
		t.Error("nil expected")
	}
	if r := BayesianBudget(syntheticResponses(rng, 168), ""); r == nil || len(r.Groups) != 3 {
		t.Errorf("from responses: %+v", r)
	}
}

var testCands = []Candidate{
	{"Близкий с общагой", 200, 30, true},
	{"Сильный далеко", 240, 400, true},
	{"Средний", 220, 150, false},
	{"Слабый рядом", 150, 10, false},
	{"Недосягаемый", 290, 50, true},
}

func TestWhatIf(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	// budget-driven applicant right at the edge between two candidates
	a := Applicant{Score: 210, BudgetImportance: 10, DormImportance: 2, DistImportance: 2}
	r := whatIf(rng, a, testCands, 1000)
	if r == nil || len(r.Candidates) != 5 {
		t.Fatalf("%+v", r)
	}
	top3sum := 0.0
	for i, c := range r.Candidates {
		top3sum += c.Top3Share
		if c.BaseRank != i+1 || c.Top3Share < 0 || c.Top3Share > 1 {
			t.Errorf("%+v", c)
		}
	}
	if math.Abs(top3sum-3) > 1e-9 {
		t.Errorf("top-3 shares must sum to 3, got %v", top3sum)
	}
	if r.MeanSpearman < 0.5 || r.MeanSpearman > 1 || r.MinSpearman > r.MeanSpearman {
		t.Errorf("%+v", r)
	}
	if r.WinnerStability >= 1 || r.WinnerStability < 0.3 {
		t.Errorf("edge case should be unstable but not random: %v", r.WinnerStability)
	}
	if r.ScoreFlipUp == nil || *r.ScoreFlipUp > 10 {
		t.Errorf("expected a close flip upwards: %v", r.ScoreFlipUp)
	}

	// a clearly dominated choice is stable
	stable := whatIf(rng, Applicant{Score: 250, BudgetImportance: 10, DormImportance: 2, DistImportance: 2}, testCands, 500)
	if stable.WinnerStability != 1 || stable.MinFlipMagnitude != 0 {
		t.Errorf("%+v", stable)
	}
	for _, f := range []*float64{r.ScoreFlipDown, r.ScoreFlipUp} {
		if f != nil && (*f < scanStep || *f > scanLimit) {
			t.Errorf("flip %v", *f)
		}
	}
	if r.WinnerStability < 1 && (r.MinFlipMagnitude < perturbMin || r.MinFlipMagnitude > perturbMax) {
		t.Errorf("min flip %v", r.MinFlipMagnitude)
	}

	// flip boundary is real: score just past it changes the winner, just before does not
	{
		w := argmax(applicantUtilities(a, testCands))
		b := a
		b.Score = a.Score + *r.ScoreFlipUp
		if argmax(applicantUtilities(b, testCands)) == w {
			t.Error("winner should differ at the boundary")
		}
		b.Score = a.Score + *r.ScoreFlipUp - scanStep
		if argmax(applicantUtilities(b, testCands)) != w {
			t.Error("winner should be unchanged before the boundary")
		}
	}

	if whatIf(rng, a, testCands[:2], 10) != nil {
		t.Error("needs at least 3 candidates")
	}
	// utilities with all-zero weights fall back to equal weights
	if u := utilities(230, 0, 0, 0, testCands); math.IsNaN(u[0]) {
		t.Error("nan")
	}
}

func TestWhatIfPopulation(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	r := whatIfPopulation(rng, syntheticResponses(rng, 168), testCands, 200)
	if r == nil || r.Students != 168 || len(r.Candidates) != 5 {
		t.Fatalf("%+v", r)
	}
	realSum, simSum := 0.0, 0.0
	for _, c := range r.Candidates {
		realSum += c.RealTop3
		simSum += c.SimulatedTop3
	}
	if math.Abs(realSum-3) > 1e-9 || math.Abs(simSum-3) > 1e-9 {
		t.Errorf("sums %v %v", realSum, simSum)
	}
	if r.RobustShare < 0 || r.RobustShare > 1 || r.MeanSpearman < 0.3 {
		t.Errorf("%+v", r)
	}
}
