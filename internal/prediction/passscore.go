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
	UniversityID int         `json:"university_id"`
	Direction    string      `json:"direction"`
	StudyFormat  string      `json:"study_format"`
	Synthetic    bool        `json:"synthetic_rt"`
	RTYear       int         `json:"rt_year"`
	ID           int         `json:"id"`
	University   string      `json:"university"`
	Name         string      `json:"name"`
	History      []YearScore `json:"history"`
	RT1          *float64    `json:"rt1,omitempty"`
	RT2          *float64    `json:"rt2,omitempty"`
}

// Prediction — прогноз проходного балла.
type Prediction struct {
	UniversityID int     `json:"university_id"`
	StudyFormat  string  `json:"study_format"`
	Direction    string  `json:"direction"`
	Method       string  `json:"method"`
	LastYear     int     `json:"last_year"`
	Synthetic    bool    `json:"synthetic_rt"`
	Low          float64 `json:"low"`
	High         float64 `json:"high"`
	ID           int     `json:"id"`
	University   string  `json:"university"`
	Name         string  `json:"name"`
	Baseline     float64 `json:"baseline"`       // история ЦТ с учётом весов и тренда
	RTAverage    float64 `json:"rt_average"`     // (РТ1+РТ2)/2, 0 если РТ нет
	Predicted    float64 `json:"predicted"`      // итоговый прогноз
	Trend        float64 `json:"trend_per_year"` // баллов в год
	Years        int     `json:"years_used"`     // сколько лет истории использовано
	UsedRT       bool    `json:"used_rt"`        // учтено ли РТ
	Sigma        float64 `json:"sigma"`          // разброс проходного, баллов
}

const (
	Weighted = "weighted"
	Mean     = "mean"
	Last     = "last"
)

// Predict retains the original next-observation interface.
func Predict(s Specialty, rtWeight float64) (Prediction, bool) {
	hist := filterHistory(s.History)
	if len(hist) == 0 {
		return Prediction{}, false
	}
	return PredictFor(s, hist[len(hist)-1].Year+1, Weighted, rtWeight)
}

func limit(score float64) float64 { return math.Min(400, math.Max(0, score)) }

// PredictFor never uses a result of the target admission campaign or a later one.
// The interval is a normal-model scenario, not an empirically calibrated guarantee.
func PredictFor(s Specialty, year int, method string, rtWeight float64) (Prediction, bool) {
	if !(rtWeight >= 0 && rtWeight <= 1) {
		return Prediction{}, false
	}
	hist := filterHistory(s.History)
	hist = hist[:sort.Search(len(hist), func(i int) bool { return hist[i].Year >= year })]
	if len(hist) == 0 {
		return Prediction{}, false
	}
	last := hist[len(hist)-1]
	p := Prediction{ID: s.ID, University: s.University, Name: s.Name, UniversityID: s.UniversityID, Direction: s.Direction, StudyFormat: s.StudyFormat,
		Years: len(hist), LastYear: last.Year, Method: method, Trend: slope(hist)}
	switch method {
	case Weighted:
		p.Baseline = weightedMean(hist) + trendDamping*p.Trend*expectedShift(hist, year)
	case Mean:
		p.Baseline = plainMean(hist)
	case Last:
		p.Baseline = last.Score
	default:
		return Prediction{}, false
	}
	p.Baseline = limit(p.Baseline)
	p.Predicted = p.Baseline
	if (s.RTYear == 0 || s.RTYear == year) && validRT(s.RT1) && validRT(s.RT2) {
		p.RTAverage = (*s.RT1 + *s.RT2) / 2
		p.Predicted = (1-rtWeight)*p.Baseline + rtWeight*p.RTAverage
		p.UsedRT = rtWeight > 0
		p.Synthetic = s.Synthetic && p.UsedRT
	}
	spread := sigma(hist) * math.Sqrt(float64(year-last.Year))
	p.Low = round1(limit(p.Predicted - 1.2815515655*spread))
	p.High = round1(limit(p.Predicted + 1.2815515655*spread))
	p.Sigma = round1(spread)
	p.Baseline = round1(p.Baseline)
	p.RTAverage = math.Round(p.RTAverage*100) / 100
	p.Predicted = round1(p.Predicted)
	p.Trend = round1(p.Trend)
	return p, true
}

func validRT(v *float64) bool { return v != nil && *v >= 0 && *v <= 400 }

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
		if y.Year >= FirstYear && y.Score > 0 && y.Score <= 400 {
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

// expectedShift — на сколько лет прогнозный год отстоит от
// «центра масс» взвешенного среднего. Через него тренд переносится от центра к прогнозу.
func expectedShift(h []YearScore, target int) float64 {
	var yw, wsum float64
	for i, y := range h {
		w := float64(i + 1)
		yw += w * float64(y.Year)
		wsum += w
	}
	return float64(target) - yw/wsum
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
		if gap := h[i].Year - h[i-1].Year; gap > 0 {
			d = append(d, (h[i].Score-h[i-1].Score)/float64(gap))
		}
	}
	if len(d) < 2 {
		return defaultSigma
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
