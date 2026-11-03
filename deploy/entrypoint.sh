#!/bin/sh
set -e
# Ensure /data exists and is owned by p2p user (uid 10001)
if [ ! -d /data ]; then
    mkdir -p /data
fi
chown 10001:10001 /data
# Drop privileges to p2p user
exec su-exec 10001:10001 "$@"
