# Performance measurement protocol

[Türkçe](PERFORMANCE.tr.md)

Status: no measured benchmark results yet. This document defines repeatable tests, not published claims.

## Environment

Record commit SHA, release build flags, distribution and kernel, architecture, CPU model and vCPU count, RAM, disk/storage type, Go version, browser version, and whether panel/helper run in a VM. Use a disposable Linux VM with systemd and Landlock ABI >= 3; keep workloads identical between runs. Record panel and helper separately and together. Run at least three repetitions and report sample count, median and relevant tails.

## Suggested acceptance targets (provisional)

| Metric | Proposed target | Measured |
| --- | --- | --- |
| Combined idle resident memory | < 50 MiB, excluding active login/hash operation | Not measured |
| Combined idle CPU | < 1% of one logical CPU over 5 min | Not measured |
| Release binary size | < 50 MiB | Not measured |
| Local lightweight API p95 | < 100 ms under specified light load | Not measured |
| Startup to healthy HTTPS response | < 3 s, initialized data directory | Not measured |
| External requests required at runtime | 0 | Not measured end-to-end |

Adjust targets only with evidence, not to disguise regressions. Targets may be unrealistic for particular machines; establish baseline first.

## Method

- Build the documented release artifact with scripts/build.sh; record exact flags and byte size.
- After startup and warm-up, sample process RSS and CPU periodically for five minutes with no browser, then with one dashboard open. Record service processes and system load. Use systemd accounting or ps/pidstat; avoid mixing percent-of-machine and percent-of-core units.
- Use an authenticated synthetic account to measure lightweight read APIs (e.g. /api/system/metrics), separately from login, file transfers and service mutations. Record concurrency, request count, p50/p95/p99, error rate and whether TLS is included.
- Exercise 1, 5 and 10 concurrent logins on disposable accounts, respecting the existing rate limiter. Argon2id uses a 64 MiB memory parameter per hash; observe peak RSS, latency and rejected requests without weakening authentication.
- Test file listing and transfers with fixed file counts and sizes; verify file contents and cleanup. Exercise repeated dashboard/terminal navigation and compare process memory and child counts after cleanup.
- Run a sustained mixed workload for at least 30 minutes and record any leaks, crashes, timeouts and database contention.
- Block external network access after install; exercise browser flows and check request logs for external dependencies.

## Results template

| Commit / environment | Workload | Repetitions | Median / p95 | Peak RSS | Errors | Raw evidence |
| --- | --- | --- | --- | --- | --- | --- |
| Pending | Pending | — | — | — | — | — |

Publish only reproducible results, with limitations and links to sanitized raw evidence. Do not compare against another panel without equivalent workload and environment.
