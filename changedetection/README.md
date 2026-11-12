# changedetection.io

Website change detection and monitoring.

Docs / upstream compose: https://github.com/dgtlmoon/changedetection.io/blob/master/docker-compose.yml

Assumptions:
- Image pinned to `0.70.3` (latest release); upstream example is untagged.
- Container listens on 5000; exposed via Traefik on the `intranet` network.
- Persistent datastore lives in `/data/config_storage/changedetection`.
- Optional browser sidecars (sockpuppetbrowser / selenium) from upstream are not included.
