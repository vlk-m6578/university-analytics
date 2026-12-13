package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/km/university-analytics/pkg/config"
)

// Run against a disposable PostgreSQL instance; all tables are session-local.
func TestSurveyPostgres(t *testing.T) {
	port := os.Getenv("UNIVERSITY_TEST_POSTGRES_PORT")
	if port == "" {
		t.Skip("set UNIVERSITY_TEST_POSTGRES_PORT to use a local test instance")
	}
	p, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := New(&config.Config{DBUser: "postgres", DBPassword: os.Getenv("UNIVERSITY_TEST_POSTGRES_PASSWORD"), DBName: "postgres", DBHost: "127.0.0.1", DBPort: p})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	repo.db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = repo.db.ExecContext(ctx, `
 SET search_path = pg_temp;
 CREATE TEMP TABLE form_responses (
 id serial PRIMARY KEY, timestamp timestamptz NOT NULL,
 raw_data jsonb NOT NULL, event_key text UNIQUE
 );
 INSERT INTO form_responses (timestamp,raw_data,event_key) VALUES (now(),'{"demo":"test"}','sample:2026:1');
 CREATE TEMP TABLE universities (id int,name text,city text,lat float,lon float,has_dormitory bool);
 INSERT INTO universities VALUES(1,'Вуз','Могилёв',53.9,30.3,true);
 CREATE TEMP TABLE cities AS SELECT city AS name,lat,lon FROM universities;
 CREATE TEMP TABLE admission_history (specialty_id int,year int,pass_score float);
 INSERT INTO admission_history VALUES(9,2025,312),(9,2026,318);
 CREATE TEMP TABLE specialties (id int,university_id int,name text,pass_score_budget int,pass_score_paid int,direction text,study_format text,medal_admission bool);
 INSERT INTO specialties VALUES(9,1,'Тест',308,0,'Backend','parttime',true);`)
	if err != nil {
		t.Fatal(err)
	}
	if samples, err := repo.OnlySampleSurveys(); err != nil || !samples {
		t.Fatalf("seeded database: %v %v", samples, err)
	}
	if _, err := repo.db.ExecContext(ctx, `INSERT INTO form_responses (timestamp,raw_data) VALUES (now(),'{"old":"private"}')`); err != nil {
		t.Fatal(err)
	}
	if samples, err := repo.OnlySampleSurveys(); err != nil || samples {
		t.Fatalf("legacy surveys must stay private: %v %v", samples, err)
	}
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := map[string]string{"city": "Минск"}
	id, err := repo.SaveFormResponse(ctx, "event:1", a, ts)
	if err != nil {
		t.Fatal(err)
	}
	same, err := repo.SaveFormResponse(ctx, "event:1", a, ts)
	if err != nil || same != id {
		t.Fatalf("retry: %d %v", same, err)
	}
	if _, err = repo.SaveFormResponse(ctx, "event:1", map[string]string{"city": "Гродно"}, ts); !errors.Is(err, ErrEventConflict) {
		t.Fatalf("conflict: %v", err)
	}
	all, err := repo.GetFormResponsesAsMaps(false)
	if err != nil || len(all) != 2 || all[0]["old"] != "private" || all[1]["_id"] != strconv.Itoa(id) || all[1]["_timestamp"] != ts.Format(time.RFC3339) {
		t.Fatalf("all rows: %v %v", all, err)
	}
	demos, err := repo.GetFormResponsesAsMaps(true)
	if err != nil || len(demos) != 1 || demos[0]["demo"] != "test" {
		t.Fatalf("demo rows: %v %v", demos, err)
	}
	if _, _, err = repo.GetWebhookResponse(ctx, 1); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("demo event: %v", err)
	}
	saved, key, err := repo.GetWebhookResponse(ctx, id)
	if err != nil || key != "event:1" || saved["city"] != "Минск" {
		t.Fatalf("saved: %v %s %v", saved, key, err)
	}
	universities, err := repo.GetAllUniversities()
	if err != nil || len(universities) != 1 || !universities[0].HasDormitory {
		t.Fatalf("universities: %v %v", universities, err)
	}
	specs, err := repo.GetSpecialtiesByDirection(ctx, "Backend")
	if err != nil || len(specs) != 1 || specs[0].InCatalog || specs[0].LatestYear == nil || *specs[0].LatestYear != 2026 || specs[0].LatestBudget == nil || *specs[0].LatestBudget != 318 || specs[0].StudyFormat != "parttime" || specs[0].PassScorePaid != nil || !specs[0].MedalAdmission || !specs[0].University.HasDormitory {
		t.Fatalf("catalog: %v %v", specs, err)
	}
	if _, _, err := repo.GetCityCoordinates(ctx, "могилев"); err != nil {
		t.Fatal(err)
	}
}
