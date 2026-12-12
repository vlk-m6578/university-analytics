-- Исторические проходные баллы (с 2023 года) и результаты репетиционного тестирования.
-- Данные РТ-1/РТ-2 и проходные 2026 появятся позже: пока модель работает по истории.
CREATE TABLE IF NOT EXISTS admission_history (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year         INTEGER NOT NULL,
    pass_score   DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (specialty_id, year)
);

-- Средние баллы РТ по специальности (rt_number = 1 или 2) за год.
CREATE TABLE IF NOT EXISTS rt_results (
    specialty_id INTEGER NOT NULL REFERENCES specialties(id),
    year         INTEGER NOT NULL,
    rt_number    INTEGER NOT NULL CHECK (rt_number IN (1, 2)),
    avg_score    DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (specialty_id, year, rt_number)
);
