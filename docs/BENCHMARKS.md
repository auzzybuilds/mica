# Mica benchmarks

All numbers below are measured, not estimated. They come from Go microbenchmarks in `internal/engine/bench_test.go` and from running the built binary.

## Environment

- Date: 2026-12-18
- Host: Linux x86_64 cloud VM, 2 vCPU (AMD Ryzen 7 3800X 8-Core Processor, virtualised)
- Go: go1.23.6 linux/amd64
- Command: `go test -run '^$' -bench=. -benchmem -benchtime=1s ./internal/engine/`

Each benchmark compiles the program once, then for each iteration creates a fresh VM and runs it with output discarded. `fib(25)` and the 1,000,000-iteration loop use a 100,000,000 step budget. Results vary with host load; treat them as relative costs, not absolute guarantees.

## Raw output

```text
goos: linux
goarch: amd64
pkg: github.com/auzzybuilds/mica/internal/engine
cpu: AMD Ryzen 7 3800X 8-Core Processor
BenchmarkFib25-2                  14      80945852 ns/op        16143693 B/op    1531758 allocs/op
BenchmarkLoopSum1M-2               3     385533380 ns/op        32001506 B/op    4000021 allocs/op
BenchmarkClosureCalls100K-2       31      32758104 ns/op         4001576 B/op     500025 allocs/op
BenchmarkFib20-2                 160       8126968 ns/op         1460317 B/op     138134 allocs/op
PASS
ok      github.com/auzzybuilds/mica/internal/engine  6.526s
```

## Summary

| Benchmark | Work done | Time per run | Memory per run | Allocations |
| --- | --- | ---: | ---: | ---: |
| `BenchmarkFib25` | recursive `fib(25)` = 75,025 | 80.9 ms | 16.1 MB | 1,531,758 |
| `BenchmarkFib20` | recursive `fib(20)` = 6,765 | 8.13 ms | 1.46 MB | 138,134 |
| `BenchmarkLoopSum1M` | `while` loop, 1,000,000 iterations | 385.5 ms | 32.0 MB | 4,000,021 |
| `BenchmarkClosureCalls100K` | 100,000 closure calls updating a captured variable | 32.8 ms | 4.00 MB | 500,025 |

## End-to-end CLI

A script that calls `fib(25)` and prints the result, run from a prebuilt binary (includes process start, parse, compile and run):

```text
$ cat fib25.mica
fn fib(n) { if (n < 2) { return n; } return fib(n - 1) + fib(n - 2); }
print(fib(25));

$ ./bin/mica run fib25.mica
75025
```

Wall-clock time for three runs of the built binary, measured with `date +%s%N` around the process: 85 ms, 78 ms, 85 ms. This includes process start, parse, compile and execution.

## Notes

- The VM boxes numbers and function values in Go interfaces, which is the main source of allocations. `BenchmarkLoopSum1M` allocates about 4 MB per 1M loop iterations (4 allocations per iteration: loop counter arithmetic, comparison and assignment).
- Closure calls are cheaper than recursion-heavy benchmarks per operation because a closure call only allocates the call frame when needed for captured state (about 5 allocations per call including the `for` loop overhead in the benchmark).
- The playground API and CLI tests are fast: each package's test binary finishes in milliseconds without `-race`; with `-race` the whole suite still finishes in a few seconds.
