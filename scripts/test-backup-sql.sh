#!/usr/bin/env bash
# Run only in an isolated, unprivileged Linux test environment.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
for tool in initdb pg_ctl createdb pg_dump pg_restore psql mariadb-install-db mariadbd mariadb mariadb-dump openssl go; do
  command -v "$tool" >/dev/null
done
work="$(mktemp -d)"
base="$(dirname "$(dirname "$(command -v mariadbd)")")"
export PGHOST=127.0.0.1 PGPORT=55432 TULPAR_MYSQL_ADMIN_HOST=127.0.0.1 TULPAR_MYSQL_ADMIN_PORT=53306
unset PGUSER PGDATABASE PGSERVICE PGOPTIONS PGPASSFILE
unset RESTIC_REPOSITORY
pw="$(openssl rand -hex 18)"
export TULPAR_TEST_EPHEMERAL_PASSWORD="$pw"
cleanup() {
  if [[ -n "${mpid:-}" ]]; then
    kill "$mpid" 2>/dev/null || true
    wait "$mpid" || true
  fi
  if [[ -f "$work/pg/postmaster.pid" ]]; then
    pg_ctl -D "$work/pg" stop || return 1
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
echo "$pw" >"$work/pw"
initdb -D "$work/pg" --locale=C --encoding=UTF8 -U fixture -A scram-sha-256 --pwfile="$work/pw" >/dev/null
pg_ctl -D "$work/pg" -o "-c listen_addresses=127.0.0.1 -p 55432 -c unix_socket_directories=''" -l "$work/pglog" start
PGPASSWORD="$pw" psql -X -U fixture -d postgres -v ON_ERROR_STOP=1 <<SQL
CREATE ROLE tenant_test LOGIN CREATEDB PASSWORD '$pw';
CREATE DATABASE source_postgresql OWNER tenant_test;
SQL
mariadb-install-db --no-defaults --basedir="$base" --datadir="$work/my" --auth-root-authentication-method=socket >"$work/install" 2>&1
cat >"$work/init.sql" <<SQL
CREATE USER 'fixture'@'127.0.0.1' IDENTIFIED BY '$pw';
GRANT ALL PRIVILEGES ON *.* TO 'fixture'@'127.0.0.1' WITH GRANT OPTION;
CREATE USER 'tenant_test'@'localhost' IDENTIFIED BY '$pw';
CREATE DATABASE source_mariadb;
GRANT ALL ON source_mariadb.* TO 'tenant_test'@'localhost';
GRANT ALL ON \`restore_%\`.* TO 'tenant_test'@'localhost';
SQL
mariadbd --no-defaults --basedir="$base" --datadir="$work/my" --bind-address=127.0.0.1 --port=53306 --socket= --init-file="$work/init.sql" --pid-file="$work/my.pid" >"$work/mylog" 2>&1 &
mpid=$!
for i in {1..50}; do
  kill -0 "$mpid"
  if MYSQL_PWD="$pw" mariadb --no-defaults -h127.0.0.1 -P53306 -utenant_test -e 'SELECT 1' source_mariadb >/dev/null 2>&1; then break; fi
  sleep 0.2
done
[[ "$(cat "$work/my.pid")" == "$mpid" ]]
go test ./internal/modules -run '^TestIsolatedDatabaseRestore$' -count=1 -v
