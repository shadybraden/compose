# Protomaps

https://docs.protomaps.com/guide/getting-started

Serves PMTiles archives from `${HOME}/config_storage/protomaps/tiles` (on maul) at `https://tiles.${DOMAIN}`. The archives are not in the repo, so a deploy never removes them.

Generate the archives from `areas.txt` (one `<name> <bbox> [maxzoom]` per line) on maul with:

```sh
./extract_tiles.sh            # or: SOURCE_URL=https://build.protomaps.com/<YYYYMMDD>.pmtiles ./extract_tiles.sh
```

Requires podman. The extract step reads `SOURCE_URL` over the network through squid (`protomaps_builds` in `squid/squid.conf`). Alternatively, extract on a machine with direct access and copy the `.pmtiles` files into the tiles dir.

`areas.txt` covers the whole USA (contiguous, Alaska, Hawaii) plus Puerto Rico, capped at zoom 10. That gives countries, states, cities and towns, and leaves out most roads and buildings.

Tiles are public, with no tinyauth, because MapLibre clients fetch them without a login.
