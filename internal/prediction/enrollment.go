package prediction

import (
	"math/rand"
	"sort"
)

const (
	// enrollIterations — число прогонов Монте-Карло.
	enrollIterations = 2000
	// DefaultStudentSigma — на сколько баллов итог настоящего ЦТ может отличаться
	// от балла, который школьник указал в форме (ожидания vs реальность).
	DefaultStudentSigma = 12.0
)

// Recommended — одна рекомендованная специальность с прогнозом проходного на 2027 год.
type Recommended struct {
	SpecialtyID int     `json:"specialty_id"`
	Name        string  `json:"name"`
	Threshold   float64 `json:"threshold"` // прогноз проходного
	Sigma       float64 `json:"sigma"`     // неопределённость проходного
}

// Student — участник формы, его балл и то, что мы ему посоветовали.
type Student struct {
	ID    int           `json:"id"`
	Score float64       `json:"score"` // сумма баллов, указанная в форме
	Recs  []Recommended `json:"recs"`
}

// SpecialtyOutcome — итог по специальности среди тех, кому её рекомендовали.
type SpecialtyOutcome struct {
	SpecialtyID    int     `json:"specialty_id"`
	Name           string  `json:"name"`
	Recommended    int     `json:"recommended"`     // сколько раз рекомендовали
	ExpectedPassed float64 `json:"expected_passed"` // сколько в среднем бы прошло на неё
	PassRate       float64 `json:"pass_rate"`       // ExpectedPassed / Recommended
}

// EnrollmentForecast — прогноз, сколько из рекомендованных поступит.
type EnrollmentForecast struct {
	Students       int                `json:"students"`
	ExpectedPassed float64            `json:"expected_passed"` // школьников, прошедших хотя бы на одну из рекомендованных
	Low            float64            `json:"low"`             // 10-й перцентиль
	High           float64            `json:"high"`            // 90-й перцентиль
	Share          float64            `json:"share"`           // ExpectedPassed / Students
	BySpecialty    []SpecialtyOutcome `json:"by_specialty"`
}

// ForecastEnrollment оценивает, сколько школьников реально прошло бы хотя бы на одну
// из рекомендованных специальностей.
//
// Метод — Монте-Карло. В каждом прогоне:
//  1. для каждой специальности один раз разыгрывается проходной ~ N(threshold, sigma)
//     (общий для всех школьников — поэтому «тяжёлый» год бьёт по всем сразу);
//  2. для каждого школьника разыгрывается реальный балл ~ N(score, studentSigma);
//  3. школьник проходит на специальность, если балл >= проходного.
//
// Не учитываются: конкурс по количеству мест, льготы и медали, платное обучение.
func ForecastEnrollment(students []Student, studentSigma float64) *EnrollmentForecast {
	return forecastEnrollment(rand.New(rand.NewSource(rand.Int63())), students, studentSigma)
}

func forecastEnrollment(rng *rand.Rand, students []Student, studentSigma float64) *EnrollmentForecast {
	if len(students) == 0 {
		return nil
	}
	if studentSigma <= 0 {
		studentSigma = DefaultStudentSigma
	}

	// Уникальные специальности и их параметры.
	type spec struct {
		rec    Recommended
		count  int
		passed float64
	}
	specs := map[int]*spec{}
	var ids []int
	for _, st := range students {
		for _, r := range st.Recs {
			sp, ok := specs[r.SpecialtyID]
			if !ok {
				sp = &spec{rec: r}
				specs[r.SpecialtyID] = sp
				ids = append(ids, r.SpecialtyID)
			}
			sp.count++
		}
	}
	sort.Ints(ids)

	thresholds := make(map[int]float64, len(ids))
	totals := make([]float64, enrollIterations)
	for it := 0; it < enrollIterations; it++ {
		for _, id := range ids {
			sp := specs[id]
			thresholds[id] = sp.rec.Threshold + rng.NormFloat64()*sp.rec.Sigma
		}
		passedStudents := 0
		for _, st := range students {
			actual := st.Score + rng.NormFloat64()*studentSigma
			any := false
			for _, r := range st.Recs {
				if actual >= thresholds[r.SpecialtyID] {
					specs[r.SpecialtyID].passed++
					any = true
				}
			}
			if any {
				passedStudents++
			}
		}
		totals[it] = float64(passedStudents)
	}

	res := &EnrollmentForecast{Students: len(students)}
	var sum float64
	for _, v := range totals {
		sum += v
	}
	sort.Float64s(totals)
	res.ExpectedPassed = round1(sum / enrollIterations)
	res.Low = totals[enrollIterations/10]
	res.High = totals[enrollIterations*9/10]
	res.Share = round1(res.ExpectedPassed/float64(res.Students)*1000) / 10 // в процентах

	for _, id := range ids {
		sp := specs[id]
		exp := sp.passed / enrollIterations
		res.BySpecialty = append(res.BySpecialty, SpecialtyOutcome{
			SpecialtyID:    id,
			Name:           sp.rec.Name,
			Recommended:    sp.count,
			ExpectedPassed: round1(exp),
			PassRate:       round1(exp/float64(sp.count)*1000) / 10,
		})
	}
	sort.Slice(res.BySpecialty, func(i, j int) bool {
		return res.BySpecialty[i].ExpectedPassed > res.BySpecialty[j].ExpectedPassed
	})
	return res
}
