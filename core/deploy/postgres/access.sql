\set ON_ERROR_STOP on
\getenv app_pass APP_PASSWORD
SELECT 'CREATE ROLE idf_app LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='idf_app') \gexec
ALTER ROLE idf_app PASSWORD :'app_pass';
GRANT USAGE ON SCHEMA public TO idf_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO idf_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO idf_app;
REVOKE UPDATE, DELETE ON audit_entries FROM idf_app;
REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM idf_app;
SELECT 'CREATE PUBLICATION idf_analytics' WHERE NOT EXISTS (SELECT FROM pg_publication WHERE pubname='idf_analytics') \gexec
\ir publication.sql
