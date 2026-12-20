// Package compiler lowers a Mica syntax tree to bytecode for the stack VM.
package compiler

import (
	"fmt"

	"github.com/verkstaddev/mica/internal/ast"
	"github.com/verkstaddev/mica/internal/bytecode"
)

// BuiltinNames lists the global functions provided by the VM.
var BuiltinNames = []string{"print", "len", "str", "num", "push", "range", "clock", "keys"}

// Error is a compile-time error with a source position.
type Error struct {
	Line int
	Col  int
	Msg  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("compile error at line %d, col %d: %s", e.Line, e.Col, e.Msg)
}

type local struct {
	name  string
	depth int
	slot  int
}

type upvalue struct {
	name string
	desc bytecode.UpvalueDesc
}

type loopCtx struct {
	breaks    []int
	continues []int
}

type compiler struct {
	parent     *compiler
	fn         *bytecode.FunctionProto
	locals     []local
	scopeDepth int
	scopeBase  []int
	nextSlot   int
	upvalues   []upvalue
	loops      []*loopCtx
	globals    map[string]bool // every global name visible to functions
	defined    map[string]bool // globals declared so far while compiling top level
	builtins   map[string]bool
	hiddenSeq  int
}

// Compile lowers a parsed program into a top-level function prototype.
func Compile(prog *ast.Program) (*bytecode.FunctionProto, error) {
	return compileProgram(prog, nil, false)
}

// CompileWithGlobals is like Compile but treats the given names as globals
// that already exist, which lets a REPL add to a persistent VM.
func CompileWithGlobals(prog *ast.Program, existing []string) (*bytecode.FunctionProto, error) {
	return compileProgram(prog, existing, false)
}

// CompileInteractive is like CompileWithGlobals but returns the value of a
// trailing expression statement, so a REPL can echo it.
func CompileInteractive(prog *ast.Program, existing []string) (*bytecode.FunctionProto, error) {
	return compileProgram(prog, existing, true)
}

func compileProgram(prog *ast.Program, existing []string, echoLast bool) (*bytecode.FunctionProto, error) {
	builtins := map[string]bool{}
	globals := map[string]bool{}
	defined := map[string]bool{}
	for _, name := range BuiltinNames {
		builtins[name] = true
		globals[name] = true
		defined[name] = true
	}
	for _, name := range existing {
		globals[name] = true
	}
	// Hoist top-level declaration names so functions can refer to globals
	// that are declared later in the file.
	for _, stmt := range prog.Stmts {
		switch s := stmt.(type) {
		case *ast.LetStmt:
			globals[s.Name] = true
		case *ast.FnDecl:
			globals[s.Name] = true
		}
	}
	c := &compiler{
		fn:       &bytecode.FunctionProto{Name: "<main>"},
		globals:  globals,
		defined:  defined,
		builtins: builtins,
	}
	for i, stmt := range prog.Stmts {
		if echoLast && i == len(prog.Stmts)-1 {
			if es, ok := stmt.(*ast.ExprStmt); ok {
				if err := c.compileExpr(es.Expr); err != nil {
					return nil, err
				}
				c.emit(bytecode.OpReturn, 0, es.Line)
				continue
			}
		}
		if err := c.compileStmt(stmt); err != nil {
			return nil, err
		}
	}
	c.emit(bytecode.OpNil, 0, 0)
	c.emit(bytecode.OpReturn, 0, 0)
	c.fn.NumLocals = c.nextSlot
	return c.fn, nil
}

func errAt(line, col int, format string, args ...any) error {
	return &Error{Line: line, Col: col, Msg: fmt.Sprintf(format, args...)}
}

func nodeErr(n ast.Node, format string, args ...any) error {
	line, col := n.Pos()
	return errAt(line, col, format, args...)
}

func (c *compiler) emit(op bytecode.Op, a int, line int) int {
	idx := len(c.fn.Code)
	c.fn.Code = append(c.fn.Code, bytecode.Instruction{Op: op, A: a, B: 0, Line: line})
	return idx
}

func (c *compiler) addConst(v any) int {
	c.fn.Constants = append(c.fn.Constants, v)
	return len(c.fn.Constants) - 1
}

func (c *compiler) patch(idx, target int) {
	if idx >= 0 {
		c.fn.Code[idx].A = target
	}
}

func (c *compiler) beginScope() {
	c.scopeBase = append(c.scopeBase, len(c.locals))
	c.scopeDepth++
}

