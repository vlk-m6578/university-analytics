#!/bin/sh
set -eu
initialize_university_database() (
    run_sql() {
        psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"
    }
    cd /data/catalog
    run_sql -f /migrations/001_schema.sql -f /migrations/admission_history.sql -f seed.sql
    cd /data/admissions
    run_sql -f import.sql
    run_sql -1 -f samples.sql
)
initialize_university_database
