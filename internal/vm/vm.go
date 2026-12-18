// Package vm implements the stack virtual machine that executes Mica bytecode.
package vm

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/auzzybuilds/mica/internal/bytecode"
)

// Value is any Mica runtime value: nil, bool, float64, string, *Array, *Map,
// *Closure or *Native.
type Value = any

// Cell is a heap-allocated variable slot. Closures capture cells so inner
// functions share variables with their enclosing function.
type Cell struct {
	Value Value
}

// Array is a mutable list of values.
type Array struct {
	Items []Value
}

// Map is an insertion-ordered string-keyed map.
type Map struct {
	Keys []string
	Vals map[string]Value
}

// NewMap returns an empty map.
func NewMap() *Map {
	return &Map{Vals: map[string]Value{}}
}

// Set inserts or replaces a key and keeps first-insertion order.
func (m *Map) Set(key string, value Value) {
	if _, ok := m.Vals[key]; !ok {
		m.Keys = append(m.Keys, key)
	}
	m.Vals[key] = value
}

// Get returns the value for a key.
func (m *Map) Get(key string) (Value, bool) {
	v, ok := m.Vals[key]
	return v, ok
}

// Closure is a function value with captured upvalue cells.
type Closure struct {
	Proto    *bytecode.FunctionProto
	Upvalues []*Cell
}

// Native is a built-in function implemented in Go.
type Native struct {
	Name string
	Fn   func(vm *VM, args []Value) (Value, error)
}

// Frame is one position in a runtime stack trace.
type Frame struct {
	Func string
	Line int
}

// RuntimeError is an error raised while executing bytecode, with a trace.
type RuntimeError struct {
	Msg   string
	Trace []Frame
}

func (e *RuntimeError) Error() string {
	var b strings.Builder
	b.WriteString("runtime error: ")
	b.WriteString(e.Msg)
	for _, f := range e.Trace {
		fmt.Fprintf(&b, "\n  at %s (line %d)", f.Func, f.Line)
	}
	return b.String()
}

// Default execution limits. The playground applies tighter limits of its own.
const (
	DefaultMaxSteps  = 50_000_000
	DefaultMaxDepth  = 512
	DefaultMaxOutput = 1 << 20
)

// Options configures a VM. Zero values select the defaults above.
type Options struct {
	Out       io.Writer
	MaxSteps  int
	MaxDepth  int
	MaxOutput int
}

type frame struct {
	closure *Closure
	ip      int
	locals  []*Cell
	line    int
}

// VM executes bytecode. Globals persist across Run calls so a REPL can keep
// definitions between lines.
type VM struct {
	Globals map[string]Value
	Out     io.Writer

	maxSteps  int
	maxDepth  int
	maxOutput int

	Steps       int
	outputBytes int
	frames      []frame
	stack       []Value
}

// New returns a VM with built-ins installed.
func New(opts Options) *VM {
	v := &VM{
		Globals:   map[string]Value{},
		Out:       opts.Out,
		maxSteps:  opts.MaxSteps,
		maxDepth:  opts.MaxDepth,
		maxOutput: opts.MaxOutput,
	}
	if v.Out == nil {
		v.Out = io.Discard
	}
	if v.maxSteps <= 0 {
		v.maxSteps = DefaultMaxSteps
	}
	if v.maxDepth <= 0 {
		v.maxDepth = DefaultMaxDepth
	}
	if v.maxOutput <= 0 {
		v.maxOutput = DefaultMaxOutput
	}
	v.installBuiltins()
	return v
}

