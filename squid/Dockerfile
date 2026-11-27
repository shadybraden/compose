FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:87b9c6914ee08e7ca7b25a375e71ae84786035a86e689372d00e523a15c415e9

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
