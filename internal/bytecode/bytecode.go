// Package bytecode defines Mica's instruction set, function prototypes and
// disassembler. The compiler emits these structures and the VM executes them.
package bytecode

import (
	"fmt"
	"strings"
)

// Op is a single VM instruction opcode.
type Op uint8

const (
	OpConstant Op = iota
	OpNil
	OpTrue
	OpFalse
	OpGetLocal
	OpSetLocal
	OpGetUpvalue
	OpSetUpvalue
	OpGetGlobal
	OpSetGlobal
	OpGetIndex
	OpSetIndex
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot
	OpEqual
	OpNotEqual
	OpLess
	OpLessEq
	OpGreater
	OpGreaterEq
	OpJump
	OpJumpIfFalse
	OpJumpIfFalsePeek
	OpJumpIfTruePeek
	OpCall
	OpClosure
	OpReturn
	OpArray
	OpMap
	OpLen
	OpIterCheck
	OpPop
)

var opNames = [...]string{
	OpConstant:        "OP_CONSTANT",
	OpNil:             "OP_NIL",
	OpTrue:            "OP_TRUE",
	OpFalse:           "OP_FALSE",
	OpGetLocal:        "OP_GET_LOCAL",
	OpSetLocal:        "OP_SET_LOCAL",
	OpGetUpvalue:      "OP_GET_UPVALUE",
	OpSetUpvalue:      "OP_SET_UPVALUE",
	OpGetGlobal:       "OP_GET_GLOBAL",
	OpSetGlobal:       "OP_SET_GLOBAL",
	OpGetIndex:        "OP_GET_INDEX",
	OpSetIndex:        "OP_SET_INDEX",
	OpAdd:             "OP_ADD",
	OpSub:             "OP_SUB",
	OpMul:             "OP_MUL",
	OpDiv:             "OP_DIV",
	OpMod:             "OP_MOD",
	OpNeg:             "OP_NEG",
	OpNot:             "OP_NOT",
	OpEqual:           "OP_EQUAL",
	OpNotEqual:        "OP_NOT_EQUAL",
	OpLess:            "OP_LESS",
	OpLessEq:          "OP_LESS_EQUAL",
	OpGreater:         "OP_GREATER",
	OpGreaterEq:       "OP_GREATER_EQUAL",
	OpJump:            "OP_JUMP",
	OpJumpIfFalse:     "OP_JUMP_IF_FALSE",
	OpJumpIfFalsePeek: "OP_JUMP_IF_FALSE_PEEK",
	OpJumpIfTruePeek:  "OP_JUMP_IF_TRUE_PEEK",
	OpCall:            "OP_CALL",
	OpClosure:         "OP_CLOSURE",
	OpReturn:          "OP_RETURN",
	OpArray:           "OP_ARRAY",
	OpMap:             "OP_MAP",
	OpLen:             "OP_LEN",
	OpIterCheck:       "OP_ITER_CHECK",
	OpPop:             "OP_POP",
}

// String returns the mnemonic for an opcode.
func (o Op) String() string {
	if int(o) < len(opNames) && opNames[o] != "" {
		return opNames[o]
	}
	return fmt.Sprintf("OP_UNKNOWN(%d)", int(o))
}

// Instruction is one bytecode operation with optional integer operands and
// the source line that produced it.
type Instruction struct {
	Op   Op
	A    int
	B    int
	Line int
}

// UpvalueDesc describes how a closure captures one variable from its
// enclosing function: either a local slot of the immediate parent, or an
// upvalue already held by the parent closure.
type UpvalueDesc struct {
	IsLocal bool
	Index   int
}

// FunctionProto is the compiled form of a top-level script or function body.
type FunctionProto struct {
	Name      string
	Code      []Instruction
	Constants []any // float64 or string
	Protos    []*FunctionProto
	NumParams int
	NumLocals int
	Upvalues  []UpvalueDesc
}

// Disassemble renders a prototype and its nested functions as readable text.
func (p *FunctionProto) Disassemble() string {
	var b strings.Builder
	p.disassemble(&b, "")
	return b.String()
}

func (p *FunctionProto) disassemble(b *strings.Builder, indent string) {
	fmt.Fprintf(b, "%s== %s (params=%d, locals=%d, instructions=%d) ==\n",
		indent, p.Name, p.NumParams, p.NumLocals, len(p.Code))
	for i, ins := range p.Code {
		fmt.Fprintf(b, "%s%04d  %-22s", indent, i, ins.Op)
		switch ins.Op {
		case OpConstant:
			fmt.Fprintf(b, " %d (%s)", ins.A, formatConstant(p, ins.A))
		case OpGetLocal, OpSetLocal, OpGetUpvalue, OpSetUpvalue, OpArray, OpMap, OpCall, OpClosure:
			if ins.Op == OpClosure && ins.A >= 0 && ins.A < len(p.Protos) {
				fmt.Fprintf(b, " %d (%s)", ins.A, p.Protos[ins.A].Name)
			} else {
				fmt.Fprintf(b, " %d", ins.A)
			}
		case OpGetGlobal, OpSetGlobal:
			fmt.Fprintf(b, " %d (%s)", ins.A, formatConstant(p, ins.A))
		case OpJump, OpJumpIfFalse, OpJumpIfFalsePeek, OpJumpIfTruePeek:
			fmt.Fprintf(b, " -> %04d", ins.A)
		}
		if ins.Line > 0 {
			fmt.Fprintf(b, "  ; line %d", ins.Line)
		}
		fmt.Fprintln(b)
	}
	for _, child := range p.Protos {
		fmt.Fprintln(b)
		child.disassemble(b, indent+"  ")
	}
}

func formatConstant(p *FunctionProto, idx int) string {
	if idx < 0 || idx >= len(p.Constants) {
		return "?"
	}
	switch v := p.Constants[idx].(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case float64:
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}
