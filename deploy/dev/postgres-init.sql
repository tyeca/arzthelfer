-- Local development only: runtime login users with fixed dev passwords.
-- In production these users are created by the operator with generated
-- passwords (see docs/architecture.md), never with these values.
CREATE ROLE app_rw NOLOGIN;
CREATE ROLE app_scheduler NOLOGIN;
CREATE ROLE arzthelfer_app LOGIN PASSWORD 'dev-app-password' IN ROLE app_rw;
CREATE ROLE arzthelfer_scheduler LOGIN PASSWORD 'dev-scheduler-password' IN ROLE app_scheduler;
