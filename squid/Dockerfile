FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:aba93764de720d545fbee75e3fcde7ae69a9b934930e4f79241745d9403cb51c

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
