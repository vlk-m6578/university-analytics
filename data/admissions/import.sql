\set ON_ERROR_STOP on
\encoding UTF8
-- Из каталога data/admissions. Обычный запуск загружает только проходные.
-- В отдельной базе university_demo_2026 доступен режим -v demo_2026=1.
\if :{?demo_2026}
\else
  \set demo_2026 0
\endif
BEGIN;
SET LOCAL search_path = pg_temp, public;
CREATE TEMP TABLE source_history (
    specialty_id integer NOT NULL,
    university text NOT NULL,
    specialty text NOT NULL,
    study_format text NOT NULL,
    year integer NOT NULL CHECK (year BETWEEN 2023 AND 2026),
    pass_score numeric CHECK (pass_score > 0 AND pass_score <= 400),
    partial_score numeric CHECK (partial_score > 0 AND partial_score <= 400),
    source_url text NOT NULL,
    source_name text,
    note text,
    PRIMARY KEY (specialty_id, year)
) ON COMMIT DROP;
\copy source_history FROM 'history.csv' WITH (FORMAT csv, HEADER MATCH)

DO $$
BEGIN
    IF (SELECT count(*) FROM source_history) <> 300 OR
       (SELECT count(DISTINCT specialty_id) FROM source_history) <> 75 THEN
        RAISE EXCEPTION 'Expected 75 specialties and four years per specialty';
    END IF;
    IF EXISTS (
        SELECT 1 FROM source_history h
        LEFT JOIN public.specialties s ON s.id = h.specialty_id
        LEFT JOIN public.universities u ON u.id = s.university_id
        WHERE (s.name, u.name, s.study_format)
              IS DISTINCT FROM (h.specialty, h.university, h.study_format)
    ) THEN
        RAISE EXCEPTION 'Catalog mismatch. Verify university, specialty, ID and study format';
    END IF;
END $$;

\if :demo_2026
DO $$
BEGIN
    IF current_database() <> 'university_demo_2026' OR
       EXISTS (SELECT 1 FROM public.admission_history WHERE year >= 2026) THEN
        RAISE EXCEPTION 'Use university_demo_2026 without actuals from 2026 onwards';
    END IF;
END $$;
DELETE FROM source_history WHERE year >= 2026;
CREATE TEMP TABLE demo_rt (
    specialty_id integer NOT NULL,
    year integer NOT NULL CHECK (year = 2026),
    rt_number integer NOT NULL CHECK (rt_number IN (1, 2)),
    avg_score numeric NOT NULL CHECK (avg_score BETWEEN 0 AND 400),
    synthetic boolean NOT NULL CHECK (synthetic),
    PRIMARY KEY (specialty_id, year, rt_number)
) ON COMMIT DROP;
\copy demo_rt FROM 'rt_2026_synthetic.csv' WITH (FORMAT csv, HEADER MATCH)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM (SELECT DISTINCT specialty_id FROM source_history WHERE pass_score IS NOT NULL) h
        FULL JOIN (SELECT specialty_id, count(*) AS n FROM demo_rt GROUP BY specialty_id) r
            USING (specialty_id)
        WHERE h.specialty_id IS NULL OR r.n IS DISTINCT FROM 2
    ) THEN
        RAISE EXCEPTION 'Expected two synthetic stages for each specialty with history';
    END IF;
END $$;
INSERT INTO public.rt_results (specialty_id, year, rt_number, avg_score, synthetic)
SELECT specialty_id, year, rt_number, avg_score, true FROM demo_rt
ON CONFLICT (specialty_id,year,rt_number) DO UPDATE SET synthetic = true;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM demo_rt r JOIN public.rt_results v USING (specialty_id, year, rt_number)
        WHERE v.avg_score <> r.avg_score::double precision
    ) THEN
        RAISE EXCEPTION 'Existing RT values differ from demo data';
    END IF;
END $$;
\else
DO $$
BEGIN
    IF current_database() = 'university_demo_2026' THEN
        RAISE EXCEPTION 'Use -v demo_2026=1 in university_demo_2026';
    END IF;
