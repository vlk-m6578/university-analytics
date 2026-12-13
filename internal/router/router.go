package router

import (
	"github.com/gorilla/mux"
	"github.com/km/university-analytics/internal/handlers"
)

func NewRouter(h *handlers.Handler) *mux.Router {
	r := mux.NewRouter()

	r.HandleFunc("/api/form-webhook", h.FormWebhook).Methods("POST")
	r.HandleFunc("/api/stats", h.GetStats).Methods("GET")
	r.HandleFunc("/api/recommend", h.RecommendHandler).Methods("POST")
	r.HandleFunc("/api/simulation", h.GetSimulation).Methods("GET")
	r.HandleFunc("/api/simulation/extended", h.GetSimulationExtended).Methods("GET")
	r.HandleFunc("/api/prediction/pass-score", h.GetPassScorePrediction).Methods("GET")
	r.HandleFunc("/api/prediction/enrollment", h.GetEnrollmentForecast).Methods("POST")
	r.HandleFunc("/api/prediction/backtest", h.GetBacktest).Methods("GET")
	r.HandleFunc("/api/responses", h.GetResponses).Methods("GET")

	r.HandleFunc("/health", h.Health).Methods("GET", "HEAD")
	r.HandleFunc("/api/config", h.GetConfig).Methods("GET")
	r.HandleFunc("/api/catalog", h.GetCatalog).Methods("GET")
	r.HandleFunc("/api/prediction/cohort", h.GetCohort).Methods("GET")
	return r
}
