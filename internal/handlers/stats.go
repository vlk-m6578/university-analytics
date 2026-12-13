package handlers

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"sync"

	"github.com/km/university-analytics/internal/statistics"
)

func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Repo.GetFormResponsesAsMaps(h.Cfg.Demo)
	if err != nil {
		unavailable(w, err)
		return
	}
	if len(rows) == 0 {
		respond(w, 200, map[string]any{"message": "no data yet", "summary": summary(rows)})
		return
	}
	respond(w, 200, struct {
		*statistics.FullStatistics
		Summary any `json:"summary"`
	}{statistics.CalculateAll(rows), summary(rows)})
}

func (h *Handler) GetResponses(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.Cfg.Demo {
		respond(w, 403, map[string]string{"error": "Анкеты доступны только в демонстрационном режиме"})
		return
	}
	rows, err := h.Repo.GetFormResponsesAsMaps(true)
	if err != nil {
		unavailable(w, err)
		return
	}
	respond(w, 200, rows)
}

// Only the last aggregate per simulation is retained. The stable seed permits
// sharing the calculation across concurrent requests for the same survey data.
type simulationCache struct {
	mu    sync.Mutex
	key   [32]byte
	value any
}

func (c *simulationCache) read(rows []map[string]string, calculate func() any) any {
	hash := sha256.New()
	_ = json.NewEncoder(hash).Encode(rows)
	key := [32]byte(hash.Sum(nil))
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.value == nil || c.key != key {
		c.value = calculate()
		c.key = key
	}
	return c.value
}

func (h *Handler) simulate(w http.ResponseWriter, extended bool) {
	rows, err := h.Repo.GetFormResponsesAsMaps(h.Cfg.Demo)
	if err != nil {
		unavailable(w, err)
		return
	}
	cache := &h.simulations[0]
	if extended {
		cache = &h.simulations[1]
	}
	result := cache.read(rows, func() any {
		if extended {
			if s := statistics.SimulateExtended(rows); s != nil {
				return s
			}
		} else if s := statistics.SimulateBudgetImportance(rows); s != nil {
			return s
		}
		return map[string]string{"message": "not enough data"}
	})
	respond(w, 200, result)
}

func (h *Handler) GetSimulation(w http.ResponseWriter, r *http.Request)         { h.simulate(w, false) }
func (h *Handler) GetSimulationExtended(w http.ResponseWriter, r *http.Request) { h.simulate(w, true) }
