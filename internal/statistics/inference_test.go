package statistics

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"
)

// Reference calculations from SciPy 1.18.1. The data intentionally have unequal
// sample sizes, tied ranks and a genuine zero.
func referenceResponses() []map[string]string {
	var out []map[string]string
	for i, g := range [][]int{{0, 5, 5, 8, 9}, {3, 4, 8, 10, 12, 16}, {12, 14, 14, 15, 20}} {
		for _, s := range g {
			out = append(out, map[string]string{scoreKey: strconv.Itoa(s), budgetImportanceKey: []string{"10", "4", "1"}[i], directionKey: []string{"Backend", "DevOps", "Frontend"}[i]})
		}
	}
	return out
}

func checkValue(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s = %.14g, want %.14g ± %g", name, got, want, tol)
	}
}

func TestSurveyAgainstScipy(t *testing.T) {
	r := referenceResponses()
	a := AnovaOnBudgetImportance(r)
	checkValue(t, "f_oneway F", a.FValue, 7.489696246562045, 1e-10)
	checkValue(t, "f_oneway p", a.PValue, .006857770803430322, 1e-11)
	k := KruskalWallisByDirection(r)
	checkValue(t, "kruskal H", k.HValue, 7.755917159763314, 1e-10)
	checkValue(t, "kruskal p", k.PValue, .02069302525107883, 1e-11)
	if !a.Significant || !k.Significant {
		t.Error("Both omnibus tests should reject at 5%")
	}
	tukey := TukeyHSDByDirection(r)
	expected := map[string]float64{"Backend/DevOps": .35771934091022073, "Backend/Frontend": .005681985888129182, "DevOps/Frontend": .05798748441326551}
	if len(tukey.Pairs) != 3 {
		t.Fatalf("got %d pairwise comparisons", len(tukey.Pairs))
	}
	for _, p := range tukey.Pairs {
		name := p.Group1 + "/" + p.Group2
		checkValue(t, "tukey_hsd "+name, p.PValue, expected[name], 1e-6)
		if p.Significant != (expected[name] < .05) {
			t.Error("unexpected significance", name)
		}
	}
}

func TestRepeatedRanksAndIntervals(t *testing.T) {
	r := referenceResponses()[:5]
	for i, v := range []string{"9", "9", "5", "3", "1"} {
		r[i][budgetImportanceKey] = v
	}
	sp := SpearmanBudgetImportance(r)
	if sp.Count != 5 {
		t.Errorf("n=%d", sp.Count)
	}
	checkValue(t, "spearmanr rho", sp.Rho, -.9210526315789475, 1e-12)
	checkValue(t, "spearmanr p", sp.PValue, .026310519685577904, 1e-10)
	intervals := ConfidenceIntervalsForFactors(r).Intervals
	if len(intervals) != 1 {
		t.Fatalf("%v", intervals)
	}
	checkValue(t, "t.interval lower", intervals[0].Lower, .9576878316835309, 1e-8)
	checkValue(t, "t.interval upper", intervals[0].Upper, 9.84231216831647, 1e-8)
}

func TestSurveyScales(t *testing.T) {
	r := referenceResponses()
	for _, s := range []string{"", "-2", "210/300", "20.5", "301", "2e2"} {
		r = append(r, map[string]string{scoreKey: s, budgetImportanceKey: " 9 "})
	}
	r = append(r, map[string]string{scoreKey: " 300 ", budgetImportanceKey: " 10 "})
	n := len(referenceResponses()) + 1
	if len(allScores(r)) != n || SpearmanBudgetImportance(r).Count != n {
		t.Errorf("expected %d valid scores, got %v", n, allScores(r))
	}
	if values := budgetGroups(r)[0]; len(values) != 6 || values[0] != 0 || values[5] != 300 {
		t.Errorf("high importance scores = %v", values)
	}
	rank := RankFactors(r).Factors[0]
	ci := ConfidenceIntervalsForFactors(r).Intervals[0]
	if rank.Average != ci.Mean || rank.Count != ci.Count {
		t.Errorf("ranking and CIs disagree: %+v %+v", rank, ci)
	}
	checkValue(t, "importance mean", rank.Average, 143.0/23, 1e-12)
}

func TestJackknifeReference(t *testing.T) {
	// scipy.stats.ttest_ind(a,b,equal_var=False) after removing one value.
	r := JackknifeDiffMeans([]float64{0, 5, 5, 8, 9}, []float64{3, 4, 8, 10, 12, 16})
	if len(r.PValues) != 11 {
		t.Fatalf("n=%d", len(r.PValues))
	}
	checkValue(t, "remove a0", r.PValues[0], .38587801753443357, 1e-10)
	checkValue(t, "remove b0", r.PValues[5], .11003686395502163, 1e-10)
	if len(JackknifeDiffMeans([]float64{0, 3}, []float64{2, 3}).PValues) != 0 {
		t.Fatal("jackknife with a singleton after omission must not report p-values")
	}
}

func TestSparseSimulation(t *testing.T) {
	data := referenceResponses()
	small := append(data[:2:2], data[11:13]...)
	s := SimulateBudgetImportance(small)
	if s == nil || s.Jackknife.Robust || s.Jackknife.Total != 0 {
		t.Errorf("2+2 jackknife should be unavailable: %+v", s)
	}
	for _, x := range []any{s, CalculateAll(small), CalculateAll(nil)} {
		if _, err := json.Marshal(x); err != nil {
			t.Error(err)
		}
	}
}

