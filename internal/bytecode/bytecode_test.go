package bytecode

import (
	"strings"
	"testing"
)

func TestOpNames(t *testing.T) {
	if OpConstant.String() != "OP_CONSTANT" {
		t.Errorf("OpConstant = %q", OpConstant.String())
	}
	if OpPop.String() != "OP_POP" {
		t.Errorf("OpPop = %q", OpPop.String())
	}
	if got := Op(200).String(); !strings.Contains(got, "OP_UNKNOWN") {
		t.Errorf("unknown op = %q", got)
	}
	for i := Op(0); int(i) < len(opNames); i++ {
		if opNames[i] == "" {
			t.Errorf("opcode %d has no name", i)
		}
	}
}

func TestDisassemble(t *testing.T) {
	proto := &FunctionProto{
		Name:      "<main>",
		NumParams: 0,
		NumLocals: 1,
		Constants: []any{42.0, "x", "hello"},
		Code: []Instruction{
			{Op: OpConstant, A: 0, Line: 1},
			{Op: OpSetGlobal, A: 1, Line: 1},
			{Op: OpPop, Line: 1},
			{Op: OpGetGlobal, A: 1, Line: 2},
			{Op: OpCall, A: 0, Line: 2},
			{Op: OpJumpIfFalse, A: 10, Line: 2},
			{Op: OpReturn, Line: 3},
		},
		Protos: []*FunctionProto{
			{Name: "add", NumParams: 2, NumLocals: 3, Code: []Instruction{{Op: OpReturn, Line: 1}}},
		},
	}
	out := proto.Disassemble()
	checks := []string{
		"== <main>",
		"0000  OP_CONSTANT            0 (42)  ; line 1",
		`OP_SET_GLOBAL          1 ("x")  ; line 1`,
		"OP_JUMP_IF_FALSE       -> 0010",
		"== add (params=2, locals=3",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("disassembly missing %q\n%s", want, out)
		}
	}
}

func TestDisassembleClosureAndSafeIndex(t *testing.T) {
	proto := &FunctionProto{
		Name:      "<main>",
		Constants: []any{"unused"},
		Code: []Instruction{
			{Op: OpClosure, A: 0},
			{Op: OpConstant, A: 99},
			{Op: OpGetGlobal, A: 99},
		},
		Protos: []*FunctionProto{{Name: "inner", Code: []Instruction{{Op: OpReturn}}}},
	}
	out := proto.Disassemble()
	if !strings.Contains(out, "0 (inner)") {
		t.Errorf("closure target missing:\n%s", out)
	}
	if !strings.Contains(out, "(?)") {
		t.Errorf("out-of-range constant not marked:\n%s", out)
	}
}