// Run executes a compiled prototype and returns its final value.
func (v *VM) Run(proto *bytecode.FunctionProto) (Value, error) {
	if proto == nil {
		return nil, fmt.Errorf("runtime error: nil program")
	}
	v.Steps = 0
	v.outputBytes = 0
	v.frames = v.frames[:0]
	v.stack = v.stack[:0]

	mainClosure := &Closure{Proto: proto}
	v.frames = append(v.frames, frame{closure: mainClosure, locals: makeLocals(proto.NumLocals)})

	for {
		if len(v.frames) == 0 {
			return nil, nil
		}
		f := &v.frames[len(v.frames)-1]
		p := f.closure.Proto
		if f.ip >= len(p.Code) {
			// Defensive: a well-formed prototype always ends with OP_RETURN.
			result := Value(nil)
			if len(v.stack) > 0 {
				result = v.stack[len(v.stack)-1]
			}
			v.frames = v.frames[:len(v.frames)-1]
			if len(v.frames) == 0 {
				return result, nil
			}
			v.push(result)
			continue
		}
		ins := p.Code[f.ip]
		f.ip++
		f.line = ins.Line
		v.Steps++
		if v.Steps > v.maxSteps {
			return nil, v.rtError("execution limit exceeded (%d steps)", v.maxSteps)
		}

		switch ins.Op {
		case bytecode.OpConstant:
			v.push(constantAt(p, ins.A))
		case bytecode.OpNil:
			v.push(nil)
		case bytecode.OpTrue:
			v.push(true)
		case bytecode.OpFalse:
			v.push(false)
		case bytecode.OpPop:
			v.pop()
		case bytecode.OpGetLocal:
			v.push(v.localAt(f, ins.A))
		case bytecode.OpSetLocal:
			v.setLocalAt(f, ins.A, v.peek())
		case bytecode.OpGetUpvalue:
			v.push(v.upvalueAt(f, ins.A))
		case bytecode.OpSetUpvalue:
			v.setUpvalueAt(f, ins.A, v.peek())
		case bytecode.OpGetGlobal:
			name, _ := constantAt(p, ins.A).(string)
			val, ok := v.Globals[name]
			if !ok {
				return nil, v.rtError("undefined global %q", name)
			}
			v.push(val)
		case bytecode.OpSetGlobal:
			name, _ := constantAt(p, ins.A).(string)
			v.Globals[name] = v.peek()
		case bytecode.OpGetIndex:
			idx := v.pop()
			obj := v.pop()
			val, err := v.indexGet(obj, idx)
			if err != nil {
				return nil, err
			}
			v.push(val)
		case bytecode.OpSetIndex:
			val := v.pop()
			idx := v.pop()
			obj := v.pop()
			if err := v.indexSet(obj, idx, val); err != nil {
				return nil, err
			}
			v.push(val)
		case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod:
			b := v.pop()
			a := v.pop()
			res, err := v.binaryArith(ins.Op, a, b)
			if err != nil {
				return nil, err
			}
			v.push(res)
		case bytecode.OpNeg:
			val := v.pop()
			n, ok := val.(float64)
			if !ok {
				return nil, v.rtError("unary '-' expects a number, got %s", TypeName(val))
			}
			v.push(-n)
		case bytecode.OpNot:
			v.push(!Truthy(v.pop()))
		case bytecode.OpEqual:
			b := v.pop()
			a := v.pop()
			v.push(Equal(a, b))
		case bytecode.OpNotEqual:
			b := v.pop()
			a := v.pop()
			v.push(!Equal(a, b))
		case bytecode.OpLess, bytecode.OpLessEq, bytecode.OpGreater, bytecode.OpGreaterEq:
			b := v.pop()
			a := v.pop()
			res, err := v.compare(ins.Op, a, b)
			if err != nil {
				return nil, err
			}
			v.push(res)
		case bytecode.OpJump:
			f.ip = ins.A
		case bytecode.OpJumpIfFalse:
			if !Truthy(v.pop()) {
				f.ip = ins.A
			}
		case bytecode.OpJumpIfFalsePeek:
			if !Truthy(v.peek()) {
				f.ip = ins.A
			} else {
				v.pop()
			}
		case bytecode.OpJumpIfTruePeek:
			if Truthy(v.peek()) {
				f.ip = ins.A
			} else {
				v.pop()
			}
		case bytecode.OpArray:
			n := ins.A
			items := make([]Value, n)
			for i := n - 1; i >= 0; i-- {
				items[i] = v.pop()
			}
			v.push(&Array{Items: items})
		case bytecode.OpMap:
			n := ins.A
			entries := make([]Value, 2*n)
			for i := 2*n - 1; i >= 0; i-- {
				entries[i] = v.pop()
			}
			m := NewMap()
			for i := 0; i < n; i++ {
				key, ok := entries[2*i].(string)
				if !ok {
					return nil, v.rtError("map key must be a string, got %s", TypeName(entries[2*i]))
				}
				m.Set(key, entries[2*i+1])
			}
			v.push(m)
		case bytecode.OpLen:
			val := v.pop()
			n, err := v.lenOf(val, "len()")
			if err != nil {
				return nil, err
			}
			v.push(float64(n))
		case bytecode.OpIterCheck:
			switch v.peek().(type) {
			case *Array, string:
			default:
				return nil, v.rtError("for-in expects an array or string, got %s", TypeName(v.peek()))
			}
		case bytecode.OpClosure:
			cur := f
			if ins.A < 0 || ins.A >= len(p.Protos) {
				return nil, v.rtError("invalid closure prototype index %d", ins.A)
			}
			child := p.Protos[ins.A]
			ups := make([]*Cell, len(child.Upvalues))
			for i, d := range child.Upvalues {
				if d.IsLocal {
					ups[i] = cur.locals[d.Index]
				} else {
					ups[i] = cur.closure.Upvalues[d.Index]
				}
			}
			v.push(&Closure{Proto: child, Upvalues: ups})
		case bytecode.OpCall:
			if err := v.call(ins.A); err != nil {
				return nil, err
			}
		case bytecode.OpReturn:
			result := v.pop()
			v.frames = v.frames[:len(v.frames)-1]
			if len(v.frames) == 0 {
				return result, nil
			}
			v.push(result)
		default:
			return nil, v.rtError("unknown opcode %d", int(ins.Op))
		}
	}
}

