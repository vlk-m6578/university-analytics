package models

import (
	"math"
	"testing"
)

func TestParseSurvey(t *testing.T) {
	a := map[string]string{
		"  Введите сумму баллов ЦТ и ЦЭ (0-300): ":               "218",
		"Введите средний балл аттестата:":                        "7,7",
		"В каком городе Вы живете?":                              "  Могилёв  ",
		"Какой формат обучения Вам подходит?":                    "Очный (дневной)",
		"Какое IT-направление вас интересует?":                   "Data Science",
		"Какие льготы или индивидуальные достижения у вас есть?": "Золотая медаль, Спортивные разряды",
	}
	r, err := ParseSurvey(a)
	if err != nil || math.Abs(r.TotalScore()-295) > 1e-8 || r.StudyFormat != "fulltime" || r.Direction != "DataScience" || r.City != "Могилёв" || !r.Benefits.GoldMedal || !r.Benefits.FirstSportsRank {
		t.Fatalf("unexpected result %+v: %v", r, err)
	}
}

func TestSurveyValidation(t *testing.T) {
	for k, v := range map[string]string{"avg_grade": "NaN", "avg_score": "301", "budget_importance": "0", "distance_importance": "11", "direction": "wrong", "study_format": "x"} {
		a := map[string]string{"avg_score": "250", "avg_grade": "8.8", "direction": "Frontend", "study_format": "Заочный", "city": "Минск"}
		a[k] = v
		if _, err := ParseSurvey(a); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
}

func TestScoreWithRT(t *testing.T) {
	a := map[string]string{
		"avg_score": "200", "avg_grade": "8", "direction": "Frontend",
		"study_format": "Очный (дневной)", "city": "Минск",
		RT1Field: "160", RT2Field: "180",
	}
	r, err := ParseSurvey(a)
	if err != nil || !r.HasRT() {
		t.Fatalf("RT not parsed: %+v %v", r, err)
	}
	if got := r.ScoreWithRT(0.5); math.Abs(got-(0.5*200+0.5*170+80)) > 1e-8 {
		t.Errorf("weighted score %v", got)
	}
	if got := r.ScoreWithRT(0); got != r.TotalScore() {
		t.Errorf("zero weight changed score: %v", got)
	}
	a[RT2Field] = "abc"
	r, err = ParseSurvey(a)
	if err != nil || r.HasRT() || r.ScoreWithRT(0.5) != r.TotalScore() {
		t.Errorf("invalid RT must fall back to the declared score: %+v %v", r, err)
	}
}
