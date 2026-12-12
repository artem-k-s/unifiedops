# Source from maintenance scripts. Linux flock belongs to the open file
# description. Nested migration -> backup reuses the already locked descriptor.
: "${PILOT_DIR:?private local runtime directory required}"
[[ -d $PILOT_DIR && $PILOT_DIR == /* && ! -L $PILOT_DIR && $(stat -c %u:%a "$PILOT_DIR") == "$UID:700" ]] || exit 1
if [[ ! /proc/self/fd/9 -ef $PILOT_DIR ]]; then
    exec 9<"$PILOT_DIR"
fi
flock -n 9 || { echo 'Pilot maintenance busy' >&2; exit 75; }
