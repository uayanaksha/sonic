# syntax=docker/dockerfile:1

# ---- build stage: compile the Go binary (templates/static are embedded) ----
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false \
    -ldflags="-s -w" -o /out/sonic ./cmd/sonic

# ---- runtime stage: Liquidsoap (modern, full codecs) + Icecast + supervisor ----
# Base on the official savonet image: Debian-based with a current Liquidsoap and
# the full decoder/encoder set (the Debian apt package lags and can omit codecs).
FROM savonet/liquidsoap:v2.4.4
USER root
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        icecast2 supervisor gettext-base ffmpeg ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/sonic /usr/local/bin/sonic
COPY deploy/supervisord.conf /etc/supervisor/conf.d/sonic.conf
COPY deploy/icecast.xml.tmpl /etc/icecast2/icecast.xml.tmpl
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
COPY deploy/wait-and-run-liquidsoap.sh /usr/local/bin/wait-and-run-liquidsoap.sh
RUN chmod +x /usr/local/bin/entrypoint.sh /usr/local/bin/wait-and-run-liquidsoap.sh \
    && mkdir -p /etc/liquidsoap /run/icecast2 /var/log/icecast2

EXPOSE 8080
VOLUME ["/music"]
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
