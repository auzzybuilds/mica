package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args []string, stdin string) (code int, stdout, stderr string) {
	var out, errBuf bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestVersionAndHelp(t *testing.T) {
	code, out, errOut := runCLI([]string{"version"}, "")
	if code != 0 || out != "mica 1.0.0\n" || errOut != "" {
		t.Errorf("version: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runCLI([]string{"help"}, "")
	if code != 0 || !strings.Contains(out, "mica run") || !strings.Contains(out, "--max-steps") || !strings.Contains(out, "mica play") {
		t.Errorf("help: code=%d out=%q", code, out)
	}
}

func TestNoArgsAndUnknownCommand(t *testing.T) {
	code, _, errOut := runCLI(nil, "")
	if code != 2 || !strings.Contains(errOut, "Usage:") {
		t.Errorf("no args: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLI([]string{"frobnicate"}, "")
	if code != 2 || !strings.Contains(errOut, `unknown command "frobnicate"`) {
		t.Errorf("unknown: code=%d err=%q", code, errOut)
	}
}

func TestRunFile(t *testing.T) {
	path := writeTemp(t, "hello.mica", "let name = \"mica\";\nprint(\"hello, \" + name + \"!\");\nprint(6 * 7);\n")
	code, out, errOut := runCLI([]string{"run", path}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("run: code=%d err=%q", code, errOut)
	}
	if out != "hello, mica!\n42\n" {
		t.Errorf("out = %q", out)
	}
}

func TestRunErrors(t *testing.T) {
	if code, _, errOut := runCLI([]string{"run", "/definitely/missing.mica"}, ""); code != 1 || !strings.Contains(errOut, "no such file") {
		t.Errorf("missing file: code=%d err=%q", code, errOut)
	}
	parsePath := writeTemp(t, "bad.mica", "let x = ;\n")
	if code, _, errOut := runCLI([]string{"run", parsePath}, ""); code != 1 || !strings.Contains(errOut, "parse error at line 1") {
		t.Errorf("parse error: code=%d err=%q", code, errOut)
	}
	runtimePath := writeTemp(t, "boom.mica", "fn f(x) { return x / 0; }\nprint(f(1));\n")
	code, out, errOut := runCLI([]string{"run", runtimePath}, "")
	if code != 1 || out != "" {
		t.Errorf("runtime error: code=%d out=%q", code, out)
	}
	if !strings.Contains(errOut, "runtime error: division by zero") || !strings.Contains(errOut, "at f (line 1)") || !strings.Contains(errOut, "at <main> (line 2)") {
		t.Errorf("runtime error stderr = %q", errOut)
	}
	if code, _, errOut := runCLI([]string{"run"}, ""); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("run with no file: code=%d err=%q", code, errOut)
	}
}

func TestRunMaxStepsFlag(t *testing.T) {
	loop := writeTemp(t, "loop.mica", "while (true) {}\n")
	code, _, errOut := runCLI([]string{"run", "--max-steps", "500", loop}, "")
	if code != 1 || !strings.Contains(errOut, "execution limit exceeded (500 steps)") {
		t.Errorf("--max-steps: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLI([]string{"run", "--max-steps=1000", loop}, "")
	if code != 1 || !strings.Contains(errOut, "execution limit exceeded (1000 steps)") {
		t.Errorf("--max-steps=: code=%d err=%q", code, errOut)
	}
	ok := writeTemp(t, "ok.mica", "let i = 0; while (i < 100) { i = i + 1; } print(i);\n")
	if code, out, errOut := runCLI([]string{"run", "--max-steps=100000", ok}, ""); code != 0 || out != "100\n" || errOut != "" {
		t.Errorf("bounded: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := runCLI([]string{"run", "--max-steps", "0", ok}, ""); code != 2 || !strings.Contains(errOut, "positive integer") {
		t.Errorf("bad max steps: code=%d err=%q", code, errOut)
	}
	if code, _, errOut := runCLI([]string{"run", "--max-steps"}, ""); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("missing max steps value: code=%d err=%q", code, errOut)
	}
}

func TestDisasm(t *testing.T) {
	path := writeTemp(t, "add.mica", "let x = 1 + 2;\nprint(x);\n")
	code, out, errOut := runCLI([]string{"disasm", path}, "")
	if code != 0 || errOut != "" {
		t.Fatalf("disasm: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"== <main>", "OP_CONSTANT", "OP_ADD", "OP_SET_GLOBAL", "OP_CALL"} {
		if !strings.Contains(out, want) {
			t.Errorf("disasm missing %q:\n%s", want, out)
		}
	}
	if code, _, errOut := runCLI([]string{"disasm"}, ""); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("disasm no args: code=%d err=%q", code, errOut)
	}
}

func TestREPLSession(t *testing.T) {
	input := strings.Join([]string{
		"let x = 2;",
		"print(x + 3);",
		"x * 10;",
		"fn double(n) {",
		"  return n * 2;",
		"}",
		"double(x);",
		":reset",
		"print(\"fresh\");",
		":help",
		":quit",
		"",
	}, "\n")
	code, out, errOut := runCLI([]string{"repl"}, input)
	if code != 0 || errOut != "" {
		t.Fatalf("repl: code=%d err=%q", code, errOut)
	}
	want := "5\n20\n4\nREPL state cleared\nfresh\nCommands: :help, :reset (clear globals), :quit.\nMulti-line blocks continue until braces balance. Trailing expressions are echoed.\n"
	if out != want {
		t.Errorf("out = %q\nwant  %q", out, want)
	}
}

func TestREPLErrorsAndCommands(t *testing.T) {
	input := "print(1 / 0);\nprint(\"still alive\");\n:nope\n// {\nhello\n"
	code, out, errOut := runCLI([]string{"repl"}, input)
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	if out != "still alive\n" {
		t.Errorf("out = %q", out)
	}
	if !strings.Contains(errOut, "runtime error: division by zero") {
		t.Errorf("stderr missing runtime error: %q", errOut)
	}
	if !strings.Contains(errOut, `unknown command ":nope"`) {
		t.Errorf("stderr missing unknown command: %q", errOut)
	}
	if !strings.Contains(errOut, "error:") {
		t.Errorf("stderr missing error for bad input: %q", errOut)
	}
}

func TestREPLExitAtEOF(t *testing.T) {
	code, out, _ := runCLI([]string{"repl"}, "1 + 1;\n")
	if code != 0 || out != "2\n" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestDelimiterBalance(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"fn f() {", 1},
		{"fn f() {\n  return 1;\n}", 0},
		{`print("{")`, 0},
		{`print("x") // {`, 0},
		{`let a = [1, (2 + 3)]`, 0},
		{"if (true) { if (true) {", 2},
	}
	for _, tc := range cases {
		if got := delimiterBalance(tc.in); got != tc.want {
			t.Errorf("delimiterBalance(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestPlayBadArgs(t *testing.T) {
	if code, _, errOut := runCLI([]string{"play", "--bogus"}, ""); code != 2 || !strings.Contains(errOut, "unknown argument") {
		t.Errorf("bad arg: code=%d err=%q", code, errOut)
	}
	if code, _, errOut := runCLI([]string{"play", "--addr"}, ""); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("missing addr: code=%d err=%q", code, errOut)
	}
	if code, out, _ := runCLI([]string{"play", "--help"}, ""); code != 0 || !strings.Contains(out, "usage:") {
		t.Errorf("play help: code=%d out=%q", code, out)
	}
}

func TestPlayBindError(t *testing.T) {
	// Port 1 is privileged and unavailable to non-root users; binding should fail.
	code, _, errOut := runCLI([]string{"play", "--addr", "192.0.2.1:1"}, "")
	if code != 1 || !strings.Contains(errOut, "mica play:") {
		t.Errorf("bind error: code=%d err=%q", code, errOut)
	}
}
