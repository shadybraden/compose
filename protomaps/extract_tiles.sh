#!/usr/bin/env bash
# Extract areas from a Protomaps daily build into the tiles dir served by the protomaps service.
# Usage: ./extract_tiles.sh [areas.txt]
# Each non-empty, non-comment line of areas.txt: <name> <minlon,minlat,maxlon,maxlat> [maxzoom]
# Runs on maul with podman. Output is owned by maul (no --user), so the protomaps container can read it.
set -euo pipefail

SOURCE_URL="${SOURCE_URL:-https://build.protomaps.com/20261209.pmtiles}"  # pick a recent build from maps.protomaps.com/builds
PMTILES_IMAGE="${PMTILES_IMAGE:-protomaps/go-pmtiles:v1.31.2}"
OUT_DIR="${OUT_DIR:-${HOME}/config_storage/protomaps/tiles}"
LIST="${1:-$(dirname "$0")/areas.txt}"

mkdir -p "$OUT_DIR"

while read -r name bbox maxzoom _; do
  [[ -z "${name:-}" || "$name" == \#* ]] && continue

  args=(extract "$SOURCE_URL" "/data/${name}.pmtiles" "--bbox=${bbox}")
  [[ -n "${maxzoom:-}" ]] && args+=("--maxzoom=${maxzoom}")

  echo "==> ${name} (bbox=${bbox}${maxzoom:+, maxzoom=${maxzoom}})"
  podman run --rm -v "${OUT_DIR}:/data:Z" "$PMTILES_IMAGE" "${args[@]}"
done < "$LIST"

echo "Done. Archives in ${OUT_DIR}:"
ls -lh "$OUT_DIR"/*.pmtiles
