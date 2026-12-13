package handlers

import (
	"github.com/km/university-analytics/internal/prediction"
	"net/http/httptest"
	"testing"
)

func TestQueryBounds(t *testing.T) {
	for _, q := range []string{"year=2023", "year=2028", "year=2026&year=2025", "rt_weight=NaN", "rt_weight=-1", "rt_weight=1.1", "method=bogus", "delta=51", "university_id=-2", "scope=all", "year=foo", "unknown=true"} {
		if _, err := parseOptions(httptest.NewRequest("GET", "/?"+q, nil)); err == nil {
			t.Errorf("accepted %q", q)
		}
	}
	o, err := parseOptions(httptest.NewRequest("GET", "/", nil))
	if err != nil || o.Year != 2026 || o.Method != prediction.Weighted || o.Weight != .5 {
		t.Fatalf("defaults %+v", o)
	}
}
func TestParticipantValidation(t *testing.T) {
	score := 0.
	rec := prediction.Recommended{SpecialtyID: 12, Threshold: 250, Sigma: 8}
	first := participant{ID: 1, Score: &score, Recs: []prediction.Recommended{rec, rec}}
	missing := participant{ID: 2, Score: &score, Recs: []prediction.Recommended{{SpecialtyID: 99, Threshold: 123}, {SpecialtyID: 99}}}
	allowed := map[int]prediction.Recommended{12: {SpecialtyID: 12, StudyFormat: "fulltime"}}
	group, skipped, err := resolveStudents([]participant{first, missing}, allowed)
	if err != nil || len(group) != 1 || len(group[0].Recs) != 1 || len(skipped) != 1 || skipped[0] != 99 {
		t.Fatalf("unexpected result %+v %v %v", group, skipped, err)
	}
	for _, rows := range [][]participant{{first, first}, {{ID: 1}}, {first, {Score: &score, Recs: []prediction.Recommended{{SpecialtyID: 12, Threshold: 300}}}}} {
		if _, _, err := resolveStudents(rows, allowed); err == nil {
			t.Errorf("accepted invalid student %+v", rows)
		}
	}
}
func TestAggregateMissingValuesAndCache(t *testing.T) {
	rows := []map[string]string{{"Введите сумму баллов ЦТ и ЦЭ (0-300):": "0", "Ваш пол?": "private answer"}, {"Ваш возраст?": "bad"}}
	s := summary(rows)
	if *s["mean_score"].(*float64) != 0 || s["mean_age"].(*float64) != nil || s["gender"].([]bucket)[0].Name != "Другое" {
		t.Fatalf("invalid aggregate %+v", s)
	}
	c := &simulationCache{}
	calls := 0
	fn := func() any { calls++; return calls }
	c.read(rows, fn)
	c.read(rows, fn)
	rows[0]["Ваш возраст?"] = "20"
	c.read(rows, fn)
	if calls != 2 {
		t.Fatalf("cache misses: %d", calls)
	}
}
