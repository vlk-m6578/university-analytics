package prediction

import "testing"

func fp(v float64) *float64 { return &v }

func TestPredictWithoutRT(t *testing.T) {
	s := Specialty{History: []YearScore{{2023, 280}, {2024, 290}, {2025, 300}}}
	p, ok := Predict(s, DefaultRTWeight)
	if !ok || p.UsedRT {
		t.Fatalf("ok=%v usedRT=%v", ok, p.UsedRT)
	}
	// линейный рост на 10/год: прогноз должен быть выше последнего значения 300 не более чем на тренд
	if p.Trend != 10 || p.Predicted <= 290 || p.Predicted > 310 {
		t.Fatalf("unexpected prediction: %+v", p)
	}
}

func TestPredictWithRT(t *testing.T) {
	s := Specialty{
		History: []YearScore{{2024, 260}, {2025, 260}},
		RT1:     fp(240), RT2: fp(280),
	}
	p, _ := Predict(s, 0.5)
	if !p.UsedRT || p.RTAverage != 260 || p.Predicted != 260 {
		t.Fatalf("unexpected prediction: %+v", p)
	}
}

func TestIgnoresOldYearsAndEmpty(t *testing.T) {
	if _, ok := Predict(Specialty{History: []YearScore{{2021, 250}}}, 0.5); ok {
		t.Fatal("history before 2023 must be ignored")
	}
	p, _ := Predict(Specialty{History: []YearScore{{2022, 100}, {2023, 270}}}, 0.5)
	if p.Years != 1 || p.Predicted != 270 {
		t.Fatalf("unexpected prediction: %+v", p)
	}
}

func TestPredictAllSorted(t *testing.T) {
	res := PredictAll([]Specialty{
		{Name: "a", History: []YearScore{{2024, 200}}},
		{Name: "b", History: []YearScore{{2024, 300}}},
		{Name: "c"},
	}, 0.5)
	if len(res) != 2 || res[0].Name != "b" {
		t.Fatalf("unexpected: %+v", res)
	}
}