func (c *compiler) endScope() {
	if len(c.scopeBase) == 0 {
		return
	}
	base := c.scopeBase[len(c.scopeBase)-1]
	c.scopeBase = c.scopeBase[:len(c.scopeBase)-1]
	c.locals = c.locals[:base]
	c.scopeDepth--
}

func (c *compiler) declareLocal(name string, line, col int) (int, error) {
	for i := len(c.locals) - 1; i >= 0; i-- {
		l := c.locals[i]
		if l.depth != c.scopeDepth {
			continue
		}
		if l.name == name {
			return 0, errAt(line, col, "variable %q is already declared in this scope", name)
		}
	}
	slot := c.nextSlot
	c.nextSlot++
	c.locals = append(c.locals, local{name: name, depth: c.scopeDepth, slot: slot})
	return slot, nil
}

func (c *compiler) declareHidden() int {
	c.hiddenSeq++
	name := fmt.Sprintf("$tmp%d", c.hiddenSeq)
	slot := c.nextSlot
	c.nextSlot++
	c.locals = append(c.locals, local{name: name, depth: c.scopeDepth, slot: slot})
	return slot
}

func (c *compiler) resolveLocal(name string) (int, bool) {
	for i := len(c.locals) - 1; i >= 0; i-- {
		if c.locals[i].name == name {
			return c.locals[i].slot, true
		}
	}
	return 0, false
}

func (c *compiler) resolveUpvalue(name string) (int, bool) {
	if c.parent == nil {
		return 0, false
	}
	if slot, ok := c.parent.resolveLocal(name); ok {
		return c.addUpvalue(name, bytecode.UpvalueDesc{IsLocal: true, Index: slot}), true
	}
	if idx, ok := c.parent.resolveUpvalue(name); ok {
		return c.addUpvalue(name, bytecode.UpvalueDesc{IsLocal: false, Index: idx}), true
	}
	return 0, false
}

func (c *compiler) addUpvalue(name string, desc bytecode.UpvalueDesc) int {
	for i, u := range c.upvalues {
		if u.name == name && u.desc == desc {
			return i
		}
	}
	c.upvalues = append(c.upvalues, upvalue{name: name, desc: desc})
	return len(c.upvalues) - 1
}

func (c *compiler) pushLoop() *loopCtx {
	ctx := &loopCtx{}
	c.loops = append(c.loops, ctx)
	return ctx
}

func (c *compiler) popLoop() {
	c.loops = c.loops[:len(c.loops)-1]
}

func (c *compiler) compileStmt(stmt ast.Stmt) error {
	switch s := stmt.(type) {
	case *ast.LetStmt:
		return c.compileLet(s)
	case *ast.FnDecl:
		return c.compileFnDecl(s)
	case *ast.ExprStmt:
		if err := c.compileExpr(s.Expr); err != nil {
			return err
		}
		c.emit(bytecode.OpPop, 0, s.Line)
		return nil
	case *ast.BlockStmt:
		c.beginScope()
		for _, inner := range s.Stmts {
			if err := c.compileStmt(inner); err != nil {
				return err
			}
		}
		c.endScope()
		return nil
	case *ast.IfStmt:
		return c.compileIf(s)
	case *ast.WhileStmt:
		return c.compileWhile(s)
	case *ast.ForStmt:
		return c.compileFor(s)
	case *ast.ForInStmt:
		return c.compileForIn(s)
	case *ast.ReturnStmt:
		if s.Value != nil {
			if err := c.compileExpr(s.Value); err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNil, 0, s.Line)
		}
		c.emit(bytecode.OpReturn, 0, s.Line)
		return nil
	case *ast.BreakStmt:
		if len(c.loops) == 0 {
			return nodeErr(s, "'break' outside of a loop")
		}
		j := c.emit(bytecode.OpJump, -1, s.Line)
		ctx := c.loops[len(c.loops)-1]
		ctx.breaks = append(ctx.breaks, j)
		return nil
	case *ast.ContinueStmt:
		if len(c.loops) == 0 {
			return nodeErr(s, "'continue' outside of a loop")
		}
		j := c.emit(bytecode.OpJump, -1, s.Line)
		ctx := c.loops[len(c.loops)-1]
		ctx.continues = append(ctx.continues, j)
		return nil
	default:
		return nodeErr(stmt, "unsupported statement %T", stmt)
	}
}

func (c *compiler) atTopLevel() bool {
	return c.parent == nil && c.scopeDepth == 0
}

func (c *compiler) declareGlobal(name string, line, col int) error {
	if c.builtins[name] {
		return errAt(line, col, "cannot redeclare built-in %q", name)
	}
	if c.defined[name] {
		return errAt(line, col, "global variable %q is already declared", name)
	}
	c.defined[name] = true
	return nil
}

