package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/km/university-analytics/internal/prediction"
)

// GetPassScorePrediction возвращает прогноз проходного балла.
// Параметры: year (год РТ, по умолчанию текущий), rt_weight (0..1, по умолчанию 0.5).
func (h *Handler) GetPassScorePrediction(w http.ResponseWriter, r *http.Request) {
	year := time.Now().Year()
	if v := r.URL.Query().Get("year"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			year = n
		}
	}
	rtWeight := prediction.DefaultRTWeight
	if v := r.URL.Query().Get("rt_weight"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			rtWeight = f
		}
	}

	specs, err := h.Repo.GetPredictionInput(year)
	if err != nil {
		log.Printf("Error reading prediction input: %v", err)
		http.Error(w, "Failed to get data", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"year":        year,
		"rt_weight":   rtWeight,
		"predictions": prediction.PredictAll(specs, rtWeight),
	})
}

type enrollmentRequest struct {
	Year         int                  `json:"year"`
	RTWeight     *float64             `json:"rt_weight"`
	StudentSigma float64              `json:"student_sigma"`
	Students     []prediction.Student `json:"students"`
}

// GetEnrollmentForecast прогнозирует, сколько из рекомендованных школьников прошло бы
// на рекомендованные специальности. Проходной берётся из модели прогноза, если у
// рекомендации не задан threshold.
func (h *Handler) GetEnrollmentForecast(w http.ResponseWriter, r *http.Request) {
	req := enrollmentRequest{Year: 2027}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	rtWeight := prediction.DefaultRTWeight
	if req.RTWeight != nil && *req.RTWeight >= 0 && *req.RTWeight <= 1 {
		rtWeight = *req.RTWeight
	}

	specs, err := h.Repo.GetPredictionInput(req.Year)
	if err != nil {
		log.Printf("Error reading prediction input: %v", err)
		http.Error(w, "Failed to get data", http.StatusInternalServerError)
		return
	}
	preds := map[int]prediction.Prediction{}
	for _, p := range prediction.PredictAll(specs, rtWeight) {
		preds[p.ID] = p
	}

	// Рекомендации без известного проходного отбрасываем и сообщаем о них.
	var skipped []int
	for i := range req.Students {
		kept := req.Students[i].Recs[:0]
		for _, rec := range req.Students[i].Recs {
			if p, ok := preds[rec.SpecialtyID]; ok {
				if rec.Threshold == 0 {
					rec.Threshold = p.Predicted
				}
				if rec.Sigma == 0 {
					rec.Sigma = p.Sigma
				}
				if rec.Name == "" {
					rec.Name = p.Name
				}
			}
			if rec.Threshold == 0 {
				skipped = append(skipped, rec.SpecialtyID)
				continue
			}
			if rec.Sigma == 0 {
				rec.Sigma = 8
			}
			kept = append(kept, rec)
		}
		req.Students[i].Recs = kept
	}

	forecast := prediction.ForecastEnrollment(req.Students, req.StudentSigma)
	if forecast == nil {
		http.Error(w, "No students", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"year":                  req.Year,
		"forecast":              forecast,
		"skipped_specialty_ids": skipped,
	})
}

// GetBacktest проверяет модель прогноза на прошлых годах: прогноз по данным до года Y
// сравнивается с фактическим проходным Y.
func (h *Handler) GetBacktest(w http.ResponseWriter, r *http.Request) {
	specs, err := h.Repo.GetPredictionInput(time.Now().Year())
	if err != nil {
		log.Printf("Error reading prediction input: %v", err)
		http.Error(w, "Failed to get data", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	res := prediction.Backtest(specs)
	if res == nil {
		json.NewEncoder(w).Encode(map[string]string{"message": "not enough history"})
		return
	}
	json.NewEncoder(w).Encode(res)
}
