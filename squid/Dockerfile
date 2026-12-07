FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:5c111d4efdde4da3381c187bdfb4ceb2b64d2f933170e95f4cc5b687a62f6c43

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