func (c *compiler) compileLet(s *ast.LetStmt) error {
	if err := c.compileExpr(s.Value); err != nil {
		return err
	}
	if c.atTopLevel() {
		if err := c.declareGlobal(s.Name, s.NameLine, s.NameCol); err != nil {
			return err
		}
		idx := c.addConst(s.Name)
		c.emit(bytecode.OpSetGlobal, idx, s.Line)
		c.emit(bytecode.OpPop, 0, s.Line)
		return nil
	}
	slot, err := c.declareLocal(s.Name, s.NameLine, s.NameCol)
	if err != nil {
		return err
	}
	c.emit(bytecode.OpSetLocal, slot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)
	return nil
}

func (c *compiler) compileFnDecl(s *ast.FnDecl) error {
	if c.atTopLevel() {
		if err := c.declareGlobal(s.Name, s.NameLine, s.NameCol); err != nil {
			return err
		}
		if err := c.compileFnProto(s.Name, s.Params, s.Body, s.Line); err != nil {
			return err
		}
		idx := c.addConst(s.Name)
		c.emit(bytecode.OpSetGlobal, idx, s.Line)
		c.emit(bytecode.OpPop, 0, s.Line)
		return nil
	}
	// Declare the local before compiling the body so the function can call itself.
	slot, err := c.declareLocal(s.Name, s.NameLine, s.NameCol)
	if err != nil {
		return err
	}
	if err := c.compileFnProto(s.Name, s.Params, s.Body, s.Line); err != nil {
		return err
	}
	c.emit(bytecode.OpSetLocal, slot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)
	return nil
}

// compileFnProto compiles a function body and emits the OpClosure instruction
// that creates the closure at runtime.
func (c *compiler) compileFnProto(name string, params []string, body *ast.BlockStmt, line int) error {
	child := &compiler{
		parent:   c,
		fn:       &bytecode.FunctionProto{Name: name, NumParams: len(params)},
		globals:  c.globals,
		defined:  map[string]bool{},
		builtins: c.builtins,
	}
	child.beginScope()
	for _, p := range params {
		child.locals = append(child.locals, local{name: p, depth: child.scopeDepth, slot: child.nextSlot})
		child.nextSlot++
	}
	for _, stmt := range body.Stmts {
		if err := child.compileStmt(stmt); err != nil {
			return err
		}
	}
	child.endScope()
	child.emit(bytecode.OpNil, 0, body.Line)
	child.emit(bytecode.OpReturn, 0, body.Line)
	child.fn.NumLocals = child.nextSlot
	child.fn.Upvalues = make([]bytecode.UpvalueDesc, len(child.upvalues))
	for i, u := range child.upvalues {
		child.fn.Upvalues[i] = u.desc
	}
	c.fn.Protos = append(c.fn.Protos, child.fn)
	idx := len(c.fn.Protos) - 1
	c.emit(bytecode.OpClosure, idx, line)
	return nil
}

func (c *compiler) compileIf(s *ast.IfStmt) error {
	if err := c.compileExpr(s.Cond); err != nil {
		return err
	}
	jumpElse := c.emit(bytecode.OpJumpIfFalse, -1, s.Line)
	if err := c.compileStmt(s.Then); err != nil {
		return err
	}
	if s.Else == nil {
		c.patch(jumpElse, len(c.fn.Code))
		return nil
	}
	jumpEnd := c.emit(bytecode.OpJump, -1, s.Line)
	c.patch(jumpElse, len(c.fn.Code))
	if err := c.compileStmt(s.Else); err != nil {
		return err
	}
	c.patch(jumpEnd, len(c.fn.Code))
	return nil
}

func (c *compiler) compileWhile(s *ast.WhileStmt) error {
	start := len(c.fn.Code)
	if err := c.compileExpr(s.Cond); err != nil {
		return err
	}
	jumpExit := c.emit(bytecode.OpJumpIfFalse, -1, s.Line)
	ctx := c.pushLoop()
	if err := c.compileStmt(s.Body); err != nil {
		return err
	}
	for _, j := range ctx.continues {
		c.patch(j, start)
	}
	c.emit(bytecode.OpJump, start, s.Line)
	end := len(c.fn.Code)
	c.patch(jumpExit, end)
	for _, j := range ctx.breaks {
		c.patch(j, end)
	}
	c.popLoop()
	return nil
}

