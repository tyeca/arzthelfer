#!/bin/sh
# Runs once, when the PostgreSQL volume is created (docker-entrypoint-initdb.d).
# Creates the restricted login users of the services; the group roles and
# their privileges come from the migrations. Passwords come from .env.
set -eu
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD is not set}"
: "${SCHEDULER_DB_PASSWORD:?SCHEDULER_DB_PASSWORD is not set}"
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
	-v app_pw="$APP_DB_PASSWORD" -v sched_pw="$SCHEDULER_DB_PASSWORD" <<'SQL'
CREATE ROLE app_rw NOLOGIN;
CREATE ROLE app_scheduler NOLOGIN;
CREATE ROLE arzthelfer_app LOGIN PASSWORD :'app_pw' IN ROLE app_rw;
CREATE ROLE arzthelfer_scheduler LOGIN PASSWORD :'sched_pw' IN ROLE app_scheduler;
REVOKE ALL ON DATABASE :"DBNAME" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"DBNAME" TO arzthelfer_app, arzthelfer_scheduler;
SQL
