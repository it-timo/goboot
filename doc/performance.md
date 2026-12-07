# Performance and Scale

`goboot` measures the work that dominates larger generation runs and supports
bounded concurrency for independent services.

## Service parallelism

Set `parallelism` in the root configuration:

```yaml
parallelism: 4
```

The supported range is `1` through `32`. When the field is omitted, goboot uses
`1` to preserve the serial behavior of existing configurations.

The execution phases remain explicit:

1. `base_project` initializes the project root.
2. Configured independent services run in a bounded worker pool.
3. `base_ci` and `base_local` render their aggregated registrations.

Only the middle phase runs concurrently. The manager waits for every scheduled
service before starting aggregate output. If multiple services fail, goboot
returns the error for the lexicographically first service ID so the reported
failure does not depend on goroutine scheduling.

The CI and local command registries serialize concurrent writes and copy
registered command slices. Services therefore cannot mutate shared aggregate
state after registration.

## Benchmarks

Run the complete benchmark suite locally:

```bash
make benchmark
# or
task benchmark
```

Override the sample duration when comparing changes:

```bash
make benchmark BENCH_TIME=3s
```

The suite covers:

| Benchmark | Scale contract |
| --------- | -------------- |
| `BenchmarkExecuteTemplateText` | Small and large in-memory templates |
| `BenchmarkRenderTemplateToFile` | Parse, render, and atomic file replacement |
| `BenchmarkLargeProjectRendering` | 500 templates per generated-project operation |
| `BenchmarkGoBootConfigParsing` | Root configuration with 500 disabled service entries |
| `BenchmarkRegularServiceExecution` | 64 services at parallelism 1, 4, and 8 |

Pull requests run the same suite in `.github/workflows/performance.yml` and
retain `benchmark-results.txt` for 14 days. Hosted-runner measurements are
recorded as evidence rather than used as a hard pass/fail threshold because
shared runners do not provide stable enough timing for a trustworthy gate.

## Reference measurements

Measured at commit `e028f52` on Linux amd64 with an AMD Ryzen 9 9950X3D,
Go 1.27.4, and `GOMAXPROCS=4`.

The [README timings](../README.md#performance) use the committed
`configs/goboot.yml` example with its `standard` profile, GitLab provider,
and `parallelism: 4`. For each repetition, point `targetPath` at a fresh
temporary directory. Time validation, initial generation, unchanged
regeneration, and an unchanged dry run in that order. Use the same compiled
binary and pass `--skip-go-mod-tidy` for generation, regeneration, and dry run.
The medians use 20 samples per operation after five warm-up repetitions.
The generated project contained 59 files, including its ownership manifest.

The Go benchmark results are medians of five samples at 500 ms per sample.

| Workload | Median time | Allocated per operation |
| --- | ---: | ---: |
| Parse and validate a config with 500 disabled services | 0.84 ms | 648 KiB |
| Parse and render 500 templates in memory | 28.2 ms | 29.5 MiB |
| Execute 64 synthetic services with one worker | 169 µs | 3.6 KiB |
| Execute 64 synthetic services with four workers | 56 µs | 7.4 KiB |
| Execute 64 synthetic services with eight workers | 56 µs | 7.6 KiB |

The worker benchmark hashes a small payload in each service. Real workloads
also depend on template complexity, filesystem speed, and dependency resolution.

```bash
GOMAXPROCS=4 go test ./pkg/config ./pkg/gobootutils ./pkg/goboot \
  -run '^$' \
  -bench '^(BenchmarkGoBootConfigParsing|BenchmarkLargeProjectRendering|BenchmarkRegularServiceExecution)$' \
  -benchmem -count=5 -benchtime=500ms
```

## CPU and memory profiles

Capture profiles for the large-project rendering benchmark:

```bash
make profile_generation BENCH_TIME=3s
# or
task profile:generation
```

This writes:

- `profiles/generation-cpu.out`
- `profiles/generation-memory.out`

Inspect them with the standard Go profiler:

```bash
go tool pprof profiles/generation-cpu.out
go tool pprof profiles/generation-memory.out
```

The `profiles/` directory is ignored by Git. Commit benchmark code and documented
conclusions, not machine-specific profile binaries.

## Comparing results

Use the same Go version, host, `GOMAXPROCS`, and benchmark duration for both
revisions. Compare `ns/op`, `B/op`, and `allocs/op`; do not infer a regression
from a single hosted-runner sample. Functional tests and the race detector remain
the correctness gates for the parallel execution path.

## Supported and measured limits

The table lists enforced limits and the workloads used in benchmarks.

| Dimension | Contract | Behavior beyond it |
| --- | --- | --- |
| Service parallelism | Enforced range `1..32` | Configuration validation fails |
| Root config parsing | Benchmarked with 500 service entries | Supported but not a latency guarantee |
| Large-project rendering | Benchmarked with 500 templates | Supported subject to local memory and disk |
| Concurrent service execution | Benchmarked with 64 independent services | Supported within the parallelism cap |
| Generated bytes and file count | Limited by the local filesystem | No global size quota is currently enforced |

The benchmark scales are regression evidence, not service-level objectives.
Production users should profile representative templates on their own runner and
reserve enough disk for both the staged and target project during transactional
generation. Inputs large enough to exhaust local memory or disk are outside the
availability guarantee and are recorded in the threat model.
