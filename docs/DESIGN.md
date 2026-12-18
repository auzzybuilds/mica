# Mica design notes

Mica is a compact Go codebase spanning the lexer, parser, compiler, bytecode, VM, engine, CLI and playground. This document explains how the pieces fit and why they are built this way.

## Pipeline

```text
source
  -> lexer.Tokenize       tokens with line, column and byte offset
  -> parser.Parse         AST (internal/ast) with source spans
  -> compiler.Compile     bytecode.FunctionProto (constants, instructions, upvalue metadata)
  -> bytecode.Disassemble optional human-readable listing
  -> vm.Run               stack VM with call frames and closures
```

`internal/engine` is the only package callers need. It exposes `Compile`, `RunCode`, `RunInteractive` and `Execute`.

## Why a bytecode VM instead of a tree walker

A tree-walking interpreter would be fewer lines. The bytecode design was chosen for three concrete reasons:

1. **Step limits are exact and cheap.** The VM increments a counter per dispatch loop when a program requests a limit. An infinite loop (`while (true) {}`) reliably stops at the configured budget instead of hanging a playground worker.
2. **Stack traces carry line numbers.** Every instruction records the source line. When a runtime error occurs, the VM walks its call frames and prints the current line of each frame.
3. **Closures map cleanly to upvalues.** The compiler resolves captured variables to upvalue slots once, so calling a closure does not walk an environment chain at runtime.

The tradeoff is more moving parts: the compiler must patch jump targets, track local slot lifetimes and emit closure metadata. Tests cover each of those cases directly.

## Scoping, locals and upvalues

- Each function has a fixed number of local slots. `let` allocates the next slot in the current block; leaving a block releases slots so later blocks can reuse them.
- Loop bodies create a new scope per iteration at compile time; a `let` in a `for` initializer lives in the loop's implicit block.
- The compiler keeps a chain of function compilers. When an inner function references a name that resolves to a local of an enclosing function, the compiler marks that variable as captured (`isCaptured`) and emits an upvalue descriptor `(isLocal, index)` for the inner function. Resolution walks outward until it finds the variable and adds upvalue chains for intermediate functions.
- At runtime a closure value stores a pointer to the VM's upvalue cell. Cells are heap-allocated when first captured, so mutating the variable after capture is visible to every closure that shares it. The counter example (`makeCounter`) is the regression test for this.
- Globals live in a map on the VM. The REPL compiles each line with the current set of global names so earlier `let` bindings stay visible and names that do not exist yet are still compile errors.

## Control flow compilation

- `if` / `else` compile the condition, emit `OP_JUMP_IF_FALSE` with a placeholder target, compile the then branch, emit `OP_JUMP` to skip the else branch, then patch targets.
- `while` and C-style `for` store loop start, exit jumps and `break` placeholders; `continue` patches jumps back to the loop post/condition. `for ... in` is lowered to an iterator protocol (`OP_ITER_INIT`, `OP_ITER_NEXT`, `OP_ITER_CLOSE`) over arrays and strings with a hidden local holding the iterator. Maps are iterated explicitly with `keys(map)`.
- Logical `and`/`or` short-circuit with jumps, so the right side is not evaluated when the left side decides the result.

## Value representation

Values are `any` (`float64`, `string`, `bool`, `nil`, `*Array`, `*Map`, `*Closure`, `*Native`). Using Go's interface keeps the code small and lets Go's runtime manage memory. The cost is boxing and allocations: the benchmarks show `fib(25)` allocating about 1.5 million small objects and 16 MB. A tagged union would cut that, but would make every opcode longer and error-prone. For a small teaching language, clarity won.

## Runtime safety and isolation

- The playground endpoint parses and runs each request on a fresh VM. There are no file, network or process builtins, so a script cannot reach the host.
- Bounded resources: 64 KiB request body, 32 KiB source, 2,000,000 steps, call depth 256, 64 KiB output, 2 second wall-clock timeout, and a 16-slot semaphore for concurrent runs.
- Output is written through a capped writer; exceeding the cap is a runtime error rather than silent truncation.
- Input is not interpreted by a shell; the server sends JSON only and sets `Content-Type: application/json` (with no CORS headers, so other origins cannot use it as a compute proxy from a browser without a preflight).

## CLI and REPL

`cmd/mica` is a single binary with subcommands. The REPL reads lines, compiles them with the accumulated global names using `CompileInteractive` (which keeps the value of a trailing expression statement on the stack) and prints the formatted result. Syntax errors do not terminate the REPL.

## Testing strategy

- Table-driven lexer, parser, compiler and VM tests for normal and error paths.
- Example tests compile and run every file in `examples/` and compare the exact output.
- Playground tests run against `httptest.Server` and cover success, syntax and runtime errors, step limits, output limits, body limits, wrong methods and concurrent requests under `-race`.
- Benchmarks live in `internal/engine/bench_test.go`.

## Limitations

- `keys(map)` returns a snapshot of keys in insertion order; new keys added during the loop are not visited.
- No garbage collector of its own; memory is reclaimed by Go.
- Numbers are float64 only, so very large integers lose precision.
- Single-threaded per script; no coroutines or channels.
- The language has no module system; a script is one file.
