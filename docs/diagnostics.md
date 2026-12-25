# Fixture World diagnostics

Both listeners emit one JSON `world_request` event on completion. There is no
sampling or retry deduplication. Request IDs are random per attempt and returned
in `X-World-Request-ID`. Timestamps record completion. Use elapsed_ms to
estimate start time. The IDs do not identify players or link separate attempts.

## Capture the manifest experiment

Keep port 8100 behind the content gateway. Forward **all** matching paths to
that listener with caching, negative caching, redirects and rewrites disabled.
The lab Caddyfile does this for reslist prefixes, .list, .manifest and .pkg
suffixes, including case variants and nested names. Both root paths
/reslist_28010.list and /reslist_1634804.list serve the same ten-byte 28010 header.
Keep the requested filename in logs. Other manifest paths return 404.

A manifest event gives the filename, revision when numeric, known flag, root
flag, method, range, HTTP status, body bytes written, elapsed time and completion
state. A repeated request gets its own event. HEAD reports zero body bytes.
An unexpected single range can produce 416. A successful write cannot prove
that the device applied a resource or even received the response.

Collect the current lab container's Docker logs before rotation or recreation.
Run from the repository root in PowerShell. For integrated mode add
`-f compose.integrated.yaml` after `docker compose`.

```powershell
$events = docker compose logs --since 30m --no-log-prefix --no-color fixture-world
$events | python tools/request_report.py
$events | python tools/request_report.py --manifests | Set-Content -Encoding utf8 .local/manifest-attempts.jsonl
```

The summary groups filename, path fingerprint and status, counts failures and
calculates p95 latency per request type. The JSON Lines export preserves every
manifest attempt in input order. Compare clean, returning 28010 and returning
1634804 runs in separate windows. Record the first failed operation after each
404 and whether the next startup stage succeeds. Avoid inferring that adjacent
requests on a shared server came from one client.

## Read game failures

Check result_code even for HTTP 200. Code 1 indicates success. Review failure
for credential, PV availability, friend lookup and save transaction failures.
A rejected operation can include a fixed game-rule reason. Unknown operations
return 501. See validation_ms for the combined credential and context calls,
transaction_ms for the local save and gameplay work, and elapsed_ms for total
handler time. Tutorial fields describe attempts. Verify result_code before
counting progress. Readiness, mail, summaries and content use separate kinds.

## Optional shared Grafana and Loki

1. Use [the shared overlay](../compose.analytics.shared.yaml) with either
   base Compose file. Set MONITORING_NETWORK, WORLD_LOKI_PUSH_URL and DOCKER_GID
   for the existing private monitoring network. The collector needs the Docker
   socket. Treat that permission as privileged even when mounted read-only.
2. Review the combined configuration before enabling the analytics profile.
   For example, run `docker compose -f compose.integrated.yaml -f compose.analytics.shared.yaml --profile analytics config --quiet`.
   Apply both files together with the profile when starting the pilot. This
   labels Fixture World and starts world-alloy. Avoid a second collector for
   the same container.
3. Import [the dashboard](../analytics/fixture-world.json) in Grafana, selecting
   the shared Loki data source. The dashboard includes traffic, application
   failures, slow responses, tutorial activity, callbacks and raw manifest
   events. Filter by instance in Explore when comparing deployments.
4. Confirm collection by requesting a unique, nonexistent manifest once.
   Verify its 404 and request ID in Docker and Loki. Check the current header
   separately. A zero dashboard count alone never establishes reachability.

```logql
{job="blustone-fixture-world",service_name="fixture-world"} |= `"kind":"manifest"` | json | known="false"
```

Keep filenames and request IDs out of indexed labels. Filenames are limited
to 128 ASCII letters, digits, periods, underscores and hyphens. Other names
are redacted with a stable truncated SHA-256 path fingerprint. Only conventional
single byte ranges are retained. The recorder omits IPs, query strings, form
values, cookies, user agents, credentials and response bodies. Treat paths
as untrusted and keep reports private. Docker rotation caps lab logs at two
5 MB files and integrated logs at four 10 MB files. Shared Loki retention
is controlled by its operator.

Requests satisfied from device or edge caches, blocked upstream, routed to
another service, or interrupted by process termination before completion can
be absent. Grafana log views also have row limits. Preserve the local export
for experiments. This instrumentation covers the World boundary only.

## Stock client acceptance

Record the package, build, CPU ABI, assertion behavior and the last server
request separately. A stock 28010 ARM64 installation can be checked by
comparing the SHA-256 of its installed base APK and ARM64 split with the
corresponding files in the original XAPK. Keep the client and saves intact.

The ARMv7 instrumented build used in the early walkthrough suppresses the
empty-value assertion in GMLevelDB::Put. A completed battle there does not
verify that a stock client can persist the start response. Recheck on stock
after changes to stage admission, reward previews or replay handling. Other
instrumented builds may have different settings.

- After prologue 0/5, the name prompt reports Airport 1/0 on completion.
  With `nickname_confirm=1` the client skips that prompt and can start at
  1/1. A displayed nickname alone does not establish confirmation. Accept
  either sequence. Recording 1/0 with 1/1 only advances world tutorial
  progress. PV owns nickname confirmation. Check that steps 2 and 3 follow
  in order and duplicate reports preserve progress.
- On /mission/Start the native callback writes mission.item to local storage
  before transitioning to battle. It needs a nonempty string, even for no
  drops ("[]"). The fixture encodes potential drops as a JSON string of
  item IDs, one per unit. The client converts each element to text and counts
  entries. This quantity convention is a fixture assumption. The first-clear
  marker belongs to completion. No first-clear-only item rule is assumed.
  Gold and both experience fields use the reserved stage terms. Rewards are
  applied on a successful /mission/Complete only.
- For an existing reservation repeat the same stage and deck. Verify the
  preview, battle ID and AP debit survive a restart. A successful HTTP
  response alone cannot confirm the client made it into combat. Record
  actual combat entry, settlement and any subsequent assertion separately.