END $$;
\endif

-- Only repair known transcription errors from the previous archive, never custom scores.
UPDATE public.admission_history a SET pass_score=h.pass_score
FROM source_history h JOIN public.admission_sources d USING (specialty_id,year)
WHERE (a.specialty_id,a.year)=(h.specialty_id,h.year)
  AND (a.specialty_id,a.year,a.pass_score,h.pass_score)=(158,2023,375,275)
  AND d.source_url='https://abiturient.by/node/11394/inrates/2023'
  AND h.source_url='https://abitur.bsuir.by/prokhodnye-bally-2023-goda';

INSERT INTO public.admission_history (specialty_id, year, pass_score)
SELECT specialty_id, year, pass_score FROM source_history WHERE pass_score IS NOT NULL
ON CONFLICT DO NOTHING;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM source_history h JOIN public.admission_history v USING (specialty_id, year)
        WHERE v.pass_score IS DISTINCT FROM h.pass_score::double precision
    ) THEN
        RAISE EXCEPTION 'Existing admission scores differ from CSV';
    END IF;
END $$;
CREATE TEMP TABLE source_paid (LIKE public.admission_paid INCLUDING ALL) ON COMMIT DROP;
\copy source_paid (specialty_id,year,paid_score,source_url,source_name,note,paid_partial_score) FROM 'paid.csv' WITH (FORMAT csv, HEADER MATCH)
\if :demo_2026
DELETE FROM source_paid WHERE year >= 2026;
\endif
UPDATE public.admission_paid a SET paid_score=s.paid_score
FROM source_paid s
WHERE (a.specialty_id,a.year)=(s.specialty_id,s.year)
  AND a.source_url='https://abiturient.by/node/11394/inrates/'||a.year
  AND s.source_url='https://abitur.bsuir.by/prokhodnye-bally-'||a.year||'-goda'
  AND ((a.specialty_id,a.year,a.paid_score,s.paid_score) IN
          ((121,2024,258,269),(123,2024,269,258),(147,2023,377,277))
       OR ((a.specialty_id,a.year,a.paid_score,s.paid_partial_score)=(127,2026,206,206)
           AND s.paid_score IS NULL));

DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM source_paid p LEFT JOIN source_history h USING (specialty_id,year)
        LEFT JOIN public.admission_paid v USING (specialty_id,year)
        WHERE h.specialty_id IS NULL
          OR (v.paid_score IS NOT NULL AND p.paid_score IS DISTINCT FROM v.paid_score)
          OR (v.paid_partial_score IS NOT NULL AND p.paid_partial_score IS DISTINCT FROM v.paid_partial_score)
          OR p.paid_partial_score > p.paid_score
          OR (p.paid_score IS NULL AND p.paid_partial_score IS NULL AND p.note IS NULL)
    ) THEN
        RAISE EXCEPTION 'Paid scores do not match history keys or existing facts';
    END IF;
END $$;
INSERT INTO public.admission_paid AS old SELECT * FROM source_paid
ON CONFLICT (specialty_id,year) DO UPDATE SET
    paid_score = coalesce(excluded.paid_score,old.paid_score),
    paid_partial_score = coalesce(excluded.paid_partial_score,old.paid_partial_score),
    source_url = excluded.source_url, source_name = excluded.source_name, note = excluded.note;

INSERT INTO public.admission_sources (specialty_id,year,partial_score,source_url,source_name,note)
SELECT specialty_id,year,partial_score,source_url,source_name,note FROM source_history
ON CONFLICT (specialty_id,year) DO UPDATE SET
    partial_score = excluded.partial_score, source_url = excluded.source_url,
    source_name = excluded.source_name, note = excluded.note;

SELECT university, count(pass_score) AS pass_scores,
       count(*) FILTER (WHERE pass_score IS NULL AND partial_score IS NOT NULL) AS partial_only,
       count(*) FILTER (WHERE pass_score IS NULL AND partial_score IS NULL) AS unavailable
FROM source_history GROUP BY university ORDER BY university;
COMMIT;
