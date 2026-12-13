package statistics

import (
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/km/university-analytics/internal/models"
)

const (
	alpha         = 0.05
	groupBudget   = 0
	groupFlexible = 1
	groupPaid     = 2
)

var budgetGroupNames = []string{"Высокая важность (8–10)", "Средняя важность (4–7)", "Низкая важность (1–3)"}

// budgetGroups splits scores into three slots: budget / flexible / paid.
func budgetGroups(responses []map[string]string) [][]float64 {
	return importanceGroups(responses, budgetImportanceKey)
}

func importanceGroups(responses []map[string]string, key string) [][]float64 {
	data := make([][]float64, len(budgetGroupNames))
	for _, resp := range responses {
		importance := ParseScore(resp[key])
		value, ok := ParseExamScore(resp[scoreKey])
		if !ok {
			continue
		}
		score := float64(value)
		switch {
		case importance >= 8:
			data[groupBudget] = append(data[groupBudget], score)
		case importance >= 4:
			data[groupFlexible] = append(data[groupFlexible], score)
		case importance >= 1:
			data[groupPaid] = append(data[groupPaid], score)
		}
	}
	return data
}

// Use the same directions in both omnibus and pairwise tests. A fixed order
// keeps group names and pairs stable across requests.
func directionGroups(responses []map[string]string) ([]string, [][]float64) {
	byDirection := make(map[string][]float64)
	for _, r := range responses {
		d := models.NormalizeDirection(r[directionKey])
		if d == "" {
			continue
		}
		if n, ok := ParseExamScore(r[scoreKey]); ok {
			byDirection[d] = append(byDirection[d], float64(n))
		}
	}
	names := make([]string, 0, len(byDirection))
	for d := range byDirection {
		names = append(names, d)
	}
	sort.Strings(names)
	data := make([][]float64, 0, len(names))
	for _, d := range names {
		data = append(data, byDirection[d])
	}
	return names, data
}

func enoughForComparison(data [][]float64) bool {
	return len(data) > groupPaid && len(data[groupBudget]) >= 2 && len(data[groupPaid]) >= 2
}

func newRNG() *rand.Rand {
	return rand.New(rand.NewSource(time.Now().UnixNano()))
}

func flatten(groups [][]float64) []float64 {
	var all []float64
	for _, g := range groups {
		all = append(all, g...)
	}
	return all
}

// compact drops groups with fewer than two observations and returns the
// positions of the budget and paid groups inside the result (-1 if dropped).
func compact(groups [][]float64) (out [][]float64, a, b int) {
	a, b = -1, -1
	for i, g := range groups {
		if len(g) < 2 {
			continue
		}
		if i == groupBudget {
			a = len(out)
		}
		if i == groupPaid {
			b = len(out)
		}
		out = append(out, g)
	}
	return out, a, b
}

type pooledStats struct {
	means []float64
	vars  []float64
	ns    []float64
	msw   float64
	df    float64
}

func pooled(groups [][]float64) pooledStats {
	s := pooledStats{}
	ssw, total := 0.0, 0
	for _, g := range groups {
		m := Mean(g)
		s.means = append(s.means, m)
		s.vars = append(s.vars, variance(g))
		s.ns = append(s.ns, float64(len(g)))
		for _, v := range g {
			ssw += (v - m) * (v - m)
		}
		total += len(g)
	}
	s.df = float64(total - len(groups))
	if s.df > 0 {
		s.msw = ssw / s.df
	}
	return s
}

// tukeyKramerP is the Tukey HSD p-value for groups i and j.
func (s pooledStats) tukeyKramerP(i, j int) float64 {
	if s.df <= 0 || s.msw == 0 {
		return 1
	}
	se := math.Sqrt(s.msw / 2 * (1/s.ns[i] + 1/s.ns[j]))
	q := math.Abs(s.means[i]-s.means[j]) / se
	return studentizedRangeP(q, len(s.means), s.df)
}

// gamesHowellP is the Games-Howell p-value for groups i and j.
func (s pooledStats) gamesHowellP(i, j int) float64 {
	vi, vj := s.vars[i]/s.ns[i], s.vars[j]/s.ns[j]
	if vi+vj == 0 {
		return 1
	}
	q := math.Abs(s.means[i]-s.means[j]) / math.Sqrt((vi+vj)/2)
	df := (vi + vj) * (vi + vj) / (vi*vi/(s.ns[i]-1) + vj*vj/(s.ns[j]-1))
	return studentizedRangeP(q, len(s.means), df)
}

// keyPairTukeyP is the Tukey p-value for budget vs paid within the three
// groups. ok is false if either of the two groups has fewer than 2 values.
func keyPairTukeyP(groups [][]float64) (p float64, ok bool) {
	g, a, b := compact(groups)
	if a < 0 || b < 0 {
		return 1, false
	}
	s := pooled(g)
	if s.df <= 0 || s.msw <= 0 {
		return 1, false
	}
	return s.tukeyKramerP(a, b), true
}

func anovaP(groups [][]float64) float64 {
	g, _, _ := compact(groups)
	if len(g) < 2 {
		return 1
	}
	_, p := ANOVA(g...)
	return p
}

func resample(rng *rand.Rand, src, dst []float64) {
	for i := range dst {
		dst[i] = src[rng.Intn(len(src))]
	}
}

func minMax(values []float64) (lo, hi float64) {
	lo, hi = values[0], values[0]
	for _, v := range values {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	return lo, hi
}

func percentiles95(values []float64) (lo, hi float64) {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return percentile(sorted, 2.5), percentile(sorted, 97.5)
}
