# Protomaps

https://docs.protomaps.com/guide/getting-started

Serves PMTiles archives from `/data/config_storage/protomaps/tiles` at `https://tiles.${DOMAIN}`.

Generate the archives from `areas.txt` (one `<name> <bbox> [maxzoom]` per line) with:

```sh
./extract_tiles.sh            # or: SOURCE_URL=https://build.protomaps.com/<YYYYMMDD>.pmtiles ./extract_tiles.sh
```

Requires Docker on the host.

The MapLibre style for clients such as Immich is served by the `protomaps-style` nginx container from `./style/style.json` at `https://tiles.${DOMAIN}/style/style.json`. Set Immich's Map Style URL to that address (not the bare tiles host).
