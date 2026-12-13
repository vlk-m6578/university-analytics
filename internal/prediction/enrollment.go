package prediction

import (
	"math/rand"
	"sort"
)

const (
	enrollIterations    = 2000
	DefaultStudentSigma = 12.0
	EnrollmentSeed      = 2026
)

type Recommended struct {
	SpecialtyID  int     `json:"specialty_id"`
	UniversityID int     `json:"university_id,omitempty"`
	University   string  `json:"university,omitempty"`
	Name         string  `json:"name"`
	StudyFormat  string  `json:"study_format,omitempty"`
	Threshold    float64 `json:"threshold"`
	Sigma        float64 `json:"sigma"`
}
type Student struct {
	ID    int           `json:"id"`
	Score float64       `json:"score"`
	Recs  []Recommended `json:"recs"`
}

type SpecialtyOutcome struct {
	SpecialtyID    int     `json:"specialty_id,omitempty"`
	UniversityID   int     `json:"university_id,omitempty"`
	University     string  `json:"university,omitempty"`
	Name           string  `json:"name"`
	StudyFormat    string  `json:"study_format,omitempty"`
	Recommended    int     `json:"recommended"`
	Direct         int     `json:"direct_passed"`
	DirectShare    float64 `json:"direct_share"`
	ExpectedPassed float64 `json:"expected_passed"`
	PassRate       float64 `json:"pass_rate"`
}
type EnrollmentForecast struct {
	Students       int                `json:"students"`
	Direct         int                `json:"direct_passed"`
	DirectShare    float64            `json:"direct_share"`
	ExpectedPassed float64            `json:"expected_passed"`
	Low            float64            `json:"low"`
	High           float64            `json:"high"`
	Share          float64            `json:"share"`
	BySpecialty    []SpecialtyOutcome `json:"by_specialty"`
	ByUniversity   []SpecialtyOutcome `json:"by_university"`
	Scores         [8]int             `json:"score_counts"`
	Iterations     int                `json:"iterations"`
	Seed           int                `json:"seed"`
}

// The same seed makes scenario comparisons repeatable.
func ForecastEnrollment(students []Student, studentSigma float64) *EnrollmentForecast {
	f := forecastEnrollment(rand.New(rand.NewSource(EnrollmentSeed)), students, studentSigma)
	if f != nil {
		f.Seed = EnrollmentSeed
	}
	return f
}

type counter struct {
	SpecialtyOutcome
	lastTrial              int
	passed                 int
	threshold, sigma, draw float64
	parent                 *counter
}

// A trial number identifies one student in one Monte Carlo draw.
func (c *counter) hit(trial int) {
	if c.lastTrial == trial {
		return
	}
	c.lastTrial = trial
	c.passed++
	if c.parent != nil {
		c.parent.hit(trial)
	}
}

func outcomes(groups []*counter) []SpecialtyOutcome {
	out := make([]SpecialtyOutcome, 0, len(groups))
	for _, g := range groups {
		expected := float64(g.passed) / enrollIterations
		g.ExpectedPassed = round1(expected)
		g.DirectShare = round1(100 * float64(g.Direct) / float64(g.Recommended))
		g.PassRate = round1(100 * expected / float64(g.Recommended))
		out = append(out, g.SpecialtyOutcome)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Recommended > out[j].Recommended })
	return out
}

// Each draw uses one threshold per program and one score per student.
// A student passing several programs counts once per university and once overall.
func forecastEnrollment(rng *rand.Rand, students []Student, studentSigma float64) *EnrollmentForecast {
	if studentSigma <= 0 {
		studentSigma = DefaultStudentSigma
	}
	type candidate struct {
		score   float64
		choices []*counter
	}
	var eligible []candidate
	seen := map[int]bool{}
	bySpec, byUni := map[int]*counter{}, map[int]*counter{}
	var specs, universities []*counter
	res := &EnrollmentForecast{Iterations: enrollIterations}
	for _, st := range students {
		if len(st.Recs) == 0 || st.ID != 0 && seen[st.ID] {
			continue
		}
		seen[st.ID] = true
		c := candidate{score: st.Score}
		chosen := map[int]bool{}
		passed := false
		for _, rec := range st.Recs {
			if chosen[rec.SpecialtyID] {
				continue
			}
			chosen[rec.SpecialtyID] = true
			sp := bySpec[rec.SpecialtyID]
			if sp == nil {
				u := byUni[rec.UniversityID]
				if u == nil && rec.UniversityID > 0 {
					u = &counter{SpecialtyOutcome: SpecialtyOutcome{UniversityID: rec.UniversityID, Name: rec.University}}
					byUni[rec.UniversityID] = u
					universities = append(universities, u)
				}
				sp = &counter{
					parent: u, threshold: rec.Threshold, sigma: rec.Sigma,
					SpecialtyOutcome: SpecialtyOutcome{
						SpecialtyID: rec.SpecialtyID, UniversityID: rec.UniversityID,
						University: rec.University, Name: rec.Name, StudyFormat: rec.StudyFormat,
					},
				}
				bySpec[rec.SpecialtyID] = sp
				specs = append(specs, sp)
			}
			c.choices = append(c.choices, sp)
		}
		// For direct comparison only the lowest threshold per university matters.
		universitiesSeen := map[*counter]bool{}
		for _, sp := range c.choices {
			sp.Recommended++
			hit := st.Score >= sp.threshold
			if hit {
				sp.Direct++
				passed = true
			}
			if sp.parent != nil {
				universitiesSeen[sp.parent] = universitiesSeen[sp.parent] || hit
			}
		}
		for u, hit := range universitiesSeen {
			u.Recommended++
			if hit {
				u.Direct++
			}
		}
		if passed {
			res.Direct++
		}
		res.Scores[min(7, max(0, int(st.Score/50)))]++
		eligible = append(eligible, c)
	}
	res.Students = len(eligible)
	if res.Students == 0 {
		return nil
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].SpecialtyID < specs[j].SpecialtyID })
	totals := make([]int, enrollIterations)
	sum := 0
	for it := range totals {
		for _, sp := range specs {
			sp.draw = limit(sp.threshold + rng.NormFloat64()*sp.sigma)
		}
		for i, st := range eligible {
			actual := limit(st.score + rng.NormFloat64()*studentSigma)
			any := false
			for _, sp := range st.choices {
				if actual >= sp.draw {
					sp.hit(it*res.Students + i + 1)
					any = true
				}
			}
			if any {
				totals[it]++
			}
		}
		sum += totals[it]
	}
	sort.Ints(totals)
	expected := float64(sum) / enrollIterations
	res.ExpectedPassed = round1(expected)
	res.Low = float64(totals[enrollIterations/10])
	res.High = float64(totals[enrollIterations*9/10])
	res.Share = round1(100 * expected / float64(res.Students))
	res.DirectShare = round1(100 * float64(res.Direct) / float64(res.Students))
	res.BySpecialty = outcomes(specs)
	res.ByUniversity = outcomes(universities)
	return res
}
