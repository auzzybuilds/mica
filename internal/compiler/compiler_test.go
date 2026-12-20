package compiler

import (
	"strings"
	"testing"

	"github.com/verkstaddev/mica/internal/bytecode"
	"github.com/verkstaddev/mica/internal/parser"
)

func compileSource(t *testing.T, src string) *bytecode.FunctionProto {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	proto, err := Compile(prog)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	return proto
}

func TestCompileEmptyProgram(t *testing.T) {
	proto := compileSource(t, "")
	if len(proto.Code) != 2 || proto.Code[0].Op != bytecode.OpNil || proto.Code[1].Op != bytecode.OpReturn {
		t.Fatalf("unexpected code: %s", proto.Disassemble())
	}
	if proto.NumLocals != 0 {
		t.Errorf("NumLocals = %d, want 0", proto.NumLocals)
	}
}

func TestCompileGlobalsAndLocals(t *testing.T) {
	proto := compileSource(t, `
let a = 1;
fn f(x) {
  let y = x + a;
  return y;
}
let b = f(2);
`)
	if len(proto.Protos) != 1 || proto.Protos[0].Name != "f" {
		t.Fatalf("protos = %+v, want one function f", proto.Protos)
	}
	f := proto.Protos[0]
	if f.NumParams != 1 || f.NumLocals != 2 {
		t.Errorf("f params=%d locals=%d, want params=1 locals=2", f.NumParams, f.NumLocals)
	}
	out := proto.Disassemble()
	if !strings.Contains(out, "OP_SET_GLOBAL") || !strings.Contains(out, "OP_GET_GLOBAL") {
		t.Errorf("expected global access in disassembly:\n%s", out)
	}
	if !strings.Contains(out, "OP_SET_LOCAL") || !strings.Contains(out, "OP_GET_LOCAL") {
		t.Errorf("expected local access in disassembly:\n%s", out)
	}
	if !strings.Contains(out, "OP_CLOSURE") {
		t.Errorf("expected closure creation in disassembly:\n%s", out)
	}
}

func TestCompileClosureUpvalues(t *testing.T) {
	proto := compileSource(t, `
fn makeCounter(start) {
  let n = start;
  return fn() {
    n = n + 1;
    return n;
  };
}
`)
	fn := proto.Protos[0]
	if fn.Name != "makeCounter" || len(fn.Protos) != 1 {
		t.Fatalf("unexpected protos for makeCounter: %+v", fn)
	}
	inner := fn.Protos[0]
	if len(inner.Upvalues) != 1 {
		t.Fatalf("inner upvalues = %d, want 1", len(inner.Upvalues))
	}
	if !inner.Upvalues[0].IsLocal || inner.Upvalues[0].Index != 1 {
		t.Errorf("upvalue = %+v, want local slot 1", inner.Upvalues[0])
	}
}

func TestCompileNestedUpvalueChain(t *testing.T) {
	proto := compileSource(t, `
fn outer() {
  let x = 10;
  fn middle() {
    fn inner() { return x; }
    return inner;
  }
  return middle;
}
`)
	outer := proto.Protos[0]
	middle := outer.Protos[0]
	inner := middle.Protos[0]
	if len(middle.Upvalues) != 1 || len(inner.Upvalues) != 1 {
		t.Fatalf("middle=%v inner=%v, want one upvalue each", middle.Upvalues, inner.Upvalues)
	}
	if !middle.Upvalues[0].IsLocal || middle.Upvalues[0].Index != 0 {
		t.Errorf("middle upvalue = %+v, want local slot 0", middle.Upvalues[0])
	}
	if inner.Upvalues[0].IsLocal || inner.Upvalues[0].Index != 0 {
		t.Errorf("inner upvalue = %+v, want non-local index 0", inner.Upvalues[0])
	}
}

func TestCompileForwardsGlobalReference(t *testing.T) {
	proto := compileSource(t, `
fn greet() { return helper(); }
fn helper() { return "hi"; }
let msg = greet();
`)
	if len(proto.Protos) != 2 {
		t.Fatalf("protos = %d, want 2", len(proto.Protos))
	}
}

func TestCompileLoopsAndControlFlow(t *testing.T) {
	proto := compileSource(t, `
let total = 0;
for (let i = 0; i < 5; i = i + 1) {
  if (i == 2) { continue; }
  if (i == 4) { break; }
  total = total + i;
}
for (let v in [1, 2, 3]) { total = total + v; }
while (total > 100) { total = total - 1; }
`)
	for _, ins := range proto.Code {
		if ins.Op == bytecode.OpJump || ins.Op == bytecode.OpJumpIfFalse {
			if ins.A < 0 || ins.A >= len(proto.Code) {
				t.Fatalf("unpatched or invalid jump target %d in:\n%s", ins.A, proto.Disassemble())
			}
		}
	}
}

func TestCompileShadowingAndBlockScope(t *testing.T) {
	proto := compileSource(t, `
let x = 1;
if (true) {
  let x = 2;
  print(x);
}
print(x);
`)
	// Top-level total is a global, the inner x is a local slot in main.
	if proto.NumLocals != 1 {
		t.Errorf("NumLocals = %d, want 1", proto.NumLocals)
	}
}

func TestCompileErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"undefined variable", "print(missing);", `undefined variable "missing"`},
		{"undefined assignment", "missing = 1;", `undefined variable "missing"`},
		{"redeclare builtin", "let print = 1;", `cannot redeclare built-in "print"`},
		{"assign builtin", "print = 1;", `cannot assign to built-in "print"`},
		{"duplicate global", "let x = 1;\nlet x = 2;", `global variable "x" is already declared`},
		{"duplicate local", "fn f() { let a = 1; let a = 2; }", `variable "a" is already declared in this scope`},
		{"duplicate param local", "fn f(a) { let a = 1; }", `variable "a" is already declared in this scope`},
		{"break outside loop", "break;", "'break' outside of a loop"},
		{"continue outside loop", "continue;", "'continue' outside of a loop"},
		{"break in function in loop", "while (true) { let f = fn() { break; }; }", "'break' outside of a loop"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}
			_, err = Compile(prog)
			if err == nil {
				t.Fatalf("Compile(%q) succeeded, want error", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.want)
			}
			if !strings.HasPrefix(err.Error(), "compile error at line ") {
				t.Errorf("error = %q, want position prefix", err.Error())
			}
		})
	}
}
