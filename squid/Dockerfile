FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:33d4994052b7e322714db276d55535369f1a53f9002c6c858798eb72f58fb495

COPY squid-log-level.awk /usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /var/lib/pebble/default/layers/002-squid-log.yaml
