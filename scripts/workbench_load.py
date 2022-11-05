import argparse
import concurrent.futures
import math
import pathlib
import platform
import tempfile
import threading
import time

from evidence_files import dump
from smoke_http import ROOT, open_table, request, server

TABLES = 12
READS_PER_TABLE = 20
ANALYSES = 4
LATENCY_LIMITS_MS = {"read": 500, "write": 500, "analysis": 7500, "reconnect": 500}


def exercise(engine, rooms):
    trace = []
    lock = threading.Lock()

    def measured(kind, table, operation):
        start = time.perf_counter_ns()
        response = operation()
        duration = time.perf_counter_ns() - start
        status = 422 if "error" in response else 200
        with lock:
            trace.append({"kind": kind, "table": table, "status": status, "durationNanos": duration})
        return response

    with concurrent.futures.ThreadPoolExecutor(max_workers=TABLES + ANALYSES) as pool:
        with server(engine, rooms) as port:
            hosted = [open_table(port, "holdem-nl") for _ in range(TABLES)]

            contenders = [threading.Barrier(2, timeout=5) for _ in hosted]

            def compete(i):
                path, token, state = hosted[i]
                move = {"command": "act", "version": state["version"], "action": {"move": "call"}}
                contenders[i].wait()
                return measured("write", i, lambda: request(port, path, move, token, status=(200, 422)))

            writes = list(pool.map(compete, [i for i in range(TABLES) for _ in range(2)]))
            accepted = [None] * TABLES
            for offset, result in enumerate(writes):
                i = offset // 2
                if "error" in result:
                    if "refresh and retry" not in result["error"]:
                        raise ValueError("write failed for a reason other than a version conflict")
                    continue
                if accepted[i] is not None or result["version"] != hosted[i][2]["version"] + 1:
                    raise ValueError("competing actions both advanced the same table")
                accepted[i] = result
            if any(row is None for row in accepted):
                raise ValueError("missing successful action")

            barrier = threading.Barrier(TABLES + ANALYSES, timeout=5)

            def read_table(i):
                path, token, _ = hosted[i]
                barrier.wait()
                for _ in range(READS_PER_TABLE):
                    current = measured("read", i, lambda: request(port, path, token=token))
                    if current != accepted[i]:
                        raise ValueError("table changed during read-only traffic")

            def analyze(i):
                path, token, _ = hosted[i]
                barrier.wait()
                payload = {"samples": 360, "style": "balanced", "seed": "882"}
                result = measured("analysis", i, lambda: request(port, path + "/ev", payload, token, timeout=8))
                if result["samples"] != payload["samples"] or not result["actions"]:
                    raise ValueError("action analysis did not finish")

            jobs = [pool.submit(read_table, i) for i in range(TABLES)]
            jobs.extend(pool.submit(analyze, i) for i in range(ANALYSES))
            for job in jobs:
                job.result()

        with server(engine, rooms) as port:
            def reconnect(i):
                path, token, _ = hosted[i]
                recovered = measured("reconnect", i, lambda: request(port, path, token=token))
                if recovered != accepted[i]:
                    raise ValueError("restart changed a recovered table")
            list(pool.map(reconnect, range(TABLES)))

    return trace


def summarize(trace):
    groups = {}
    for kind, limit in LATENCY_LIMITS_MS.items():
        millis = sorted(row["durationNanos"] / 1e6 for row in trace if row["kind"] == kind)
        groups[kind] = {"requests": len(millis), "p50Ms": millis[math.ceil(.50 * len(millis)) - 1],
                        "p95Ms": millis[math.ceil(.95 * len(millis)) - 1], "limitMs": limit}
    return groups


def main():
    cli = argparse.ArgumentParser()
    cli.add_argument("--out", type=pathlib.Path, required=True)
    args = cli.parse_args()
    with tempfile.TemporaryDirectory(dir=ROOT / "build") as folder:
        trace = exercise(ROOT / "build/riverglass", pathlib.Path(folder) / "rooms")
    summary = summarize(trace)
    dump(args.out, {"host": platform.platform(), "tables": TABLES, "summary": summary, "requests": trace})
    for kind, outcome in summary.items():
        print(f"{kind}: {outcome['requests']} requests, p95 {outcome['p95Ms']:.2f} ms")
    if any(row["p95Ms"] > row["limitMs"] for row in summary.values()):
        raise SystemExit("workbench latency budget exceeded")


if __name__ == "__main__":
    main()