func makeLocals(n int) []*Cell {
	cells := make([]Cell, n)
	locals := make([]*Cell, n)
	for i := range cells {
		locals[i] = &cells[i]
	}
	return locals
}

func constantAt(p *bytecode.FunctionProto, idx int) Value {
	if idx < 0 || idx >= len(p.Constants) {
		return nil
	}
	switch v := p.Constants[idx].(type) {
	case float64:
		return v
	case string:
		return v
	default:
		return v
	}
}

func (v *VM) push(val Value) {
	v.stack = append(v.stack, val)
}

func (v *VM) pop() Value {
	if len(v.stack) == 0 {
		return nil
	}
	val := v.stack[len(v.stack)-1]
	v.stack = v.stack[:len(v.stack)-1]
	return val
}

func (v *VM) peek() Value {
	if len(v.stack) == 0 {
		return nil
	}
	return v.stack[len(v.stack)-1]
}

func (v *VM) localAt(f *frame, slot int) Value {
	if slot < 0 || slot >= len(f.locals) {
		return nil
	}
	return f.locals[slot].Value
}

func (v *VM) setLocalAt(f *frame, slot int, val Value) {
	if slot >= 0 && slot < len(f.locals) {
		f.locals[slot].Value = val
	}
}

func (v *VM) upvalueAt(f *frame, idx int) Value {
	if idx < 0 || idx >= len(f.closure.Upvalues) {
		return nil
	}
	return f.closure.Upvalues[idx].Value
}

func (v *VM) setUpvalueAt(f *frame, idx int, val Value) {
	if idx >= 0 && idx < len(f.closure.Upvalues) {
		f.closure.Upvalues[idx].Value = val
	}
}

func (v *VM) rtError(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	trace := make([]Frame, 0, len(v.frames))
	for i := len(v.frames) - 1; i >= 0; i-- {
		f := v.frames[i]
		trace = append(trace, Frame{Func: f.closure.Proto.Name, Line: f.line})
	}
	return &RuntimeError{Msg: msg, Trace: trace}
}

