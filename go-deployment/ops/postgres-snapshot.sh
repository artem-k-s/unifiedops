#!/usr/bin/env bash
set -euo pipefail

usage() {
    printf 'Usage: %s backup|restore DATABASE ARCHIVE\n' "$0" >&2
}

if [[ $# != 3 || ( "$1" != backup && "$1" != restore ) ]]; then
    usage
    exit 2
fi
database=$2
archive=$3
if [[ ! "$database" =~ ^[a-zA-Z0-9_]{1,63}$ ]]; then
    printf '%s\n' 'Use a database name of at most 63 letters, digits or underscores.' >&2
    exit 2
fi

deployment_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
compose_file=${UNIFIEDOPS_COMPOSE_FILE:-"$deployment_dir/docker-compose.yml"}
compose_args=()
env_file=${UNIFIEDOPS_ENV_FILE:-"$deployment_dir/../.env"}
if [[ -f "$env_file" || -n "${UNIFIEDOPS_ENV_FILE:-}" ]]; then
    compose_args+=(--env-file "$env_file")
fi
if [[ -n "${UNIFIEDOPS_COMPOSE_PROJECT:-}" ]]; then
    compose_args+=(-p "$UNIFIEDOPS_COMPOSE_PROJECT")
fi
postgres() {
    docker compose "${compose_args[@]}" -f "$compose_file" exec -T postgres "$@"
}

if [[ "$1" == backup ]]; then
    # Stage in the destination directory and publish without replacing an archive.
    umask 077
    temporary=$(mktemp -- "$(dirname -- "$archive")/.unifiedops-pg.XXXXXX")
    trap 'rm -f -- "$temporary"' EXIT
    postgres sh -eu -c '
        exec pg_dump --username="$POSTGRES_USER" --dbname="$1" --format=custom             --exclude-table-data=public.sessions
    ' sh "$database" > "$temporary"
    postgres pg_restore --list < "$temporary" > /dev/null
    ln -T -- "$temporary" "$archive"
    printf 'Created archive: %s\n' "$archive"
    exit
fi

# Validate the archive first. createdb refuses an existing target.
postgres pg_restore --list < "$archive" > /dev/null
postgres sh -eu -c '
    exec createdb --username="$POSTGRES_USER" --maintenance-db=postgres -- "$1"
' sh "$database"
if ! postgres sh -eu -c '
    exec pg_restore --username="$POSTGRES_USER" --dbname="$1"         --no-owner --no-acl --single-transaction --exit-on-error
' sh "$database" < "$archive"; then
    printf 'Restore failed. Database %s was created and retained for inspection.\n' "$database" >&2
    exit 1
fi
# --no-acl omits the administrative function's PUBLIC restriction (schema 026+).
postgres sh -eu -c '
    exec psql -X -v ON_ERROR_STOP=1 --username="$POSTGRES_USER" --dbname="$1"
' sh "$database" <<'SQL'
DO $$
BEGIN
    IF to_regprocedure('public.retire_agent_key(uuid,uuid,uuid,text,text)') IS NOT NULL THEN
        REVOKE ALL ON FUNCTION public.retire_agent_key(uuid,uuid,uuid,text,text) FROM PUBLIC;
    END IF;
END;
$$;
SQL
printf 'Restored into new database: %s\n' "$database"
