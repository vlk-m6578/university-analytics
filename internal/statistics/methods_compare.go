package statistics

import (
	"math"
	"math/rand"
	"sort"
)

const dunnettDraws = 20000

type MethodRow struct {
	Method           string  `json:"method"`
	Found            bool    `json:"found"`
	MinP             float64 `json:"min_p"`
	SignificantCnt   int     `json:"significant_count"`
	Total            int     `json:"total"`
	KeyPairAvailable bool    `json:"key_pair_available"`
	KeyPairP         float64 `json:"key_pair_p"`
	KeyPairFound     bool    `json:"key_pair_found"`
	Note             string  `json:"note,omitempty"`
}

type MethodsCompareResult struct {
	Methods []MethodRow `json:"methods"`
}

// MethodsCompare runs ANOVA, Tukey, Games-Howell and Dunnett on the same data.
// "Found" means the method reports at least one significant difference;
// the key pair is budget vs paid. Dunnett uses the paid group as control.
func MethodsCompare(groups [][]float64) *MethodsCompareResult {
	return methodsCompare(rand.New(rand.NewSource(1)), groups)
}

func methodsCompare(rng *rand.Rand, groups [][]float64) *MethodsCompareResult {
	if !enoughForComparison(groups) {
		return nil
	}
	g, a, b := compact(groups)
	s := pooled(g)
	if s.df <= 0 || s.msw <= 0 {
		return nil
	}
	k := len(g)

	anova := anovaP(groups)
	res := &MethodsCompareResult{}
	res.Methods = append(res.Methods, MethodRow{
		Method: "ANOVA", Found: anova < alpha, MinP: anova,
		Total:          1,
		SignificantCnt: boolToInt(anova < alpha),
		Note:           "общий F-тест, без попарных сравнений",
	})

	pairwise := func(name string, p func(i, j int) float64) MethodRow {
		row := MethodRow{Method: name, MinP: 1}
		for i := 0; i < k; i++ {
			for j := i + 1; j < k; j++ {
				if name == "Games-Howell" && s.vars[i]+s.vars[j] == 0 {
					row.Note = "Пары с нулевой дисперсией обеих групп исключены."
					continue
				}
				v := p(i, j)
				row.Total++
				row.MinP = math.Min(row.MinP, v)
				if v < alpha {
					row.SignificantCnt++
				}
				if i == a && j == b || i == b && j == a {
					row.KeyPairAvailable = true
					row.KeyPairP = v
					row.KeyPairFound = v < alpha
				}
			}
		}
		row.Found = row.SignificantCnt > 0
		return row
	}
	res.Methods = append(res.Methods,
		pairwise("Tukey", s.tukeyKramerP),
		pairwise("Games-Howell", s.gamesHowellP),
		dunnett(rng, s, a, b),
	)
	return res
}

// dunnett compares every group to the control (paid) group; p-values come
// from a Monte Carlo of the max |t| under the null.
func dunnett(rng *rand.Rand, s pooledStats, treatmentKey, control int) MethodRow {
	k := len(s.means)
	row := MethodRow{Method: "Dunnett", MinP: 1, Note: "Контрольная группа оценивает важность бюджета на 1–3. Значимость оценена методом Монте-Карло."}
	if s.df <= 0 || s.msw == 0 {
		row.MinP, row.KeyPairP = 1, 1
		return row
	}

	maxT := make([]float64, dunnettDraws)
	df := int(s.df)
	for d := range maxT {
		chi := 0.0
		for i := 0; i < df; i++ {
			z := rng.NormFloat64()
			chi += z * z
		}
		sd := math.Sqrt(chi / s.df)
		x0 := rng.NormFloat64() / math.Sqrt(s.ns[control])
		m := 0.0
		for i := 0; i < k; i++ {
			if i == control {
				continue
			}
			xi := rng.NormFloat64() / math.Sqrt(s.ns[i])
			t := math.Abs(xi-x0) / (sd * math.Sqrt(1/s.ns[i]+1/s.ns[control]))
			m = math.Max(m, t)
		}
		maxT[d] = m
	}
	sort.Float64s(maxT)

	for i := 0; i < k; i++ {
		if i == control {
			continue
		}
		t := math.Abs(s.means[i]-s.means[control]) / math.Sqrt(s.msw*(1/s.ns[i]+1/s.ns[control]))
		idx := sort.SearchFloat64s(maxT, t)
		p := float64(dunnettDraws-idx+1) / float64(dunnettDraws+1)
		row.Total++
		row.MinP = math.Min(row.MinP, p)
		if p < alpha {
			row.SignificantCnt++
		}
		if i == treatmentKey {
			row.KeyPairAvailable = true
			row.KeyPairP, row.KeyPairFound = p, p < alpha
		}
	}
	row.Found = row.SignificantCnt > 0
	return row
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