func (c *compiler) compileFor(s *ast.ForStmt) error {
	c.beginScope()
	if s.Init != nil {
		if err := c.compileStmt(s.Init); err != nil {
			return err
		}
	}
	condStart := len(c.fn.Code)
	jumpExit := -1
	if s.Cond != nil {
		if err := c.compileExpr(s.Cond); err != nil {
			return err
		}
		jumpExit = c.emit(bytecode.OpJumpIfFalse, -1, s.Line)
	}
	ctx := c.pushLoop()
	if err := c.compileStmt(s.Body); err != nil {
		return err
	}
	continueTarget := len(c.fn.Code)
	for _, j := range ctx.continues {
		c.patch(j, continueTarget)
	}
	if s.Post != nil {
		if err := c.compileExpr(s.Post); err != nil {
			return err
		}
		c.emit(bytecode.OpPop, 0, s.Line)
	}
	c.emit(bytecode.OpJump, condStart, s.Line)
	end := len(c.fn.Code)
	c.patch(jumpExit, end)
	for _, j := range ctx.breaks {
		c.patch(j, end)
	}
	c.popLoop()
	c.endScope()
	return nil
}

func (c *compiler) compileForIn(s *ast.ForInStmt) error {
	c.beginScope()
	if err := c.compileExpr(s.Iterable); err != nil {
		return err
	}
	c.emit(bytecode.OpIterCheck, 0, s.Line)
	iterSlot := c.declareHidden()
	c.emit(bytecode.OpSetLocal, iterSlot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)

	c.emit(bytecode.OpConstant, c.addConst(0.0), s.Line)
	idxSlot := c.declareHidden()
	c.emit(bytecode.OpSetLocal, idxSlot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)

	varSlot, err := c.declareLocal(s.Name, s.NameLine, s.NameCol)
	if err != nil {
		return err
	}
	loopStart := len(c.fn.Code)
	c.emit(bytecode.OpGetLocal, idxSlot, s.Line)
	c.emit(bytecode.OpGetLocal, iterSlot, s.Line)
	c.emit(bytecode.OpLen, 0, s.Line)
	c.emit(bytecode.OpLess, 0, s.Line)
	jumpExit := c.emit(bytecode.OpJumpIfFalse, -1, s.Line)

	c.emit(bytecode.OpGetLocal, iterSlot, s.Line)
	c.emit(bytecode.OpGetLocal, idxSlot, s.Line)
	c.emit(bytecode.OpGetIndex, 0, s.Line)
	c.emit(bytecode.OpSetLocal, varSlot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)

	ctx := c.pushLoop()
	if err := c.compileStmt(s.Body); err != nil {
		return err
	}
	continueTarget := len(c.fn.Code)
	for _, j := range ctx.continues {
		c.patch(j, continueTarget)
	}
	c.emit(bytecode.OpGetLocal, idxSlot, s.Line)
	c.emit(bytecode.OpConstant, c.addConst(1.0), s.Line)
	c.emit(bytecode.OpAdd, 0, s.Line)
	c.emit(bytecode.OpSetLocal, idxSlot, s.Line)
	c.emit(bytecode.OpPop, 0, s.Line)
	c.emit(bytecode.OpJump, loopStart, s.Line)
	end := len(c.fn.Code)
	c.patch(jumpExit, end)
	for _, j := range ctx.breaks {
		c.patch(j, end)
	}
	c.popLoop()
	c.endScope()
	return nil
}

func (c *compiler) compileExpr(expr ast.Expr) error {
	switch e := expr.(type) {
	case *ast.NumberLit:
		c.emit(bytecode.OpConstant, c.addConst(e.Value), e.Line)
		return nil
	case *ast.StringLit:
		c.emit(bytecode.OpConstant, c.addConst(e.Value), e.Line)
		return nil
	case *ast.BoolLit:
		if e.Value {
			c.emit(bytecode.OpTrue, 0, e.Line)
		} else {
			c.emit(bytecode.OpFalse, 0, e.Line)
		}
		return nil
	case *ast.NilLit:
		c.emit(bytecode.OpNil, 0, e.Line)
		return nil
	case *ast.Ident:
		return c.compileIdentLoad(e)
	case *ast.ArrayLit:
		for _, el := range e.Elements {
			if err := c.compileExpr(el); err != nil {
				return err
			}
		}
		c.emit(bytecode.OpArray, len(e.Elements), e.Line)
		return nil
	case *ast.MapLit:
		for i, key := range e.Keys {
			c.emit(bytecode.OpConstant, c.addConst(key), e.Line)
			if err := c.compileExpr(e.Values[i]); err != nil {
				return err
			}
		}
		c.emit(bytecode.OpMap, len(e.Keys), e.Line)
		return nil
	case *ast.UnaryExpr:
		if err := c.compileExpr(e.Right); err != nil {
			return err
		}
		if e.Op == "-" {
			c.emit(bytecode.OpNeg, 0, e.Line)
		} else {
			c.emit(bytecode.OpNot, 0, e.Line)
		}
		return nil
	case *ast.BinaryExpr:
		return c.compileBinary(e)
	case *ast.AssignExpr:
		return c.compileAssign(e)
	case *ast.CallExpr:
		if err := c.compileExpr(e.Callee); err != nil {
			return err
		}
		for _, arg := range e.Args {
			if err := c.compileExpr(arg); err != nil {
				return err
			}
		}
		c.emit(bytecode.OpCall, len(e.Args), e.Line)
		return nil
	case *ast.IndexExpr:
		if err := c.compileExpr(e.Object); err != nil {
			return err
		}
		if err := c.compileExpr(e.Index); err != nil {
			return err
		}
		c.emit(bytecode.OpGetIndex, 0, e.Line)
		return nil
	case *ast.FnExpr:
		return c.compileFnProto("<fn>", e.Params, e.Body, e.Line)
	default:
		return nodeErr(expr, "unsupported expression %T", expr)
	}
}

