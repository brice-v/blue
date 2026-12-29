package repl

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"blue/consts"
)

func scriptedReplInput(t *testing.T, lines string) io.ReadCloser {
	t.Helper()
	return io.NopCloser(strings.NewReader(lines))
}

func TestStartLexerReplEmitsTokensThenExitsOnEOF(t *testing.T) {
	var out bytes.Buffer
	if err := startLexerRepl(scriptedReplInput(t, "1 + 2\n"), &out, "tester"); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "MODE: LEX") {
		t.Fatalf("missing banner in output: %s", s)
	}
	for _, want := range []string{"Type:INT", "Literal:+"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %s token in output, got: %s", want, s)
		}
	}
}

func TestStartParserReplPrintsProgramThenExitsOnEOF(t *testing.T) {
	var out bytes.Buffer
	if err := startParserRepl(scriptedReplInput(t, "let x = 1\n"), &out, "tester"); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "MODE: PARSE") || !strings.Contains(s, "x") {
		t.Fatalf("unexpected output: %s", s)
	}
}

func TestStartParserReplReportsParseErrorsWithoutExiting(t *testing.T) {
	var out bytes.Buffer
	if err := startParserRepl(scriptedReplInput(t, "let x =\nlet y = 2\n"), &out, "tester"); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "y") {
		t.Fatalf("valid line after a bad one should still be parsed: %s", s)
	}
}

func TestStartVmReplEvaluatesAndStoresResultVars(t *testing.T) {
	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "1 + 2\n3 * 4\n"), &out, "tester", "", ""); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "MODE: VM") {
		t.Fatalf("missing banner in output: %s", s)
	}
	for _, want := range []string{"_1 => 3", "_2 => 12"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in output, got: %s", want, s)
		}
	}
}

func TestStartVmReplExitsOnDotExit(t *testing.T) {
	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "1 + 2\n.exit\nnever-evaluated"), &out, "tester", "", ""); err != nil {
		t.Fatalf("expected clean exit on .exit, got %v", err)
	}
	s := out.String()
	if strings.Contains(s, "never-evaluated") {
		t.Fatalf("input after .exit should not be processed: %s", s)
	}
}

func TestStartVmReplSurfacesRuntimeErrors(t *testing.T) {
	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "1 + true\n\n# comment\n2 + 3\n4 + 5\n"), &out, "tester", "", ""); err != nil {
		t.Fatalf("runtime errors should not end the session, got %v", err)
	}
	s := out.String()
	if got := strings.Count(s, "type mismatch"); got != 1 {
		t.Fatalf("runtime error reported %d times, want 1: %s", got, s)
	}
	for _, want := range []string{"_1 => 5", "_2 => 9"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in output, got: %s", want, s)
		}
	}
	if strings.Contains(s, "_3") {
		t.Fatalf("empty lines should not bind a result var: %s", s)
	}
}

func TestStartVmReplKeepsSessionAfterCompilerErrors(t *testing.T) {
	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "let x =\n2 + 3\n"), &out, "tester", "", ""); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	if !strings.Contains(out.String(), "_1 => 5") {
		t.Fatalf("valid line after a compiler error should still be evaluated: %s", out.String())
	}
}

func TestStartVmReplCompilerErrorHasNoExtraNewlines(t *testing.T) {
	errFile, err := os.CreateTemp(t.TempDir(), "repl-stderr")
	if err != nil {
		t.Fatal(err)
	}
	oldStderr := os.Stderr
	oldPrinter := consts.ErrorPrinter
	os.Stderr = errFile
	consts.ErrorPrinter = func(format string, a ...any) {
		_, _ = fmt.Fprintf(errFile, format, a...)
	}
	defer func() {
		os.Stderr = oldStderr
		consts.ErrorPrinter = oldPrinter
		_ = errFile.Close()
	}()

	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "println(nope)\n2 + 3\n"), &out, "tester", "", ""); err != nil {
		t.Fatalf("expected clean exit on EOF, got %v", err)
	}
	if _, err := errFile.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	stderr, err := io.ReadAll(errFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "[ERROR] CompilerError: identifier not found nope\n"
	if string(stderr) != want {
		t.Fatalf("compiler error output = %q, want %q", string(stderr), want)
	}
	if !strings.Contains(out.String(), "_1 => 5") {
		t.Fatalf("valid line after compiler error should still run: %s", out.String())
	}
}

func TestStartVmReplRecoversVmPanics(t *testing.T) {
	var out bytes.Buffer
	if err := startVmRepl(scriptedReplInput(t, "1 << -1\n2 + 3\n"), &out, "tester", "", ""); err != nil {
		t.Fatalf("a vm error should not end the session, got %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "negative shift count: -1") {
		t.Fatalf("expected the shift error in output, got: %s", s)
	}
	if !strings.Contains(s, "_1 => 5") {
		t.Fatalf("valid line after an error should still be evaluated: %s", s)
	}
}
