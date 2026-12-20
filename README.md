# mica

[![CI](https://github.com/verkstaddev/mica/actions/workflows/ci.yml/badge.svg)](https://github.com/verkstaddev/mica/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-blue.svg)

**Mica is a small scripting language built from scratch in Go: lexer, parser, bytecode compiler, stack VM, REPL and a browser playground.** No parser generators and no third-party packages. It supports closures, recursion, arrays, maps, loops and clear errors with line and column numbers, and it runs untrusted playground code under hard step, time and output limits.

![Mica playground running a program](docs/screenshot.png)

## Quick start

Needs Go 1.23 or newer.

```bash
# Run a script
go run ./cmd/mica run examples/fib.mica

# Start the interactive REPL
go run ./cmd/mica repl

# Print the bytecode for a program
go run ./cmd/mica disasm examples/fizzbuzz.mica

# Start the browser playground on http://127.0.0.1:8090
go run ./cmd/mica play

# Build a single binary
make build && ./bin/mica run examples/quicksort.mica
```

With Docker:

```bash
docker compose up --build   # playground on http://localhost:8090
```

## The language in 30 seconds

```mica
// Closures capture variables by reference.
fn makeCounter(start) {
  let count = start;
  return fn() {
    count = count + 1;
    return count;
  };
}

fn fib(n) {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}

let counter = makeCounter(10);
print(counter(), counter(), counter());   // 11 12 13
print(fib(10));                           // 55

let scores = {"alice": 42, "bob": 17};
for (let name in keys(scores)) {
  print(name + " scored " + str(scores[name]));
}

let squares = [];
for (let i = 0; i < 5; i = i + 1) {
  push(squares, i * i);
}
print(squares);                           // [0, 1, 4, 9, 16]
```

The full grammar, operators, builtins and error rules are in [docs/LANGUAGE.md](docs/LANGUAGE.md).

## Examples

| File | What it shows |
| --- | --- |
| [`examples/fib.mica`](examples/fib.mica) | Recursion and string concatenation |
| [`examples/fizzbuzz.mica`](examples/fizzbuzz.mica) | Loops, conditionals and `%` |
| [`examples/closures.mica`](examples/closures.mica) | Counters, partial application, function composition |
| [`examples/quicksort.mica`](examples/quicksort.mica) | Arrays, `for ... in`, recursion |
| [`examples/wordcount.mica`](examples/wordcount.mica) | Maps, string iteration, insertion sort |

Each example has its exact expected output checked by a test.

## CLI

| Command | Purpose |
| --- | --- |
| `mica run [--max-steps N] <file>` | Parse, compile and run a script (default step limit 50,000,000) |
| `mica repl` | Interactive read-eval-print loop; globals persist between lines; end a line with `;` |
| `mica disasm <file>` | Print the compiled bytecode with line numbers |
| `mica play [--addr host:port]` | Serve the embedded browser playground (default `127.0.0.1:8090`) |
| `mica version` | Print the version |

## Playground API

`mica play` serves a self-contained HTML/CSS/JS playground (no CDN, no build step) and one JSON endpoint:

```bash
curl -s -X POST http://127.0.0.1:8090/api/run \
  -H 'Content-Type: application/json' \
  -d '{"code":"print(21 * 2);"}'
```

```json
{"ok":true,"output":"42\n","steps":8,"duration_ms":0.093}
```

The public endpoint runs each request on a fresh VM with no filesystem or network access, at most 2,000,000 steps, 256 call depth, 64 KiB of output, a 2 second timeout, 64 KiB request bodies and 16 concurrent executions. Errors return a clear message:

```json
{"ok":false,"output":"","error":"runtime error: execution limit exceeded (2000000 steps)\n  at <main> (line 1)","steps":2000001,"duration_ms":3.1}
```

## Architecture

```mermaid
flowchart LR
    SRC["source text"] --> LEX["internal/lexer<br/>tokens with line + column"]
    LEX --> PAR["internal/parser<br/>recursive descent + Pratt precedence<br/>AST in internal/ast"]
    PAR --> CMP["internal/compiler<br/>scopes, closures, upvalues<br/>loops and break/continue"]
    CMP --> BC["internal/bytecode<br/>instructions, constants, prototypes<br/>disassembler"]
    BC --> VM["internal/vm<br/>stack VM, call frames, closures<br/>step/output limits, stack traces"]
    VM --> OUT["stdout / REPL / HTTP response"]
    subgraph playground["mica play"]
      WEB["embedded web UI<br/>(index.html, app.js, styles.css)"] --> API["POST /api/run<br/>bounded worker"]
      API --> ENG["internal/engine<br/>compile + execute"]
    end
    ENG --> VM
```

- **Lexer** (`internal/lexer`): single-pass tokenizer with byte offsets, line and column on every token, `//` comments, string escapes and number literals.
- **Parser** (`internal/parser`): recursive descent for statements and a Pratt/precedence parser for expressions, producing a typed AST with source spans.
- **Compiler** (`internal/compiler`): resolves locals, globals, upvalues and captured variables, emits bytecode with jump patching for `if`, `while`, `for`, `for ... in`, `break` and `continue`.
- **VM** (`internal/vm`): stack machine with call frames, closures, maps, arrays, builtins, step counting, output caps and runtime stack traces.
- **Engine** (`internal/engine`): one entry point used by the CLI, REPL and playground.
- **Playground** (`internal/playground`): `go:embed` static assets plus a semaphore-bounded, timeout-guarded execution API.

Design decisions and tradeoffs are in [docs/DESIGN.md](docs/DESIGN.md).

## Measured performance

Go microbenchmarks on the engine, measured on 2026-12-18 on a Linux x86_64 cloud VM (2 vCPU AMD Ryzen 7 3800X, Go 1.23.6). No numbers are estimated; full raw output is in [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

```bash
go test -run '^$' -bench=. -benchmem -benchtime=1s ./internal/engine/
```

| Benchmark | Time per run | Memory per run | Allocations |
| --- | ---: | ---: | ---: |
| `BenchmarkFib25` (`fib(25)` = 75,025) | 80.9 ms | 16.1 MB | 1,531,758 |
| `BenchmarkFib20` (`fib(20)` = 6,765) | 8.13 ms | 1.46 MB | 138,134 |
| `BenchmarkLoopSum1M` (while loop, 1,000,000 iterations) | 385.5 ms | 32.0 MB | 4,000,021 |
| `BenchmarkClosureCalls100K` (100,000 closure calls) | 32.8 ms | 4.00 MB | 500,025 |

A 16-line `fib(25)` script run end to end with the built binary (parse, compile, run) takes about 0.1 s on the same machine.

## Tests

```bash
go test -race -count=1 ./...
go vet ./...
gofmt -l .
```

The suite covers the lexer, parser (precedence, control flow, syntax errors with positions), compiler, VM (closures, recursion, arrays, maps, builtins, runtime errors, stack traces, step and output limits), the five example programs with exact output, the CLI and the playground HTTP API (including timeouts, body limits and concurrency). CI runs formatting, `go vet`, the race-enabled test suite, a build and a Docker smoke test.

## What I learned and tradeoffs

- **Bytecode makes limits and debugging real.** A tree-walking interpreter is shorter, but compiling to bytecode gave one place to count steps, cap output and report the line of every runtime error. The cost is a compiler pass and careful jump patching.
- **Closures need upvalues, not copied values.** Closing over a mutable variable means the closure holds a reference to the same cell, so mutating it after capture works as expected. Tests cover counters and shared captures across sibling closures.
- **Semantics I chose on purpose:** numbers are `float64` only (no separate integer type), semicolons are required, maps have string keys, and undefined variables are compile errors rather than runtime surprises. That keeps programs predictable and error messages early.
- **Playground safety is a product feature.** The endpoint never exposes the filesystem, bounds concurrency with a semaphore, and limits steps, depth, output, body size and wall time. One request cannot starve the server.
- **Not implemented (on purpose):** classes/objects, modules/imports, exceptions, string methods, garbage collection beyond Go's runtime, and JIT compilation. See [docs/LANGUAGE.md](docs/LANGUAGE.md) for the exact surface.

## Docs

- [docs/LANGUAGE.md](docs/LANGUAGE.md) — syntax, operators, builtins, errors and limits
- [docs/DESIGN.md](docs/DESIGN.md) — compiler and VM design, closures, playground isolation, tradeoffs
- [docs/BENCHMARKS.md](docs/BENCHMARKS.md) — benchmark commands and raw results

## License

MIT © 2026 Auzzy. See [LICENSE](LICENSE).
