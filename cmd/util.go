package cmd

import (
	"blue/ast"
	"blue/bluec"
	"blue/blueutil"
	"blue/code"
	"blue/compiler"
	"blue/consts"
	"blue/lexer"
	"blue/object"
	"blue/parser"
	"blue/token"
	"blue/vm"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ImageFileExtension is the conventional extension for compiled blue images.
const ImageFileExtension = ".bluec"

// installFullBuildHooks wires up runtime features that require the full
// lexer/parser/compiler toolchain (the `eval` keyword and builtins like
// `to_num`). Minimal VM-only builds never call this.
func installFullBuildHooks() {
	vm.EvalHook = evalSourceString
	vm.ParseNumHook = parseNumLiteral
}

// evalSourceString is the production implementation of vm.EvalHook.
func evalSourceString(src string) object.Object {
	l := lexer.New(src, "<internal:string>")
	p := parser.New(l)
	prog := p.ParseProgram()
	if p.HasErrors() {
		return &object.Error{Message: fmt.Sprintf("failed to `eval` string, found '%d' parser errors", len(p.ErrorMessages()))}
	}
	c := compiler.New()
	if err := c.Compile(prog); err != nil {
		return &object.Error{Message: "compiler error in `eval` string: " + err.Error()}
	}
	vmInstance := vm.New(c.Bytecode())
	if err := vmInstance.Run(); err != nil {
		return &object.Error{Message: "vm error in `eval` string: " + err.Error()}
	}
	return vmInstance.LastPoppedStackElem()
}

func numericExpressionToObject(expression ast.Expression, negate bool) (object.Object, bool) {
	switch v := expression.(type) {
	case *ast.IntegerLiteral:
		if negate {
			return object.NewInteger(-v.Value), true
		}
		return object.NewInteger(v.Value), true
	case *ast.BigIntegerLiteral:
		if negate {
			return &object.BigInteger{Value: new(big.Int).Neg(v.Value)}, true
		}
		return &object.BigInteger{Value: v.Value}, true
	case *ast.FloatLiteral:
		if negate {
			return &object.Float{Value: -v.Value}, true
		}
		return &object.Float{Value: v.Value}, true
	case *ast.BigFloatLiteral:
		if negate {
			return &object.BigFloat{Value: v.Value.Neg()}, true
		}
		return &object.BigFloat{Value: v.Value}, true
	case *ast.UIntegerLiteral:
		return &object.UInteger{Value: v.Value}, true
	case *ast.BinaryLiteral:
		return &object.UInteger{Value: v.Value}, true
	case *ast.OctalLiteral:
		return &object.UInteger{Value: v.Value}, true
	case *ast.HexLiteral:
		return &object.UInteger{Value: v.Value}, true
	}
	return nil, false
}

func parseNumLiteral(src string) object.Object {
	negate := false
	if strings.HasPrefix(src, "-") {
		negate = true
		src = strings.TrimPrefix(src, "-")
	}
	if expr, ok := parser.ParseNumberLiteral(src); ok {
		if obj, ok := numericExpressionToObject(expr, negate); ok {
			return obj
		}
	}
	l := lexer.New(src, "<internal:string>")
	p := parser.New(l)
	prog := p.ParseProgram()
	if p.HasErrors() {
		return &object.Error{Message: fmt.Sprintf("failed to `parse_num` string, found '%d' parser errors", len(p.ErrorMessages()))}
	}
	if len(prog.Statements) != 1 {
		return &object.Error{Message: fmt.Sprintf("failed to `parse_num` string, expected 1 statement got %d", len(prog.Statements))}
	}
	stmt := prog.Statements[0]
	expr, ok := stmt.(*ast.ExpressionStatement)
	if !ok {
		return &object.Error{Message: fmt.Sprintf("failed to `parse_num` string, expected *ast.ExpressionStatement got %T", stmt)}
	}
	if obj, ok := numericExpressionToObject(expr.Expression, negate); ok {
		return obj
	}
	return &object.Error{Message: fmt.Sprintf("failed to `parse_num` string, expected numeric literal got %T", expr.Expression)}
}

// out is where normal program and command output is written
var out = os.Stdout

// failf formats an error, prints it to stderr, and returns it so commands can
// report failure without exiting the process. The returned error carries the
// same message that was printed, keeping the string in one place.
func failf(format string, args ...any) error {
	err := fmt.Errorf(format, args...)
	consts.ErrorPrinter("%s\n", err.Error())
	return err
}

// isFile checks whether fpath exists and is not a directory.
func isFile(fpath string) bool {
	info, err := os.Stat(fpath)
	return err == nil && !info.IsDir()
}

// lexFile tokenizes and lexically analyzes the given file
func lexFile(fpath string) error {
	var data []byte
	var err error
	fname := fpath
	if fpath == STDIN_ARG {
		data, err = io.ReadAll(os.Stdin)
		fname = STDIN_NAME
	} else {
		data, err = os.ReadFile(fpath)
	}
	if err != nil {
		return failf("`lexFile` error trying to read file `%s`: %w", fpath, err)
	}

	l := lexer.New(string(data), fname)

	for tok := l.NextToken(); tok.Type != token.EOF; tok = l.NextToken() {
		fmt.Printf("%+v\n", tok)
	}
	return nil
}

// parseFile parses the given file and writes the resulting program to out
func parseFile(fpath string, allErrors bool) error {
	program, err := lexAndParse(fpath, true, allErrors)
	if err != nil {
		return err
	}
	for _, text := range []string{program.String(), "\n"} {
		if _, err := io.WriteString(out, text); err != nil {
			return fmt.Errorf("failed to write program to output: %w", err)
		}
	}
	return nil
}

// STDIN_ARG is the conventional argument that means read the program from STDIN
const STDIN_ARG = "-"

// STDIN_NAME is the name reported in error traces for programs read from STDIN
const STDIN_NAME = "<stdin>"

// stdinIsTerminal reports whether stdin is attached to a terminal as
// opposed to being piped or redirected
func stdinIsTerminal() bool {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}

// ErrProgramFailed is returned by Run when an evaluated program failed at
// runtime; the run itself already printed its error to stderr.
var ErrProgramFailed = errors.New("blue program exited with an error")

func lexAndParse(inputOrFpath string, isFpath bool, allErrors bool) (*ast.Program, error) {
	var l *lexer.Lexer
	if inputOrFpath == STDIN_ARG {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, failf("error trying to read from stdin: %w", err)
		}
		l = lexer.New(string(data), STDIN_NAME)
	} else if isFpath {
		data, err := os.ReadFile(inputOrFpath)
		if err != nil {
			return nil, failf("error trying to read file `%s`: %w", inputOrFpath, err)
		}
		l = lexer.New(string(data), inputOrFpath)
	} else {
		l = lexer.New(inputOrFpath, "<stdin>")
	}

	var p *parser.Parser
	if allErrors {
		p = parser.New(l)
	} else {
		p = parser.NewWithStopAfterFirst(l)
	}
	program := p.ParseProgram()
	if p.HasErrors() {
		p.PrintParserErrors(os.Stderr)
		return nil, fmt.Errorf("%d parser error(s) found", len(p.ErrorMessages()))
	}
	return program, nil
}

