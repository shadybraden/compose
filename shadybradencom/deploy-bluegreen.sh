#!/usr/bin/env bash
# Blue/green deploy for shadybradencom. Runs on maul from ~/config_storage/shadybradencom.
# Usage: bash deploy-bluegreen.sh
set -euo pipefail
cd "$(dirname "$0")"
export XDG_RUNTIME_DIR="/run/user/$(id -u)"

service=shadybradencom
legacy=shadybradencom  # single container from before blue/green, removed at cutover

is_live() {
  [ "$(podman inspect -f '{{index .Config.Labels "traefik.enable"}}' "$1" 2>/dev/null)" = "true" ]
}

live=""
for color in blue green; do
  if is_live "$service-$color"; then live=$color; fi
done

if [ "$live" = blue ]; then idle=green; else idle=blue; fi
name="$service-$idle"
echo "live: ${live:-none}, deploying to: $idle"

COLOR=$idle podman compose -p "$name" -f compose.yaml up -d --force-recreate

healthy=false
for _ in $(seq 1 30); do
  if podman exec "$name" curl -fsS http://localhost:8088/ >/dev/null 2>&1; then
    healthy=true
    break
  fi
  sleep 2
done
if [ "$healthy" != true ]; then
  echo "$name failed its health check, stopping it. Live color is unchanged." >&2
  podman stop "$name" >/dev/null
  exit 1
fi

COLOR=$idle podman compose -p "$name" -f compose.yaml -f live.yaml up -d --force-recreate

# Let Traefik register the new container before the old one drops out.
sleep 5

if [ -n "$live" ]; then
  COLOR=$live podman compose -p "$service-$live" -f compose.yaml up -d --force-recreate
fi

if podman container exists "$legacy"; then
  podman rm -f "$legacy" >/dev/null
fi

echo "$name is live"
