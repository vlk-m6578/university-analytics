\set ON_ERROR_STOP on
BEGIN;
\copy universities (id,name,city,lat,lon,has_dormitory) FROM 'universities.csv' WITH (FORMAT csv, HEADER MATCH)
\copy specialties (id,university_id,name,pass_score_budget,pass_score_paid,direction,study_format,medal_admission) FROM 'specialties.csv' WITH (FORMAT csv, HEADER MATCH)
DO $$ BEGIN
    IF (SELECT count(*) FROM universities) <> 20 OR (SELECT count(*) FROM specialties) <> 171 THEN
        RAISE EXCEPTION 'Catalog seed requires an empty database';
    END IF;
END $$;
SELECT setval(pg_get_serial_sequence('universities','id'),max(id)) FROM universities;
SELECT setval(pg_get_serial_sequence('specialties','id'),max(id)) FROM specialties;
\i cities.sql
INSERT INTO cities (name,lat,lon)
SELECT DISTINCT ON (city) city,lat,lon FROM universities WHERE lat IS NOT NULL AND lon IS NOT NULL ORDER BY city,id
ON CONFLICT DO NOTHING;
COMMIT;
