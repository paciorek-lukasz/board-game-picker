#!/bin/sh
# Creates one database and one login role per service on the shared local PostgreSQL
# instance. Credentials are for local development only.
#
# Idempotent: it runs automatically on the first start of an empty data volume
# (docker-entrypoint-initdb.d) and by hand through `make createdb`, which also covers
# a volume that already existed before a service was added.
set -eu

create_database() {
  svc=$1
  password=$2
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
    -v svc="$svc" -v pw="$password" <<'SQL'
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', :'svc', :'pw')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'svc') \gexec

SELECT format('CREATE DATABASE %I OWNER %I', :'svc', :'svc')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'svc') \gexec

-- a service must not be able to connect to another service's database
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', :'svc') \gexec
SQL
}

create_database catalog catalog
create_database users users
create_database auth auth