func TestUnavailableInference(t *testing.T) {
	r := referenceResponses()
	for _, row := range r {
		row[scoreKey] = "0"
	}
	a, k, sp, tk := AnovaOnBudgetImportance(r), KruskalWallisByDirection(r), SpearmanBudgetImportance(r), TukeyHSDByDirection(r)
	sim, ext := SimulateBudgetImportance(r), SimulateExtended(r)
	for name, status := range map[string]Availability{
		"anova": a.Availability, "kruskal": k.Availability, "spearman": sp.Availability, "tukey": tk.Availability,
		"jackknife": sim.Jackknife.Availability, "permutation": sim.Permutation.Availability, "extended": ext.Availability,
	} {
		if status.Available || status.Reason == "" {
			t.Errorf("%s: %+v", name, status)
		}
	}
	if len(tk.Pairs) != 0 || sim.Jackknife.Robust || sim.Bootstrap.Stable {
		t.Error("degenerate input produced an inference")
	}
	if p := JackknifeDiffMeans([]float64{2, 2, 5}, []float64{0, 0, 0}); p.Available || len(p.PValues) != 0 {
		t.Errorf("undefined after removal: %+v", p)
	}
	if c := ConfidenceIntervalsForFactors(r[:1]); len(c.Intervals) > 0 {
		t.Error("CI needs more than one observation")
	}
}

func TestSurveyParsingAndCounts(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want int
		ok   bool
	}{
		{"0", 0, true}, {" 300 ", 300, true}, {"250", 250, true}, {"", 0, false},
		{"210/300", 0, false}, {"12.5", 0, false}, {"-2", 0, false}, {"301", 0, false}, {"99999999999999999999", 0, false},
	} {
		if v, ok := ParseExamScore(tc.s); ok != tc.ok || v != tc.want {
			t.Errorf("%q: got %d,%v", tc.s, v, ok)
		}
	}
	r := []map[string]string{{}, {scoreKey: "  "}, {scoreKey: "301"}, {scoreKey: "0"}, {scoreKey: " 300 "}}
	if got := CalculateAll(r).Counts; got != (ScoreCounts{Total: 5, Valid: 2, Missing: 2, Invalid: 1}) {
		t.Errorf("bad counts: %+v", got)
	}
}

func TestMultipleDirectionsAndTukeyTails(t *testing.T) {
	a := []float64{0, 5, 5, 8, 9}
	b := []float64{3, 4, 8, 10, 12, 16}
	c := []float64{12, 14, 14, 15, 20}
	_, p := KruskalWallis(a, b, c, []float64{5, 6, 7}, []float64{20, 12, 9}, []float64{0, 1, 6})
	checkValue(t, "kruskal df5", p, .011922785589351736, 1e-10)
	for _, tc := range []struct {
		q        float64
		k        int
		df, want float64
	}{
		{2.5, 3, 3, .318774192}, {4, 3, 4, .0983406213}, {5, 4, 5, .0583251037}, {12, 6, 20, 6.29622872e-7}, {15, 6, 5, .000909397737},
	} {
		checkValue(t, "studentized_range.sf", studentizedRangeP(tc.q, tc.k, tc.df), tc.want, 1e-6)
	}
}

func TestSimulationReproducible(t *testing.T) {
	r := referenceResponses()
	a, b := SimulateBudgetImportance(r), SimulateBudgetImportance(r)
	if a.Bootstrap != b.Bootstrap || a.Permutation != b.Permutation {
		t.Error("identical inputs should reproduce the same results")
	}
	if a.Permutation.PValue <= 0 || a.Permutation.PValue > 1 {
		t.Errorf("p=%g", a.Permutation.PValue)
	}
	if a.Seed != simulationSeed || !a.Jackknife.Available || a.Jackknife.Total != 10 {
		t.Errorf("%+v", a)
	}
}

func TestOmissionsMustAgreeWithBaseDecision(t *testing.T) {
	result := JackknifeResult{Availability: Availability{Available: true}, BaseP: .04, PValues: []float64{.06, .07, .07}}
	if jackknifeSummary(result).Robust {
		t.Error("omissions reverse the base decision")
	}
}

func TestDirectionsAndEqualRanks(t *testing.T) {
	r := referenceResponses()
	r[0][directionKey] = " backend "
	r[1][directionKey] = "BACKEND"
	r[2][directionKey] = "Data Science"
	r[3][directionKey] = "unknown"
	for _, row := range r {
		row[distanceKey] = row[budgetImportanceKey]
	}
	k := KruskalWallisByDirection(r)
	if len(k.Groups) != 4 || k.Groups[0].Name != "Backend" || k.Groups[0].Count != 3 || k.Groups[1].Name != "DataScience" {
		t.Errorf("direction normalization: %+v", k.Groups)
	}
	ranking := RankFactors(r).Factors
	if len(ranking) != 2 || ranking[0].Rank != 1 || ranking[1].Rank != 1 || ranking[0].FactorName > ranking[1].FactorName {
		t.Errorf("tied factor ranks: %+v", ranking)
	}
}

func TestSurveyInferenceNullAndPerfectOrdering(t *testing.T) {
	r := referenceResponses()[:5]
	for i, row := range r {
		row[scoreKey] = strconv.Itoa(i)
		row[budgetImportanceKey] = strconv.Itoa(10 - i)
	}
	sp := SpearmanBudgetImportance(r)
	if !sp.Available || sp.Rho != -1 || sp.PValue != 0 {
		t.Errorf("perfect ordering: %+v", sp)
	}
	a, b := []float64{1, 2, 3}, []float64{3, 2, 1}
	f, p := ANOVA(a, nil, b)
	if f != 0 || p != 1 {
		t.Errorf("expected null F=0,p=1: %v,%v", f, p)
	}
	h, p := KruskalWallis(a, nil, b)
	checkValue(t, "identical distribution", h, 0, 1e-10)
	checkValue(t, "identical p", p, 1, 1e-7)
}
