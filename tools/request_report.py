# SPDX-License-Identifier: GPL-3.0-only
"""Summarize Fixture World JSON lines from stdin. Keep repeated attempts."""
import argparse
from collections import Counter, defaultdict
import json
import math
import sys


def report(lines, emit):
    counts = Counter()
    files = Counter()
    failures = Counter()
    delays = defaultdict(list)
    for line in lines:
        try:
            event = json.loads(line)
        except ValueError:
            counts["unreadable_lines"] += 1
            continue
        if not isinstance(event, dict) or event.get("msg") != "world_request":
            continue
        kind = event["kind"]
        counts["requests"] += 1
        delays[kind].append(event["elapsed_ms"])
        code = event.get("result_code")
        if event["status"] >= 400 or event["completion"] != "complete" or code not in (None, 1):
            failures[(event["route"], event["status"], code, event.get("failure") or
                      event.get("reason") or event["completion"])] += 1
        if kind == "manifest":
            counts["manifest_attempts"] += 1
            counts["unknown_attempts"] += int(not event["known"])
            files[(event["file"], event["path_key"], event["status"])] += 1
            if emit:
                # Re-export only the diagnostic columns, never unrecognized log fields.
                keys = ("time", "request_id", "method", "file", "revision", "path_key",
                        "root", "known", "range", "status", "bytes", "completion", "elapsed_ms")
                print(json.dumps({key: event[key] for key in keys}))
    return {
        "totals": dict(counts),
        "manifests": [dict(file=f, path_key=k, status=s, count=n)
                      for (f, k, s), n in files.most_common()],
        "failures": [dict(route=r, status=s, result_code=c, detail=d, count=n)
                     for (r, s, c, d), n in failures.most_common()],
        "latency": {kind: dict(requests=len(times), p95_ms=sorted(times)[math.ceil(len(times)*.95)-1])
                    for kind, times in delays.items()},
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifests", action="store_true",
                        help="Emit one JSON line per manifest attempt instead of aggregate totals")
    args = parser.parse_args()
    result = report(sys.stdin, args.manifests)
    if not args.manifests:
        print(json.dumps(result, indent=2))
    if not result["totals"].get("requests"):
        sys.exit("No request events in input. Check the chosen container and retention window.")
