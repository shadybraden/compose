import json
import os
import sys
import threading
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

API = os.environ.get("API", "http://socket-proxy:2375")
INTERVAL = float(os.environ.get("INTERVAL", "15"))
PORT = int(os.environ.get("PORT", "9101"))
TIMEOUT = 15

OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))
lock = threading.Lock()
state = {"rows": [], "up": 0, "last": 0.0}


def get_json(path):
    with OPENER.open(API + path, timeout=TIMEOUT) as r:
        return json.load(r)


def sample(container_id):
    frames = []
    with OPENER.open(f"{API}/containers/{container_id}/stats?stream=true", timeout=TIMEOUT) as r:
        while len(frames) < 2:
            line = r.readline()
            if not line:
                break
            if line.strip():
                frames.append(json.loads(line))
    return frames if len(frames) == 2 else None


def poll_one(container):
    name = container["Names"][0].lstrip("/") if container.get("Names") else container["Id"][:12]
    try:
        frames = sample(container["Id"])
    except Exception as e:
        print(f"stats failed for {name}: {e}", file=sys.stderr, flush=True)
        return None
    if frames is None:
        return None
    prev, cur = frames
    cpu_delta = cur["cpu_stats"]["cpu_usage"]["total_usage"] - prev["cpu_stats"]["cpu_usage"]["total_usage"]
    system_delta = cur["cpu_stats"].get("system_cpu_usage", 0) - prev["cpu_stats"].get("system_cpu_usage", 0)
    cpu_percent = 100.0 * cpu_delta / system_delta if cpu_delta > 0 and system_delta > 0 else 0.0
    mem = cur.get("memory_stats", {})
    mem_stats = mem.get("stats", {})
    memory = mem.get("usage", 0) - mem_stats.get("inactive_file", mem_stats.get("cache", 0))
    networks = cur.get("networks") or {}
    return {
        "name": name,
        "cpu_percent": cpu_percent,
        "memory_bytes": max(memory, 0),
        "rx_bytes": sum(n.get("rx_bytes", 0) for n in networks.values()),
        "tx_bytes": sum(n.get("tx_bytes", 0) for n in networks.values()),
    }


def poll_all():
    containers = get_json("/containers/json")
    with ThreadPoolExecutor(max_workers=8) as pool:
        results = list(pool.map(poll_one, containers))
    return [r for r in results if r is not None]


def loop():
    while True:
        try:
            rows = poll_all()
            with lock:
                state.update(rows=rows, up=1, last=time.time())
        except Exception as e:
            print(f"poll failed: {e}", file=sys.stderr, flush=True)
            with lock:
                state["up"] = 0
        time.sleep(INTERVAL)


def label(name):
    return name.replace("\\", "\\\\").replace('"', '\\"')


def render():
    with lock:
        rows = list(state["rows"])
        up = state["up"]
        last = state["last"]
    families = [
        ("podman_exporter_up", "gauge", "1 if the last poll of the stats API succeeded", [("", up)]),
        ("podman_exporter_last_success_timestamp_seconds", "gauge", "Unix time of the last successful poll",
         [("", last)]),
        ("podman_container_cpu_host_percent", "gauge", "Container CPU as a percent of the whole host",
         [(f'{{name="{label(r["name"])}"}}', r["cpu_percent"]) for r in rows]),
        ("podman_container_memory_bytes", "gauge", "Container memory usage (page cache excluded)",
         [(f'{{name="{label(r["name"])}"}}', r["memory_bytes"]) for r in rows]),
        ("podman_container_network_receive_bytes_total", "counter", "Container bytes received",
         [(f'{{name="{label(r["name"])}"}}', r["rx_bytes"]) for r in rows]),
        ("podman_container_network_transmit_bytes_total", "counter", "Container bytes sent",
         [(f'{{name="{label(r["name"])}"}}', r["tx_bytes"]) for r in rows]),
    ]
    out = []
    for metric, kind, help_text, samples in families:
        out.append(f"# HELP {metric} {help_text}")
        out.append(f"# TYPE {metric} {kind}")
        for labels, value in samples:
            out.append(f"{metric}{labels} {value}")
    return "\n".join(out) + "\n"


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/metrics":
            self.send_response(404)
            self.end_headers()
            return
        body = render().encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    threading.Thread(target=loop, daemon=True).start()
    ThreadingHTTPServer(("0.0.0.0", PORT), Handler).serve_forever()
