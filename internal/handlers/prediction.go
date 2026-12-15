package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/km/university-analytics/internal/models"
	"github.com/km/university-analytics/internal/prediction"
	"github.com/km/university-analytics/internal/repository"
)

const defaultYear = 2026

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("JSON: %v", err)
	}
}

func bad(w http.ResponseWriter, message string) { respond(w, 400, map[string]string{"error": message}) }

func unavailable(w http.ResponseWriter, err error) {
	log.Printf("data: %v", err)
	respond(w, 503, map[string]string{"error": "Данные временно недоступны"})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.Repo.Ready(ctx); err != nil {
		unavailable(w, err)
		return
	}
	respond(w, 200, map[string]string{"status": "ok"})
}

func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	cities, err := h.Repo.CityNames(r.Context())
	if err != nil {
		unavailable(w, err)
		return
	}
	respond(w, 200, map[string]any{"demo": h.Cfg.Demo, "default_year": defaultYear, "synthetic_rt": h.Cfg.Demo, "cities": cities})
}

type options struct {
	Year       int     `json:"year"`
	Weight     float64 `json:"rt_weight"`
	Method     string  `json:"method"`
	University int     `json:"university_id,omitempty"`
	Scope      string  `json:"scope,omitempty"`
	Delta      int     `json:"delta,omitempty"`
}

func defaults() options {
	return options{Year: defaultYear, Weight: prediction.DefaultRTWeight, Method: prediction.Weighted}
}

func (o options) valid() bool {
	return o.Year >= prediction.FirstYear+1 && o.Year <= defaultYear+1 &&
		o.Weight >= 0 && o.Weight <= 1 && (o.Method == prediction.Mean || o.Method == prediction.Last || o.Method == prediction.Weighted) &&
		o.University >= 0 && o.Delta >= -50 && o.Delta <= 50 &&
		(o.Scope == "" || o.Scope == "recommended" || o.Scope == "direction")
}

func parseOptions(r *http.Request) (options, error) {
	o := defaults()
	for key, vs := range r.URL.Query() {
		if len(vs) != 1 {
			return o, fmt.Errorf("Повтор параметра %s", key)
		}
		var err error
		switch key {
		case "year":
			o.Year, err = strconv.Atoi(vs[0])
		case "rt_weight":
			o.Weight, err = strconv.ParseFloat(vs[0], 64)
		case "method":
			o.Method = vs[0]
		case "university_id":
			o.University, err = strconv.Atoi(vs[0])
		case "scope":
			o.Scope = vs[0]
		case "delta":
			o.Delta, err = strconv.Atoi(vs[0])
		default:
			return o, fmt.Errorf("Неизвестный параметр %s", key)
		}
		if err != nil {
			return o, fmt.Errorf("Неверное значение %s", key)
		}
	}
	if !o.valid() {
		return o, fmt.Errorf("Проверьте год (2024–2027), метод, вес РТ (0–1) и параметры группы")
	}
	return o, nil
}

func (h *Handler) readCatalog(w http.ResponseWriter, r *http.Request) (options, []repository.CatalogEntry, bool) {
	o, err := parseOptions(r)
	if err != nil {
		bad(w, err.Error())
		return o, nil, false
	}
	entries, err := h.Repo.Catalog(r.Context(), o.Year, h.Cfg.Demo)
	if err != nil {
		unavailable(w, err)
		return o, nil, false
	}
	if o.University > 0 {
		matches := entries[:0]
		for _, e := range entries {
			if e.UniversityID == o.University {
				matches = append(matches, e)
			}
		}
		if len(matches) == 0 {
			bad(w, "Неизвестный вуз")
			return o, nil, false
		}
		entries = matches
	}
	return o, entries, true
}

func (h *Handler) GetCatalog(w http.ResponseWriter, r *http.Request) {
	o, entries, ok := h.readCatalog(w, r)
	if !ok {
		return
	}
	universities, err := h.Repo.GetAllUniversities()
	if err != nil {
		unavailable(w, err)
		return
	}
	included := map[int]bool{}
	for _, e := range entries {
		included[e.UniversityID] = true
	}
	selected := universities[:0]
	for _, u := range universities {
		if included[u.ID] {
			selected = append(selected, u)
		}
	}
	respond(w, 200, map[string]any{"year": o.Year, "specialties": entries, "universities": selected})
}

