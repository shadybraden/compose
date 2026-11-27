FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:51e524f1b8c72b5ce15c288ba0b1618771cee09dc1a317b0dd7d81dc4f441312

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
