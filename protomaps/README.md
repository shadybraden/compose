# Protomaps

https://docs.protomaps.com/guide/getting-started

Serves PMTiles archives from `/data/config_storage/protomaps/tiles` at `https://tiles.${DOMAIN}`.

Generate the archives from `areas.txt` (one `<name> <bbox> [maxzoom]` per line) with:

```sh
./extract_tiles.sh            # or: SOURCE_URL=https://build.protomaps.com/<YYYYMMDD>.pmtiles ./extract_tiles.sh
```

Requires Docker on the host.