func forecasts(entries []repository.CatalogEntry, o options) []prediction.Prediction {
	out := []prediction.Prediction{}
	for _, e := range entries {
		if p, ok := prediction.PredictFor(e.Specialty, o.Year, o.Method, o.Weight); ok {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Predicted > out[j].Predicted })
	return out
}

func (h *Handler) GetPassScorePrediction(w http.ResponseWriter, r *http.Request) {
	o, entries, ok := h.readCatalog(w, r)
	if !ok {
		return
	}
	respond(w, 200, map[string]any{"year": o.Year, "rt_weight": o.Weight, "method": o.Method, "predictions": forecasts(entries, o)})
}

func (h *Handler) GetBacktest(w http.ResponseWriter, r *http.Request) {
	o, entries, ok := h.readCatalog(w, r)
	if !ok {
		return
	}
	specs := make([]prediction.Specialty, len(entries))
	for i, e := range entries {
		s := e.Specialty
		s.History = s.History[:sort.Search(len(s.History), func(i int) bool { return s.History[i].Year > o.Year })]
		specs[i] = s
	}
	res := prediction.Backtest(specs)
	if res == nil {
		respond(w, 200, map[string]string{"message": "not enough history"})
		return
	}
	respond(w, 200, res)
}

func asChoice(p prediction.Prediction) prediction.Recommended {
	return prediction.Recommended{SpecialtyID: p.ID, UniversityID: p.UniversityID, University: p.University, Name: p.Name, StudyFormat: p.StudyFormat, Threshold: p.Predicted, Sigma: p.Sigma}
}

// GetCohort compares current recommendations or all matching programs. It never
// returns survey IDs or individual scores. These are reconstructed choices.
func (h *Handler) GetCohort(w http.ResponseWriter, r *http.Request) {
	o, entries, ok := h.readCatalog(w, r)
	if !ok {
		return
	}
	if o.Scope == "" {
		o.Scope = "recommended"
	}
	rows, err := h.Repo.GetFormResponsesAsMaps(h.Cfg.Demo)
	if err != nil {
		unavailable(w, err)
		return
	}
	byID := map[int]prediction.Recommended{}
	for _, p := range forecasts(entries, o) {
		byID[p.ID] = asChoice(p)
	}
	allowed := make(map[int]bool, len(entries))
	for _, e := range entries {
		allowed[e.ID] = true
	}
	cache := h.Recommender.WithCache()
	var group []prediction.Student
	var total, invalid, missing, noMatches, withRT int
	for _, row := range rows {
		req, err := models.ParseSurvey(row)
		format := req.StudyFormat
		if err != nil {
			format = models.NormalizeStudyFormat(row["Какой формат обучения Вам подходит?"])
		}
		if format != "fulltime" {
			continue
		}
		total++
		if err != nil {
			invalid++
			continue
		}
		id, _ := strconv.Atoi(row["_id"])
		usedRT := req.HasRT() && o.Weight > 0
		st := prediction.Student{ID: id, Score: min(400, max(0, req.ScoreWithRT(o.Weight)+float64(o.Delta)))}
		var ids []int
		if o.Scope == "recommended" {
			result, err := cache.RecommendAmong(r.Context(), req, allowed)
			if err != nil {
				unavailable(w, err)
				return
			}
			for _, rec := range result.Recommendations {
				ids = append(ids, rec.SpecialtyID)
			}
		} else {
			for _, s := range entries {
				if s.Direction == req.Direction && s.StudyFormat == req.StudyFormat {
					ids = append(ids, s.ID)
				}
			}
		}
		for _, id := range ids {
			if c, ok := byID[id]; ok {
				st.Recs = append(st.Recs, c)
			}
		}
		switch {
		case len(ids) == 0:
			noMatches++
		case len(st.Recs) == 0:
			missing++
		default:
			group = append(group, st)
			if usedRT {
				withRT++
			}
		}
	}
	respond(w, 200, map[string]any{
		"total": total, "invalid": invalid, "no_matches": noMatches, "missing_threshold": missing,
		"options": o, "forecast": prediction.ForecastEnrollment(group, prediction.DefaultStudentSigma),
		"student_rt": map[string]any{"used": withRT, "synthetic": h.Cfg.Demo},
	})
}

