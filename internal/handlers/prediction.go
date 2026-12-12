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
