package cmd

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"blue/bluec"
	"blue/blueutil"
	"blue/consts"
	"blue/lexer"
	"blue/object"
	"blue/token"
	"blue/vm"
)

// runBytecode executes a program image and returns ErrProgramFailed when the
// program raised a VM/runtime error; errors are printed to stderr using the
// same colored trace formatting as the rest of the binary. When printResult
// is set (the `vm` command behavior), the value of the last evaluated
// expression is written to stdout.
func runBytecode(bc *bluec.Bytecode, noExec, printResult bool) (err error) {
	globals := make([]object.Object, vm.GlobalsSize)
	v := vm.NewWithGlobalsStore(bc, globals)
	object.NoExec = noExec
	// A panic that escapes the VM loop (a bug, or a native dependency that
	// does not go through the builtin boundary) is still reported as a normal
	// blue runtime error instead of crashing the process with a Go stack
	// trace.
	defer func() {
		if r := recover(); r != nil {
			printVMError(v.TokensForErrorTrace, fmt.Sprintf("panic: %v", r))
			err = ErrProgramFailed
		}
	}()
	if runErr := v.Run(); runErr != nil {
		printVMError(v.TokensForErrorTrace, runErr.Error())
		return ErrProgramFailed
	}
	val := v.LastPoppedStackElem()
	if val.Type() == object.ERROR_OBJ {
		printVMErrorMessageOnly(val.(*object.Error).Message)
		return ErrProgramFailed
	}
	if printResult {
		if _, wErr := fmt.Fprintf(os.Stdout, "%s\n", val.Inspect()); wErr != nil {
			fmt.Fprintln(os.Stderr, "Failed to write result:", wErr)
			return ErrProgramFailed
		}
	}
	return nil
}

// printVMError renders a runtime error raised by vm.Run(), walking any
// recorded token trace so users get file/line pointers. Images compiled
// without tokens still print the message, just without position info.
func printVMError(tokens []*token.Token, message string) {
	if len(tokens) == 0 {
		consts.ErrorPrinter("%s%s\n", consts.VM_ERROR_PREFIX, message)
		return
	}
	for i, tok := range tokens {
		errorLine := lexer.GetErrorLineMessage(*tok)
		fullMsg := fmt.Sprintf("%s\n%s", message, errorLine)
		blueutil.PrintCustomError(os.Stderr, consts.VM_ERROR_PREFIX, fullMsg, tok.LineNumber, i == 0)
	}
}

// printVMErrorMessageOnly preserves the historical formatting used when a
// run finishes and leaves an ERROR object as its result.
func printVMErrorMessageOnly(message string) {
	var buf bytes.Buffer
	buf.WriteString(message)
	buf.WriteByte('\n')
	msg := fmt.Sprintf("%s%s", consts.VM_ERROR_PREFIX, buf.String())
	splitMsg := strings.Split(msg, "\n")
	for i, s := range splitMsg {
		if i == 0 {
			consts.ErrorPrinter("%s\n", s)
			continue
		}
		delimeter := ""
		if i != len(splitMsg)-1 {
			delimeter = "\n"
		}
		if _, err := fmt.Fprintf(os.Stderr, "%s%s", s, delimeter); err != nil {
			fmt.Fprintln(os.Stderr, "Failed to write to output:", err)
			break
		}
	}
}
