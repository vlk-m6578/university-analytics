package repository

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"
	"strings"

	_ "github.com/lib/pq"
	"github.com/km/university-analytics/internal/models"
	"github.com/km/university-analytics/internal/prediction"
	"github.com/km/university-analytics/pkg/config"
)

type Repository struct {
	db *sql.DB
}

func New(cfg *config.Config) (*Repository, error) {
    psqlInfo := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
        cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName)

    db, err := sql.Open("postgres", psqlInfo)
    if err != nil {
        return nil, err
    }

    if err := db.Ping(); err != nil {
        log.Printf("Warning: database not available: %v", err)
    } else {
        log.Println("Database connected successfully")
    }

    return &Repository{db: db}, nil
}

func (r *Repository) Close() error {
	return r.db.Close()
}

// SaveFormResponse сохраняет ответ из вебхука
func (r *Repository) SaveFormResponse(answers map[string]string, timestamp time.Time) (int, error) {
    jsonData, err := json.Marshal(answers)
    if err != nil {
        return 0, fmt.Errorf("failed to marshal answers: %w", err)
    }

    var id int
    query := `INSERT INTO form_responses (timestamp, raw_data) VALUES ($1, $2) RETURNING id`
    err = r.db.QueryRow(query, timestamp, jsonData).Scan(&id)
    if err != nil {
        return 0, fmt.Errorf("failed to insert response: %w", err)
    }

    log.Printf("Saved form response with ID: %d", id)
    return id, nil
}

func (r *Repository) GetAllUniversities() ([]models.University, error) {
	rows, err := r.db.Query(`SELECT id, name, city, lat, lon FROM universities`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var universities []models.University
	for rows.Next() {
		var u models.University
		err := rows.Scan(&u.ID, &u.Name, &u.City, &u.Lat, &u.Lon)
		if err != nil {
			return nil, err
		}
		universities = append(universities, u)
	}
	return universities, nil
}

func (r *Repository) GetSpecialtiesByDirection(direction string) ([]models.Specialty, error) {
    rows, err := r.db.Query(`
        SELECT s.id, s.university_id, s.name, s.pass_score_budget, s.pass_score_paid, s.direction,
               u.id, u.name, u.city, u.lat, u.lon, u.has_dormitory
        FROM specialties s
        JOIN universities u ON s.university_id = u.id
        WHERE s.direction = $1 OR $1 = ''`, direction)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var specialties []models.Specialty
    for rows.Next() {
        var s models.Specialty
        var u models.University
        err := rows.Scan(
            &s.ID, &s.UniversityID, &s.Name, &s.PassScoreBudget, &s.PassScorePaid, &s.Direction,
            &u.ID, &u.Name, &u.City, &u.Lat, &u.Lon, &u.HasDormitory,
        )
        if err != nil {
            return nil, err
        }
        s.University = u
        specialties = append(specialties, s)
    }
    return specialties, nil
}

func (r *Repository) GetFormResponsesAsMaps() ([]map[string]string, error) {
    rows, err := r.db.Query(`SELECT raw_data FROM form_responses ORDER BY id`)
    if err != nil {
        return nil, fmt.Errorf("failed to query form_responses: %w", err)
    }
    defer rows.Close()

    var results []map[string]string
    for rows.Next() {
        var rawData []byte
        if err := rows.Scan(&rawData); err != nil {
            return nil, fmt.Errorf("failed to scan row: %w", err)
        }

        var answers map[string]string
        if err := json.Unmarshal(rawData, &answers); err != nil {
            log.Printf("Warning: failed to unmarshal raw_data: %v", err)
            continue
        }
        results = append(results, answers)
    }

    log.Printf("Retrieved %d form responses", len(results))
    return results, nil
}


// GetCityCoordinates возвращает координаты города по названию
// GetCityCoordinates возвращает координаты города по названию
func (r *Repository) GetCityCoordinates(cityName string) (float64, float64, error) {
    var lat, lon float64
    query := `SELECT lat, lon FROM cities WHERE name = $1`
    err := r.db.QueryRow(query, cityName).Scan(&lat, &lon)
    if err != nil {
        return 0, 0, err
    }
    return lat, lon, nil
}

func normalizeCityName(city string) string {
    if city == "" {
        return ""
    }
    return strings.ToUpper(city[:1]) + strings.ToLower(city[1:])
}

// SaveCity сохраняет город в таблицу cities
func (r *Repository) SaveCity(name string, lat, lon float64) error {
    query := `INSERT INTO cities (name, lat, lon) VALUES ($1, $2, $3) ON CONFLICT (name) DO UPDATE SET lat = $2, lon = $3`
    _, err := r.db.Exec(query, name, lat, lon)
    return err
}


// GetPredictionInput собирает историю проходных и РТ (за год year) по специальностям
// БГУИР, БНТУ и БГУ для модели прогноза.
func (r *Repository) GetPredictionInput(year int) ([]prediction.Specialty, error) {
	rows, err := r.db.Query(`
        SELECT s.id, u.name, s.name
        FROM specialties s
        JOIN universities u ON s.university_id = u.id
        WHERE u.name ILIKE '%БГУИР%' OR u.name ILIKE '%БНТУ%' OR u.name ILIKE '%БГУ%'
           OR u.name ILIKE '%радиоэлектроник%' OR u.name ILIKE '%национальный технический%'
           OR u.name ILIKE '%государственный университет%'
        ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[int]*prediction.Specialty{}
	var order []int
	for rows.Next() {
		var s prediction.Specialty
		if err := rows.Scan(&s.ID, &s.University, &s.Name); err != nil {
			return nil, err
		}
		byID[s.ID] = &s
		order = append(order, s.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	hist, err := r.db.Query(`SELECT specialty_id, year, pass_score FROM admission_history WHERE year >= $1`, prediction.FirstYear)
	if err != nil {
		return nil, err
	}
	defer hist.Close()
	for hist.Next() {
		var id int
		var y prediction.YearScore
		if err := hist.Scan(&id, &y.Year, &y.Score); err != nil {
			return nil, err
		}
		if s, ok := byID[id]; ok {
			s.History = append(s.History, y)
		}
	}
	if err := hist.Err(); err != nil {
		return nil, err
	}

	rt, err := r.db.Query(`SELECT specialty_id, rt_number, avg_score FROM rt_results WHERE year = $1`, year)
	if err != nil {
		return nil, err
	}
	defer rt.Close()
	for rt.Next() {
		var id, n int
		var v float64
		if err := rt.Scan(&id, &n, &v); err != nil {
			return nil, err
		}
		if s, ok := byID[id]; ok {
			if n == 1 {
				s.RT1 = &v
			} else {
				s.RT2 = &v
			}
		}
	}
	if err := rt.Err(); err != nil {
		return nil, err
	}

	out := make([]prediction.Specialty, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, nil
}
