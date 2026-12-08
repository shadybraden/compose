# changedetection.io

Website change detection and monitoring.

Docs / upstream compose: https://github.com/dgtlmoon/changedetection.io/blob/master/docker-compose.yml

Assumptions:
- Image pinned to `0.70.3` (latest release); upstream example is untagged.
- Container listens on 5000; exposed via Traefik on the `intranet` network.
- Persistent datastore lives in `/data/config_storage/changedetection`.
- `browser-sockpuppet-chrome` sidecar (sockpuppetbrowser `0.0.4`) is included for JavaScript-heavy pages; the main service reaches it via `PLAYWRIGHT_DRIVER_URL`.
- The upstream selenium-chrome sidecar is deprecated upstream and not included.