func newCompiler(isFpath bool, fpath string) *compiler.Compiler {
	constants := object.NewObjectConstants()
	symbolTable := compiler.NewSymbolTable()
	compiler.DefineAllBuiltinSymbols(symbolTable)
	c := compiler.NewWithStateAndCore(symbolTable, constants)
	if isFpath {
		c.CompilerBasePath = filepath.Dir(fpath)
	}
	return c
}

func compileProgram(c *compiler.Compiler, program *ast.Program) error {
	if err := c.Compile(program); err != nil {
		errToPrint, _, _ := strings.Cut(err.Error(), "\n"+consts.INTERNAL_ERROR_PATTERN)
		consts.ErrorPrinter("%s%s\n", consts.COMPILER_ERROR_PREFIX, errToPrint)
		c.PrintStackTrace()
		return err
	}
	return nil
}

func instantiateCompiler(inputOrFpath string, isFpath bool, allErrors bool) (*compiler.Compiler, error) {
	program, err := lexAndParse(inputOrFpath, isFpath, allErrors)
	if err != nil {
		return nil, err
	}
	c := newCompiler(isFpath, inputOrFpath)
	if err := compileProgram(c, program); err != nil {
		return nil, err
	}
	return c, nil
}

func instantiateCompilerForDoc(fpath string) string {
	modName := strings.ReplaceAll(filepath.Base(fpath), ".b", "")
	program, err := lexAndParse(fpath, true, false)
	if err != nil {
		return ""
	}
	c := newCompiler(true, fpath)
	c.SetDocModName(modName)
	if err := compileProgram(c, program); err != nil {
		return ""
	}
	pubFunHelpStr := c.GetDocOrderedPublicFunctionHelpString(modName)
	return object.CreateHelpStringFromProgramTokens(modName, program.HelpStrTokens, pubFunHelpStr) + "\n"
}