func (v *VM) call(argc int) error {
	if argc < 0 || argc+1 > len(v.stack) {
		return v.rtError("stack underflow on call")
	}
	calleeIdx := len(v.stack) - argc - 1
	callee := v.stack[calleeIdx]
	args := make([]Value, argc)
	copy(args, v.stack[calleeIdx+1:])
	v.stack = v.stack[:calleeIdx]

	switch fn := callee.(type) {
	case *Native:
		result, err := fn.Fn(v, args)
		if err != nil {
			if _, ok := err.(*RuntimeError); ok {
				return err
			}
			return v.rtError("%s", err.Error())
		}
		v.push(result)
		return nil
	case *Closure:
		proto := fn.Proto
		if argc != proto.NumParams {
			word := "arguments"
			if proto.NumParams == 1 {
				word = "argument"
			}
			return v.rtError("function %q expects %d %s, got %d", proto.Name, proto.NumParams, word, argc)
		}
		if len(v.frames) >= v.maxDepth {
			return v.rtError("stack overflow: maximum call depth of %d exceeded", v.maxDepth)
		}
		locals := makeLocals(proto.NumLocals)
		for i := 0; i < argc && i < len(locals); i++ {
			locals[i].Value = args[i]
		}
		v.frames = append(v.frames, frame{closure: fn, locals: locals})
		return nil
	default:
		return v.rtError("cannot call %s value (expected a function)", TypeName(callee))
	}
}

func (v *VM) binaryArith(op bytecode.Op, a, b Value) (Value, error) {
	if op == bytecode.OpAdd {
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return as + bs, nil
			}
		}
	}
	an, aok := a.(float64)
	bn, bok := b.(float64)
	if !aok || !bok {
		symbol := map[bytecode.Op]string{
			bytecode.OpAdd: "+", bytecode.OpSub: "-", bytecode.OpMul: "*",
			bytecode.OpDiv: "/", bytecode.OpMod: "%",
		}[op]
		if op == bytecode.OpAdd {
			return nil, v.rtError("operator '+' expects two numbers or two strings, got %s and %s", TypeName(a), TypeName(b))
		}
		return nil, v.rtError("operator '%s' expects two numbers, got %s and %s", symbol, TypeName(a), TypeName(b))
	}
	switch op {
	case bytecode.OpAdd:
		return an + bn, nil
	case bytecode.OpSub:
		return an - bn, nil
	case bytecode.OpMul:
		return an * bn, nil
	case bytecode.OpDiv:
		if bn == 0 {
			return nil, v.rtError("division by zero")
		}
		return an / bn, nil
	case bytecode.OpMod:
		if bn == 0 {
			return nil, v.rtError("modulo by zero")
		}
		return math.Mod(an, bn), nil
	}
	return nil, v.rtError("unknown arithmetic opcode")
}

func (v *VM) compare(op bytecode.Op, a, b Value) (Value, error) {
	switch av := a.(type) {
	case float64:
		bv, ok := b.(float64)
		if !ok {
			return nil, v.rtError("cannot compare number and %s", TypeName(b))
		}
		switch op {
		case bytecode.OpLess:
			return av < bv, nil
		case bytecode.OpLessEq:
			return av <= bv, nil
		case bytecode.OpGreater:
			return av > bv, nil
		case bytecode.OpGreaterEq:
			return av >= bv, nil
		}
	case string:
		bv, ok := b.(string)
		if !ok {
			return nil, v.rtError("cannot compare string and %s", TypeName(b))
		}
		switch op {
		case bytecode.OpLess:
			return av < bv, nil
		case bytecode.OpLessEq:
			return av <= bv, nil
		case bytecode.OpGreater:
			return av > bv, nil
		case bytecode.OpGreaterEq:
			return av >= bv, nil
		}
	}
	return nil, v.rtError("cannot order values of type %s and %s", TypeName(a), TypeName(b))
}

func (v *VM) indexGet(obj, idx Value) (Value, error) {
	switch o := obj.(type) {
	case *Array:
		n, err := v.intIndex(idx, "array")
		if err != nil {
			return nil, err
		}
		if n < 0 || n >= len(o.Items) {
			return nil, v.rtError("array index %d out of range (length %d)", n, len(o.Items))
		}
		return o.Items[n], nil
	case string:
		n, err := v.intIndex(idx, "string")
		if err != nil {
			return nil, err
		}
		runes := []rune(o)
		if n < 0 || n >= len(runes) {
			return nil, v.rtError("string index %d out of range (length %d)", n, len(runes))
		}
		return string(runes[n]), nil
	case *Map:
		key, ok := idx.(string)
		if !ok {
			return nil, v.rtError("map key must be a string, got %s", TypeName(idx))
		}
		val, _ := o.Get(key)
		return val, nil
	default:
		return nil, v.rtError("cannot index %s value", TypeName(obj))
	}
}

