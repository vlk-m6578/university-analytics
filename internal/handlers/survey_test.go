package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/km/university-analytics/internal/models"
	"github.com/km/university-analytics/internal/recommender"
	"github.com/km/university-analytics/internal/repository"
	"github.com/km/university-analytics/pkg/config"
)

type testSurveys struct {
	key  string
	data map[string]string
}

func (s *testSurveys) SaveFormResponse(ctx context.Context, key string, a map[string]string, ts time.Time) (int, error) {
	if key == s.key && s.data["В каком городе Вы живёте?"] != a["В каком городе Вы живёте?"] {
		return 0, repository.ErrEventConflict
	}
	s.key, s.data = key, a
	return 23, nil
}
func (s *testSurveys) GetWebhookResponse(ctx context.Context, id int) (map[string]string, string, error) {
	if id != 23 {
		return nil, "", sql.ErrNoRows
	}
	return s.data, s.key, nil
}
func (s *testSurveys) GetSpecialtiesByDirection(ctx context.Context, d string) ([]models.Specialty, error) {
	return nil, nil
}
func (s *testSurveys) GetCityCoordinates(ctx context.Context, c string) (float64, float64, error) {
	return 53.9, 27.56, nil
}
func callSurvey(fn http.HandlerFunc, body, secret string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("X-Webhook-Secret", secret)
	w := httptest.NewRecorder()
	fn(w, r)
	return w
}

const sampleForm = `{"timestamp":"2026-03-26T14:09:10+03:00","rowNumber":4,"answers":{"avg_score":[232],"avg_grade":"8,5","city":"Минск","direction":"Frontend","study_format":"Очный (дневной)","secret_note":"PRIVATE"}}`

func TestWebhookAndPersonalRecommendation(t *testing.T) {
	db := &testSurveys{}
	h := &Handler{surveys: db, Cfg: &config.Config{WebhookSecret: "test-secret"}, Recommender: recommender.NewRecommender(db)}
	submit := func(body string) *httptest.ResponseRecorder { return callSurvey(h.FormWebhook, body, "test-secret") }
	w := submit(sampleForm)
	if w.Code != 200 {
		t.Fatalf("submit: %d %s", w.Code, w.Body.String())
	}
	if retry := submit(sampleForm); retry.Body.String() != w.Body.String() {
		t.Fatalf("retry: %s", retry.Body.String())
	}
	if clash := submit(strings.Replace(sampleForm, "Минск", "Брест", 1)); clash.Code != 409 {
		t.Fatalf("clash %v", clash)
	}
	var reply struct {
		ID    int    `json:"id"`
		Token string `json:"response_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.ID != 23 || reply.Token == "" {
		t.Fatalf("reply %v: %v", reply, err)
	}
	for _, test := range []struct {
		token string
		want  int
	}{{reply.Token, 200}, {reply.Token + "x", 401}, {"23", 401}} {
		r := callSurvey(h.RecommendHandler, `{"response_token":"`+test.token+`"}`, "")
		if r.Code != test.want || strings.Contains(r.Body.String(), "PRIVATE") {
			t.Fatalf("token: %d %s", r.Code, r.Body.String())
		}
	}
}

func TestSurveyValidationHTTP(t *testing.T) {
	db := &testSurveys{}
	h := &Handler{surveys: db, Cfg: &config.Config{WebhookSecret: "secret"}, Recommender: recommender.NewRecommender(db)}
	if w := callSurvey(h.FormWebhook, sampleForm, ""); w.Code != 401 {
		t.Errorf("unauthenticated: %d", w.Code)
	}
	for _, bad := range []string{"{}", sampleForm + "{}", strings.Replace(sampleForm, "2026-03", "bad", 1), strings.Replace(sampleForm, "232", "302", 1)} {
		if w := callSurvey(h.FormWebhook, bad, "secret"); w.Code != 400 {
			t.Errorf("bad webhook: %d", w.Code)
		}
	}
	if db.key != "" {
		t.Error("unexpected write")
	}
	for _, bad := range []string{"{}", `{"avg_grade":7}`, `{"avg_score":301,"avg_grade":9}`} {
		if w := callSurvey(h.RecommendHandler, bad, ""); w.Code != 400 {
			t.Errorf("bad profile: %d", w.Code)
		}
	}
	const valid = `{"avg_score":230,"avg_grade":8.5,"study_format":"parttime","direction":"Backend","city":"Гродно","benefits":{"gold_medal":true},"distance_importance":3,"budget_importance":5,"dormitory_importance":9}`
	w := callSurvey(h.RecommendHandler, valid, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"total_score":315`) {
		t.Fatalf("manual: %d %s", w.Code, w.Body.String())
	}
	if db.key != "" {
		t.Error("manual profile was stored")
	}
}
