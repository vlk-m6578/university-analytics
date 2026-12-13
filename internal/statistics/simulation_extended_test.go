package statistics

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func TestStudentizedRangeCriticalValues(t *testing.T) {
	cases := []struct {
		q    float64
		k    int
		df   float64
		want float64 // upper tail
	}{
		{3.314, 3, 1e6, 0.05},
		{3.578, 3, 20, 0.05},
		{3.151, 2, 10, 0.05},
		{4.64, 3, 20, 0.01},
	}
	for _, c := range cases {
		got := studentizedRangeP(c.q, c.k, c.df)
		if math.Abs(got-c.want) > 0.002 {
			t.Errorf("q=%v k=%d df=%v: p=%.4f want %.2f", c.q, c.k, c.df, got, c.want)
		}
	}
}

func TestFUpperP(t *testing.T) {
	// F(2,20) 5% critical value is 3.493; F(3,30) is 2.922.
	if p := fUpperP(3.493, 2, 20); math.Abs(p-0.05) > 0.001 {
		t.Errorf("p=%v", p)
	}
	if p := fUpperP(2.922, 3, 30); math.Abs(p-0.05) > 0.001 {
		t.Errorf("p=%v", p)
	}
}

func TestTukeyTwoGroupsMatchesWelchlessT(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	a, b := normalSample(rng, 100, 10, 40), normalSample(rng, 105, 10, 40)
	p, ok := keyPairTukeyP([][]float64{a, nil, b})
	if !ok {
		t.Fatal("not ok")
	}
	// equal-n two-group Tukey == pooled t-test
	sp := math.Sqrt((variance(a) + variance(b)) / 2)
	tt := math.Abs(Mean(a)-Mean(b)) / (sp * math.Sqrt(2.0/40))
	want := fUpperP(tt*tt, 1, 78)
	if math.Abs(p-want) > 1e-3 {
		t.Errorf("tukey p=%v t-test p=%v", p, want)
	}
}

func normalSample(rng *rand.Rand, mean, sd float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = mean + sd*rng.NormFloat64()
	}
	return out
}

func testGroups(rng *rand.Rand, gap float64) [][]float64 {
	return [][]float64{
		normalSample(rng, 200+gap, 30, 60),
		normalSample(rng, 200, 30, 50),
		normalSample(rng, 200-gap, 30, 58),
	}
}

func TestAllSimulations(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	strong := testGroups(rng, 40)
	none := testGroups(rng, 0)

	bt := BootstrapTukey(strong)
	if bt.ProbPositive < 0.99 || bt.CILow <= 0 || bt.TukeyP >= alpha {
		t.Errorf("bootstrap strong: %+v", bt)
	}
	if bn := bootstrapTukey(simulationRNG(0), none); bn.CILow > 0 || bn.CIHigh < 0 {
		t.Errorf("bootstrap none: %+v", bn)
	}

	sub := subsampling(rng, strong)
	if len(sub.Sizes) != 3 || len(sub.TooLarge) != 0 {
		t.Fatalf("sub: %+v", sub)
	}
	for _, s := range sub.Sizes {
		if s.PMin > s.PMean || s.PMean > s.PMax || s.Runs == 0 {
			t.Errorf("sub row: %+v", s)
		}
	}

	pw := power(rng, strong)
	if len(pw.Points) != 5 {
		t.Fatalf("power: %+v", pw)
	}
	for i := 1; i < len(pw.Points); i++ {
		if pw.Points[i].Power+0.05 < pw.Points[i-1].Power {
			t.Errorf("power should grow with n: %+v", pw.Points)
		}
	}
	if pw.Points[4].Power < 0.95 {
		t.Errorf("power at 400: %+v", pw.Points[4])
	}
	if pn := power(rng, none); pn.Points[4].Power > 0.15 {
		t.Errorf("type I error too high: %+v", pn.Points[4])
	}

	se := sensitivity(rng, strong)
	if !se.BaseSignificant || len(se.Levels) != 4 || se.Levels[0].SignificantShare < 0.95 {
		t.Errorf("sensitivity: %+v", se)
	}

	mc := methodsCompare(rng, strong)
	if len(mc.Methods) != 4 {
		t.Fatalf("methods: %+v", mc)
	}
	for _, m := range mc.Methods {
		if m.KeyPairAvailable != (m.Method != "ANOVA") {
			t.Errorf("wrong pair availability: %+v", m)
		}
		if !m.Found || (m.KeyPairAvailable && !m.KeyPairFound) {
			t.Errorf("strong effect missed: %+v", m)
		}
	}
	for _, m := range methodsCompare(rng, none).Methods {
		if m.Found && m.MinP < 0.001 {
			t.Errorf("false positive: %+v", m)
		}
	}
}

func TestThreshold(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	// budget respondents score higher; true 50% point is near 200
	g := [][]float64{normalSample(rng, 230, 30, 80), nil, normalSample(rng, 170, 30, 80)}
	th := threshold(rng, g)
	if th == nil {
		t.Fatal("nil")
	}
	if math.Abs(th.Threshold-200) > 10 {
		t.Errorf("threshold %v", th.Threshold)
	}
	if !(th.CILow < th.Threshold && th.Threshold < th.CIHigh) || th.Valid < 900 {
		t.Errorf("ci: %+v", th)
	}
	if threshold(rng, [][]float64{{5, 5}, nil, {5, 5}}) != nil {
		t.Error("degenerate data should give nil")
	}
}

func TestSimulateExtendedFromResponses(t *testing.T) {
	var resp []map[string]string
	rng := rand.New(rand.NewSource(5))
	for i := 0; i < 168; i++ {
		imp, base := 9, 230.0
		switch i % 3 {
		case 1:
			imp, base = 5, 200
		case 2:
			imp, base = 2, 170
		}
		resp = append(resp, map[string]string{
			budgetImportanceKey: fmt.Sprint(imp),
			scoreKey:            fmt.Sprint(clampScore(base + 30*rng.NormFloat64())),
		})
	}
	r := SimulateExtended(resp)
	if r == nil || r.BootstrapTukey == nil || r.Subsampling == nil || r.Power == nil ||
		r.Sensitivity == nil || r.MethodsCompare == nil || r.Threshold == nil {
		t.Fatalf("%+v", r)
	}
	if SimulateExtended(nil) != nil {
		t.Error("expected nil")
	}
}

func BenchmarkSimulateExtended(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	g := testGroups(rng, 20)
	for i := 0; i < b.N; i++ {
		Power(g)
		Sensitivity(g)
		Subsampling(g)
	}
}