func compileFileOrString(inputOrFpath string, isFpath bool, allErrors bool) error {
	c, err := instantiateCompiler(inputOrFpath, isFpath, allErrors)
	if err != nil {
		return err
	}
	offset := 0
	for i, ins := range c.Bytecode().Instructions {
		if ins == byte(code.OpCoreCompiled) {
			offset = i
		}
	}
	fmt.Print(blueutil.BytecodeDebugStringWithOffset(offset, c.Bytecode().Instructions[offset:], c.Bytecode().Constants))
	return nil
}

// compileFileOrStringToImage compiles like compileFileOrString and returns
// the merged program image ready to be encoded into a .bluec container.
func compileFileOrStringToImage(inputOrFpath string, isFpath bool, allErrors bool) (*bluec.Bytecode, error) {
	c, err := instantiateCompiler(inputOrFpath, isFpath, allErrors)
	if err != nil {
		return nil, err
	}
	bc := c.Bytecode()
	if idx, err := object.FindUnserializableConstant(bc.Constants); err != nil {
		return nil, fmt.Errorf("constant %d cannot be stored in a binary image: %w\n%s", idx, err, object.DebugDumpConstants(bc.Constants))
	}
	return bc, nil
}

// saveImageFile encodes an image and writes it to fpath.
func saveImageFile(bc *bluec.Bytecode, fpath string, noTokens bool) error {
	data, err := bluec.Encode(bc, bluec.EncodeOptions{NoTokens: noTokens})
	if err != nil {
		return failf("error encoding `%s`: %w", fpath, err)
	}
	if err := os.WriteFile(fpath, data, 0o755); err != nil {
		return failf("error trying to write file `%s`: %w", fpath, err)
	}
	return nil
}

// loadImageFile reads a .bluec container from disk. It sniffs the magic so
// files with any extension (or none) are supported.
func loadImageFile(fpath string) (*bluec.Bytecode, error) {
	data, err := os.ReadFile(fpath)
	if err != nil {
		return nil, err
	}
	return bluec.Decode(data, true)
}

// looksLikeImage reports whether input should be treated as a compiled
// binary image rather than blue source.
func looksLikeImage(inputOrFpath string) bool {
	if !isFile(inputOrFpath) && inputOrFpath != STDIN_ARG {
		return false
	}
	if strings.HasSuffix(strings.ToLower(inputOrFpath), ImageFileExtension) {
		return true
	}
	f, err := os.Open(inputOrFpath)
	if err != nil {
		return false
	}
	defer func() {
		err := f.Close()
		if err != nil {
			log.Printf("Failed to close file with path: %s, error: %s", inputOrFpath, err.Error())
		}
	}()
	header := make([]byte, len(bluec.Magic))
	n, _ := io.ReadFull(f, header)
	return n == len(header) && bluec.SniffMagic(header[:n])
}

func loadImageIfLooksLike(inputOrFpath string) (*bluec.Bytecode, bool, error) {
	if !isFile(inputOrFpath) && inputOrFpath != STDIN_ARG {
		return nil, false, nil
	}
	if strings.HasSuffix(strings.ToLower(inputOrFpath), ImageFileExtension) {
		img, err := loadImageFile(inputOrFpath)
		return img, true, err
	}
	f, err := os.Open(inputOrFpath)
	if err != nil {
		return nil, false, nil
	}
	defer func() {
		err := f.Close()
		if err != nil {
			log.Printf("Failed to close file with path: %s, error: %s", inputOrFpath, err.Error())
		}
	}()
	header := make([]byte, len(bluec.Magic))
	n, readErr := io.ReadFull(f, header)
	if n != len(header) || readErr != nil || !bluec.SniffMagic(header[:n]) {
		return nil, false, nil
	}
	rest, readErr := io.ReadAll(f)
	if readErr != nil {
		return nil, true, readErr
	}
	data := make([]byte, 0, n+len(rest))
	data = append(data, header[:n]...)
	data = append(data, rest...)
	img, err := bluec.Decode(data, true)
	return img, true, err
}

