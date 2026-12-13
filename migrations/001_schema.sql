BEGIN;
CREATE TABLE IF NOT EXISTS universities (
    id serial PRIMARY KEY, name varchar(255) NOT NULL, city varchar(100) NOT NULL,
    lat double precision, lon double precision, has_dormitory boolean DEFAULT false
);
CREATE TABLE IF NOT EXISTS specialties (
    id serial PRIMARY KEY, university_id integer NOT NULL REFERENCES universities(id),
    name varchar(255) NOT NULL, pass_score_budget integer, pass_score_paid integer,
    direction varchar(50), study_format varchar(20) DEFAULT 'fulltime',
    medal_admission boolean DEFAULT false
);
CREATE INDEX IF NOT EXISTS idx_specialties_direction ON specialties(direction);
CREATE INDEX IF NOT EXISTS idx_specialties_university_id ON specialties(university_id);
CREATE TABLE IF NOT EXISTS form_responses (
    id serial PRIMARY KEY, timestamp timestamptz NOT NULL,
    raw_data jsonb NOT NULL, created_at timestamptz DEFAULT now()
);
ALTER TABLE form_responses ADD COLUMN IF NOT EXISTS event_key text;
CREATE UNIQUE INDEX IF NOT EXISTS idx_form_event ON form_responses(event_key);
CREATE TABLE IF NOT EXISTS cities (
    name text PRIMARY KEY, lat double precision NOT NULL, lon double precision NOT NULL
);
COMMIT;
