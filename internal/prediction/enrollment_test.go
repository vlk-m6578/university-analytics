package prediction

import (
	"math/rand"
	"testing"
)

func TestForecastEnrollmentExtremes(t *testing.T) {
	rec := Recommended{SpecialtyID: 1, Name: "x", Threshold: 200, Sigma: 5}
	students := []Student{
		{ID: 1, Score: 300, Recs: []Recommended{rec}}, // проходит всегда
		{ID: 2, Score: 100, Recs: []Recommended{rec}}, // не проходит никогда
	}
	f := forecastEnrollment(rand.New(rand.NewSource(1)), students, 10)
	if f.ExpectedPassed != 1 || f.Share != 50 {
		t.Fatalf("unexpected: %+v", f)
	}
	if f.BySpecialty[0].Recommended != 2 || f.BySpecialty[0].PassRate != 50 {
		t.Fatalf("unexpected: %+v", f.BySpecialty)
	}
}

func TestForecastEnrollmentBorderline(t *testing.T) {
	rec := Recommended{SpecialtyID: 1, Threshold: 250, Sigma: 5}
	f := forecastEnrollment(rand.New(rand.NewSource(1)),
		[]Student{{Score: 250, Recs: []Recommended{rec}}}, 10)
	if f.ExpectedPassed < 0.4 || f.ExpectedPassed > 0.6 {
		t.Fatalf("score == threshold should give ~50%%, got %v", f.ExpectedPassed)
	}
}

func TestMoreRecsNeverHurt(t *testing.T) {
	a := Recommended{SpecialtyID: 1, Threshold: 260, Sigma: 5}
	b := Recommended{SpecialtyID: 2, Threshold: 230, Sigma: 5}
	one := forecastEnrollment(rand.New(rand.NewSource(1)), []Student{{Score: 245, Recs: []Recommended{a}}}, 10)
	two := forecastEnrollment(rand.New(rand.NewSource(1)), []Student{{Score: 245, Recs: []Recommended{a, b}}}, 10)
	if two.ExpectedPassed <= one.ExpectedPassed {
		t.Fatalf("one=%v two=%v", one.ExpectedPassed, two.ExpectedPassed)
	}
}

func TestForecastEnrollmentEmpty(t *testing.T) {
	if ForecastEnrollment(nil, 0) != nil {
		t.Fatal("expected nil")
	}
}
