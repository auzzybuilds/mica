// Package engine ties the parser, compiler and VM together for callers such
// as the CLI, REPL and playground.
package engine

import (
	"bytes"

	"github.com/auzzybuilds/mica/internal/bytecode"
	"github.com/auzzybuilds/mica/internal/compiler"
	"github.com/auzzybuilds/mica/internal/parser"
	"github.com/auzzybuilds/mica/internal/vm"
)

// Program is a compiled Mica script.
type Program struct {
	Proto *bytecode.FunctionProto
}

// Compile parses and compiles Mica source.
func Compile(source string) (*Program, error) {
	prog, err := parser.Parse(source)
	if err != nil {
		return nil, err
	}
	proto, err := compiler.Compile(prog)
	if err != nil {
		return nil, err
	}
	return &Program{Proto: proto}, nil
}

// Disassemble returns a readable listing of the compiled program.
func (p *Program) Disassemble() string {
	return p.Proto.Disassemble()
}

// Run executes the program on a VM.
func (p *Program) Run(v *vm.VM) (vm.Value, error) {
	return v.Run(p.Proto)
}

// RunCode parses, compiles and runs source on an existing VM. Existing
// globals are visible to the new snippet and new globals persist, which is
// what the REPL uses.
func RunCode(v *vm.VM, source string) (vm.Value, error) {
	prog, err := parser.Parse(source)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(v.Globals))
	for name := range v.Globals {
		names = append(names, name)
	}
	proto, err := compiler.CompileWithGlobals(prog, names)
	if err != nil {
		return nil, err
	}
	return v.Run(proto)
}

// RunInteractive is like RunCode but returns the value of a trailing
// expression statement, so a REPL can print it.
func RunInteractive(v *vm.VM, source string) (vm.Value, error) {
	prog, err := parser.Parse(source)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(v.Globals))
	for name := range v.Globals {
		names = append(names, name)
	}
	proto, err := compiler.CompileInteractive(prog, names)
	if err != nil {
		return nil, err
	}
	return v.Run(proto)
}

// Execute runs source on a fresh VM and returns captured output, the final
// value and any error.
func Execute(source string, opts vm.Options) (output string, result vm.Value, err error) {
	var buf bytes.Buffer
	if opts.Out == nil {
		opts.Out = &buf
	}
	v := vm.New(opts)
	result, err = RunCode(v, source)
	return buf.String(), result, err
}
