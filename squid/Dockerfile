FROM docker.io/ubuntu/squid:7.2-26.04_edge@sha256:0f1f416ce714f39f439532fb32cc5cd45cf285d56824662a0bd0ea3d6b8e3317 AS squid-base

# The base image has no chown, so do the ownership fix in a stage that has coreutils.
FROM docker.io/library/ubuntu:26.04 AS rootfs
COPY --from=squid-base / /rootfs/
COPY squid-log-level.awk /rootfs/usr/local/bin/squid-log-level.awk
COPY squid-log-layer.yaml /rootfs/var/lib/pebble/default/layers/002-squid-log.yaml
# The base sets these to uid 584792, which maul's rootless subuid range can't map.
# Run as root (pebble), so /run is root-owned. Squid drops to its proxy user (13), so its cache and log dirs go to 13.
RUN chown 0:0 /rootfs/run /rootfs/run/lock \
 && chown -R 13:13 /rootfs/var/log/squid /rootfs/var/spool/squid

FROM scratch
COPY --from=rootfs /rootfs/ /
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENTRYPOINT ["/usr/bin/pebble", "enter"]
# Run as root in the container. Squid drops to its own proxy user.
USER 0
