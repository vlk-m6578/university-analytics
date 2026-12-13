package prediction

import (
	"math"
	"sort"
)

// withinTolerance — порог «почти угадали» для доли точных прогнозов, баллов.
const withinTolerance = 10.0

// ErrorStats — метрики ошибки прогноза (прогноз - факт).
type ErrorStats struct {
	N      int     `json:"n"`
	MAE    float64 `json:"mae"`       // средняя абсолютная ошибка
	RMSE   float64 `json:"rmse"`      // корень из среднего квадрата ошибки
	Bias   float64 `json:"bias"`      // средняя ошибка со знаком: >0 — завышаем
	Within float64 `json:"within_10"` // доля прогнозов с ошибкой не больше 10 баллов, %
}

// YearBacktest — результат для одного прогнозируемого года.
type YearBacktest struct {
	Year  int        `json:"year"`
	Model ErrorStats `json:"model"`
	Naive ErrorStats `json:"naive_last_year"` // «как в прошлом году»
	Mean  ErrorStats `json:"plain_mean"`      // простое среднее прошлых лет
}

// BacktestResult — сводка по всем годам и по всем вместе.
type BacktestResult struct {
	Years   []YearBacktest `json:"years"`
	Overall YearBacktest   `json:"overall"` // Year = 0
	// BeatsNaive — улучшение MAE модели относительно наивного прогноза, % (>0 — модель лучше).
	BeatsNaive float64 `json:"beats_naive_pct"`
}

// Backtest прогнозирует каждый год, у которого есть хотя бы один предыдущий год
// истории (с FirstYear), используя только данные до него, и сравнивает с фактом.
// РТ не используется: исторических РТ нет, проверяется базовая часть модели.
// Возвращает nil, если проверить нечего.
func Backtest(specs []Specialty) *BacktestResult {
	type errs struct{ model, naive, mean []float64 }
	perYear := map[int]*errs{}
	all := &errs{}

	for _, s := range specs {
		hist := filterHistory(s.History)
		for i := 1; i < len(hist); i++ {
			past, actual := hist[:i], hist[i]
			p, ok := PredictFor(Specialty{History: past}, actual.Year, Weighted, 0)
			if !ok {
				continue
			}
			e := perYear[actual.Year]
			if e == nil {
				e = &errs{}
				perYear[actual.Year] = e
			}
			m := p.Predicted - actual.Score
			n := past[len(past)-1].Score - actual.Score
			a := plainMean(past) - actual.Score
			e.model, e.naive, e.mean = append(e.model, m), append(e.naive, n), append(e.mean, a)
			all.model, all.naive, all.mean = append(all.model, m), append(all.naive, n), append(all.mean, a)
		}
	}
	if len(all.model) == 0 {
		return nil
	}

	build := func(year int, e *errs) YearBacktest {
		return YearBacktest{Year: year, Model: stats(e.model), Naive: stats(e.naive), Mean: stats(e.mean)}
	}

	res := &BacktestResult{Overall: build(0, all)}
	years := make([]int, 0, len(perYear))
	for y := range perYear {
		years = append(years, y)
	}
	sort.Ints(years)
	for _, y := range years {
		res.Years = append(res.Years, build(y, perYear[y]))
	}
	if res.Overall.Naive.MAE > 0 {
		res.BeatsNaive = round1((1 - res.Overall.Model.MAE/res.Overall.Naive.MAE) * 100)
	}
	return res
}

func plainMean(h []YearScore) float64 {
	var s float64
	for _, y := range h {
		s += y.Score
	}
	return s / float64(len(h))
}

func stats(e []float64) ErrorStats {
	st := ErrorStats{N: len(e)}
	if len(e) == 0 {
		return st
	}
	var abs, sq, sum float64
	within := 0
	for _, v := range e {
		abs += math.Abs(v)
		sq += v * v
		sum += v
		if math.Abs(v) <= withinTolerance {
			within++
		}
	}
	n := float64(len(e))
	st.MAE = round1(abs / n)
	st.RMSE = round1(math.Sqrt(sq / n))
	st.Bias = round1(sum / n)
	st.Within = round1(float64(within) / n * 100)
	return st
}
