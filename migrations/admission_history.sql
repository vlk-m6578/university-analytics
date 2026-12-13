-- Исторические проходные баллы (с 2023 года) и результаты репетиционного тестирования.
-- Полупроходные и платные баллы хранятся отдельно от бюджетных.
CREATE TABLE IF NOT EXISTS admission_history (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year         INTEGER NOT NULL,
    pass_score   DOUBLE PRECISION NOT NULL CHECK (pass_score > 0 AND pass_score <= 400),
    PRIMARY KEY (specialty_id, year)
);

-- Средние баллы РТ по специальности (rt_number = 1 или 2) за год.
CREATE TABLE IF NOT EXISTS rt_results (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year         INTEGER NOT NULL,
    rt_number    INTEGER NOT NULL CHECK (rt_number IN (1, 2)),
    avg_score    DOUBLE PRECISION NOT NULL CHECK (avg_score BETWEEN 0 AND 400),
    PRIMARY KEY (specialty_id, year, rt_number)
);

ALTER TABLE rt_results ADD COLUMN IF NOT EXISTS synthetic BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS admission_sources (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year INTEGER NOT NULL,
    partial_score DOUBLE PRECISION CHECK (partial_score > 0 AND partial_score <= 400),
    source_url TEXT NOT NULL,
    source_name TEXT,
    note TEXT,
    PRIMARY KEY (specialty_id, year)
);
CREATE TABLE IF NOT EXISTS admission_paid (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year INTEGER NOT NULL,
    paid_score DOUBLE PRECISION CHECK (paid_score > 0 AND paid_score <= 400),
    source_url TEXT NOT NULL,
    source_name TEXT,
    note TEXT,
    PRIMARY KEY (specialty_id, year)
);
-- A paid campaign may publish only a tie score or an explicit absence of seats.
ALTER TABLE admission_paid ALTER COLUMN paid_score DROP NOT NULL;
ALTER TABLE admission_paid ADD COLUMN IF NOT EXISTS paid_partial_score DOUBLE PRECISION
    CHECK (paid_partial_score > 0 AND paid_partial_score <= 400);
