package engine_test

import (
	"strings"
	"testing"

	"github.com/verkstaddev/mica/internal/engine"
	"github.com/verkstaddev/mica/internal/vm"
)

func run(t *testing.T, src string) string {
	t.Helper()
	out, _, err := engine.Execute(src, vm.Options{})
	if err != nil {
		t.Fatalf("Execute failed: %v\nsource:\n%s", err, src)
	}
	return out
}

func TestArithmeticAndPrecedence(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`print(1 + 2 * 3);`, "7\n"},
		{`print((1 + 2) * 3);`, "9\n"},
		{`print(10 - 4 - 3);`, "3\n"},
		{`print(7 % 3);`, "1\n"},
		{`print(7 / 2);`, "3.5\n"},
		{`print(-3 * -4);`, "12\n"},
		{`print(2 + 3 * 4 - 6 / 2);`, "11\n"},
		{`print(--5);`, "5\n"},
	}
	for _, tc := range cases {
		if got := run(t, tc.src); got != tc.want {
			t.Errorf("%s => %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestComparisonsAndEquality(t *testing.T) {
	got := run(t, `print(1 < 2, 2 <= 2, 3 > 4, 3 >= 3, 1 == 1, 1 != 2, "a" < "b", "a" == "a", "1" == 1, nil == nil, nil == false);`)
	want := "true true false true true true true true false true false\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLogicalOperatorsShortCircuit(t *testing.T) {
	src := `
let calls = 0;
fn bump() { calls = calls + 1; return true; }
print(false and bump(), calls);
print(true or bump(), calls);
print(true and bump(), calls);
print(false or bump(), calls);
print(nil or "fallback");
print("a" and "b");
print(not nil, not 0, not false, !true, not 1 == 2);
print(true && false || true);
`
	want := "false 0\ntrue 0\ntrue 1\ntrue 2\nfallback\nb\ntrue false true false true\ntrue\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStrings(t *testing.T) {
	src := `
print("hello" + " " + "world");
print(len("héllo"), "héllo"[1], len(""));
print("line\nbreak\t\"quoted\"\\slash");
print("abc" == "abc", "abc" != "abd", "b" > "a");
`
	want := "hello world\n5 é 0\nline\nbreak\t\"quoted\"\\slash\ntrue true true\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestArrays(t *testing.T) {
	src := `
let a = [1, 2, 3];
a[1] = 20;
let pushed = push(a, 4);
print(a, len(a), a[1], a[0], pushed == a, a == [1, 20, 3, 4], a == [1, 2]);
let nested = [[1, 2], [3, [4]]];
print(nested[1][1][0], len(nested));
print(a[3] = 99, a);
`
	want := "[1, 20, 3, 4] 4 20 1 true true false\n4 2\n99 [1, 20, 3, 99]\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMaps(t *testing.T) {
	src := `
let m = {"b": 2, "a": 1};
m["c"] = 3;
m["a"] = 10;
print(m["a"], m["missing"], len(m), keys(m));
print(m);
print(m == {"a": 10, "b": 2, "c": 3}, m == {"a": 10, "b": 2});
let empty = {};
print(empty, len(empty), keys(empty));
`
	want := "10 nil 3 [\"b\", \"a\", \"c\"]\n{\"b\": 2, \"a\": 10, \"c\": 3}\ntrue false\n{} 0 []\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestConditionals(t *testing.T) {
	src := `
fn classify(n) {
  if (n < 0) {
    return "negative";
  } else if (n == 0) {
    return "zero";
  } else {
    return "positive";
  }
}
print(classify(-5), classify(0), classify(7));
let x = 3;
if (x > 2) { print("big"); }
if (x > 10) { print("huge"); } else { print("not huge"); }
`
	want := "negative zero positive\nbig\nnot huge\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWhileLoopsBreakContinue(t *testing.T) {
	src := `
let i = 0;
let sum = 0;
while (i < 10) {
  i = i + 1;
  if (i % 2 == 0) { continue; }
  if (i > 7) { break; }
  sum = sum + i;
}
print(i, sum);
let n = 0;
while (false) { n = 1; }
print(n);
`
	want := "9 16\n0\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestForLoops(t *testing.T) {
	src := `
let total = 0;
for (let i = 0; i < 5; i = i + 1) {
  if (i == 2) { continue; }
  total = total + i;
}
print(total);
let postRuns = 0;
for (let i = 0; i < 3; i = i + 1) {
  postRuns = postRuns + 1;
  continue;
}
print(postRuns);
let outer = 0;
for (let a = 0; a < 3; a = a + 1) {
  for (let b = 0; b < 3; b = b + 1) {
    if (b == 1) { continue; }
    if (a == 2) { break; }
    outer = outer + 1;
  }
}
print(outer);
let forever = 0;
for (;;) {
  forever = forever + 1;
  if (forever == 4) { break; }
}
print(forever);
let counter = 0;
for (counter = 2; counter < 5; counter = counter + 1) {}
print(counter);
`
	want := "8\n3\n4\n4\n5\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestForInLoops(t *testing.T) {
	src := `
let sum = 0;
for (let v in [1, 2, 3, 4]) {
  if (v == 2) { continue; }
  if (v == 4) { break; }
  sum = sum + v;
}
print(sum);
let chars = "";
for (let c in "abc") { chars = chars + c + "-"; }
print(chars);
let empty = 0;
for (let x in []) { empty = empty + 1; }
print(empty);
`
	want := "4\na-b-c-\n0\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFunctionsRecursionAndHigherOrder(t *testing.T) {
	src := `
fn fib(n) {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}
fn apply(f, x) { return f(x); }
fn twice(f) { return fn(x) { return f(f(x)); }; }
fn add(a, b) { return a + b; }
fn add5(x) { return add(x, 5); }
print(fib(15));
print(apply(add5, 10));
print(twice(add5)(1));
fn noret() {}
print(noret());
fn early(n) { return n * 2; print("unreachable"); }
print(early(4));
`
	want := "610\n15\n11\nnil\n8\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMutualRecursionAndLocalFunctions(t *testing.T) {
	src := `
fn isEven(n) { if (n == 0) { return true; } return isOdd(n - 1); }
fn isOdd(n) { if (n == 0) { return false; } return isEven(n - 1); }
print(isEven(10), isOdd(10), isEven(7));
fn outer(n) {
  fn inner(x) { return x + n; }
  return inner(5);
}
print(outer(7));
`
	want := "true false false\n12\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestClosures(t *testing.T) {
	src := `
fn makeCounter(start) {
  let n = start;
  return fn() {
    n = n + 1;
    return n;
  };
}
let c1 = makeCounter(0);
let c2 = makeCounter(10);
print(c1(), c1(), c2(), c1());
fn outer(x) {
  fn middle() {
    fn inner() { return x * 2; }
    return inner;
  }
  return middle;
}
print(outer(21)()());
fn adder(a) { return fn(b) { return fn(c) { return a + b + c; }; }; }
print(adder(1)(2)(3));
`
	want := "1 2 11 3\n42\n6\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestScopeAndShadowing(t *testing.T) {
	src := `
let x = 1;
if (true) {
  let x = 2;
  print(x);
  if (true) {
    let x = 3;
    print(x);
  }
  print(x);
}
print(x);
fn local() { let x = 100; return x; }
print(local(), x);
`
	want := "2\n3\n2\n1\n100 1\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBlockScopedOutOfScope(t *testing.T) {
	_, _, err := engine.Execute(`if (true) { let hidden = 1; } print(hidden);`, vm.Options{})
	if err == nil || !strings.Contains(err.Error(), `undefined variable "hidden"`) {
		t.Fatalf("error = %v, want undefined variable", err)
	}
}

func TestAssignmentExpressions(t *testing.T) {
	src := `
let a = 0;
let b = 0;
print(a = 5, a);
a = b = 3;
print(a, b);
let arr = [1, 2];
print(arr[0] = 9, arr);
`
	want := "5 5\n3 3\n9 [9, 2]\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBuiltins(t *testing.T) {
	src := `
print(len([1, 2, 3]), len("abc"), len({"a": 1}));
print(str(42), str([1, "x"]), str(nil), num("3.5") + 1, num(4));
print(range(4), range(2, 5), range(5, 2));
print(typeMissing);
`
	_, _, err := engine.Execute(src, vm.Options{})
	if err == nil || !strings.Contains(err.Error(), `undefined variable "typeMissing"`) {
		t.Fatalf("error = %v, want undefined variable", err)
	}
	out, _, err := engine.Execute(`
print(len([1, 2, 3]), len("abc"), len({"a": 1}));
print(str(42), str([1, "x"]), str(nil), num("3.5") + 1, num(4));
print(range(4), range(2, 5), range(5, 2));
let t = clock();
print(t > 0);
`, vm.Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "3 3 1\n42 [1, \"x\"] nil 4.5 4\n[0, 1, 2, 3] [2, 3, 4] []\ntrue\n"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestTruthiness(t *testing.T) {
	src := `
fn check(v) { if (v) { return "truthy"; } return "falsy"; }
print(check(nil), check(false), check(0), check(""), check([]), check({}));
`
	want := "falsy falsy truthy truthy truthy truthy\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrintFormatting(t *testing.T) {
	src := `
print();
print(1, 2.5, "x", true, false, nil);
print([1, [2, "three"], {"k": "v"}]);
fn f() {}
print(f);
print(print);
`
	want := "\n1 2.5 x true false nil\n[1, [2, \"three\"], {\"k\": \"v\"}]\n<fn f>\n<builtin print>\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReturnFromNestedLoop(t *testing.T) {
	src := `
fn find(target) {
  for (let i = 0; i < 5; i = i + 1) {
    for (let j = 0; j < 5; j = j + 1) {
      if (i * j == target) { return [i, j]; }
    }
  }
  return nil;
}
print(find(6), find(50));
`
	want := "[2, 3] nil\n"
	if got := run(t, src); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRuntimeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"division by zero", "let x = 1;\nprint(x / 0);", "runtime error: division by zero\n  at <main> (line 2)"},
		{"modulo by zero", "print(5 % 0);", "runtime error: modulo by zero"},
		{"add types", `print(1 + "a");`, "operator '+' expects two numbers or two strings, got number and string"},
		{"subtract types", `print("a" - 1);`, "operator '-' expects two numbers, got string and number"},
		{"negate string", `print(-"a");`, "unary '-' expects a number, got string"},
		{"compare mixed", `print(1 < "a");`, "cannot compare number and string"},
		{"order booleans", `print(true < false);`, "cannot order values of type bool and bool"},
		{"call non function", "let x = 1;\nx();", "cannot call number value (expected a function)"},
		{"wrong arity", "fn f(a) { return a; }\nf(1, 2);", `function "f" expects 1 argument, got 2`},
		{"array index range", "let a = [1];\nprint(a[5]);", "array index 5 out of range (length 1)"},
		{"array negative index", "let a = [1];\nprint(a[-1]);", "array index -1 out of range (length 1)"},
		{"array fractional index", "let a = [1];\nprint(a[0.5]);", "array index must be an integer, got 0.5"},
		{"array string index", `let a = [1]; print(a["x"]);`, "array index must be a number, got string"},
		{"string index range", `print("ab"[2]);`, "string index 2 out of range (length 2)"},
		{"map non string key", `let m = {"a": 1}; print(m[1]);`, "map key must be a string, got number"},
		{"index number", `print((5)[0]);`, "cannot index number value"},
		{"assign string index", `let s = "abc"; s[0] = "x";`, "strings are immutable; cannot assign to a string index"},
		{"assign number index", `let n = 5; n[0] = 1;`, "cannot assign to index of number value"},
		{"for in number", `for (let x in 5) { print(x); }`, "for-in expects an array or string, got number"},
		{"for in map", `for (let x in {"a": 1}) { print(x); }`, "for-in expects an array or string, got map"},
		{"len number", `print(len(1));`, "len() expects an array, string, or map, got number"},
		{"push non array", `push(1, 2);`, "push() expects an array as first argument, got number"},
		{"range bad string", `range("a");`, "range() expects integer arguments, got a for end"},
		{"range fractional", `range(1.5);`, "range() expects integer arguments, got 1.5 for end"},
		{"range huge", `range(2000000);`, "range() argument 2000000 out of range"},
		{"num bad string", `num("abc");`, `num(): cannot convert "abc" to a number`},
		{"num bool", `num(true);`, "num() expects a number or string, got bool"},
		{"keys array", `keys([1]);`, "keys() expects a map, got array"},
		{"len arity", `len();`, "len() expects 1 argument, got 0"},
		{"clock arity", `clock(1);`, "clock() expects 0 arguments, got 1"},
		{"print arity ok but str arity", `str();`, "str() expects 1 argument, got 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := engine.Execute(tc.src, vm.Options{})
			if err == nil {
				t.Fatalf("expected error, got none")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q\nwant substring %q", err.Error(), tc.want)
			}
			if !strings.HasPrefix(err.Error(), "runtime error: ") {
				t.Errorf("error = %q, want runtime error prefix", err.Error())
			}
		})
	}
}

func TestStackTraceThroughFunctions(t *testing.T) {
	src := `fn inner(x) {
  return x / 0;
}
fn outer(y) {
  return inner(y);
}
print(outer(4));
`
	_, _, err := engine.Execute(src, vm.Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	want := "runtime error: division by zero\n  at inner (line 2)\n  at outer (line 5)\n  at <main> (line 7)"
	if err.Error() != want {
		t.Errorf("error = %q\nwant      %q", err.Error(), want)
	}
}

func TestCallDepthLimit(t *testing.T) {
	src := `fn recurse(n) { return recurse(n + 1); }
recurse(0);`
	_, _, err := engine.Execute(src, vm.Options{MaxDepth: 32})
	if err == nil || !strings.Contains(err.Error(), "stack overflow: maximum call depth of 32 exceeded") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "at recurse (line 1)") {
		t.Errorf("trace missing recurse frame: %v", err)
	}
}

func TestStepLimit(t *testing.T) {
	_, _, err := engine.Execute(`while (true) {}`, vm.Options{MaxSteps: 1000})
	if err == nil || !strings.Contains(err.Error(), "execution limit exceeded (1000 steps)") {
		t.Fatalf("error = %v", err)
	}
	out, _, err := engine.Execute(`let i = 0; while (true) { i = i + 1; if (i > 3) { print(i); break; } }`, vm.Options{MaxSteps: 100000})
	if err != nil || out != "4\n" {
		t.Fatalf("bounded loop out=%q err=%v", out, err)
	}
}

func TestOutputLimit(t *testing.T) {
	out, _, err := engine.Execute(`while (true) { print("xxxxxxxxxx"); }`, vm.Options{MaxOutput: 100})
	if err == nil || !strings.Contains(err.Error(), "output limit exceeded (100 bytes)") {
		t.Fatalf("error = %v", err)
	}
	if len(out) > 100 {
		t.Errorf("wrote %d bytes past output limit", len(out))
	}
}

func TestCompileErrorsThroughEngine(t *testing.T) {
	_, _, err := engine.Execute(`let x = ;`, vm.Options{})
	if err == nil || !strings.Contains(err.Error(), "parse error at line 1") {
		t.Fatalf("error = %v", err)
	}
	_, _, err = engine.Execute(`print(nope);`, vm.Options{})
	if err == nil || !strings.Contains(err.Error(), "compile error at line 1") {
		t.Fatalf("error = %v", err)
	}
}

func TestREPLPersistence(t *testing.T) {
	plainOut, _, err := engine.Execute(`let a = 1; a + 2;`, vm.Options{})
	if err != nil || plainOut != "" {
		t.Fatalf("plain script execute: out=%q err=%v", plainOut, err)
	}
	var out strings.Builder
	v := vm.New(vm.Options{Out: &out})
	if _, err := engine.RunCode(v, `let x = 5; fn double(n) { return n * 2; }`); err != nil {
		t.Fatalf("first snippet failed: %v", err)
	}
	result, err := engine.RunInteractive(v, `print(double(x)); x + 1;`)
	if err != nil {
		t.Fatalf("second snippet failed: %v", err)
	}
	if out.String() != "10\n" {
		t.Errorf("output = %q, want 10", out.String())
	}
	if result != 6.0 {
		t.Errorf("result = %v, want 6", result)
	}
}

func TestDisassembleProgram(t *testing.T) {
	p, err := engine.Compile(`let x = 1 + 2; print(x);`)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	dis := p.Disassemble()
	for _, want := range []string{"== <main>", "OP_CONSTANT", "OP_ADD", "OP_SET_GLOBAL", "OP_CALL"} {
		if !strings.Contains(dis, want) {
			t.Errorf("disassembly missing %q:\n%s", want, dis)
		}
	}
}