type participant struct {
	ID    int                      `json:"id"`
	Score *float64                 `json:"score"`
	Recs  []prediction.Recommended `json:"recs"`
}
type enrollmentRequest struct {
	Year         int           `json:"year"`
	Weight       float64       `json:"rt_weight"`
	Method       string        `json:"method"`
	StudentSigma float64       `json:"student_sigma"`
	Students     []participant `json:"students"`
}

func (h *Handler) GetEnrollmentForecast(w http.ResponseWriter, r *http.Request) {
	req := enrollmentRequest{Year: defaultYear, Weight: prediction.DefaultRTWeight, Method: prediction.Weighted}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
		bad(w, "Неверный формат запроса")
		return
	}
	o := options{Year: req.Year, Weight: req.Weight, Method: req.Method}
	if !o.valid() || len(req.Students) == 0 || len(req.Students) > 1000 || req.StudentSigma < 0 || req.StudentSigma > 100 {
		bad(w, "Проверьте параметры модели и число участников (1–1000)")
		return
	}
	entries, err := h.Repo.Catalog(r.Context(), req.Year, h.Cfg.Demo)
	if err != nil {
		unavailable(w, err)
		return
	}
	// Include eligible entries without history for explicit thresholds. Unlisted IDs
	// cannot be added to the analysis by supplying their own threshold.
	preds := make(map[int]prediction.Recommended, len(entries))
	for _, e := range entries {
		preds[e.ID] = prediction.Recommended{SpecialtyID: e.ID, UniversityID: e.UniversityID, University: e.University, Name: e.Name, StudyFormat: e.StudyFormat}
	}
	for _, p := range forecasts(entries, o) {
		preds[p.ID] = asChoice(p)
	}
	students, skipped, err := resolveStudents(req.Students, preds)
	if err != nil {
		bad(w, err.Error())
		return
	}
	respond(w, 200, map[string]any{
		"year": req.Year, "forecast": prediction.ForecastEnrollment(students, req.StudentSigma),
		"excluded": len(req.Students) - len(students), "skipped_specialty_ids": skipped,
	})
}

func resolveStudents(input []participant, preds map[int]prediction.Recommended) ([]prediction.Student, []int, error) {
	var group []prediction.Student
	people, unknown := map[int]bool{}, map[int]bool{}
	choices := map[int]prediction.Recommended{}
	skipped := []int{}
	count := 0
	for i, s := range input {
		if s.Score == nil || *s.Score < 0 || *s.Score > 400 || s.ID < 0 || people[s.ID] && s.ID != 0 {
			return nil, nil, fmt.Errorf("Участник %d. Нужен балл 0–400 и уникальный ID", i+1)
		}
		people[s.ID] = true
		st := prediction.Student{ID: s.ID, Score: *s.Score}
		seen := map[int]bool{}
		for _, c := range s.Recs {
			count++
			id := c.SpecialtyID
			if count > 10000 || id <= 0 || c.Threshold < 0 || c.Threshold > 400 || c.Sigma < 0 || c.Sigma > 100 {
				return nil, nil, fmt.Errorf("Некорректная рекомендация или превышен лимит 10 000 пар")
			}
			p, eligible := preds[id]
			if eligible {
				c.Name, c.UniversityID, c.University, c.StudyFormat = p.Name, p.UniversityID, p.University, p.StudyFormat
				if c.Threshold == 0 {
					c.Threshold = p.Threshold
				}
				if c.Sigma == 0 {
					c.Sigma = p.Sigma
				}
			}
			if !eligible || c.Threshold == 0 {
				if !unknown[id] {
					skipped = append(skipped, id)
					unknown[id] = true
				}
				continue
			}
			if c.Sigma == 0 {
				c.Sigma = 8
			}
			if old, ok := choices[id]; ok && old != c {
				return nil, nil, fmt.Errorf("Различаются параметры специальности %d", id)
			}
			choices[id] = c
			if !seen[id] {
				st.Recs = append(st.Recs, c)
				seen[id] = true
			}
		}
		if len(st.Recs) > 0 {
			group = append(group, st)
		}
	}
	sort.Ints(skipped)
	return group, skipped, nil
}
