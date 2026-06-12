#!/bin/sh
# Container entrypoint (PID 1). Prepares config from the environment + music
# volume, then hands off to supervisord which runs icecast + liquidsoap + sonic.
set -eu

: "${ICECAST_SOURCE_PASSWORD:?ICECAST_SOURCE_PASSWORD must be set}"
: "${ICECAST_ADMIN_PASSWORD:?ICECAST_ADMIN_PASSWORD must be set}"
: "${ICECAST_RELAY_PASSWORD:=$ICECAST_SOURCE_PASSWORD}"
export ICECAST_SOURCE_PASSWORD ICECAST_ADMIN_PASSWORD ICECAST_RELAY_PASSWORD

MUSIC_DIR="${SONIC_MUSIC_DIR:-/music}"
export SONIC_MUSIC_DIR="$MUSIC_DIR"
BITRATE="${SONIC_BITRATE:-128}"

# Runtime dirs (the music volume may only be mounted now).
mkdir -p /var/log/icecast2 /run/icecast2 /etc/liquidsoap
chown -R icecast2:icecast /var/log/icecast2 /run/icecast2 2>/dev/null || true

# Render the Icecast config, substituting only the password placeholders.
envsubst '${ICECAST_SOURCE_PASSWORD} ${ICECAST_RELAY_PASSWORD} ${ICECAST_ADMIN_PASSWORD}' \
  < /etc/icecast2/icecast.xml.tmpl > /etc/icecast2/icecast.xml

# Generate one Liquidsoap output per category found in the music volume.
/usr/local/bin/sonic gen-config \
  --music="$MUSIC_DIR" \
  --out=/etc/liquidsoap/radio.liq \
  --icecast-host=127.0.0.1 \
  --icecast-port=8000 \
  --bitrate="$BITRATE"

# Fail fast on any Liquidsoap syntax problem before launching the supervisor.
liquidsoap --check /etc/liquidsoap/radio.liq

exec supervisord -c /etc/supervisor/conf.d/sonic.conf
