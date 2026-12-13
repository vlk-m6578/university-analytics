package recommender

import (
	"context"
	"database/sql"
	"testing"

	"github.com/km/university-analytics/internal/models"
)

type catalogStub struct {
	specs           []models.Specialty
	missingCity     bool
	cities, queries int
}

func (s *catalogStub) GetSpecialtiesByDirection(ctx context.Context, d string) ([]models.Specialty, error) {
	s.queries++
	return s.specs, nil
}
func (s *catalogStub) GetCityCoordinates(ctx context.Context, c string) (float64, float64, error) {
	s.cities++
	if s.missingCity {
		return 0, 0, sql.ErrNoRows
	}
	return 53.9, 27.56, nil
}
func TestRecommendations(t *testing.T) {
	for _, tt := range []struct {
		name    string
		modify  func(*models.RecommendRequest, *models.Specialty, *catalogStub)
		funding string
	}{
		{"budget", func(*models.RecommendRequest, *models.Specialty, *catalogStub) {}, "budget"},
		{"paid", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) { s.PassScoreBudget = 330 }, "paid"},
		{"budget required", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			s.PassScoreBudget = 330
			r.BudgetImportance = 8
		}, ""},
		{"no scores", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			s.PassScoreBudget = 0
			s.PassScorePaid = nil
		}, ""},
		{"wrong format", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) { s.StudyFormat = "distance" }, ""},
		{"dormitory", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) { r.DormitoryImportance = 8 }, ""},
		{"far", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			r.DistanceImportance = 8
			s.University.Lon = 23.68
		}, ""},
		{"unknown distance", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			r.DistanceImportance = 9
			c.missingCity = true
		}, ""},
		{"unknown distance optional", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) { c.missingCity = true }, "budget"},
		{"medal", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			s.MedalAdmission = true
			r.Benefits.GoldMedal = true
			s.PassScoreBudget = 390
		}, "benefit"},
		{"olympiad cannot guarantee budget", func(r *models.RecommendRequest, s *models.Specialty, c *catalogStub) {
			r.Benefits.RepublicanOlympiad = true
			s.PassScoreBudget = 390
			r.BudgetImportance = 10
		}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			paid := 230
			profile := models.RecommendRequest{AvgScore: 220, AvgGrade: 8, City: "Минск", Direction: "Backend", StudyFormat: "fulltime"}
			spec := models.Specialty{ID: 5, StudyFormat: "fulltime", Direction: "Backend", PassScoreBudget: 300, PassScorePaid: &paid, University: models.University{Lat: 53.9, Lon: 27.55}}
			catalog := &catalogStub{}
			tt.modify(&profile, &spec, catalog)
			catalog.specs = []models.Specialty{spec}
			rec := NewRecommender(catalog).WithCache()
			for i := 0; i < 2; i++ {
				res, err := rec.Recommend(context.Background(), profile)
				if err != nil {
					t.Fatal(err)
				}
				if res.TotalScore != 300 || res.Recommendations == nil {
					t.Fatalf("bad result: %+v", res)
				}
				if tt.funding == "" {
					if len(res.Recommendations) > 0 {
						t.Errorf("unexpected options %+v", res)
					}
					continue
				}
				if len(res.Recommendations) != 1 {
					t.Fatalf("missing option %+v", res)
				}
				got := res.Recommendations[0]
				if got.SpecialtyID != 5 || got.Funding != tt.funding || len(got.Reasons) == 0 || (catalog.missingCity && got.DistanceKm != nil) {
					t.Errorf("wrong option: %+v", got)
				}
			}
			if catalog.cities != 1 || catalog.queries != 1 {
				t.Fatalf("cache misses: %+v", catalog)
			}
		})
	}
}

func TestRecommendAmongFiltersBeforeLimit(t *testing.T) {
	ctx := context.Background()
	req := models.RecommendRequest{AvgScore: 220, AvgGrade: 8, City: "Минск", Direction: "Backend", StudyFormat: "fulltime"}
	catalog := &catalogStub{}
	for id := 1; id <= 6; id++ {
		catalog.specs = append(catalog.specs, models.Specialty{ID: id, StudyFormat: req.StudyFormat, Direction: req.Direction, PassScoreBudget: 300 - id, InCatalog: id == 6})
	}
	rec := NewRecommender(catalog).WithCache()
	limited, err := rec.RecommendAmong(ctx, req, map[int]bool{6: true})
	if err != nil || len(limited.Recommendations) != 1 || limited.Recommendations[0].SpecialtyID != 6 || !limited.Recommendations[0].InCatalog {
		t.Fatalf("scoped ranking: %+v, %v", limited, err)
	}
	all, err := rec.Recommend(ctx, req)
	if err != nil || len(all.Recommendations) != 5 || all.Recommendations[4].SpecialtyID != 5 {
		t.Fatalf("unscoped ranking: %+v, %v", all, err)
	}
}
