package prediction

import (
	"reflect"
	"testing"
)

func TestForecastCutoffAndRTYear(t *testing.T) {
	spec := Specialty{ID: 163, History: []YearScore{{2026, 1}, {2024, 384}, {2025, 387}, {2023, 379}, {2027, 400}},
		RTYear: 2026, RT1: fp(374.9), RT2: fp(386.2), Synthetic: true}
	p, ok := PredictFor(spec, 2026, Weighted, 0)
	if !ok || p.UsedRT || p.Baseline != 388 || p.Predicted != 388 || p.Years != 3 || p.LastYear != 2025 {
		t.Fatalf("incorrect cutoff %+v", p)
	}
	spec.History[0].Score = 388
	with, ok := PredictFor(spec, 2026, Weighted, .5)
	if !ok || !with.Synthetic || with.RTAverage != 380.55 || with.Predicted != 384.3 || with.Low > with.Predicted || with.High < with.Predicted {
		t.Fatalf("RT blend %+v", with)
	}
	next, _ := PredictFor(spec, 2027, Last, .5)
	if next.Predicted != 388 || next.Years != 4 || next.UsedRT {
		t.Fatalf("RT leaked across years %+v", next)
	}
	spec.RT2 = nil
	m, _ := PredictFor(spec, 2026, Mean, 1)
	if m.UsedRT || m.Predicted != 383.3 {
		t.Fatalf("incomplete pair %+v", m)
	}
	if _, ok := PredictFor(spec, 2023, Mean, 0); ok {
		t.Fatal("no prior observation")
	}
}

func TestForecastHorizonAndLimits(t *testing.T) {
	s := Specialty{History: []YearScore{{2023, 280}, {2024, 290}, {2025, 300}}}
	near, _ := PredictFor(s, 2026, Weighted, 0)
	far, _ := PredictFor(s, 2027, Weighted, 0)
	if far.Predicted != near.Predicted+5 || far.Sigma <= near.Sigma {
		t.Fatalf("horizon not respected %+v %+v", near, far)
	}
	s.History = []YearScore{{2023, 3}, {2024, 395}, {2025, 400}}
	p, _ := PredictFor(s, 2027, Weighted, 0)
	if p.Predicted != 400 || p.High > 400 || p.Low < 0 {
		t.Fatalf("out of range %+v", p)
	}
}

func TestCohortDenominatorSharedUniversitiesAndTies(t *testing.T) {
	a := Recommended{SpecialtyID: 11, UniversityID: 1, Threshold: 300, Sigma: 5}
	b := Recommended{SpecialtyID: 12, UniversityID: 1, Threshold: 285, Sigma: 8}
	c := Recommended{SpecialtyID: 13, UniversityID: 2, Threshold: 300, Sigma: 5}
	group := []Student{
		{ID: 1, Score: 300, Recs: []Recommended{a, b, c, a}},
		{ID: 2, Score: 295, Recs: []Recommended{a, b}},
		{ID: 3, Score: 110, Recs: []Recommended{a}},
		{ID: 4, Score: 400},
	}
	f := ForecastEnrollment(group, 0)
	if f.Students != 3 || f.Direct != 2 || f.DirectShare != 66.7 || f.BySpecialty[0].Recommended != 3 || f.BySpecialty[0].Direct != 1 || f.Scores[6] != 1 {
		t.Fatalf("cohort %+v", f)
	}
	if len(f.ByUniversity) != 2 || f.ByUniversity[0].Recommended != 3 || f.ByUniversity[0].Direct != 2 || f.ByUniversity[1].Direct != 1 {
		t.Fatalf("universities %+v", f.ByUniversity)
	}
	if !reflect.DeepEqual(f, ForecastEnrollment(group, 0)) {
		t.Fatal("results must be repeatable")
	}
	if ForecastEnrollment(group[3:], 0) != nil {
		t.Fatal("no known choices should not report zero percent")
	}
}