func vmFileOrString(inputOrFpath string, isFpath, noExec, allErrors, printResult bool) error {
	var bc *bluec.Bytecode
	if img, ok, err := loadImageIfLooksLike(inputOrFpath); ok {
		if err != nil {
			return failf("error loading binary image `%s`: %w", inputOrFpath, err)
		}
		bc = img
	} else {
		c, err := instantiateCompiler(inputOrFpath, isFpath, allErrors)
		if err != nil {
			return err
		}
		bc = c.Bytecode()
	}
	return runBytecode(bc, noExec, printResult)
}

func getBuiltinHelpIfExists(name string) string {
	var out bytes.Buffer
	found := false
	// Look through modules
	for _, builtins := range object.AllBuiltins {
		if builtins.Name == name {
			found = true
			fmt.Fprintf(&out, "MODULE: %s\n", name)
			for _, b := range builtins.Builtins {
				fmt.Fprintf(&out, "%s\n", b.HelpText())
			}
		}
	}
	// Look through builtins individually
	if !found {
		for _, builtins := range object.AllBuiltins {
			for _, b := range builtins.Builtins {
				if b.Name == name || b.Name[1:] == name {
					fmt.Fprintf(&out, "%s", b.HelpText())
				}
			}
		}
	}
	return out.String()
}

// docFilePath resolves a plain file or module name to an existing source file, first as given and then with a .b extension appended, which is the convention for local modules (`blue doc foo` meaning `foo.b`).
func docFilePath(name string) string {
	if isFile(name) {
		return name
	}
	if isFile(name + ".b") {
		return name + ".b"
	}
	return ""
}

// cutModuleMember splits a dotted reference into its module and member parts, as in `math.rand` or `./sub/mod.b.pi`.
func cutModuleMember(name string) (string, string, bool) {
	i := strings.LastIndex(name, ".")
	if i <= 0 || i == len(name)-1 {
		return "", "", false
	}
	return name[:i], name[i+1:], true
}

func getDocStringFor(name string) string {
	if name == "std" {
		mods := compiler.StdModuleNames()
		sort.Strings(mods)
		var out bytes.Buffer
		c := compiler.NewFromCore()
		for i, mod := range mods {
			out.WriteString(c.GetStdModuleDocString(mod))
			if i != len(mods)-1 {
				out.WriteByte('\n')
			}
		}
		return out.String()
	}
	if compiler.IsStd(name) {
		c := compiler.NewFromCore()
		return c.GetStdModuleDocString(name)
	}
	if fpath := docFilePath(name); fpath != "" {
		return instantiateCompilerForDoc(fpath)
	}
	if builtinHelpStr := getBuiltinHelpIfExists(name); builtinHelpStr != "" {
		return builtinHelpStr
	}

	if modName, member, ok := cutModuleMember(name); ok {
		return getDocStringForModuleMember(modName, member)
	}
	return ""
}

func stdModuleMemberDoc(modName string, member string) string {
	c := compiler.NewFromCore()
	if err := c.CompileStdModule(modName, nil, false); err != nil {
		return ""
	}
	if helpStr := c.GetCompiledFunctionHelpString(modName + "." + member); helpStr != "" {
		return helpStr + "\n"
	}
	_, builtins := object.GetIndexAndBuiltinsOf(modName)
	for _, b := range builtins {
		if b == nil || b.Name == "" {
			continue
		}
		if b.Name == member || strings.TrimLeft(b.Name, "_") == member {
			return b.HelpText() + "\n"
		}
	}
	return ""
}

func getDocStringForModuleMember(modName string, member string) string {
	if compiler.IsStd(modName) {
		return stdModuleMemberDoc(modName, member)
	}
	fpath := docFilePath(modName)
	if fpath == "" {
		return ""
	}
	modBase := strings.ReplaceAll(filepath.Base(fpath), ".b", "")
	program, err := lexAndParse(fpath, true, false)
	if err != nil {
		return ""
	}
	c := newCompiler(true, fpath)
	c.SetDocModName(modBase)
	if err := compileProgram(c, program); err != nil {
		return ""
	}
	helpStr := c.GetCompiledFunctionHelpString(modBase + "." + member)
	if helpStr == "" {
		return ""
	}
	return helpStr + "\n"
}
