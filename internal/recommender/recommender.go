package recommender

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/km/university-analytics/internal/models"
)

type Catalog interface {
	GetSpecialtiesByDirection(context.Context, string) ([]models.Specialty, error)
	GetCityCoordinates(context.Context, string) (float64, float64, error)
}

type Recommender struct {
	repo Catalog
}

func NewRecommender(repo Catalog) *Recommender { return &Recommender{repo: repo} }

type RecommendationResult struct {
	InCatalog       bool     `json:"in_catalog"`
	LatestYear      *int     `json:"latest_year"`
	LatestBudget    *float64 `json:"latest_budget"`
	SpecialtyID     int      `json:"specialty_id"`
	UniversityID    int      `json:"university_id"`
	UniversityName  string   `json:"university_name"`
	UniversityCity  string   `json:"university_city"`
	SpecialtyName   string   `json:"specialty_name"`
	Direction       string   `json:"direction"`
	StudyFormat     string   `json:"study_format"`
	DistanceKm      *float64 `json:"distance_km"`
	HasDormitory    bool     `json:"has_dormitory"`
	PassScoreBudget *int     `json:"pass_score_budget"`
	PassScorePaid   *int     `json:"pass_score_paid"`
	Funding         string   `json:"funding"`
	Reasons         []string `json:"reasons"`
}

type Result struct {
	TotalScore      float64                `json:"total_score"`
	Recommendations []RecommendationResult `json:"recommendations"`
	Warnings        []string               `json:"warnings"`
}

func (r *Recommender) Recommend(ctx context.Context, req models.RecommendRequest) (Result, error) {
	return r.RecommendAmong(ctx, req, nil)
}

// RecommendAmong applies the analysis scope before ranking and the five-choice limit.
func (r *Recommender) RecommendAmong(ctx context.Context, req models.RecommendRequest, allowed map[int]bool) (Result, error) {
	res := Result{TotalScore: req.TotalScore(), Recommendations: []RecommendationResult{}, Warnings: []string{}}
	specs, err := r.repo.GetSpecialtiesByDirection(ctx, req.Direction)
	if err != nil {
		return res, err
	}
	lat, lon, err := r.repo.GetCityCoordinates(ctx, req.City)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return res, err
	}
	known := err == nil && (lat != 0 || lon != 0)
	if !known {
		res.Warnings = append(res.Warnings, "Город не найден в справочнике. Без координат нельзя проверить ограничение по расстоянию.")
	}
	if req.Benefits != (models.Benefits{}) {
		res.Warnings = append(res.Warnings, "Справочник отмечает только приём по медали. Право на льготы и условия зачисления уточните в приёмной комиссии.")
	}
	limit := 0.
	if req.DistanceImportance >= 8 {
		limit = 150
	} else if req.DistanceImportance >= 6 {
		limit = 300
	}
	for _, s := range specs {
		if allowed != nil && !allowed[s.ID] {
			continue
		}
		if req.Direction != s.Direction || req.StudyFormat != s.StudyFormat {
			continue
		}
		u := s.University
		if req.DormitoryImportance >= 8 && !u.HasDormitory {
			continue
		}
		var km *float64
		if known && (u.Lat != 0 || u.Lon != 0) {
			d := haversine(lat, lon, u.Lat, u.Lon)
			if limit > 0 && d > limit {
				continue
			}
			rounded := math.Round(d*10) / 10
			km = &rounded
		} else if limit > 0 {
			continue
		}

		funding, reason := fundingFor(req, s)
		if funding == "" {
			continue
		}
		result := RecommendationResult{
			InCatalog: s.InCatalog, LatestYear: s.LatestYear, LatestBudget: s.LatestBudget,
			SpecialtyID: s.ID, UniversityID: s.UniversityID, UniversityName: u.Name, UniversityCity: u.City,
			SpecialtyName: s.Name, Direction: s.Direction, StudyFormat: s.StudyFormat, DistanceKm: km, HasDormitory: u.HasDormitory,
			Funding: funding, Reasons: []string{"Совпадают направление и форма обучения.", reason},
		}
		if s.PassScoreBudget > 0 {
			result.PassScoreBudget = &s.PassScoreBudget
		}
		if s.PassScorePaid != nil && *s.PassScorePaid > 0 {
			result.PassScorePaid = s.PassScorePaid
		}
		if u.HasDormitory {
			result.Reasons = append(result.Reasons, "У вуза есть общежитие.")
		}
		if limit > 0 {
			result.Reasons = append(result.Reasons, fmt.Sprintf("Расстояние по прямой в пределах %.0f км.", limit))
		}
		res.Recommendations = append(res.Recommendations, result)
	}
	sort.Slice(res.Recommendations, func(i, j int) bool {
		a, b := res.Recommendations[i], res.Recommendations[j]
		if a.Funding != b.Funding {
			return fundingRank(a.Funding) < fundingRank(b.Funding)
		}
		if req.DormitoryImportance >= 6 && a.HasDormitory != b.HasDormitory {
			return a.HasDormitory
		}
		if req.DistanceImportance >= 6 && a.DistanceKm != nil && b.DistanceKm != nil && *a.DistanceKm != *b.DistanceKm {
			return *a.DistanceKm < *b.DistanceKm
		}
		if threshold(a) != threshold(b) {
			return threshold(a) > threshold(b)
		}
		return a.SpecialtyID < b.SpecialtyID
	})
	if len(res.Recommendations) > 5 {
		res.Recommendations = res.Recommendations[:5]
	}
	if len(res.Recommendations) == 0 {
		res.Warnings = append(res.Warnings, "В каталоге нет вариантов, которые соответствуют всем указанным условиям.")
	}
	return res, nil
}

