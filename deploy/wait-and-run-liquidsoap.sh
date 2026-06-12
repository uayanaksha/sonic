#!/bin/sh
# Wait for Icecast to accept connections, then run Liquidsoap. Prevents
# Liquidsoap from failing its source connection during the brief window before
# Icecast is listening.
set -eu
/usr/local/bin/sonic wait --addr 127.0.0.1:8000 --timeout 60s
exec liquidsoap /etc/liquidsoap/radio.liq
