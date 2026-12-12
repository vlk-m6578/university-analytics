package prediction

import "testing"

func TestBacktestPerfectlyStable(t *testing.T) {
	res := Backtest([]Specialty{{History: []YearScore{{2023, 250}, {2024, 250}, {2025, 250}}}})
	if res == nil || res.Overall.Model.MAE != 0 || res.Overall.Model.Within != 100 {
		t.Fatalf("unexpected: %+v", res)
	}
	if len(res.Years) != 2 || res.Years[0].Year != 2024 {
		t.Fatalf("years: %+v", res.Years)
	}
}

func TestBacktestUsesOnlyPast(t *testing.T) {
	// 2025 резко выше: прогноз на 2025 не должен «видеть» его.
	res := Backtest([]Specialty{{History: []YearScore{{2023, 200}, {2024, 200}, {2025, 300}}}})
	y25 := res.Years[1]
	if y25.Year != 2025 || y25.Model.Bias != -100 || y25.Naive.MAE != 100 {
		t.Fatalf("unexpected: %+v", y25)
	}
}

func TestBacktestBeatsNaiveOnNoise(t *testing.T) {
	// Шум вокруг 250: среднее по истории точнее, чем «как в прошлом году».
	res := Backtest([]Specialty{{History: []YearScore{{2023, 240}, {2024, 260}, {2025, 240}, {2026, 260}}}})
	if res.BeatsNaive <= 0 {
		t.Fatalf("expected model to beat naive, got %v", res.BeatsNaive)
	}
}

func TestBacktestNothingToCheck(t *testing.T) {
	if Backtest([]Specialty{{History: []YearScore{{2025, 250}}}}) != nil {
		t.Fatal("expected nil")
	}
}
