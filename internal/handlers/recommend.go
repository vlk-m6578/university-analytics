package handlers

import (
	"crypto/hmac"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/km/university-analytics/internal/models"
)

type recommendationInput struct {
	Token               string           `json:"response_token"`
	Answers             map[string]any   `json:"answers"`
	AvgScore            *float64         `json:"avg_score"`
	AvgGrade            *float64         `json:"avg_grade"`
	City                string           `json:"city"`
	Direction           string           `json:"direction"`
	StudyFormat         string           `json:"study_format"`
	BudgetImportance    *int             `json:"budget_importance"`
	DormitoryImportance *int             `json:"dormitory_importance"`
	DistanceImportance  *int             `json:"distance_importance"`
	Benefits            *models.Benefits `json:"benefits"`
}

func (input recommendationInput) profile() (models.RecommendRequest, error) {
	a, err := surveyStrings(input.Answers)
	if err != nil {
		return models.RecommendRequest{}, err
	}
	if input.AvgScore != nil {
		a["avg_score"] = strconv.FormatFloat(*input.AvgScore, 'f', -1, 64)
	}
	if input.AvgGrade != nil {
		a["avg_grade"] = strconv.FormatFloat(*input.AvgGrade, 'f', -1, 64)
	}
	if input.City != "" {
		a["city"] = input.City
	}
	if input.Direction != "" {
		a["direction"] = input.Direction
	}
	if input.StudyFormat != "" {
		a["study_format"] = input.StudyFormat
	}
	for k, v := range map[string]*int{"budget_importance": input.BudgetImportance, "dormitory_importance": input.DormitoryImportance, "distance_importance": input.DistanceImportance} {
		if v != nil {
			a[k] = strconv.Itoa(*v)
		}
	}
	req, err := models.ParseSurvey(a)
	if input.Benefits != nil {
		req.Benefits = *input.Benefits
	}
	return req, err
}

func (h *Handler) RecommendHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		surveyError(w, 405, "Ожидается POST")
		return
	}
	var input recommendationInput
	if !readSurveyJSON(w, r, &input) {
		return
	}
	var req models.RecommendRequest
	var err error
	if input.Token != "" {
		prefix, _, ok := strings.Cut(input.Token, ".")
		id, parseErr := strconv.Atoi(prefix)
		if h.Cfg.WebhookSecret == "" || len(input.Token) > 80 || !ok || parseErr != nil || id <= 0 {
			surveyError(w, 401, "Недействительный токен анкеты")
			return
		}
		a, key, fetchErr := h.surveys.GetWebhookResponse(r.Context(), id)
		if fetchErr != nil && !errors.Is(fetchErr, sql.ErrNoRows) {
			surveyError(w, 500, "Не удалось прочитать анкету")
			return
		}
		if fetchErr != nil || !hmac.Equal([]byte(input.Token), []byte(h.responseToken(id, key))) {
			surveyError(w, 401, "Недействительный токен анкеты")
			return
		}
		req, err = models.ParseSurvey(a)
	} else {
		req, err = input.profile()
	}
	if err != nil {
		surveyError(w, 400, err.Error())
		return
	}
	results, err := h.Recommender.Recommend(r.Context(), req)
	if err != nil {
		surveyError(w, 500, "Не удалось подобрать специальности")
		return
	}
	surveyReply(w, 200, results)
}
