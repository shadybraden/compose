FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:0f1f416ce714f39f439532fb32cc5cd45cf285d56824662a0bd0ea3d6b8e3317

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
