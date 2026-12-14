#!/usr/bin/env python3
"""Start the single service in <dir>/compose.yaml with rootful podman and wait for its healthcheck.

The runner is privileged, so podman runs inside the job container. Pulls use the vfs
storage driver, the same as playbooks/maul_service.yaml. The container runs with the
service's image, environment, user, capabilities, read-only root, tmpfs, ulimits, and
healthcheck from compose.yaml. Resource limits and init are not applied.
"""
import shlex
import subprocess
import sys
import time
from pathlib import Path

import yaml

WAIT_SECONDS = 180
POLL_SECONDS = 5
PODMAN = ["podman", "--storage-driver", "vfs"]


def podman(*args, **kwargs):
    return subprocess.run(PODMAN + list(args), **kwargs)


def build_run_args(name, svc):
    args = ["run", "-d", "--name", name, "--network", "host", "--cgroups", "disabled"]

    env = svc.get("environment", [])
    pairs = [f"{k}={v}" for k, v in env.items()] if isinstance(env, dict) else env
    for pair in pairs:
        args += ["-e", str(pair)]

    if "user" in svc:
        args += ["--user", str(svc["user"])]
    if svc.get("read_only"):
        args.append("--read-only")
    for cap in svc.get("cap_drop", []):
        args += ["--cap-drop", cap]
    for opt in svc.get("security_opt", []):
        args += ["--security-opt", opt]
    for mount in svc.get("tmpfs", []):
        args += ["--tmpfs", mount]
    for limit, value in svc.get("ulimits", {}).items():
        if isinstance(value, dict):
            value = f"{value['soft']}:{value['hard']}"
        args += ["--ulimit", f"{limit}={value}"]

    hc = svc.get("healthcheck", {})
    test = hc.get("test")
    if test:
        if test[0] == "CMD-SHELL":
            cmd = test[1]
        elif test[0] == "CMD":
            cmd = shlex.join(test[1:])
        else:
            cmd = shlex.join(test)
        args += ["--health-cmd", cmd]
    for key, flag in [
        ("interval", "--health-interval"),
        ("timeout", "--health-timeout"),
        ("retries", "--health-retries"),
        ("start_period", "--health-start-period"),
    ]:
        if key in hc:
            args += [flag, str(hc[key])]

    return args + [svc["image"]]


def wait_healthy(name):
    deadline = time.monotonic() + WAIT_SECONDS
    while True:
        status = subprocess.run(
            PODMAN + ["inspect", "--format", "{{.State.Status}}", name],
            capture_output=True,
            text=True,
        ).stdout.strip()
        if status != "running":
            print(f"{name} is {status or 'missing'}, not running")
            return False
        if podman("healthcheck", "run", name).returncode == 0:
            print(f"{name} passed its healthcheck")
            return True
        if time.monotonic() >= deadline:
            print(f"{name} did not pass its healthcheck within {WAIT_SECONDS}s")
            return False
        time.sleep(POLL_SECONDS)


def main():
    service_dir = Path(sys.argv[1])
    compose = yaml.safe_load((service_dir / "compose.yaml").read_text())
    service_name, svc = next(iter(compose["services"].items()))
    name = f"{service_name}-smoke"

    podman("pull", svc["image"], check=True)
    podman(*build_run_args(name, svc), check=True)
    try:
        if wait_healthy(name):
            return 0
        podman("logs", name)
        podman("inspect", "--format", "{{json .State.Health}}", name)
        return 1
    finally:
        podman("rm", "-f", name)


if __name__ == "__main__":
    sys.exit(main())