func (v *VM) indexSet(obj, idx, val Value) error {
	switch o := obj.(type) {
	case *Array:
		n, err := v.intIndex(idx, "array")
		if err != nil {
			return err
		}
		if n < 0 || n >= len(o.Items) {
			return v.rtError("array index %d out of range (length %d)", n, len(o.Items))
		}
		o.Items[n] = val
		return nil
	case *Map:
		key, ok := idx.(string)
		if !ok {
			return v.rtError("map key must be a string, got %s", TypeName(idx))
		}
		o.Set(key, val)
		return nil
	case string:
		return v.rtError("strings are immutable; cannot assign to a string index")
	default:
		return v.rtError("cannot assign to index of %s value", TypeName(obj))
	}
}

func (v *VM) intIndex(idx Value, container string) (int, error) {
	n, ok := idx.(float64)
	if !ok {
		return 0, v.rtError("%s index must be a number, got %s", container, TypeName(idx))
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
		return 0, v.rtError("%s index must be an integer, got %s", container, FormatValue(idx))
	}
	if n > float64(math.MaxInt32) || n < float64(math.MinInt32) {
		return 0, v.rtError("%s index %s out of range", container, FormatValue(idx))
	}
	return int(n), nil
}

func (v *VM) lenOf(val Value, who string) (int, error) {
	switch x := val.(type) {
	case *Array:
		return len(x.Items), nil
	case string:
		return utf8.RuneCountInString(x), nil
	case *Map:
		return len(x.Keys), nil
	default:
		return 0, v.rtError("%s expects an array, string, or map, got %s", who, TypeName(val))
	}
}

// Truthy reports whether a value counts as true. Only nil and false are falsy.
func Truthy(v Value) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	default:
		return true
	}
}

// TypeName returns the language-visible type name of a value.
func TypeName(v Value) string {
	switch v.(type) {
	case nil:
		return "nil"
	case bool:
		return "bool"
	case float64:
		return "number"
	case string:
		return "string"
	case *Array:
		return "array"
	case *Map:
		return "map"
	case *Closure, *Native:
		return "function"
	case *Cell:
		return "cell"
	default:
		return "unknown"
	}
}

// FormatValue renders a value the way print and str do.
func FormatValue(v Value) string {
	return formatValue(v, false)
}

func formatValue(v Value, nested bool) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return formatNumber(x)
	case string:
		if nested {
			return strconv.Quote(x)
		}
		return x
	case *Array:
		var b strings.Builder
		b.WriteByte('[')
		for i, item := range x.Items {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(formatValue(item, true))
		}
		b.WriteByte(']')
		return b.String()
	case *Map:
		var b strings.Builder
		b.WriteByte('{')
		for i, key := range x.Keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(key))
			b.WriteString(": ")
			b.WriteString(formatValue(x.Vals[key], true))
		}
		b.WriteByte('}')
		return b.String()
	case *Closure:
		name := x.Proto.Name
		if name == "" || name == "<fn>" {
			return "<fn>"
		}
		return "<fn " + name + ">"
	case *Native:
		return "<builtin " + x.Name + ">"
	default:
		return "<unknown>"
	}
}

func formatNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	abs := math.Abs(f)
	if abs != 0 && (abs >= 1e21 || abs < 1e-6) {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// Equal implements value equality. Containers compare structurally; functions
// compare by identity.
func Equal(a, b Value) bool {
	switch av := a.(type) {
	case nil:
		return b == nil
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case *Array:
		bv, ok := b.(*Array)
		if !ok || len(av.Items) != len(bv.Items) {
			return false
		}
		for i := range av.Items {
			if !Equal(av.Items[i], bv.Items[i]) {
				return false
			}
		}
		return true
	case *Map:
		bv, ok := b.(*Map)
		if !ok || len(av.Keys) != len(bv.Keys) {
			return false
		}
		for _, key := range av.Keys {
			other, exists := bv.Get(key)
			if !exists || !Equal(av.Vals[key], other) {
				return false
			}
		}
		return true
	case *Closure:
		bv, ok := b.(*Closure)
		return ok && av == bv
	case *Native:
		bv, ok := b.(*Native)
		return ok && av == bv
	default:
		return a == b
	}
}

func (v *VM) writeOutput(s string) error {
	if v.maxOutput > 0 && v.outputBytes+len(s) > v.maxOutput {
		return v.rtError("output limit exceeded (%d bytes)", v.maxOutput)
	}
	v.outputBytes += len(s)
	_, err := io.WriteString(v.Out, s)
	if err != nil {
		return v.rtError("writing output: %v", err)
	}
	return nil
}

func (v *VM) installBuiltins() {
	register := func(name string, fn func(*VM, []Value) (Value, error)) {
		v.Globals[name] = &Native{Name: name, Fn: fn}
	}

	register("print", func(vm *VM, args []Value) (Value, error) {
		parts := make([]string, len(args))
		for i, arg := range args {
			parts[i] = FormatValue(arg)
		}
		if err := vm.writeOutput(strings.Join(parts, " ") + "\n"); err != nil {
			return nil, err
		}
		return nil, nil
	})

	register("len", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, vm.rtError("len() expects 1 argument, got %d", len(args))
		}
		n, err := vm.lenOf(args[0], "len()")
		if err != nil {
			return nil, err
		}
		return float64(n), nil
	})

	register("str", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, vm.rtError("str() expects 1 argument, got %d", len(args))
		}
		return FormatValue(args[0]), nil
	})

	register("num", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, vm.rtError("num() expects 1 argument, got %d", len(args))
		}
		switch x := args[0].(type) {
		case float64:
			return x, nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, vm.rtError("num(): cannot convert %q to a number", x)
			}
			return f, nil
		default:
			return nil, vm.rtError("num() expects a number or string, got %s", TypeName(args[0]))
		}
	})

	register("push", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 2 {
			return nil, vm.rtError("push() expects 2 arguments, got %d", len(args))
		}
		arr, ok := args[0].(*Array)
		if !ok {
			return nil, vm.rtError("push() expects an array as first argument, got %s", TypeName(args[0]))
		}
		arr.Items = append(arr.Items, args[1])
		return arr, nil
	})

	register("range", func(vm *VM, args []Value) (Value, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, vm.rtError("range() expects 1 or 2 arguments, got %d", len(args))
		}
		toInt := func(val Value, which string) (int, error) {
			f, ok := val.(float64)
			if !ok || math.Trunc(f) != f || math.IsNaN(f) || math.IsInf(f, 0) {
				return 0, vm.rtError("range() expects integer arguments, got %s for %s", FormatValue(val), which)
			}
			if f > 1_000_000 || f < -1_000_000 {
				return 0, vm.rtError("range() argument %s out of range", FormatValue(val))
			}
			return int(f), nil
		}
		start, end := 0, 0
		if len(args) == 1 {
			var err error
			end, err = toInt(args[0], "end")
			if err != nil {
				return nil, err
			}
		} else {
			var err error
			start, err = toInt(args[0], "start")
			if err != nil {
				return nil, err
			}
			end, err = toInt(args[1], "end")
			if err != nil {
				return nil, err
			}
		}
		if end <= start {
			return &Array{Items: []Value{}}, nil
		}
		if end-start > 1_000_000 {
			return nil, vm.rtError("range() result too large (max 1000000 elements)")
		}
		items := make([]Value, 0, end-start)
		for i := start; i < end; i++ {
			items = append(items, float64(i))
		}
		return &Array{Items: items}, nil
	})

	register("clock", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 0 {
			return nil, vm.rtError("clock() expects 0 arguments, got %d", len(args))
		}
		return float64(time.Now().UnixNano()) / 1e9, nil
	})

	register("keys", func(vm *VM, args []Value) (Value, error) {
		if len(args) != 1 {
			return nil, vm.rtError("keys() expects 1 argument, got %d", len(args))
		}
		m, ok := args[0].(*Map)
		if !ok {
			return nil, vm.rtError("keys() expects a map, got %s", TypeName(args[0]))
		}
		items := make([]Value, len(m.Keys))
		for i, k := range m.Keys {
			items[i] = k
		}
		return &Array{Items: items}, nil
	})
}