func (c *compiler) compileIdentLoad(e *ast.Ident) error {
	if slot, ok := c.resolveLocal(e.Name); ok {
		c.emit(bytecode.OpGetLocal, slot, e.Line)
		return nil
	}
	if idx, ok := c.resolveUpvalue(e.Name); ok {
		c.emit(bytecode.OpGetUpvalue, idx, e.Line)
		return nil
	}
	if c.globals[e.Name] {
		c.emit(bytecode.OpGetGlobal, c.addConst(e.Name), e.Line)
		return nil
	}
	return nodeErr(e, "undefined variable %q", e.Name)
}

func (c *compiler) compileBinary(e *ast.BinaryExpr) error {
	if e.Op == "and" || e.Op == "or" {
		if err := c.compileExpr(e.Left); err != nil {
			return err
		}
		op := bytecode.OpJumpIfFalsePeek
		if e.Op == "or" {
			op = bytecode.OpJumpIfTruePeek
		}
		jump := c.emit(op, -1, e.Line)
		if err := c.compileExpr(e.Right); err != nil {
			return err
		}
		c.patch(jump, len(c.fn.Code))
		return nil
	}
	if err := c.compileExpr(e.Left); err != nil {
		return err
	}
	if err := c.compileExpr(e.Right); err != nil {
		return err
	}
	var op bytecode.Op
	switch e.Op {
	case "+":
		op = bytecode.OpAdd
	case "-":
		op = bytecode.OpSub
	case "*":
		op = bytecode.OpMul
	case "/":
		op = bytecode.OpDiv
	case "%":
		op = bytecode.OpMod
	case "==":
		op = bytecode.OpEqual
	case "!=":
		op = bytecode.OpNotEqual
	case "<":
		op = bytecode.OpLess
	case "<=":
		op = bytecode.OpLessEq
	case ">":
		op = bytecode.OpGreater
	case ">=":
		op = bytecode.OpGreaterEq
	default:
		return nodeErr(e, "unknown binary operator %q", e.Op)
	}
	c.emit(op, 0, e.Line)
	return nil
}

func (c *compiler) compileAssign(e *ast.AssignExpr) error {
	switch target := e.Target.(type) {
	case *ast.Ident:
		if err := c.compileExpr(e.Value); err != nil {
			return err
		}
		if slot, ok := c.resolveLocal(target.Name); ok {
			c.emit(bytecode.OpSetLocal, slot, e.Line)
			return nil
		}
		if idx, ok := c.resolveUpvalue(target.Name); ok {
			c.emit(bytecode.OpSetUpvalue, idx, e.Line)
			return nil
		}
		if c.builtins[target.Name] {
			return nodeErr(target, "cannot assign to built-in %q", target.Name)
		}
		if c.globals[target.Name] {
			c.emit(bytecode.OpSetGlobal, c.addConst(target.Name), e.Line)
			return nil
		}
		return nodeErr(target, "undefined variable %q", target.Name)
	case *ast.IndexExpr:
		if err := c.compileExpr(target.Object); err != nil {
			return err
		}
		if err := c.compileExpr(target.Index); err != nil {
			return err
		}
		if err := c.compileExpr(e.Value); err != nil {
			return err
		}
		c.emit(bytecode.OpSetIndex, 0, e.Line)
		return nil
	default:
		return nodeErr(e, "invalid assignment target")
	}
}
