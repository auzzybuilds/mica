// Command mica is the command-line interface for the Mica scripting language:
// script runner, REPL, bytecode disassembler and browser playground server.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/auzzybuilds/mica/internal/engine"
	"github.com/auzzybuilds/mica/internal/playground"
	"github.com/auzzybuilds/mica/internal/vm"
)

const version = "1.0.0"

const usage = `mica — a small scripting language with a bytecode compiler and stack VM

Usage:
  mica run [--max-steps N] <file.mica>  Run a script (default step limit 50,000,000)
  mica repl                     Start an interactive REPL
  mica disasm <file.mica>       Print bytecode for a script
  mica play [--addr host:port]  Start the browser playground (default 127.0.0.1:8090)
  mica version                  Print the version
  mica help                     Show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the testable entry point: it returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "repl":
		return cmdREPL(stdin, stdout, stderr)
	case "disasm":
		return cmdDisasm(args[1:], stdout, stderr)
	case "play":
		return cmdPlay(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "mica %s\n", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "mica: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func compileFile(path string, stderr io.Writer) (*engine.Program, bool) {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "mica: %v\n", err)
		return nil, false
	}
	program, err := engine.Compile(string(source))
	if err != nil {
		fmt.Fprintf(stderr, "mica: %v\n", err)
		return nil, false
	}
	return program, true
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	maxSteps := 0
	var files []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--max-steps" || arg == "-max-steps":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "usage: mica run [--max-steps N] <file.mica>")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				fmt.Fprintf(stderr, "mica run: --max-steps must be a positive integer, got %q\n", args[i])
				return 2
			}
			maxSteps = n
		case strings.HasPrefix(arg, "--max-steps="):
			raw := strings.TrimPrefix(arg, "--max-steps=")
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				fmt.Fprintf(stderr, "mica run: --max-steps must be a positive integer, got %q\n", raw)
				return 2
			}
			maxSteps = n
		case arg == "--help" || arg == "-h":
			fmt.Fprintln(stdout, "usage: mica run [--max-steps N] <file.mica>")
			return 0
		default:
			files = append(files, arg)
		}
	}
	if len(files) != 1 {
		fmt.Fprintln(stderr, "usage: mica run [--max-steps N] <file.mica>")
		return 2
	}
	program, ok := compileFile(files[0], stderr)
	if !ok {
		return 1
	}
	v := vm.New(vm.Options{Out: stdout, MaxSteps: maxSteps})
	if _, err := program.Run(v); err != nil {
		fmt.Fprintf(stderr, "mica: %v\n", err)
		return 1
	}
	return 0
}

func cmdDisasm(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: mica disasm <file.mica>")
		return 2
	}
	program, ok := compileFile(args[0], stderr)
	if !ok {
		return 1
	}
	fmt.Fprint(stdout, program.Disassemble())
	return 0
}

func cmdPlay(args []string, stdout, stderr io.Writer) int {
	addr := "127.0.0.1:8090"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--addr" || arg == "-addr":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "usage: mica play [--addr host:port]")
				return 2
			}
			i++
			addr = args[i]
		case strings.HasPrefix(arg, "--addr="):
			addr = strings.TrimPrefix(arg, "--addr=")
		case strings.HasPrefix(arg, "-addr="):
			addr = strings.TrimPrefix(arg, "-addr=")
		case arg == "--help" || arg == "-h":
			fmt.Fprintln(stdout, "usage: mica play [--addr host:port]")
			return 0
		default:
			fmt.Fprintf(stderr, "mica play: unknown argument %q\nusage: mica play [--addr host:port]\n", arg)
			return 2
		}
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(stderr, "mica play: %v\n", err)
		return 1
	}
	srv := &http.Server{
		Handler:           playground.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	fmt.Fprintf(stdout, "mica playground listening on http://%s\n", ln.Addr().String())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return 0
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		fmt.Fprintf(stderr, "mica play: %v\n", err)
		return 1
	}
}

func cmdREPL(stdin io.Reader, stdout, stderr io.Writer) int {
	interactive := false
	if f, ok := stdin.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			interactive = true
		}
	}
	v := vm.New(vm.Options{Out: stdout})
	if interactive {
		fmt.Fprintf(stderr, "mica %s REPL — type :help for commands, :quit to exit\n", version)
	}
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var buf strings.Builder
	prompt := func() {
		if !interactive {
			return
		}
		if buf.Len() == 0 {
			fmt.Fprint(stderr, "mica> ")
		} else {
			fmt.Fprint(stderr, "  ... ")
		}
	}
	execute := func(source string) {
		result, err := engine.RunInteractive(v, source)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return
		}
		if result != nil {
			fmt.Fprintln(stdout, vm.FormatValue(result))
		}
	}

	prompt()
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if buf.Len() == 0 {
			if trimmed == "" {
				prompt()
				continue
			}
			if strings.HasPrefix(trimmed, ":") {
				switch trimmed {
				case ":quit", ":exit", ":q":
					return 0
				case ":help":
					fmt.Fprintln(stdout, "Commands: :help, :reset (clear globals), :quit.")
					fmt.Fprintln(stdout, "Multi-line blocks continue until braces balance. Trailing expressions are echoed.")
				case ":reset":
					v = vm.New(vm.Options{Out: stdout})
					fmt.Fprintln(stdout, "REPL state cleared")
				default:
					fmt.Fprintf(stderr, "unknown command %q (try :help)\n", trimmed)
				}
				prompt()
				continue
			}
		}
		buf.WriteString(line)
		buf.WriteString("\n")
		if delimiterBalance(buf.String()) > 0 {
			prompt()
			continue
		}
		source := buf.String()
		buf.Reset()
		execute(source)
		prompt()
	}
	if buf.Len() > 0 {
		execute(buf.String())
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(stderr, "mica: %v\n", err)
		return 1
	}
	return 0
}

// delimiterBalance counts unmatched {, (, and [ outside strings and line
// comments. A positive result means the input is probably incomplete.
func delimiterBalance(src string) int {
	balance := 0
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			continue
		}
		if ch == '/' && i+1 < len(src) && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		switch ch {
		case '{', '(', '[':
			balance++
		case '}', ')', ']':
			balance--
		}
	}
	return balance
}
