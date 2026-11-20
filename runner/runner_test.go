package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"blue/bluec"
	"blue/compiler"
	"blue/consts"
	"blue/lexer"
	"blue/object"
	"blue/parser"
	"blue/runner"
)

// compileForRunnerTest lexes, parses and compiles src with the core prelude
// (the same setup the b_program_test harness uses), so the produced image
// carries the token table RunBytecode uses for error traces. The source is
// written to a real temp file because the error formatter reads it back
// from disk to print the offending line.
func compileForRunnerTest(t *testing.T, src string) *bluec.Bytecode {
	t.Helper()
	fpath := filepath.Join(t.TempDir(), "prog.b")
	if err := os.WriteFile(fpath, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	l := lexer.New(src, fpath)
	p := parser.New(l)
	program := p.ParseProgram()
	if p.HasErrors() {
		t.Fatalf("parser errors: %v", p.ErrorMessages())
	}
	symbolTable := compiler.NewSymbolTable()
	constants := object.NewObjectConstants()
	for i, v := range object.AllBuiltins[0].Builtins {
		symbolTable.DefineBuiltin(i, v.Name, 0, v.Help())
	}
	c := compiler.NewWithStateAndCore(symbolTable, constants)
	if err := c.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err.Error())
	}
	return c.Bytecode()
}

// captureStd replaces os.Stdout, os.Stderr and consts.ErrorPrinter (which
// the runner's error formatting goes through) with temp files, returning
// restore and read-back functions. RunBytecode writes user-facing output
// only through these three, so this is enough to make its formatting
// observable without a terminal.
func captureStd(t *testing.T) (restore func(), readStdout, readStderr func() string) {
	t.Helper()
	dir := t.TempDir()
	outF, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	errF, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	oldStdout, oldStderr := os.Stdout, os.Stderr
	oldPrinter := consts.ErrorPrinter
	os.Stdout = outF
	os.Stderr = errF
	consts.ErrorPrinter = func(format string, a ...any) {
		_, _ = fmt.Fprintf(errF, format, a...)
	}
	restore = func() {
		os.Stdout = oldStdout
		os.Stderr = oldStderr
		consts.ErrorPrinter = oldPrinter
		_ = outF.Close()
		_ = errF.Close()
	}
	readStdout = func() string {
		bs, err := os.ReadFile(outF.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(bs)
	}
	readStderr = func() string {
		bs, err := os.ReadFile(errF.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(bs)
	}
	return restore, readStdout, readStderr
}

func TestRunBytecodePrintsLastValueAndExitsZero(t *testing.T) {
	bc := compileForRunnerTest(t, `2 + 3`)
	restore, readStdout, readStderr := captureStd(t)
	defer restore()
	defer object.ClearGlobalState()

	if code := runner.RunBytecode(bc, false, true); code != 0 {
		t.Fatalf("RunBytecode exit code = %d, want 0", code)
	}
	if got := readStdout(); !strings.Contains(got, "5") {
		t.Errorf("stdout should contain the last value 5, got %q", got)
	}
	if got := readStderr(); got != "" {
		t.Errorf("stderr should be empty on success, got %q", got)
	}
}

func TestRunBytecodeWithoutPrintResultStaysQuiet(t *testing.T) {
	bc := compileForRunnerTest(t, `2 + 3`)
	restore, readStdout, _ := captureStd(t)
	defer restore()
	defer object.ClearGlobalState()

	if code := runner.RunBytecode(bc, false, false); code != 0 {
		t.Fatalf("RunBytecode exit code = %d, want 0", code)
	}
	if got := readStdout(); got != "" {
		t.Errorf("stdout should stay empty without printResult, got %q", got)
	}
}

// TestRunBytecodeFormatsRuntimeErrorGolden pins the user-facing error
// formatting: the [ERROR] VMError header, the failing source line read back
// from disk with a position pointer, and exit code 1.
func TestRunBytecodeFormatsRuntimeErrorGolden(t *testing.T) {
	src := `val x = 1
assert(x == 2, "runner golden mismatch")`
	bc := compileForRunnerTest(t, src)
	restore, readStdout, readStderr := captureStd(t)
	defer restore()
	defer object.ClearGlobalState()

	if code := runner.RunBytecode(bc, false, false); code != 1 {
		t.Fatalf("RunBytecode exit code = %d, want 1", code)
	}
	stderr := readStderr()
	for _, want := range []string{
		"[ERROR] VMError: ",
		"`assert` failed: runner golden mismatch",
		"prog.b:2:",
		`assert(x == 2, "runner golden mismatch")`,
		"│",
		"^",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("formatted error output missing %q.\n-- got --\n%s", want, stderr)
		}
	}
	if got := readStdout(); got != "" {
		t.Errorf("stdout should stay empty on a runtime error, got %q", got)
	}
}

// TestRunBytecodeFormatsUncaughtErrorObjectGolden covers the
// last-popped-error path: an error value left as the program result prints
// with the VMError prefix and exits 1 instead of leaking to stdout.
func TestRunBytecodeFormatsUncaughtErrorObjectGolden(t *testing.T) {
	bc := compileForRunnerTest(t, `val oops = error("boom from runner test")`)
	restore, readStdout, readStderr := captureStd(t)
	defer restore()
	defer object.ClearGlobalState()

	if code := runner.RunBytecode(bc, false, false); code != 1 {
		t.Fatalf("RunBytecode exit code = %d, want 1", code)
	}
	stderr := readStderr()
	if !strings.Contains(stderr, "[ERROR] VMError: ") {
		t.Errorf("error output should carry the VMError prefix, got %q", stderr)
	}
	if !strings.Contains(stderr, "boom from runner test") {
		t.Errorf("error output should contain the error message, got %q", stderr)
	}
	if got := readStdout(); got != "" {
		t.Errorf("stdout should stay empty on an uncaught error, got %q", got)
	}
}
