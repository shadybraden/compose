# AGENTS.md

Guidance for AI agents working in this repo. Read this before changing anything that touches maul.

## What this repo is

A compose-based homelab. Two deployment targets share the repo:

- **Maul (podman, this doc's focus).** Fedora CoreOS host at `10.1.2.69`, deployed by Ansible from Forgejo Actions. Service folders named `*-podman` (plus `chhoto-url` and others) are the maul containers. Their compose files are rootless podman compose.
- **Docker hosts (Komodo).** The other service folders (`dozzle/`, `homepage/`, `tinyauth/`, `traefik/`, etc.) are Docker compose for the Komodo-managed hosts. Their compose files often reference Komodo paths such as `/data/config_storage/komodo/...`. The separate IaC repo is what Komodo deploys from; this repo is the podman side of the same homelab. Do not switch a Komodo compose file to podman unless asked. Create a `-podman` copy instead.

## Maul

- **Host:** Fedora CoreOS, `10.1.2.69`. The same IP is used for two Ansible users, `core` and `maul`.
- **Users:** `maul` runs rootless podman and owns the service data. `core` runs the host-level Ansible tasks (`rpm-ostree`, sysctl, reboots).
- **SSH:** key-only (`PasswordAuthentication no`, `PermitRootLogin no`), `AllowUsers core maul`, `MaxAuthTries 3`. SSH is only allowed from `10.1.1.0/24` by firewalld.
- **Semi-airgapped:** the host cannot reach `docker.io`, `git.holmlab.org`, or `infisical.holmlab.org` directly. Egress is forced through the squid proxy at `10.1.1.65:3128`, which only allows CONNECT to a short allowlist (Fedora, Quay, Let's Encrypt, Cloudflare API). Anything else from maul must be pulled by the CI runner and transferred.
- **Proxy handling:** `/etc/profile.d/proxy.sh` sets `http(s)_proxy` with `NO_PROXY` for `localhost`, `shadybraden.com`, and `.shadybraden.com`. Podman passes host proxy variables into containers, so containers that call each other need `NO_PROXY` too. `traefik-podman` sets `NO_PROXY` for `tinyauth`, `10.89.0.0/24` (intranet), `10.90.0.0/24` (intranet-backend), `10.96.0.0/24` (metrics), and the maul domains. `grafana-podman` and `prometheus` set `NO_PROXY` for `10.96.0.0/24` too. Traefik calls backends by container IP, so the CIDRs matter, not just names.
- **Networks:**
  - `intranet`: `10.89.0.0/24`, external, created by `playbooks/maul.yaml`.
  - `intranet-backend`: `10.90.0.0/24`, internal (no egress), created by `playbooks/maul.yaml`.
  - `docker-socket-read`: internal, subnet left to podman (`podman network inspect docker-socket-read` shows it). Only `socket-proxy` and its clients (`traefik-podman`, `homepage-podman`, `beszel-agent-podman`, `container-exporter`).
  - `docker-socket-control`: internal, subnet left to podman. Only `dozzle-socket-proxy` and `dozzle-podman`.
  - `metrics`: internal, `10.96.0.0/24`, created by `playbooks/maul.yaml`. Only `prometheus`, `traefik-podman` (static `10.96.0.9`), `grafana-podman` (for its Prometheus datasource), `crowdsec` (its Prometheus endpoint on `:6060`), `node-exporter` (host stats on `:9100`), and `container-exporter` (per-container stats on `:9101`), both in `grafana-podman`. Traefik's metrics entrypoint listens on `10.96.0.9:8080` only, so the metrics endpoint is not reachable from `intranet` or `intranet-backend`. Its `ping` stays on the normal `traefik` entrypoint. `crowdsec` also listens on LAPI `:8080` on this network, so `prometheus` and `grafana-podman` can reach LAPI too (it still needs a bouncer key).
  - `nextcloud-aio`: internal, subnet left to podman. Only the `nextcloud-mcc` containers. `nextcloud-aio-apache` is also on `intranet-backend` so Traefik can reach it.
  - Traefik is on both. Backend containers that Traefik should route to are on `intranet-backend` and set `traefik.docker.network=intranet-backend`.
- **Boot:** linger is enabled for `maul` (butane writes `/var/lib/systemd/linger/maul`). `podman-restart.service` and `podman.socket` are enabled by `playbooks/maul.yaml`. Containers with `restart: unless-stopped` come back after reboot only because of `podman-restart`.
- firewalld is installed by `playbooks/core.yaml` (`rpm-ostree install firewalld`, then reboot). The core playbook also enables it and opens TCP 25565 and TCP/UDP 19132 (Bedrock) in the public zone (`ansible.posix.firewalld`, from `requirements.yml`). `butane.yaml` also writes the public zone, so the two should agree.
- **Podman socket:** `${XDG_RUNTIME_DIR}/podman/podman.sock` (`/run/user/<uid>/podman/podman.sock`) is the Docker-compatible socket. Only the proxies in `socket-proxy-podman/` mount it. Nothing else touches it.
  - `socket-proxy` (tecnativa/docker-socket-proxy, `POST=0`): read-only API (containers, events, networks, version). Used by `traefik-podman` (`providers.docker.endpoint: tcp://socket-proxy:2375`) and `homepage-podman` (`docker.yaml` `host: socket-proxy`).
  - `dozzle-socket-proxy`: same reads, plus `ALLOW_START`, `ALLOW_STOP`, `ALLOW_RESTARTS`. Used only by `dozzle-podman` (`DOCKER_HOST=tcp://dozzle-socket-proxy:2375`). Exec, create, delete, and image/volume writes stay blocked. Upstream tecnativa blocks every POST when `POST=0`, and its `ALLOW_*` flags only work when `POST=1`, which would also open `POST /containers/create`. So `dozzle-socket-proxy` mounts `socket-proxy-podman/dozzle-haproxy.cfg.template` over the image template. It is the upstream template with one change at the `http-request deny unless` line: POST is allowed only to `/containers/{id}/(start|stop|restart)`, via one named ACL (`is_control_action`, which ANDs `method POST` with the path regex). HAProxy 3.4 has no built-in `METH_POST` ACL, and `{ }` blocks can't reference named ACLs, so keep it this way. Re-diff it against upstream when the image tag changes.
  - Each proxy is on its own internal network, so a container can only reach the proxy it's attached to. Consumers set `NO_PROXY` for the proxy hostname.
  - The proxies need `label=disable` for SELinux. That is the only remaining `label=disable` on maul (see Hardening).

## Networking

Maul's network is split across two repos:

- **This repo** owns the host side: NetworkManager profiles, the host firewall, and the proxy (`butane.yaml`), plus the container networks (`playbooks/maul.yaml`) and the squid proxy (`squid/`).
- **`../OpenWrt`** (`/code/git/OpenWrt`, a sibling checkout) owns the switch and router side: VLAN 20, the router firewall, DHCP, and DNS. It is the live source of truth for those, so read it directly and don't copy its values here. If `../OpenWrt` is missing, ask the user to restore it.

Key files in `../OpenWrt`:

- `AGENTS.md`: topology (switch ports, VLAN membership), router command notes, troubleshooting log.
- `router-vlan.yaml`: the Ansible playbook that stages VLAN 20, the firewall rules for maul, and the DHCP lease.
- `test-maul-access.sh`: run on maul (`bash test-maul-access.sh`) to check that maul only reaches what it should.
- `pihole/compose.yaml`: the `shadybraden.com` DNS record.

### Layers

| Layer | Setting | Where |
|---|---|---|
| Switch (TL-SG108E) | Port 1 (router uplink) tagged VLAN 20. Port 6 (maul, MAC `30:56:0F:2D:D9:5C`) untagged VLAN 20, PVID 20. | `../OpenWrt/AGENTS.md` (Topology) |
| Router | `br-lan.20` is `10.1.2.1/24`, zone `vlan20`, DHCP pool `.100`–`.249`, static lease `maul` to `10.1.2.69` | `../OpenWrt/router-vlan.yaml` |
| Maul NIC | Static `10.1.2.69/24`, gateway `10.1.2.1`. DHCP profile `wired-dhcp` is the fallback. | `butane.yaml` (`wired-static`, `wired-dhcp`) |
| Maul host firewall | firewalld public zone and direct rules (see below) | `butane.yaml` |
| Proxy | squid at `10.1.1.65:3128`, allowlist for CONNECT on 443 | `squid/compose.yaml`, `squid/squid.conf`, proxy env in `butane.yaml` |
| Containers | `intranet` `10.89.0.0/24` (external), `intranet-backend` `10.90.0.0/24` (internal, no egress) | `playbooks/maul.yaml` |

### Allowed traffic

Router (`../OpenWrt/router-vlan.yaml`). Everything else from VLAN 20 is rejected (zone `forward=REJECT`).

| Flow | Ports | Notes |
|---|---|---|
| LAN `10.1.1.0/24` → maul `10.1.2.69` | TCP 22 | SSH |
| LAN → maul | TCP 443 | HTTPS |
| LAN → maul | TCP 25565 | Minecraft |
| LAN → maul | TCP and UDP 19132 | Minecraft Bedrock |
| WAN → maul (DNAT) | TCP 443, TCP 25565, TCP and UDP 19132, TCP 7881, UDP 7882 | Internet access (19132 is Bedrock, 7881/7882 are Fluxer voice) |
| maul → squid `10.1.1.65` | TCP 3128 only | The only route into `10.1.1.0/24` |
| maul → router `10.1.2.1` | TCP/UDP 53 | DNS, handed out by DHCP option 6 |
| VLAN 20 DHCP | UDP 67–68 | |

Maul host (`butane.yaml`):

- **OUTPUT**: loopback, established, TCP 3128 to `10.1.1.65`, UDP 123 (NTP). Everything else is dropped.
- **FORWARD** from `10.89.0.0/24` (intranet): established, TCP 3128 to `10.1.1.65`. Everything else is dropped.
- **Public zone (INPUT)**: SSH from `10.1.1.0/24` and `10.1.2.0/24`, HTTPS, TCP 25565 (Minecraft Java), TCP and UDP 19132 (Minecraft Bedrock), and TCP 7881 / UDP 7882 (Fluxer voice) from anywhere. The Minecraft Bedrock and voice ports are opened in `playbooks/core.yaml`.
- **Rate limit (`inet maul_ratelimit`)**: a separate nftables table, installed by `playbooks/core.yaml` as `maul-ratelimit.service` (`/etc/nftables/maul-ratelimit.nft`). It runs at input priority -10, before firewalld. A source that opens more than 30 new TCP connections per minute to 443 or 25565 (burst 20) is added to the `banned` set for 10 minutes and dropped. It sees the real client IP, unlike Traefik. Inspect it with `nft list table inet maul_ratelimit`. Tune the rate in the `core.yaml` play vars. `ratelimit_loose_ip` (currently `10.2.1.1`) has its own meter with a looser rate (`ratelimit_loose_rate`, `ratelimit_loose_burst`). Every other source uses the default rate.

Published container ports (for example crafty's `25500-25600`) go through DNAT, not the INPUT zone, so the public zone doesn't govern them.

### Squid allowlist

`squid/squid.conf` allows CONNECT on port 443 only, and only to `fcos_updates` domains (Fedora, Quay, Let's Encrypt, Cloudflare API, and the Mojang/Minecraft hosts), plus `push.fluxer.com` (`fluxer_push`, the Fluxer push relay for the official mobile apps), plus `.nextcloud.com` (`nextcloud_apps`, for Nextcloud app downloads), plus the CrowdSec Central API, blocklist, PAPI, and hub hosts (`crowdsec_hub`, for the `crowdsec` container), plus `plugins.traefik.io` (`traefik_plugins`, for the Traefik CrowdSec bouncer plugin download), plus `build.protomaps.com` (`protomaps_builds`, for extracting PMTiles archives in `protomaps/extract_tiles.sh`). GitHub is not allowlisted. Any request to a GitHub host gets a `403` from squid. Everything else gets `http_access deny all`. Changing the allowlist is a squid change, so verify it with the `curl` in the comment at the bottom of `squid.conf`.

### Open items

These came from comparing the two repos. Check them on the live host or router before relying on them. Don't change `butane.yaml` to fit, because it only applies on first boot.

1. **`wired-static` priority.** `butane.yaml` sets `wired-static` to `autoconnect=true`, priority 101 (above `wired-dhcp` at 100). `../OpenWrt/AGENTS.md` says priority 50, `autoconnect=false`, activated by hand. One of them is stale.
2. **firewalld.** `butane.yaml` writes firewalld zone and direct rules, but the Maul section above says firewalld isn't on FCOS. Confirm which is true on the host.
3. **Host DNS.** The host OUTPUT chain drops UDP and TCP 53, so maul can't reach DNS at `10.1.2.1` even though the router allows it. `test-maul-access.sh` expects the DNS check to pass, so run it to confirm.
4. **Pi-hole path.** DHCP hands out `10.1.2.1` as DNS, and `../OpenWrt/AGENTS.md` says the router's dnsmasq is on port 53530 "because pihole is running on 53". The router has no DNAT to pihole, so it's unclear where pihole listens relative to `10.1.2.1`.

## butane.yaml

`butane.yaml` is the source for the FCOS first-boot config (`config.ign` is its generated output). It defines:

- the `maul` and `core` users and their SSH keys
- sshd hardening (`/etc/ssh/sshd_config.d/10-hardening.conf`)
- zincati update strategy and window
- proxy settings for zincati, rpm-ostreed, the FCOS pinger, and `/etc/profile.d/proxy.sh`
- `firewalld` zone and direct rules: outbound only to the proxy, NTP, and established traffic; everything else dropped; `FORWARD` from `10.89.0.0/24` only to the proxy
- `/etc/selinux/config` (enforcing), `/etc/hostname` (`maul`), linger for `maul`

Ignition only runs on first boot. Changing `butane.yaml` does not change a running host. Edit the live file on the host, or re-provision. Keep `config.ign` in sync with `butane.yaml` when regenerating it.

## CI/CD: `.forgejo/workflows/maul.yaml`

Runs on `tools_container`. Triggers on push to `main` and on `workflow_dispatch` (with a `service` choice, `none` skips deploys).

See IaC repo (typically at .,/IaC) for `tools_container` Dockerfile and build. TLDR: its dind, with some tools installed (curl, infisical cli, etc)
 
`concurrency: maul-deploy` with `cancel-in-progress: false`, so runs queue instead of cancelling each other.

Jobs, in order:

1. **Core**: runs `playbooks/core.yaml` with `CORE_SSH_PRIVATE_KEY`. Bootstraps python3 and podman-compose with `rpm-ostree`, reboots if needed, and installs sysbench and btop. Reboots the host when packages change.
2. **Maul**: needs Core. Runs `playbooks/maul.yaml` with `MAUL_SSH_PRIVATE_KEY`. Creates the networks, enables the podman socket and `podman-restart`, refreshes the shared repo `icons` (→ `~/icons`), and prints the OS version.
3. **Detect**: needs Maul. Works out which services to deploy.
   - Manual dispatch: the `service` input.
   - Push: every service directory in `MAUL_SERVICES` that has any changed file under it (for example, a change to `socket-proxy-podman/dozzle-haproxy.cfg.template` deploys `socket-proxy-podman`). Root-level files are ignored.
4. **Maul-Services**: needs Detect, runs only when Detect found something. Runs `playbooks/maul_service.yaml -e service=<name>` for each.

**`MAUL_SERVICES` is the list of main podman containers.** Currently: `socket-proxy-podman chhoto-url crowdsec traefik-podman tinyauth-podman homepage-podman dozzle-podman s8dicom shadybradencom sistersnsonscom mealie-podman jetlag immich-podman immich_kiosk-podman umami crafty-podman jellyfin-podman trek-podman weather filebrowser-mcc nextcloud-mcc fluxer forgejo-podman ghost grafana-podman haproxy-podman ntfy-podman protomaps beszel-podman beszel-agent-podman automad`. Adding a service means adding its directory name to `MAUL_SERVICES` and to the `options` list of the `service` input. Both places must match.

Failure notifications go to ntfy via `NTFY_TOPIC`. `playbooks/maul.yaml` also compares maul's `VERSION` from `/etc/os-release` with the `metal` release in the Fedora CoreOS stable stream (`builds.coreos.fedoraproject.org/streams/stable.json`, x86_64) and posts to ntfy when they differ. The check runs on the runner, not maul.

**Actions mirror.** Workflows use `uses: https://git.holmlab.org/shady/checkout@v7.0.1`, not `actions/checkout`, so "Set up job" doesn't depend on `data.forgejo.org` or GitHub. `shady/checkout` is a Forgejo pull mirror of `https://github.com/actions/checkout`, and its tags sync from upstream. When bumping checkout, mirror the new tag first, then update the `@` ref in the workflows. `lint.yaml` still uses a GitHub action (`docker-compose-linter/dclint-github-action`), which is not mirrored.

**PR smoke test: `.forgejo/workflows/shadybradencom-smoke.yaml`.** On pull requests that touch `shadybradencom/**`, it runs `.forgejo/scripts/compose_smoke.py shadybradencom` on `tools_container`. The script reads `compose.yaml` and starts the image with rootful podman (`--storage-driver vfs`, host network), then polls `podman healthcheck run` until it passes (up to 180s). The runner is privileged, so nested podman works. The job uses the compose settings but skips resource limits and `init`. Renovate's PR for a new tag triggers it. Other services are not covered yet.

## Deploying a service: `playbooks/maul_service.yaml`

For each service name, the runner:

1. Reads `<service>/compose.yaml` and collects the `image:` values.
2. Pulls each image on the runner, saves it to an archive in `RUNNER_TEMP`, copies it to maul, and loads it (maul cannot reach registries).
3. Logs in to Infisical with `INFISICAL_MAUL_*` secrets and exports two paths: the shared root `/` (for example `DOMAIN`) and `/<service>`. Service values override shared ones. If the service folder doesn't exist in Infisical, the service export is skipped and only `/` is used. Writes the result to `<service>/.env` with mode `0600`.
4. Copies the whole `<service>/` folder to `~/config_storage/<service>/` on maul.
5. Creates per-service state directories where needed (`traefik-podman`: `acme.json` `0600`, `logs`, and `plugins-storage`; `crowdsec`: `data` and `config` (the image fills `config` on first start); `homepage-podman`: `logs` `0777`; `dozzle-podman`: `data` `0777`; `nextcloud-mcc`: its bind-mount folders under `~/config_storage/nextcloud-mcc/` are created only if missing, `apache` at `0777`. Existing folders are never re-moded, because the nextcloud container chowns its folders to subuids, and maul can't chmod them).
6. Runs `XDG_RUNTIME_DIR=/run/user/$(id -u) podman compose -f ~/config_storage/<service>/compose.yaml up -d`. A service with a `live.yaml` is blue/green instead (see below).

Blue/green services are any service folder that has a `live.yaml`. The runner copies `playbooks/files/bluegreen-deploy.sh` to `~/config_storage/bluegreen-deploy.sh` and runs `bash ~/config_storage/bluegreen-deploy.sh ~/config_storage/<service>`. The script is shared by all of them. Services currently on it: `shadybradencom`, `s8dicom`.

- `compose.yaml` defines one service with `container_name: <name>-${COLOR}` and a `healthcheck`. It has no Traefik or homepage labels.
- `live.yaml` holds the Traefik and homepage labels. Only the live color gets it, so Traefik routes to one container. Its router and service names should be unique across services.
- Each color runs as compose project `<service>-<color>`, where `<service>` is the folder name. The script finds containers by the `com.docker.compose.project` label, not by container name.
- The live color is the one with a `traefik.enable=true` label. The script deploys the idle color, runs `podman healthcheck run` on its containers (up to 60s), then recreates the idle color with `live.yaml`. It recreates the old live color without labels, so it keeps running as a standby for rollback. A failed health check stops the new color and leaves the live one alone.

To add a blue/green service: create `<service>/compose.yaml` and `<service>/live.yaml` as above, then add it to `MAUL_SERVICES` and the `service` input options in `.forgejo/workflows/maul.yaml`. `DOMAIN` comes from the shared `/` Infisical path, so `live.yaml` gets the same `${DOMAIN}` as every other service.

Notes:

- Compose files need their `.env` values in Infisical (at the service path or `/`), or interpolation will be empty.
- Config files copied with `copy` keep their repo permissions. Secrets are only in `.env`.

## Shared repos

`playbooks/maul.yaml` defines `shared_repos`. `playbooks/tasks/maul_repo.yaml` clones each repo on the runner when `main`'s commit differs from the one recorded in `~/.revisions/<name>`, clears the destination, and copies the files to maul. `.git` is not copied.

## Sites

- No sites are built by Ansible anymore. Site content ships in versioned images, and `shadybradencom` and `jetlag` deploy like any other service through `MAUL_SERVICES`.
- `shadybradencom/compose.yaml` runs the `git.holmlab.org/shady/shadybradencom` image on `intranet-backend` (listening on 8088).
- `s8dicom/` is a copy of `shadybradencom/` served on `${SHORT_DOMAIN}` (a `/` level Infisical var, a second domain on the same Traefik and haproxy). Its `live.yaml` requests its own certificate (`tls.certresolver=cloudflare`, `tls.domains[0]`), because the `*.${DOMAIN}` cert on `traefik-secure` doesn't cover it.
- `automad/` is the Automad flat-file CMS (`automad/automad:2.0.0-beta.77`), served at `demo.jared.${DOMAIN}` on `intranet`. Like `s8dicom`, it requests its own certificate (`tls.certresolver=cloudflare`, `tls.domains[0]`), because `*.${DOMAIN}` doesn't cover two levels. Container `automad`, router `automad-secure`, data in `~/config_storage/automad/app`.
- `sistersnsonscom/` is a second Automad instance, with container `sistersnsons`, served at `sistersnsons.${DOMAIN}` (one level, so the `*.${DOMAIN}` wildcard cert covers it). It is a plain compose deploy with no `live.yaml`. Its own router (`sistersnsons-secure`), service, compose project (`sistersnsons`), and data (`~/config_storage/sistersnsonscom/app`) let it run alongside `automad/`.
  - Both instances are in `MAUL_SERVICES`. The second instance's `/app` is empty on first deploy, so it needs the same staging as `automad/` (see below). To clone the first instance instead, copy `~/config_storage/automad/app` to `~/config_storage/sistersnsonscom/app` on maul before deploying.
  - The notes below apply to both instances. Ignore the two-level cert note for `sistersnsons`. The image runs nginx and php-fpm under supervisord. `automad.conf` (nginx, mounted over the image's site file) listens on 8080, so no `NET_BIND_SERVICE` is needed. `php-hardening.ini` disables `exec`, `passthru`, `shell_exec`, and `system` (not `proc_open`, which Composer needs) and hides PHP version and errors. `COMPOSER_HOME` and `COMPOSER_CACHE_DIR` point at `/tmp` because the root filesystem is read-only. Renovate tracks beta tags for `automad/automad` (`ignoreUnstable: false`).
  - Data lives in `~/config_storage/automad/app` (mounted at `/app`), not in the repo folder. `userns_mode: keep-id:uid=82,gid=82` maps maul to the image's `www-data` user, so don't set `UID` (the image's entrypoint would `usermod` it). `keep-id` also makes the default container user 82, so `user: "0:0"` must be set explicitly. Otherwise supervisord fails with "Can't drop privilege as nonroot user".
  - Egress: the image runs `composer create-project` on first start when `/app/automad` is missing, and maul has no route to packagist or GitHub. Stage `/app` once from a machine with internet. Run the image there with the same `/app` layout, then copy the folder to maul and make it owned by maul. The first run also writes the admin account and password to the container log on that machine. If composer fails (for example at the `user:create` post-install script), `init.sh` exits before its `setPermissions` chown, so `/app` stays owned by root. Automad then returns 500 "Permission denied" for every request, including the healthcheck. Fix it with `podman exec -u 0 automad chown -R 82:82 /app`. Run Automad's console as uid 82 (`podman exec -it -u 82 automad php /app/automad/console user:create`), because `exec` defaults to root (`0:0`), and root doesn't own the files on maul.
  - Not in squid's allowlist on purpose. Don't add packagist or GitHub to it for this service.
- `hugo-builder/` is a leftover from the Komodo setup. Not used on maul.

## Traefik on maul (`traefik-podman/`)

- Unmatched requests (no router matches the host and path) go to a catch-all router in `error-pages-podman/` (`error-pages`, nginx serving a custom 404 page). It is `priority=1` on `https` with `tls=true` and no certresolver. Don't give it a certresolver, or Traefik would request certs for any hostname that reaches it.
- Only HTTPS. Host `:443` belongs to `haproxy-podman`, which forwards TCP to Traefik's `:8443` (loopback-only publish, `insecure` PROXY protocol). No `http` entrypoint, no port 80, no HTTP-to-HTTPS redirect. Don't add HTTP routers to maul services.
- Traefik also has an `internal` entrypoint on `:443` (intranet only, not published, no PROXY protocol, no middlewares). Traefik is on `intranet` at the fixed address `10.89.0.250`. Traefik gets `NET_BIND_SERVICE` to bind 443. Use it only for container-to-container calls that need a public-looking HTTPS hostname, pinned with `extra_hosts`, like `nextcloud-internal`. Its routers use the `internal@file` TLS option (`config.yaml`): TLS 1.3 and SNI check, but no post-quantum-only `curvePreferences`, because the document server's OpenSSL 3.0 can't offer the hybrid groups and the default option rejects it with `handshake failure`.
- Routers come from container labels via the docker provider (the podman socket). `config.yaml` (file provider) holds the `default-security-headers` middleware and the TLS options. The dashboard is `api@internal`, behind tinyauth ForwardAuth (`traefik-tinyauth`) and basic auth (`traefik-auth`).
- Security headers: `default-security-headers@file` is applied at the `https` entrypoint (`traefik.yaml`), so every router gets it. Don't add a global CSP. Add one per service after testing. `frameDeny` is off and `customFrameOptionsValue` is `SAMEORIGIN`.
- TLS options (`config.yaml`, `tls.options.default`): `minVersion: VersionTLS13`, `sniStrict: true`, and `curvePreferences` limited to the post-quantum hybrid groups (`X25519MLKEM768`, `SecP256r1MLKEM768`, `SecP384r1MLKEM1024`, `MLKEM1024`). This silences Traefik's "not post-quantum" warning. Clients that only support TLS 1.2 or older, or TLS 1.3 without one of these groups, will fail to connect.
- Healthcheck: `ping` is enabled in `traefik.yaml` on the internal `traefik` entrypoint (`:8081`, not published). The container runs `traefik healthcheck --ping`.
- Metrics: `/metrics` is served only on the `metrics` entrypoint (`10.96.0.9:8080`, the `metrics` network). `grafana-podman` scrapes it through Prometheus. See the `metrics` network below.
- Timestamps: `TZ` alone doesn't localize the access log. `traefik.yaml` drops `StartUTC` from `accessLog.fields`, so the CLF time uses `StartLocal` (America/New_York). Keep that drop if the access log format changes.
- Access log: `traefik-podman/logs` is mounted `:z` (shared), not `:Z`, so `alloy` in `grafana-podman` can read it. Alloy mounts it `:ro`, so Traefik is the only writer. Alloy parses each line (client IP, status, router) and pushes it to `loki`, which keeps 30 days. Client IPs are stored in Loki, so keep `loki` on `intranet-backend` with no published ports.
- TLS: Let's Encrypt via Cloudflare DNS challenge. `CF_DNS_API_TOKEN`, `CF_API_EMAIL` come from `.env`. The ACME email is set with `TRAEFIK_CERTIFICATESRESOLVERS_CLOUDFLARE_ACME_EMAIL` (no email in `traefik.yaml`).
- `exposedByDefault: false`: every routed container needs `traefik.enable=true`.
- Backend TLS verification is on. `crafty` is the only transport with `insecureSkipVerify`.

## Auth: ForwardAuth per container

Tinyauth is not a Traefik middleware in `config.yaml`. Each service that needs login defines its own middleware in its labels, named `<service>-tinyauth`:

```
traefik.http.middlewares.<service>-tinyauth.forwardauth.address=http://tinyauth:3000/api/auth/traefik
traefik.http.middlewares.<service>-tinyauth.forwardauth.trustforwardheader=false
traefik.http.middlewares.<service>-tinyauth.forwardauth.maxresponsebodysize=1048576
traefik.http.routers.<service>-secure.middlewares=<service>-tinyauth
```

Tinyauth itself is not behind ForwardAuth. If tinyauth is down, every protected service fails.

## CrowdSec on maul (`crowdsec/`)

- `crowdsec` runs the Security Engine (LAPI and log processor in one container, image `crowdsecurity/crowdsec`) with collection `crowdsecurity/traefik`. It reads Traefik's access log through `${HOME}/config_storage/traefik-podman/logs` (read-only) and `crowdsec/acquis.yaml`. It is on `intranet` only, so it can reach squid for CAPI and the hub.
- `traefik-podman` runs the `crowdsec-bouncer` middleware (the community `maxlerebourg/crowdsec-bouncer-traefik-plugin`, pinned in `traefik.yaml`). It is applied at the `https` entrypoint, so every router gets it. If the plugin fails to load, Traefik drops the middleware and every https router returns errors (`middleware "crowdsec-bouncer@docker" does not exist`). If that happens, comment out the entrypoint line in `traefik.yaml` and check `traefik.log` for the plugin error. The middleware is defined in labels on the `traefik` container. The bouncer checks each client IP against LAPI at `crowdsec:8080`. `crowdsec` is in Traefik's `NO_PROXY` because the plugin calls it by name.
- `BOUNCER_KEY_traefik` comes from Infisical and must be the same value for `crowdsec` and `traefik-podman`. Deploy `crowdsec` before `traefik-podman`. `MAUL_SERVICES` already orders it that way.
- Enrollment in the CrowdSec Console is manual and one-time: `podman exec -it crowdsec cscli console enroll --quick`, then accept the engine in app.crowdsec.net, then `podman restart crowdsec`. The credentials are in `~/config_storage/crowdsec/config`, so a redeploy keeps them. That folder is a bind mount of `/etc/crowdsec`. The image's entrypoint fills an empty `/etc/crowdsec` from `/staging/etc/crowdsec` on start, so nothing needs seeding. The tag is pinned only in `crowdsec/compose.yaml` (for Renovate). Keep `~/config_storage/crowdsec/data` (the DB) and `config` on maul's disk, not in the repo.
- Metrics: `config.yaml` in `~/config_storage/crowdsec/config` (host state, not in the repo) needs `prometheus: enabled: true`, `listen_addr: 0.0.0.0`, `listen_port: 6060`. `0.0.0.0` is needed so Prometheus can reach it over the `metrics` network. Prometheus scrapes `crowdsec:6060` (job `crowdsec`). The dashboard is `grafana-podman/crowdsec-dashboards/crowdsec.json` (its own "CrowdSec" folder in Grafana).
- Known gap: the bouncer trusts the PROXY header from haproxy. Any container on `intranet`, `intranet-backend`, or `docker-socket-read` can connect to `traefik:8443` and forge that header, so it can dodge a ban (see the "Real client IP via haproxy" note). AppSec (WAF mode) is not enabled. It would inspect request bodies, so test it against immich and nextcloud uploads first.

## Conventions for maul compose files

- File is `<service>/compose.yaml`. Folder name = service name = `MAUL_SERVICES` entry.
- Secrets live in Infisical, not in the repo. `.env` and `*.env` are gitignored.
- Bind mounts are relative to the compose file (`./config.yaml`). Use `:Z` (private SELinux label) on bind mounts that only one container uses. Use `:z` only when several containers must share the same host path. Use `label=disable` (in `security_opt`) only for the socket proxies in `socket-proxy-podman/`, until it's replaced by a policy module (see Hardening).
- Quote `"no"` for `restart`. An unquoted `no` is parsed as YAML `false`.
- No `dns:` blocks. No `http` entrypoint routers. No `anubis`. Don't publish web apps with `ports:`. Route them through Traefik.
- `tmpfs` takes only `size` and `mode` (`uid=`/`gid=` are rejected by podman).
- Don't set `ulimits.nproc`. It counts every process the `maul` user runs and makes `crun` fail with `clone: Resource temporarily unavailable`.
- Non-root containers can't bind ports below 1024 (`cap_drop: ALL`). Listen on a high port inside the container and set the Traefik `loadbalancer.server.port` to match.
- Timezone: `TZ: America/New_York` in the environment. Don't mount `/etc/localtime` into containers. The host's `/etc/localtime` is set to America/New_York by `playbooks/core.yaml`, since the first-boot butane config predates that link and the host would otherwise stay on UTC.
- Use `intranet` for services that Traefik should reach by default, `intranet-backend` for backends that shouldn't have egress.
- Forced egress (`crafty-podman/`): a sidecar (`egress`, image `git.holmlab.org/shady/crafty-egress`, built from `crafty-podman/egress/` by `.forgejo/workflows/build_crafty_egress.yaml`) owns the ports and labels. The app joins its namespace with `network_mode: "service:egress"` and no `networks:` or `ports:` of its own. The sidecar redirects outbound 443 to a Go relay, which sends CONNECT to squid using the TLS SNI as the hostname. A DNS stub answers every A query with 127.0.0.1, so squid's `dstdomain` allowlist still applies. Denied hosts show up in the `egress` container logs as `deny <host>: squid replied 403 ...`. Use this pattern for apps that ignore proxy settings. Don't add proxy env vars to those apps.

## Hardening

Every maul container should give an attacker as little as possible if it's compromised. Baseline:

- `security_opt: [no-new-privileges:true]` on every service.
- `cap_drop: [ALL]`. Add back only the capabilities the image needs, with a comment saying why. Postgres and valkey entrypoints need `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETGID`, `SETUID` (see `umami`, `immich-podman`). Before dropping caps, check the image's `USER`. An image with no `USER` runs as root, and root loses `DAC_OVERRIDE` when it writes to files owned by another user. `tinyauth-podman` needs `DAC_OVERRIDE` for this reason. Check the image's Dockerfile, not just the compose file. Port 443 is bound on the host by `haproxy-podman` (`network_mode: host`, no caps). `core.yaml` sets `net.ipv4.ip_unprivileged_port_start=443` on the host. The sysctl is per network namespace, so containers on the rootless bridges still see the default of 1024. `traefik-podman` listens on 8443 and needs no caps.
- `read_only: true` with `tmpfs` for any writable path (`/tmp`, caches, `/var/run`). Bind-mounted data dirs stay writable.
- `:Z` on single-container bind mounts (see Conventions).
- No `privileged`, no `cap_add` beyond the above, no extra host mounts. Mount the narrowest path (a file or subfolder, not a parent dir with `.env` in it).

Current exceptions, to revisit:

- `label=disable` on `socket-proxy` and `dozzle-socket-proxy`, for the podman socket. Replace with a narrow SELinux policy module that lets `container_t` connect to the socket, then drop it from both proxies.
- `dozzle-podman` can start, stop, and restart every container on maul, including `traefik-podman` and `tinyauth-podman`. That is intended. A compromise of Dozzle is therefore a control-plane compromise for the whole host. Keep Dozzle behind tinyauth.
- `NET_ADMIN` on `crafty-egress` (`crafty-podman/compose.yaml`). It sets the iptables redirects for the shared network namespace. Everything else in that container is dropped, and `crafty` joins its namespace with `cap_drop: [NET_ADMIN]`, so it can't change the rules. `crafty` keeps the default caps because its image runs `sudo` at startup, which needs `SETUID`, `SETGID`, and `AUDIT_WRITE`.
- `read_only` was added to `tinyauth-podman`, `homepage-podman`, `dozzle-podman`, `mealie-podman`, `umami`, `immich-podman` (all four containers), `jellyfin-podman`, `beszel-podman`, and `beszel-agent-podman`. These are not yet verified on maul, and tmpfs paths may need changes. Remove each from this note once confirmed. `crafty-podman` cannot be read-only: its startup writes `/crafty/tempfile.txt`, and the app lives under `/crafty`. `filebrowser-mcc` still has no `read_only`. `automad` is `read_only` with tmpfs `/tmp`, `/run`, `/var/lib/nginx/tmp`, and `/var/log/nginx`, and `cap_add: [CHOWN, SETUID, SETGID]` (nginx chowns its temp dirs and supervisord, nginx, and php-fpm drop to `www-data`). Not yet verified on maul, and it can't be verified until the first-run staging is done. `fluxer` is `read_only` with tmpfs `/tmp` and `/run` and `cap_drop: ALL`, not yet verified on maul. `forgejo-podman` is `read_only` with tmpfs `/tmp` and `cap_drop: ALL` (rootless image, `userns_mode: keep-id:uid=1000,gid=1000`), not yet verified on maul; if startup fails writing `/etc/gitea` or `/var/lib/gitea`, add a tmpfs for it or drop `read_only`.
- `cap_drop` not yet set on `jellyfin-podman`, `filebrowser-mcc`, `immich-machine-learning-podman`. These run as root or need extra setup, so drop caps only after testing.
- `nextcloud-mcc` (Nextcloud AIO, without the AIO master container): the `nextcloud-aio-nextcloud` container runs as root at start (entrypoint chowns, then drops to www-data), so it has `cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETUID]`. It also uses `userns_mode: keep-id:uid=33,gid=33`, because the installer writes as uid 33 and needs the bind-mounted `/var/www/html` and `/mnt/ncdata` to be writable. Without it, the install fails with `rsync: mkdir ... Permission denied`. It is not `read_only` yet because it writes into `/var/www/html` and its own paths; add tmpfs once verified. The database container dumps to `/mnt/data` (bind `database-dump`) on stop, so the dump folder must stay mounted and writable. `nextcloud-aio-eurooffice` runs (JWT from `EUROOFFICE_SECRET`, `EUROOFFICE_ENABLED=yes`); its `cap_add` list matches nextcloud's plus `NET_BIND_SERVICE` (nginx listens on port 80 inside the container, and without the cap it fails and the supervisor restart-loops), and it isn't `read_only`. The converter runs as `ds` (uid 105, gid 107), and the bind mount `~/config_storage/nextcloud-mcc/eurooffice` must be owned by that user. A fresh mount is root-owned, so conversions fail with `EACCES` on `/var/lib/euro-office/documentserver` and Nextcloud shows "Conversion error". `playbooks/maul_service.yaml` fixes this on every `nextcloud-mcc` deploy with `podman unshare chown 105:107` on `eurooffice` and `eurooffice-data`. It is also on `intranet-backend` and routed by Traefik at `office.${DOMAIN}` (port 80), because the browser needs a public HTTPS URL for the editor. It calls back to `nextcloud.${DOMAIN}` to fetch and convert files, and maul has no DNS for that name, so `nextcloud-aio-eurooffice` and `nextcloud-aio-nextcloud` both have an `extra_hosts` entry mapping `nextcloud.shadybraden.com` to `10.89.0.250` (Traefik's fixed address on `intranet`). Traefik's `internal` entrypoint on `:443` serves the `nextcloud-internal` router, with no PROXY protocol and no middlewares, so it isn't published to the host. `10.89.0.1` is the rootless podman gateway, not the host, so haproxy can't be reached there. The Nextcloud office connector app (`eurooffice`) is not in the image and must be installed by hand (`occ app:install eurooffice`, which needs app store egress that maul doesn't have, so it may need a tarball copied into `nextcloud/custom_apps`). Upstream optional containers (Talk, Collabora, OnlyOffice, ClamAV, Elasticsearch, Imaginary, Whiteboard, talk-recording, and Harp) were removed. Harp mounted the Docker socket, and Talk needs public TURN ports that Traefik can't route. Pinned to AIO tag `20261119_161514`. Bump all five images together. `nextcloud-aio-nextcloud` is also on `intranet` so it can reach the app store through squid (`nextcloud_apps` allowlist). It can only reach squid, not the internet directly. Apps are installed from the Nextcloud admin UI. Nextcloud's HTTP client resolves `apps.nextcloud.com` before it uses the proxy, and maul has no DNS, so `nextcloud-aio-nextcloud` has an `extra_hosts` entry that maps that name to a public address. Squid still resolves the name for the real connection. If the lookup ever starts failing, check that the pinned address (`65.21.231.50` in `nextcloud-mcc/compose.yaml`) still resolves for `apps.nextcloud.com` and is still public. `nextcloud` also has `proxy` and `proxyexclude` in `config.php`. `apk` and other package mirrors aren't allowlisted, so `ADDITIONAL_APKS`, `ADDITIONAL_PHP_EXTENSIONS`, and `STARTUP_APPS` stay empty. The `nextcloud-aio` network still has no egress.

### Auditing

`playbooks/core.yaml` installs `audit` if it's missing, deploys `/etc/audit/rules.d/90-maul.rules`, and enables `auditd`. The rules cover identity files, sshd, firewalld, nftables, sysctl, SELinux, systemd units, logins, kernel modules, clock changes, and root `execve` by interactive users (`auid>=1000`). Keys are set with `-k` (`identity`, `sshd`, `firewall`, `root-exec`, and so on). Search with `ausearch -k <key>` on the host. The rules are `-e 1`. Switch to `-e 2` only after the rules are known good, because it locks them until reboot. Logs are in `/var/log/audit/audit.log`.

When you add or review a maul service, check for these and report anything that gives a container more access than it needs: `label=disable` outside the socket, `privileged`, extra `cap_add`, host mounts that include secrets (`.env`), the podman socket mounted into a container that doesn't need it, a missing `no-new-privileges`, or a `:z` that should be `:Z`. Fix what's safe to fix in the same change, and flag the rest.

## Known pitfalls

- A bind mount to a path that doesn't exist yet is created as a **directory** by podman. Create files like `acme.json` before the container starts.
- Repos cloned on the runner must be copied, not moved. `.git` is stripped before copying.
- Shared repos (`~/icons`) are updated in place: new files overwrite, removed files are deleted, and the folder is relabelled `container_file_t` (`chcon`). Don't empty the folder first. Containers that mount it with `:z` still read the files after a refresh, with no `compose down`/`up` needed.
- Running `podman restart` doesn't pick up a changed compose file. Redeploy through the workflow or `podman compose up -d`.
- Single-file bind mounts don't see a changed file either. Ansible `copy` replaces the file with a new inode, and the container keeps the old one until it is recreated. `maul_service.yaml` adds `--force-recreate` to the compose step whenever the copy changed anything, except for `grafana-podman` and `homepage-podman`. Any new service with a file mount that doesn't need a recreate should be added to that exclusion.
- Traefik's docker provider can miss containers that start after it's running. If a router doesn't appear in the dashboard, restart the affected container, then check `/api/http/routers`.
- Never try to SSH into any of these machines (maul, core, or any other host). Access is not available to agents. Ask the user to run commands on the host instead.
- Traefik does not post its logs to `podman logs`. Read them from the files on maul: `~/config_storage/traefik-podman/logs/traefik.log` (service log) and `~/config_storage/traefik-podman/logs/access.log` (access log).
- Times in `ls -l` and logs differ between host (UTC) and containers (`America/New_York`). Compare timestamps in the same timezone.
- The squid proxy denies everything outside its allowlist with a plain `403` and `x-squid-error: ERR_ACCESS_DENIED`. If a service gets that response, a process is going through the proxy instead of connecting directly.
- Healthchecks that call `localhost` fail on maul unless the container sets `NO_PROXY=localhost` and `no_proxy=localhost`. The host's proxy variables send the check through squid, the check fails, and Traefik skips the container, so its router never appears. Any container with a `curl` healthcheck needs these vars.
- **Client IP in Traefik's access log.** Earlier, published ports on user-defined networks went through `rootlessport`, so `ClientHost` was the hop's peer address (`10.89.x.x`) and not the client. With the haproxy PROXY header (next bullet), `ClientHost` (the first field of each access log line) is the real client, for example `10.2.1.1` on the Dec 3 log. Check it against the live access log before relying on it for IP-based decisions. `ipAllowList` in Traefik is now possible in principle, but it only holds if the PROXY header can't be forged (next bullet). Enforce access control at the router or in the app until then.
- **Real client IP via haproxy.** `haproxy-podman` (`network_mode: host`) owns host `:443`, passes TCP through, and sends a PROXY v2 header to Traefik's loopback-only publish `127.0.0.1:8443`. Traefik's `https` entrypoint (`:8443`) has `proxyProtocol.insecure: true`, so it trusts any peer. The host publish is `127.0.0.1:8443` only, but the entrypoint listens on all addresses inside Traefik's container namespace, so any container on `intranet`, `intranet-backend`, or `docker-socket-read` can also connect to `traefik:8443` directly and send its own PROXY header. A compromised container on those networks can therefore forge the client IP in Traefik's logs and forwarded headers. TLS and tinyauth don't depend on that IP, so this doesn't bypass auth. Don't copy `insecure: true` to any other entrypoint. Revisit this if IP-based middleware or per-IP logging starts to matter. `trustedIPs` can't be used because the peer address changes. If the publish ever moves off loopback, switch to `trustedIPs` with a fixed address. Podman's `slirp4netns` port handler would keep the source IP, but it can't be used with user-defined networks. Pasta's port forwarding only applies to the default pasta network, and Traefik needs `intranet` and `intranet-backend`. Check the podman version before relying on either approach, since future releases may change the forwarder.

## Editing this file

Update this file when maul's config changes: new services in `MAUL_SERVICES`, new networks, new shared repos, new Ansible tasks, or changes to the proxy, firewall, or auth model.

Never commit, and never push. Leave every change uncommitted in the working tree so the user can review it and commit it themselves. Don't run `git commit`, `git push`, `git reset`, or `git stash` to move changes around.
