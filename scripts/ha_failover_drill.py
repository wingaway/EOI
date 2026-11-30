#!/usr/bin/env python3
"""Local PostgreSQL streaming-standby failover drill.

The drill runs on an isolated pair of clusters (ports 55440/55441) so it
never touches the working eoi_core database on 55432. It proves base backup,
streaming replication, primary loss, promotion and post-promotion reads.

Windows note: pg_ctl must be detached, otherwise the console handle keeps the
calling shell alive after the postmaster starts.
"""
from __future__ import annotations

import json
import os
import shutil
import socket
import subprocess
import sys
import time
from pathlib import Path

PG_BIN = Path(os.environ.get("EOI_PG_BIN", r"D:\Program Files\PostgreSQL\17\bin"))
ROOT = Path(__file__).resolve().parent.parent
BASE = Path(os.environ.get("EOI_HA_DIR", ROOT / "artifacts" / "ha-drill"))
OUT = ROOT / "artifacts" / "ha_failover_drill.json"
PRIMARY_PORT = int(os.environ.get("EOI_HA_PRIMARY_PORT", "55440"))
STANDBY_PORT = int(os.environ.get("EOI_HA_STANDBY_PORT", "55441"))
CREATE_DETACHED = 0x00000008 | 0x00000200  # DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP


def tool(name: str) -> str:
    return str(PG_BIN / name)


def run(args: list[str], check: bool = True) -> subprocess.CompletedProcess[str]:
    result = subprocess.run(args, capture_output=True, text=True, timeout=90)
    if check and result.returncode != 0:
        raise RuntimeError(f"{' '.join(args)} failed ({result.returncode}): {result.stdout}\n{result.stderr}")
    return result


def port_open(port: int) -> bool:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.settimeout(1)
        return sock.connect_ex(("127.0.0.1", port)) == 0


def wait_ready(port: int, seconds: int = 30) -> None:
    deadline = time.time() + seconds
    while time.time() < deadline:
        result = subprocess.run([tool("pg_isready.exe"), "-h", "127.0.0.1", "-p", str(port), "-U", "postgres"], capture_output=True)
        if result.returncode == 0:
            return
        time.sleep(1)
    raise RuntimeError(f"PostgreSQL on {port} did not become ready")


def wait_closed(port: int, seconds: int = 30) -> None:
    deadline = time.time() + seconds
    while time.time() < deadline:
        if not port_open(port):
            return
        time.sleep(1)
    raise RuntimeError(f"PostgreSQL on {port} did not stop")


def start_cluster(datadir: Path, logfile: Path) -> None:
    subprocess.Popen(
        [tool("pg_ctl.exe"), "-D", str(datadir), "-l", str(logfile), "-W", "start"],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, close_fds=True, creationflags=CREATE_DETACHED,
    )


def stop_cluster(datadir: Path) -> None:
    subprocess.Popen(
        [tool("pg_ctl.exe"), "-D", str(datadir), "-m", "fast", "stop"],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, close_fds=True, creationflags=CREATE_DETACHED,
    )


def sql(port: int, query: str) -> str:
    result = run([tool("psql.exe"), "-h", "127.0.0.1", "-p", str(port), "-U", "postgres", "-d", "ha_probe", "-At", "-v", "ON_ERROR_STOP=1", "-c", query])
    return result.stdout.strip()


def main() -> int:
    timings: dict[str, int] = {}
    t0 = time.time()
    if BASE.exists():
        shutil.rmtree(BASE)
    primary = BASE / "primary"
    standby = BASE / "standby"
    primary.mkdir(parents=True)
    # initdb requires an empty but existing directory.
    shutil.rmtree(primary)
    run([tool("initdb.exe"), "-D", str(primary), "-U", "postgres", "--auth=trust", "--encoding=UTF8", "--no-locale"])
    with open(primary / "postgresql.conf", "a", encoding="utf-8") as handle:
        handle.write(f"\nport = {PRIMARY_PORT}\nlisten_addresses = '127.0.0.1'\nwal_level = replica\nmax_wal_senders = 4\nhot_standby = on\n")
    start_cluster(primary, BASE / "primary.log")
    wait_ready(PRIMARY_PORT)
    timings["primary_start_ms"] = int((time.time() - t0) * 1000)

    run([tool("createdb.exe"), "-h", "127.0.0.1", "-p", str(PRIMARY_PORT), "-U", "postgres", "ha_probe"])
    run([tool("psql.exe"), "-h", "127.0.0.1", "-p", str(PRIMARY_PORT), "-U", "postgres", "-d", "ha_probe", "-v", "ON_ERROR_STOP=1", "-c",
         "CREATE TABLE ledger(id int primary key, note text); INSERT INTO ledger VALUES (1,'before'),(2,'before'),(3,'before');"])

    run([tool("pg_basebackup.exe"), "-h", "127.0.0.1", "-p", str(PRIMARY_PORT), "-U", "postgres", "-D", str(standby), "-R", "-X", "stream", "-c", "fast"], check=True)
    with open(standby / "postgresql.conf", "a", encoding="utf-8") as handle:
        handle.write(f"\nport = {STANDBY_PORT}\n")
    timings["basebackup_ms"] = int((time.time() - t0) * 1000)

    start_cluster(standby, BASE / "standby.log")
    wait_ready(STANDBY_PORT)
    before = int(sql(STANDBY_PORT, "SELECT count(*) FROM ledger;"))
    run([tool("psql.exe"), "-h", "127.0.0.1", "-p", str(PRIMARY_PORT), "-U", "postgres", "-d", "ha_probe", "-v", "ON_ERROR_STOP=1", "-c",
         "INSERT INTO ledger VALUES (4,'after'),(5,'after');"])
    time.sleep(2)
    replicated = int(sql(STANDBY_PORT, "SELECT count(*) FROM ledger;"))
    if before != 3 or replicated != 5:
        raise RuntimeError(f"replication check failed before={before} replicated={replicated}")

    t1 = time.time()
    stop_cluster(primary)
    wait_closed(PRIMARY_PORT)
    subprocess.Popen(
        [tool("pg_ctl.exe"), "-D", str(standby), "promote"],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, close_fds=True, creationflags=CREATE_DETACHED,
    )
    wait_ready(STANDBY_PORT)
    after = int(sql(STANDBY_PORT, "SELECT count(*) FROM ledger;"))
    promoted = sql(STANDBY_PORT, "SELECT pg_is_in_recovery();")
    timings["failover_ms"] = int((time.time() - t1) * 1000)
    timings["total_ms"] = int((time.time() - t0) * 1000)

    result = {
        "primary_port": PRIMARY_PORT,
        "standby_port": STANDBY_PORT,
        "replicated_before": before,
        "replicated_after": replicated,
        "rows_after_promote": after,
        "in_recovery_after_promote": promoted,
        "timings": timings,
        "ok": after == 5 and promoted == "f",
    }
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(json.dumps(result, indent=2), encoding="utf-8")
    print(json.dumps(result, indent=2))
    stop_cluster(standby)
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
