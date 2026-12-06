FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:73e666d4585680e157a05e2c44165fa1b19031b2d8d854b22ae81eaa77fc5598

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
