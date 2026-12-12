package prediction

import (
	"math"
	"sort"
)

// FirstYear — с какого года берём историю проходных баллов.
const FirstYear = 2023

// DefaultRTWeight — доля репетиционного тестирования в итоговом прогнозе
// (0.5 = простое среднее между историей и РТ).
const DefaultRTWeight = 0.5

// trendDamping гасит экстраполяцию тренда: на 2-3 точках линия шумная,
// поэтому берём только половину наклона.
const trendDamping = 0.5

// YearScore — проходной балл специальности за год.
type YearScore struct {
	Year  int     `json:"year"`
	Score float64 `json:"score"`
}

// Specialty — вход модели для одной специальности.
// RT1 и RT2 — средние баллы репетиционного тестирования (nil, пока данных нет).
type Specialty struct {
	ID         int         `json:"id"`
	University string      `json:"university"`
	Name       string      `json:"name"`
	History    []YearScore `json:"history"`
	RT1        *float64    `json:"rt1,omitempty"`
	RT2        *float64    `json:"rt2,omitempty"`
}

// Prediction — прогноз проходного балла.
type Prediction struct {
	ID         int     `json:"id"`
	University string  `json:"university"`
	Name       string  `json:"name"`
	Baseline   float64 `json:"baseline"`       // история ЦТ с учётом весов и тренда
	RTAverage  float64 `json:"rt_average"`     // (РТ1+РТ2)/2, 0 если РТ нет
	Predicted  float64 `json:"predicted"`      // итоговый прогноз
	Trend      float64 `json:"trend_per_year"` // баллов в год
	Years      int     `json:"years_used"`     // сколько лет истории использовано
	UsedRT     bool    `json:"used_rt"`        // учтено ли РТ
	Sigma      float64 `json:"sigma"`          // разброс проходного, баллов
}

// Predict считает прогноз для одной специальности.
// ok=false, если за FirstYear и позже нет ни одного года истории.
//
// Модель:
//  1. baseline = взвешенное среднее проходных с 2023 года (вес = порядковый номер
//     года, т.е. свежие годы важнее) + половина линейного тренда, сдвинутая на
//     следующий год после последнего наблюдения;
//  2. rt = (РТ1 + РТ2) / 2;
//  3. predicted = (1-w)*baseline + w*rt, w = rtWeight; без РТ predicted = baseline.
func Predict(s Specialty, rtWeight float64) (Prediction, bool) {
	hist := filterHistory(s.History)
	if len(hist) == 0 {
		return Prediction{}, false
	}

	p := Prediction{ID: s.ID, University: s.University, Name: s.Name, Years: len(hist)}
	p.Trend = slope(hist)
	p.Baseline = weightedMean(hist) + trendDamping*p.Trend*expectedShift(hist)
	p.Predicted = p.Baseline

	if s.RT1 != nil && s.RT2 != nil {
		p.RTAverage = (*s.RT1 + *s.RT2) / 2
		p.Predicted = (1-rtWeight)*p.Baseline + rtWeight*p.RTAverage
		p.UsedRT = true
	}

	p.Sigma = round1(sigma(hist))
	p.Baseline = round1(p.Baseline)
	p.RTAverage = round1(p.RTAverage)
	p.Predicted = round1(p.Predicted)
	p.Trend = round1(p.Trend)
	return p, true
}

// PredictAll считает прогнозы для всех специальностей, пропуская те, где нет истории.
// Результат отсортирован по убыванию прогноза.
func PredictAll(specs []Specialty, rtWeight float64) []Prediction {
	out := make([]Prediction, 0, len(specs))
	for _, s := range specs {
		if p, ok := Predict(s, rtWeight); ok {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Predicted > out[j].Predicted })
	return out
}

func filterHistory(h []YearScore) []YearScore {
	var res []YearScore
	for _, y := range h {
		if y.Year >= FirstYear && y.Score > 0 {
			res = append(res, y)
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Year < res[j].Year })
	return res
}

// weightedMean — среднее, где вес года равен его порядковому номеру (1, 2, 3...).
func weightedMean(h []YearScore) float64 {
	var sum, wsum float64
	for i, y := range h {
		w := float64(i + 1)
		sum += w * y.Score
		wsum += w
	}
	return sum / wsum
}

// slope — наклон МНК-прямой (баллов в год); при менее чем 3 точках тренд = 0.
func slope(h []YearScore) float64 {
	n := float64(len(h))
	if n < 3 {
		return 0
	}
	var sx, sy, sxx, sxy float64
	for _, y := range h {
		x := float64(y.Year)
		sx += x
		sy += y.Score
		sxx += x * x
		sxy += x * y.Score
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return 0
	}
	return (n*sxy - sx*sy) / den
}

// expectedShift — на сколько лет прогнозный год (последний+1) отстоит от
// «центра масс» взвешенного среднего. Через него тренд переносится от центра к прогнозу.
func expectedShift(h []YearScore) float64 {
	var yw, wsum float64
	for i, y := range h {
		w := float64(i + 1)
		yw += w * float64(y.Year)
		wsum += w
	}
	return float64(h[len(h)-1].Year+1) - yw/wsum
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

const (
	minSigma     = 5.0 // проходной редко «стоит на месте», даже если история ровная
	defaultSigma = 8.0 // когда истории мало (меньше 3 лет)
)

// sigma — стандартное отклонение годовых изменений проходного: насколько балл
// «гуляет» от года к году. Это неопределённость прогноза на следующий год.
func sigma(h []YearScore) float64 {
	if len(h) < 3 {
		return defaultSigma
	}
	d := make([]float64, 0, len(h)-1)
	for i := 1; i < len(h); i++ {
		d = append(d, h[i].Score-h[i-1].Score)
	}
	var m float64
	for _, v := range d {
		m += v
	}
	m /= float64(len(d))
	var ss float64
	for _, v := range d {
		ss += (v - m) * (v - m)
	}
	return math.Max(minSigma, math.Sqrt(ss/float64(len(d)-1)))
}
