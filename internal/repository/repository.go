package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/km/university-analytics/internal/models"

	"github.com/km/university-analytics/pkg/config"
	_ "github.com/lib/pq"
)

type Repository struct {
	db *sql.DB
}

func New(cfg *config.Config) (*Repository, error) {
	dsn := url.URL{Scheme: "postgres", User: url.UserPassword(cfg.DBUser, cfg.DBPassword), Host: net.JoinHostPort(cfg.DBHost, strconv.Itoa(cfg.DBPort)), Path: "/" + cfg.DBName, RawQuery: "sslmode=disable"}
	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(6)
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

func (r *Repository) SaveFormResponse(ctx context.Context, eventKey string, answers map[string]string, timestamp time.Time) (int, error) {
	data, err := json.Marshal(answers)
	if err != nil {
		return 0, err
	}

	// The unique key also serializes concurrent retries. Never replace an earlier
	// submission with different answers under the same key.
	const query = `INSERT INTO form_responses (event_key,timestamp, raw_data)
 VALUES ($1,$2,$3)
 ON CONFLICT (event_key) DO UPDATE SET event_key=EXCLUDED.event_key
 WHERE form_responses.raw_data=EXCLUDED.raw_data
 RETURNING id`
	var id int
	err = r.db.QueryRowContext(ctx, query, eventKey, timestamp, data).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrEventConflict
	}
	return id, err
}

var ErrEventConflict = errors.New("event key already used with different answers")

func (r *Repository) GetAllUniversities() ([]models.University, error) {
	rows, err := r.db.Query(`SELECT id, name, city, COALESCE(lat,0), COALESCE(lon,0), COALESCE(has_dormitory,false) FROM universities ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	universities := []models.University{}
	for rows.Next() {
		var u models.University
		err := rows.Scan(&u.ID, &u.Name, &u.City, &u.Lat, &u.Lon, &u.HasDormitory)
		if err != nil {
			return nil, err
		}
		universities = append(universities, u)
	}
	return universities, rows.Err()
}

func (r *Repository) GetSpecialtiesByDirection(ctx context.Context, direction string) ([]models.Specialty, error) {
	rows, err := r.db.QueryContext(ctx, `
 SELECT s.id,s.university_id,s.name,COALESCE(s.pass_score_budget,0),NULLIF(s.pass_score_paid,0),
 s.direction,COALESCE(s.study_format,''),COALESCE(s.medal_admission,false),
 u.name,u.city,COALESCE(u.lat,0),COALESCE(u.lon,0),COALESCE(u.has_dormitory,false),
 COALESCE((`+admissionsScope+`),false),latest.year,latest.pass_score
 FROM specialties s JOIN universities u ON u.id=s.university_id
 LEFT JOIN LATERAL (
     SELECT year,pass_score FROM admission_history WHERE specialty_id=s.id AND year>=2023
     ORDER BY year DESC LIMIT 1
 ) latest ON true
 WHERE s.direction=$1`, direction)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var specs []models.Specialty
	for rows.Next() {
		var s models.Specialty
		u := &s.University
		if err := rows.Scan(&s.ID, &s.UniversityID, &s.Name, &s.PassScoreBudget, &s.PassScorePaid,
			&s.Direction, &s.StudyFormat, &s.MedalAdmission, &u.Name, &u.City, &u.Lat, &u.Lon, &u.HasDormitory,
			&s.InCatalog, &s.LatestYear, &s.LatestBudget); err != nil {
			return nil, err
		}
		u.ID = s.UniversityID
		specs = append(specs, s)
	}
	return specs, rows.Err()
}

// Only seeds use this namespace. The webhook always prefixes keys with event: or row:.
// An older imported row without an event key must remain private.
const isSample = `COALESCE(event_key LIKE 'sample:%', false)`

func (r *Repository) OnlySampleSurveys() (bool, error) {
	var samples bool
	err := r.db.QueryRow(`SELECT COALESCE(bool_and(` + isSample + `), false) FROM form_responses`).Scan(&samples)
	return samples, err
}

func (r *Repository) GetFormResponsesAsMaps(samples bool) ([]map[string]string, error) {
	rows, err := r.db.Query(`SELECT id,timestamp,raw_data FROM form_responses
 WHERE `+isSample+` = $1 ORDER BY id`, samples)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]map[string]string, 0)
	for rows.Next() {
		var id int
		var ts time.Time
		var raw []byte
		if err := rows.Scan(&id, &ts, &raw); err != nil {
			return nil, err
		}
		var a map[string]string
		if err := json.Unmarshal(raw, &a); err != nil || a == nil {
			log.Printf("Ignoring malformed survey %d", id)
			continue
		}
		a["_id"] = strconv.Itoa(id)
		a["_timestamp"] = ts.UTC().Format(time.RFC3339)
		results = append(results, a)
	}
	return results, rows.Err()
}

func (r *Repository) GetCityCoordinates(ctx context.Context, city string) (float64, float64, error) {
	var lat, lon float64
	const query = `SELECT lat,lon FROM cities
 WHERE lat IS NOT NULL AND lon IS NOT NULL AND replace(lower(name),'ё','е')=replace(lower($1),'ё','е')
 ORDER BY (name=$1) DESC, name LIMIT 1`
	err := r.db.QueryRowContext(ctx, query, city).Scan(&lat, &lon)
	return lat, lon, err
}

// SaveCity сохраняет город в таблицу cities
func (r *Repository) SaveCity(name string, lat, lon float64) error {
	query := `INSERT INTO cities (name, lat, lon) VALUES ($1, $2, $3) ON CONFLICT (name) DO UPDATE SET lat = $2, lon = $3`
	_, err := r.db.Exec(query, name, lat, lon)
	return err
}

func (r *Repository) GetWebhookResponse(ctx context.Context, id int) (map[string]string, string, error) {
	var raw []byte
	var key string
	const query = `SELECT raw_data,event_key FROM form_responses WHERE id=$1 AND event_key IS NOT NULL AND NOT ` + isSample
	if err := r.db.QueryRowContext(ctx, query, id).Scan(&raw, &key); err != nil {
		return nil, "", err
	}
	var a map[string]string
	err := json.Unmarshal(raw, &a)
	return a, key, err
}
