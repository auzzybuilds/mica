package engine_test

import (
	"io"
	"testing"

	"github.com/verkstaddev/mica/internal/engine"
	"github.com/verkstaddev/mica/internal/vm"
)

const fibSource = `
fn fib(n) {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}
fib(25);
`

const loopSource = `
let i = 0;
let sum = 0;
while (i < 1000000) {
  sum = sum + i;
  i = i + 1;
}
print(sum);
`

const closureSource = `
fn makeCounter() {
  let n = 0;
  return fn() { n = n + 1; return n; };
}
let c = makeCounter();
for (let i = 0; i < 100000; i = i + 1) { c(); }
`

func benchProgram(b *testing.B, source string, opts vm.Options) {
	b.Helper()
	program, err := engine.Compile(source)
	if err != nil {
		b.Fatalf("compile: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		opts.Out = io.Discard
		v := vm.New(opts)
		if _, err := program.Run(v); err != nil {
			b.Fatalf("run: %v", err)
		}
	}
}

func BenchmarkFib25(b *testing.B) {
	benchProgram(b, fibSource, vm.Options{MaxSteps: 100_000_000})
}

func BenchmarkLoopSum1M(b *testing.B) {
	benchProgram(b, loopSource, vm.Options{MaxSteps: 100_000_000})
}

func BenchmarkClosureCalls100K(b *testing.B) {
	benchProgram(b, closureSource, vm.Options{MaxSteps: 100_000_000})
}

func BenchmarkFib20(b *testing.B) {
	benchProgram(b, `fn fib(n) { if (n < 2) { return n; } return fib(n - 1) + fib(n - 2); } fib(20);`, vm.Options{MaxSteps: 100_000_000})
}
