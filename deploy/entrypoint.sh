#!/bin/sh
# Starts lister as an unprivileged user. Fly mounts the volume owned by root,
# so this hands /data to the lister user first.
set -eu
mkdir -p /data
chown -R lister:lister /data
if [ -z "${BUCKET_NAME:-}" ] && [ -n "${FLY_APP_NAME:-}" ] && [ "${LISTER_NO_BACKUPS:-}" != "1" ]; then
	# Starting without backups would create a fresh database that a later
	# restore skips. Run `fly storage create`, or set LISTER_NO_BACKUPS=1.
	echo "BUCKET_NAME isn't set: refusing to start on Fly without backups" >&2
	exit 1
fi
if [ -n "${BUCKET_NAME:-}" ]; then
	# On a new, empty volume, restore the latest backup before starting.
	su-exec lister litestream restore -config /etc/litestream.yml -if-db-not-exists -if-replica-exists /data/lister.db
	exec su-exec lister litestream replicate -config /etc/litestream.yml -exec /usr/local/bin/lister
fi
echo "BUCKET_NAME isn't set: running without backups" >&2
exec su-exec lister /usr/local/bin/lister
