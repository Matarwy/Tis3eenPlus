import csv
import json
import math
import statistics
import sys
import time
from datetime import datetime, timezone
from http.client import HTTPConnection
from pathlib import Path

output = Path(sys.argv[1])
count = 100
warmup_reads = 10
match_id = time.time_ns()
score_path = f"/matches/{match_id}/score"
conn = HTTPConnection("127.0.0.1", 8000, timeout=5)


def request(method, path, expected_status, payload=None):
    body = None if payload is None else json.dumps(payload).encode()
    headers = {} if body is None else {"Content-Type": "application/json"}
    started = time.perf_counter()
    conn.request(method, "/api/v1" + path, body=body, headers=headers)
    response = conn.getresponse()
    raw = response.read()
    elapsed_ms = (time.perf_counter() - started) * 1000
    if response.status != expected_status:
        raise RuntimeError(f"{method} {path}: HTTP {response.status}: {raw!r}")
    return json.loads(raw), elapsed_ms


def record_phase(name, operation, writer):
    samples = []
    started = time.perf_counter()
    for index in range(1, count + 1):
        _, latency_ms = operation(index)
        samples.append(latency_ms)
        writer.writerow((name, index, f"{latency_ms:.3f}"))
    elapsed = time.perf_counter() - started
    ordered = sorted(samples)
    return {
        "requests": len(samples),
        "elapsed_sec": round(elapsed, 3),
        "requests_per_sec": round(len(samples) / elapsed, 2),
        "p50_ms": round(statistics.median(samples), 3),
        "p95_ms": round(ordered[math.ceil(0.95 * len(samples)) - 1], 3),
        "max_ms": round(max(samples), 3),
    }


request("POST", "/matches", 201, {
    "match_id": match_id,
    "home_team": "Baseline Home",
    "away_team": "Baseline Away",
    "start_time": datetime.now(timezone.utc).isoformat(timespec="seconds"),
})
request("GET", score_path, 200)  # Initialize the Redis snapshot before timing.
before, _ = request("GET", "/stats", 200)
(output / "before.json").write_text(json.dumps(before, indent=2) + "\n")


def publish(seq):
    return request("POST", "/events", 202, {
        "match_id": match_id,
        "type": "SCORE_UPDATE",
        "score": "2-0" if seq == count else "1-0",
        "minute": seq,
        "seq": seq,
        "event_id": f"baseline-{match_id}-{seq}",
    })


with (output / "latencies.csv").open("w", newline="") as file:
    writer = csv.writer(file)
    writer.writerow(("phase", "request", "latency_ms"))
    ingestion = record_phase("ingestion", publish, writer)
    file.flush()

    deadline = time.monotonic() + 30
    while True:
        stats, _ = request("GET", "/stats", 200)
        score, _ = request("GET", score_path, 200)
        if (stats["events_applied"] - before["events_applied"] >= count
                and score["score"] == "2-0" and score["minute"] == count):
            break
        if time.monotonic() >= deadline:
            raise RuntimeError(f"Consumer did not finish: stats={stats}, score={score}")
        time.sleep(0.25)

    for _ in range(warmup_reads):
        request("GET", score_path, 200)
    reads = record_phase("score_read", lambda _: request("GET", score_path, 200), writer)

after, _ = request("GET", "/stats", 200)
(output / "after.json").write_text(json.dumps(after, indent=2) + "\n")
expected = {
    "events_received": count,
    "events_applied": count,
    "events_duplicate": 0,
    "events_stale": 0,
    "events_rejected": 0,
}
deltas = {key: after[key] - before[key] for key in expected}
if deltas != expected:
    raise RuntimeError(f"Unexpected counter deltas: {deltas}, expected {expected}")

summary = {
    "match_id": match_id,
    "concurrency": 1,
    "score_warmup_requests": warmup_reads,
    "ingestion": ingestion,
    "score_read": reads,
    "event_counter_deltas": deltas,
    "final_score": {"score": score["score"], "minute": score["minute"]},
}
result = json.dumps(summary, indent=2)
(output / "summary.json").write_text(result + "\n")
print(result)
conn.close()
