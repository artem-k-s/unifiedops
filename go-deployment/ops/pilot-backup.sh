#!/usr/bin/env bash
# Linux. Never expose a decrypted dump to pg_restore before authenticating it.
set -euo pipefail
umask 077
ops=$(cd "$(dirname "$0")" && pwd)
fail() { echo "$*" >&2; exit 1; }
if [[ ${1:-} != verify ]]; then source "$ops/pilot-lock.sh"; fi
if [[ ${1:-} == age ]]; then
    read -r stamp name <"$PILOT_DIR/last-backup"
    [[ $stamp =~ ^[0-9]{10}$ && $name =~ ^unifiedops-[0-9]{8}T[0-9]{6}Z-[a-zA-Z0-9]{8}\.pgdump\.gpg$ ]] || fail 'Invalid backup receipt'
    age=$(( $(date +%s) - 10#$stamp ))
    [[ $age -ge 0 && $age -le 90000 ]] || fail 'Backup stale or clock skew'
    [[ $(findmnt -rn -T "${BACKUP_DIR:?}" -o SOURCE) == "${BACKUP_SOURCE:?}" && -s $BACKUP_DIR/$name ]] || fail 'Backup unavailable'
    echo "Last verified backup age: $age seconds"
    exit 0
fi
key=${BACKUP_KEY_FILE:?private 32-byte random hex key file required}
[[ $key == /* && -f $key && ! -L $key && $(stat -c %u:%a "$key") == "$UID:600" ]] || fail 'Unsafe backup key permissions'
[[ $(<"$key") =~ ^[0-9a-f]{64}$ ]] || fail 'Invalid backup key'
[[ $(findmnt -rn -T /dev/shm -o FSTYPE) == tmpfs ]] || fail 'Need private scratch space on tmpfs'
scratch=$(mktemp -d /dev/shm/uo.XXXXXXXX)
partial=
cleanup() {
    gpgconf --homedir "$scratch" --kill gpg-agent || true
    rm -rf -- "$scratch"
    if [[ -n $partial ]]; then rm -f -- "$partial"; fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM
crypt() {
    gpg --no-options --homedir "$scratch" --batch --no-tty --no-symkey-cache \
        --pinentry-mode loopback --passphrase-fd 3 "$@" 3<"$key"
}
decrypt() {
    crypt --status-fd 4 --output "$scratch/dump" --decrypt -- "$1" 4>"$scratch/status"
    grep -qx '\[GNUPG:\] GOODMDC' "$scratch/status" || fail 'Unauthenticated archive'
}
verify() {
    # Fresh PG15 process, anonymous data volume removed on exit, no network or host mounts.
    local image
    image=$(awk '/^FROM postgres:15\./ {print $2}' "$ops/../Dockerfile.postgres")
    [[ $image =~ @sha256:[a-f0-9]{64}$ ]] || fail 'Unpinned PostgreSQL image'
    docker run --rm -i --network none --cap-drop ALL --security-opt no-new-privileges \
        --user 70:70 "$image" sh -ec '
        initdb -D "$PGDATA" --auth-local=trust --auth-host=reject </dev/null >/dev/null
        pg_ctl -D "$PGDATA" -o "-c listen_addresses= -k /tmp" -w start </dev/null >/dev/null
        pg_restore -h /tmp -d postgres --no-owner --no-acl --single-transaction --exit-on-error
        psql -h /tmp -X -Atqc "SELECT EXISTS(SELECT FROM tenants) AND NOT EXISTS(SELECT FROM sessions)" | grep -qx t
        pg_ctl -D "$PGDATA" -m fast -w stop >/dev/null
    ' <"$scratch/dump"
}
case ${1:-} in
    backup|local-check)
        dest=${BACKUP_DIR:?private destination required}
        [[ $dest == /* && -d $dest && ! -L $dest && $(stat -c %u:%a "$dest") == "$UID:700" ]] || fail 'Unsafe archive directory'
        cd -P "$dest"
        if [[ $1 == backup ]]; then
            [[ $(findmnt -rn -T "$PWD" -o SOURCE) == "${BACKUP_SOURCE:?expected remote mount source}" ]] || fail 'Wrong backup mount'
            [[ $(findmnt -rn -T "$PWD" -o FSTYPE) =~ ^(nfs4?|cifs|fuse.sshfs)$ ]] || fail 'Missing remote backup mount'
        fi
        [[ $(realpath "$key") != "$PWD/"* ]] || fail 'Keep the key separate from archives'
        partial=$(mktemp .pending.XXXXXXXX)
        docker compose --env-file /dev/null -p "${COMPOSE_PROJECT_NAME:?explicit Compose project required}" \
            -f "$ops/../docker-compose.production.yml" exec -T postgres pg_dump -U aidevops -d aidevops \
            -Fc --exclude-table-data=public.sessions |
            crypt --cipher-algo AES256 --force-mdc --compress-algo none --symmetric --output - >"$partial"
        decrypt "$partial"
        verify
        final="unifiedops-$(date -u +%Y%m%dT%H%M%SZ)-${partial##*.}.pgdump.gpg"
        sync -f "$partial"
        ln -T -- "$partial" "$final"
        sync -f .
        if [[ $1 == backup ]]; then
            receipt=$(mktemp "$PILOT_DIR/.receipt.XXXXXXXX")
            printf '%s %s\n' "$(date +%s)" "$final" >"$receipt"
            mv -T "$receipt" "$PILOT_DIR/last-backup"
        fi
        printf 'Verified archive: %s/%s\n' "$PWD" "$final"
        ;;
    verify)
        decrypt "${2:?archive required}"
        verify
        ;;
    restore)
        [[ ${3:-} =~ ^recovery_[a-z0-9_]{1,48}$ ]] || fail 'Use a new recovery_ database'
        decrypt "${2:?archive required}"
        verify
        export UNIFIEDOPS_COMPOSE_FILE="$ops/../docker-compose.production.yml"
        export UNIFIEDOPS_ENV_FILE=/dev/null UNIFIEDOPS_COMPOSE_PROJECT=${COMPOSE_PROJECT_NAME:?}
        bash "$ops/postgres-snapshot.sh" restore "$3" "$scratch/dump"
        ;;
    *) fail 'Usage: pilot-backup.sh backup | age | local-check | verify FILE | restore FILE recovery_NAME' ;;
esac
