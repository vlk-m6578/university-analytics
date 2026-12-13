\set ON_ERROR_STOP on
-- Run with psql -1 from /data/admissions. Existing surveys and RT take precedence.
DO $$ BEGIN
    IF current_database() <> 'university_local' THEN
        RAISE EXCEPTION 'Samples require university_local';
    END IF;
END $$;
LOCK TABLE form_responses, rt_results IN SHARE ROW EXCLUSIVE MODE;
SELECT NOT EXISTS (SELECT FROM form_responses)
   AND NOT EXISTS (SELECT FROM rt_results) AS empty_inputs \gset
\if :empty_inputs
\copy rt_results (specialty_id,year,rt_number,avg_score,synthetic) FROM 'rt_2026_synthetic.csv' WITH (FORMAT csv, HEADER MATCH)
\i /generate_test_data.sql
\endif
