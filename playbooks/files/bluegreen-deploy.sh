#!/usr/bin/env bash
# Blue/green deploy for one maul service. Copied to ~/config_storage/ by playbooks/maul_service.yaml.
# Usage: bash bluegreen-deploy.sh <service dir>   (for example ~/config_storage/shadybradencom)
#
# The service dir needs:
#   compose.yaml  one service, container_name with ${COLOR} in it, and a healthcheck
#   live.yaml     Traefik and homepage labels. Applied only to the live color.
# The folder name is the service name. Each color runs as compose project <service>-<color>.
set -euo pipefail
cd "$1"
export XDG_RUNTIME_DIR="/run/user/$(id -u)"

service=$(basename "$PWD")

project() {
  echo "$service-$1"
}

containers() {
  podman ps -aq --filter "label=com.docker.compose.project=$(project "$1")"
}

is_live() {
  [ -n "$(podman ps -aq --filter "label=com.docker.compose.project=$(project "$1")" --filter label=traefik.enable=true)" ]
}

is_healthy() {
  local ids
  ids=$(containers "$1")
  [ -n "$ids" ] || return 1
  local id
  for id in $ids; do
    podman healthcheck run "$id" >/dev/null 2>&1 || return 1
  done
}

live=""
for color in blue green; do
  if is_live "$color"; then live=$color; fi
done

if [ "$live" = blue ]; then idle=green; else idle=blue; fi
echo "$service live: ${live:-none}, deploying to: $idle"

COLOR=$idle podman compose -p "$(project "$idle")" -f compose.yaml up -d --force-recreate

healthy=false
for _ in $(seq 1 30); do
  if is_healthy "$idle"; then
    healthy=true
    break
  fi
  sleep 2
done
if [ "$healthy" != true ]; then
  echo "$service $idle failed its health check, stopping it. Live color is unchanged." >&2
  containers "$idle" | xargs -r podman stop >/dev/null
  exit 1
fi

COLOR=$idle podman compose -p "$(project "$idle")" -f compose.yaml -f live.yaml up -d --force-recreate

# Let Traefik register the new container before the old one drops out.
sleep 5

if [ -n "$live" ]; then
  COLOR=$live podman compose -p "$(project "$live")" -f compose.yaml up -d --force-recreate
fi

echo "$service $idle is live"