func fundingFor(req models.RecommendRequest, s models.Specialty) (string, string) {
	if s.PassScoreBudget > 0 && req.TotalScore() >= float64(s.PassScoreBudget) {
		return "budget", fmt.Sprintf("Ваш балл не ниже бюджетного порога из каталога (%d).", s.PassScoreBudget)
	}
	if s.PassScoreBudget > 0 && s.MedalAdmission && (req.Benefits.GoldMedal || req.Benefits.SilverMedal) {
		return "benefit", "Ваш балл ниже бюджетного порога. В каталоге отмечен возможный приём по медали, условия требуют проверки."
	}
	if req.BudgetImportance < 8 && s.PassScorePaid != nil && *s.PassScorePaid > 0 && req.TotalScore() >= float64(*s.PassScorePaid) {
		return "paid", fmt.Sprintf("Ваш балл не ниже порога платного обучения из каталога (%d).", *s.PassScorePaid)
	}
	return "", ""
}
func fundingRank(funding string) int {
	switch funding {
	case "budget":
		return 0
	case "paid":
		return 1
	default:
		return 2
	}
}
func threshold(option RecommendationResult) int {
	if option.Funding == "paid" {
		return *option.PassScorePaid
	}
	return *option.PassScoreBudget
}

func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lon2-lon1)*rad/2), 2)
	return 2 * 6371 * math.Asin(math.Min(1, math.Sqrt(a)))
}

// WithCache scopes catalogue lookups to one sequential group calculation.
// The server-wide recommender never holds participant data.
func (r *Recommender) WithCache() *Recommender {
	return NewRecommender(&catalogCache{Catalog: r.repo, specs: make(map[string][]models.Specialty), cities: make(map[string]coordinates)})
}

type coordinates struct {
	lat, lon float64
	err      error
}
type catalogCache struct {
	Catalog
	specs  map[string][]models.Specialty
	cities map[string]coordinates
}

func (c *catalogCache) GetSpecialtiesByDirection(ctx context.Context, d string) ([]models.Specialty, error) {
	if list, ok := c.specs[d]; ok {
		return list, nil
	}
	list, err := c.Catalog.GetSpecialtiesByDirection(ctx, d)
	if err == nil {
		c.specs[d] = list
	}
	return list, err
}
func (c *catalogCache) GetCityCoordinates(ctx context.Context, name string) (float64, float64, error) {
	key := strings.ToLower(name)
	if v, ok := c.cities[key]; ok {
		return v.lat, v.lon, v.err
	}
	lat, lon, err := c.Catalog.GetCityCoordinates(ctx, name)
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		c.cities[key] = coordinates{lat, lon, err}
	}
	return lat, lon, err
}
