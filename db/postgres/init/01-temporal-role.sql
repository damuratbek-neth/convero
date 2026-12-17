CREATE USER temporal WITH PASSWORD 'local-dev-only' LOGIN;
CREATE DATABASE temporal OWNER temporal;
GRANT ALL PRIVILEGES ON DATABASE temporal TO temporal;
