package compiler

import (
	"blue/ast"
	"blue/code"
	"blue/consts"
	"blue/lexer"
	"blue/object"
	"blue/parser"
	"blue/token"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

func (c *Compiler) compileInfixExpression(operator string) error {
	switch operator {
	case "+":
		c.emit(code.OpAdd)
	case "-":
		c.emit(code.OpMinus)
	case "*":
		c.emit(code.OpStar)
	case "**":
		c.emit(code.OpPow)
	case "/":
		c.emit(code.OpDiv)
	case "//":
		c.emit(code.OpFlDiv)
	case "%":
		c.emit(code.OpPercent)
	case "^":
		c.emit(code.OpCarat)
	case "&":
		c.emit(code.OpAmpersand)
	case "|":
		c.emit(code.OpPipe)
	case "in":
		c.emit(code.OpIn)
	case "notin":
		c.emit(code.OpNotin)
	case "..":
		c.emit(code.OpRange)
	case "..<":
		c.emit(code.OpNonIncRange)
	case ">>":
		c.emit(code.OpRshift)
	case "<<":
		c.emit(code.OpLshift)
	case "==":
		c.emit(code.OpEqual)
	case "!=":
		c.emit(code.OpNotEqual)
	case "||", "or":
		c.emit(code.OpOr)
	case "&&", "and":
		c.emit(code.OpAnd)
	case ">=", "<=":
		c.emit(code.OpGreaterThanOrEqual)
	case ">", "<":
		c.emit(code.OpGreaterThan)
	case "@":
		c.emit(code.OpMatMul)
	default:
		return fmt.Errorf("unsupported operator: %s", operator)
	}
	return nil
}

func (c *Compiler) leaveBranchValue(block *ast.BlockStatement) {
	if block != nil && len(block.Statements) > 0 {
		if _, ok := block.Statements[len(block.Statements)-1].(*ast.ExpressionStatement); ok && c.lastInstructionIs(code.OpPop) {
			c.removeLastPop()
			return
		}
	}
	c.emit(code.OpNull)
}

func (c *Compiler) compileIfExpression(node *ast.IfExpression) error {
	allEndingJumpPos := []int{}
	for i := range node.Conditions {
		err := c.Compile(node.Conditions[i])
		if err != nil {
			return err
		}
		// Emit an `OpJumpNotTruthy` with a bogus value
		jumpNotTruthyPos := c.emit(code.OpJumpNotTruthy, 9999)
		err = c.Compile(node.Consequences[i])
		if err != nil {
			return err
		}
		c.leaveBranchValue(node.Consequences[i])
		// Emit an `OpJump` with a bogus value
		jumpPos := c.emit(code.OpJump, 9999)
		allEndingJumpPos = append(allEndingJumpPos, jumpPos)
		afterConsequencePos := len(c.currentInstructions())
		c.changeOperand(jumpNotTruthyPos, afterConsequencePos)
	}
	if node.Alternative == nil {
		c.emit(code.OpNull)
	} else {
		err := c.Compile(node.Alternative)
		if err != nil {
			return err
		}
		c.leaveBranchValue(node.Alternative)
	}
	afterAlternativePos := len(c.currentInstructions())
	for _, jumpPos := range allEndingJumpPos {
		c.changeOperand(jumpPos, afterAlternativePos)
	}
	return nil
}

func (c *Compiler) enterBlock() {
	c.symbolTable.BlockNestLevel++
}

func (c *Compiler) exitBlock() {
	c.symbolTable.exitBlock()
}

func (c *Compiler) loadSymbol(s Symbol) {
	if s.Scope == SpecialFunctionScope {
		c.emit(code.OpGetFunctionParameterSpecial, s.BuiltinModuleIndex, s.Index)
		return
	}
	if s.Immutable {
		switch s.Scope {
		case GlobalScope:
			c.emit(code.OpGetGlobalImm, s.Index)
		case LocalScope:
			c.emit(code.OpGetLocalImm, s.Index)
		case BuiltinScope:
			c.emit(code.OpGetBuiltin, s.BuiltinModuleIndex, s.Index)
		case FreeScope:
			c.emit(code.OpGetFreeImm, s.Index)
		}
	} else {
		switch s.Scope {
		case GlobalScope:
			c.emit(code.OpGetGlobal, s.Index)
		case LocalScope:
			c.emit(code.OpGetLocal, s.Index)
		case BuiltinScope:
			c.emit(code.OpGetBuiltin, s.BuiltinModuleIndex, s.Index)
		case FreeScope:
			c.emit(code.OpGetFree, s.Index)
		}
	}
}

func (c *Compiler) compileAssignmentExpression(node *ast.AssignmentExpression) error {
	if ident, ok := node.Left.(*ast.Identifier); ok {
		return c.compileAssignmentWithIdent(ident, node.Token.Literal, node.Value)
	} else if indexExp, ok := node.Left.(*ast.IndexExpression); ok {
		return c.compileAssignmentWithIndex(indexExp, node.Token.Literal, node.Value)
	}
	return fmt.Errorf("left side type not supported for assignment expression: %T", node.Left)
}

func (c *Compiler) compileAssignmentWithIdent(ident *ast.Identifier, operator string, v ast.Expression) error {
	// TODO: Look into why this is necessary (happens with for ident in iterable in imported file)
	// Resolve without the module qualifier first so that a local (such as a
	// parameter with a default value) takes precedence over a module level
	// symbol that happens to share its name
	unqualifiedSym, unqualifiedOk := c.symbolTable.Resolve(ident.Value)
	sym := unqualifiedSym
	if !unqualifiedOk || unqualifiedSym.Scope != LocalScope {
		qualifiedSym, qualifiedOk := c.symbolTable.Resolve(c.getName(ident.Value))
		if qualifiedOk {
			sym = qualifiedSym
		} else if !unqualifiedOk {
			return fmt.Errorf("identifier not found: %s", ident.Value)
		}
		// else: fall back to the unqualified symbol to resolve local
		// variables from imported files
	}
	if sym.Immutable {
		return fmt.Errorf("'%s' is immutable", ident.Value)
	}
	// If its not assignment then compile as if this is an infix expression
	if operator != "=" {
		// Compile "get" for the variable being assigned to
		c.loadSymbol(sym)
		// Always compile right hand side value first
		err := c.Compile(v)
		if err != nil {
			return err
		}
		op, ok := assignmentToInfixOperator[operator]
		if !ok {
			return fmt.Errorf("invalid assignment operator: %s", operator)
		}
		err = c.compileInfixExpression(op)
		if err != nil {
			return err
		}
	} else {
		err := c.Compile(v)
		if err != nil {
			return err
		}
	}
	if sym.Scope == GlobalScope {
		c.emit(code.OpSetGlobal, sym.Index)
	} else {
		c.emit(code.OpSetLocal, sym.Index)
	}
	return nil
}

var assignmentToInfixOperator = map[string]string{
	"+=":  "+",
	"-=":  "-",
	"*=":  "*",
	"/=":  "/",
	"//=": "//",
	"**=": "**",
	"&=":  "&",
	"|=":  "|",
	"<<=": "<<",
	">>=": ">>",
	"%=":  "%",
	"^=":  "^",
	"&&=": "&&",
	"||=": "||",
	"@=":  "@",
}

func (c *Compiler) compileAssignmentWithIndex(index *ast.IndexExpression, operator string, v ast.Expression) error {
	rootIdent, ok := getRootIdent(index)
	if !ok {
		return fmt.Errorf("could not find identifier for assignmenet")
	}
	var sym Symbol
	// Resolve without the module qualifier first so that a local (such as a
	// parameter with a default value) takes precedence over a module level
	// symbol that happens to share its name
	unqualifiedSym, unqualifiedOk := c.symbolTable.Resolve(rootIdent.Value)
	sym = unqualifiedSym
	if !unqualifiedOk || unqualifiedSym.Scope != LocalScope {
		qualifiedSym, qualifiedOk := c.symbolTable.Resolve(c.getName(rootIdent.Value))
		if qualifiedOk {
			sym = qualifiedSym
		} else if !unqualifiedOk {
			return fmt.Errorf("identifier not found: %s", rootIdent.Value)
		}
		// else: fall back to the unqualified symbol to resolve local
		// variables from imported files
	}
	if sym.Immutable {
		return fmt.Errorf("'%s' is immutable", rootIdent.Value)
	}
	if operator != "=" {
		err := c.Compile(index)
		if err != nil {
			return err
		}
		err = c.Compile(v)
		if err != nil {
			return err
		}
		op, ok := assignmentToInfixOperator[operator]
		if !ok {
			return fmt.Errorf("invalid assignment operator: %s", operator)
		}
		err = c.compileInfixExpression(op)
		if err != nil {
			return err
		}
	} else {
		err := c.Compile(v)
		if err != nil {
			return err
		}
	}
	err := c.Compile(index)
	if err != nil {
		return err
	}
	if c.lastInstructionIs(code.OpIndex) {
		c.removeLastInstruction()
	}
	_, direct := index.Left.(*ast.Identifier)
	if direct && (sym.Scope == GlobalScope || sym.Scope == LocalScope || sym.Scope == FreeScope) {
		c.emit(code.OpIndexSetResult)
		c.emitSetSymbolOpcode(sym, false)
		c.emit(code.OpNull)
		return nil
	}
	c.emit(code.OpIndexSet)
	return nil
}

func getRootIdent(node *ast.IndexExpression) (*ast.Identifier, bool) {
	left := node.Left
	for {
		if ident, ok := left.(*ast.Identifier); ok {
			left = ident
			break
		} else if indx, ok := left.(*ast.IndexExpression); ok {
			left = indx.Left
		} else {
			return nil, false
		}
	}
	ident, ok := left.(*ast.Identifier)
	if !ok {
		return nil, false
	}
	return ident, ok
}

func (c *Compiler) compileForStatement(node *ast.ForStatement) error {
	nodeCopy := *node
	node = &nodeCopy
	c.forIndex++
	if node.UsesVar {
		err := c.Compile(node.Initializer)
		if err != nil {
			return err
		}
	} else {
		ok, sym, right := c.isIdentOnLeftInIterableOnRight(node.Condition)
		if ok {
			err := c.compileIdentInIterableFor(sym, node, right)
			if err != nil {
				return err
			}
		} else {
			ok, sym1, sym2, right := c.isListIdentsOnLeftInIterableOnRight(node.Condition)
			if ok {
				err := c.compileListIdentsInIterableFor(sym1, sym2, node, right)
				if err != nil {
					return err
				}
			}
		}
	}
	condPos := len(c.currentInstructions())
	err := c.Compile(node.Condition)
	if err != nil {
		return err
	}
	// Emit an `OpJumpNotTruthy` with a bogus value
	jumpNotTruthyPos := c.emit(code.OpJumpNotTruthy, 9999)
	for _, setter := range node.IterableSetters {
		err := c.Compile(setter)
		if err != nil {
			return err
		}
	}
	err = c.Compile(node.Consequence)
	if err != nil {
		return err
	}
	postExpPos := -1
	if node.PostExp != nil {
		postExpPos = len(c.currentInstructions())
		err = c.Compile(node.PostExp)
		if err != nil {
			return err
		}
	}
	// NOTE: unlike if/match expressions, a for statement is never used as an
	// expression, so the body's trailing value must be popped every
	// iteration. Stripping this OpPop leaked one stack slot per iteration
	// until long lived loops exhausted the vm stack.
	if c.lastInstructionIs(code.OpNull) {
		c.removeLastInstruction()
	}
	c.emit(code.OpJump, condPos)
	afterConsequencePos := len(c.currentInstructions())
	c.changeOperand(jumpNotTruthyPos, afterConsequencePos)
	if breakPoss, ok := c.breakPos[c.forIndex]; ok {
		for _, pos := range breakPoss {
			c.changeOperand(pos, afterConsequencePos)
		}
	}
	if contPoss, ok := c.contPos[c.forIndex]; ok {
		for _, pos := range contPoss {
			if node.PostExp != nil {
				c.changeOperand(pos, postExpPos)
			} else {
				c.changeOperand(pos, condPos)
			}
		}
	}
	delete(c.breakPos, c.forIndex)
	delete(c.contPos, c.forIndex)
	c.forIndex--
	return nil
}

func (c *Compiler) getName(name string) string {
	if c.importNestLevel == -1 {
		return name
	}
	return fmt.Sprintf("%s.%s", c.modName[c.importNestLevel], name)
}

func (c *Compiler) createFilePathFromImportPath(importPath string) string {
	var fpath bytes.Buffer
	if c.CompilerBasePath != "." {
		fpath.WriteString(c.CompilerBasePath)
		fpath.WriteString(string(os.PathSeparator))
	}
	importPath = strings.ReplaceAll(importPath, ".", string(os.PathSeparator))
	fpath.WriteString(importPath)
	fpath.WriteString(".b")
	return fpath.String()
}

// isPublicName reports whether a top level name may be pulled into an importing
// scope. Names starting with an underscore are private to their module, which is
// the same rule explicit imports enforce.
func isPublicName(name string) bool {
	return !strings.HasPrefix(name, "_")
}

// isCompilingModule reports whether name is the module currently being
// compiled. A module that refers to itself should keep access to its own
// members, including private ones.
func (c *Compiler) isCompilingModule(name string) bool {
	return c.importNestLevel >= 0 && c.importNestLevel < len(c.modName) && c.modName[c.importNestLevel] == name
}

// topLevelDeclaredNames returns the name bound by every top level function,
// var and val declaration in program, including destructured ones.
func topLevelDeclaredNames(program *ast.Program) []string {
	names := []string{}
	for _, statement := range program.Statements {
		switch node := statement.(type) {
		case *ast.FunctionStatement:
			if node.Name != nil {
				names = append(names, node.Name.Value)
			}
		case ast.VarValStatement:
			for _, name := range node.VVNames() {
				names = append(names, name.Value)
			}
			for _, name := range node.VVKeyValueNames() {
				names = append(names, name.Value)
			}
		}
	}
	return names
}

// savedPrivateSymbol remembers what the symbol table held for one private top
// level name before a wildcard import compiled over it.
type savedPrivateSymbol struct {
	name    string
	symbol  Symbol
	existed bool
}

// snapshotPrivateTopLevelNames captures the current binding of every private
// (underscore prefixed) top level declaration in program. A wildcard import
// compiles the module straight into the importing scope, so without this the
// module's private helpers would be defined (and existing names shadowed) where
// the importer can see them.
func (c *Compiler) snapshotPrivateTopLevelNames(program *ast.Program) []savedPrivateSymbol {
	saved := []savedPrivateSymbol{}
	seen := map[string]struct{}{}
	for _, name := range topLevelDeclaredNames(program) {
		if isPublicName(name) {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		symbol, existed := c.symbolTable.LookupDirect(name)
		saved = append(saved, savedPrivateSymbol{name: name, symbol: symbol, existed: existed})
	}
	return saved
}

// restorePrivateTopLevelNames undoes the effect a wildcard import had on the
// module's private names. Names the module introduced are removed again; names
// it shadowed are restored to the symbol the importing scope had before. The
// compiled code keeps working because it captured the module's own global slots
// when it was emitted, only the names stop being addressable.
func (c *Compiler) restorePrivateTopLevelNames(saved []savedPrivateSymbol) {
	for _, entry := range saved {
		if entry.existed {
			c.symbolTable.SetDirect(entry.name, entry.symbol)
		} else {
			c.symbolTable.Remove(entry.name)
		}
	}
}

func (c *Compiler) compileImportStatement(node *ast.ImportStatement) error {
	name := node.Path.Value
	if IsStd(name) {
		if node.Alias != nil {
			return fmt.Errorf("alias for std module not supported")
		}
		return c.CompileStdModule(name, node.IdentsToImport, node.ImportAll)
	}
	fpath := c.createFilePathFromImportPath(name)
	modName := strings.ReplaceAll(filepath.Base(fpath), ".b", "")
	var inputStr string
	var program *ast.Program
	var cachePath string
	var cacheInfo os.FileInfo
	if !object.IsEmbed {
		file, err := filepath.Abs(fpath)
		if err != nil {
			return fmt.Errorf("failed to import '%s'. Could not get absolute filepath", name)
		}
		if info, statErr := os.Stat(file); statErr == nil {
			key := file + "\x00" + fpath
			if cached := loadCachedModuleAST(key, info); cached != nil {
				program = cached
				cachePath = key
				cacheInfo = info
				c.ReadFiles = append(c.ReadFiles, file)
			}
		}
		if program == nil {
			ofile, err := os.Open(file)
			if err != nil {
				return fmt.Errorf("failed to import '%s'. Could not open file '%s' for reading", name, file)
			}
			defer func() {
				err := ofile.Close()
				if err != nil {
					log.Printf("Failed to close embed file %s, error: %s", fpath, err.Error())
				}
			}()
			fileData, err := io.ReadAll(ofile)
			if err != nil {
				return fmt.Errorf("failed to import '%s'. Could not read the file", name)
			}
			inputStr = string(fileData)
			c.ReadFiles = append(c.ReadFiles, file)
			if info, statErr := os.Stat(file); statErr == nil {
				cachePath = file + "\x00" + fpath
				cacheInfo = info
			}
		}
	} else {
		fileData, err := object.Files.ReadFile(consts.EMBED_FILES_PREFIX + fpath)
		if err != nil {
			return fmt.Errorf("failed to import '%s'. Could not read the file at path '%s'", name, fpath)
		}
		inputStr = string(fileData)
	}

	if program == nil {
		l := lexer.New(inputStr, fpath)
		p := parser.New(l)
		program = p.ParseProgram()
		if p.HasErrors() {
			p.PrintParserErrors(os.Stderr)
			return fmt.Errorf("%sFile '%s' contains Parser Errors", consts.PARSER_ERROR_PREFIX, name)
		}
		if cachePath != "" {
			storeCachedModuleAST(cachePath, cacheInfo, program)
		}
	}
	if node.ImportAll {
		// Import All acts as if everything is in the current file, except that
		// private (underscore prefixed) top level names stay out of the
		// importing scope instead of being pulled in automatically.
		saved := c.snapshotPrivateTopLevelNames(program)
		err := c.Compile(program)
		if err != nil {
			return err
		}
		c.restorePrivateTopLevelNames(saved)
		return nil
	}
	checkNodeIdentsToImport := len(node.IdentsToImport) > 0
	if checkNodeIdentsToImport {
		for _, ident := range node.IdentsToImport {
			if !isPublicName(ident.Value) {
				return fmt.Errorf("imports must be public to import them. failed to import %s from %s", ident.Value, modName)
			}
		}
	}
	if node.Alias != nil {
		modName = node.Alias.Value
	}
	c.importNestLevel++
	c.modName = append(c.modName, modName)
	var err error
	if checkNodeIdentsToImport {
		err = c.compileModuleForImportRoots(program, node.IdentsToImport, modName)
	} else {
		err = c.Compile(program)
	}
	if err != nil {
		return err
	}
	if checkNodeIdentsToImport {
		for _, ident := range node.IdentsToImport {
			err := c.symbolTable.UpdateName(fmt.Sprintf("%s.%s", modName, ident.Value), ident.Value)
			if err != nil {
				return err
			}
		}
	}
	c.modName = c.modName[:c.importNestLevel]
	c.importNestLevel--
	if checkNodeIdentsToImport {
		// A selective `from mod import {..}` only pulls the requested names into
		// scope, so there is no module namespace to define. This also avoids a
		// clash when a member shares the module's base name such as
		// `from foo.bar import {bar}`.
		return nil
	}
	c.ValidModuleNames = append(c.ValidModuleNames, modName)
	// So the problem now is that index operator, needs to work based off available modules
	// while compiling, if we encounter a identifier that is a module, we must pull it in
	pubFunHelpStr := c.symbolTable.GetOrderedPublicFunctionHelpString(modName)
	literal := &object.Module{Name: modName, Env: nil, HelpStr: object.CreateHelpStringFromProgramTokens(modName, program.HelpStrTokens, pubFunHelpStr)}
	c.emit(code.OpConstant, c.addConstant(literal))
	symbol := c.symbolTable.Define(modName, true)
	switch symbol.Scope {
	case GlobalScope:
		c.emit(code.OpSetGlobalImm, symbol.Index)
	case LocalScope:
		c.emit(code.OpSetLocalImm, symbol.Index)
	}
	return nil
}

func (c *Compiler) compileIndexExpression(node *ast.IndexExpression) error {
	c.emitNode(node)
	if infixExpr, isInfix := node.Index.(*ast.InfixExpression); isInfix {
		if infixExpr.Operator == ".." || infixExpr.Operator == "..<" {
			return c.compileSliceExpression(node)
		}
	}
	leftIdent, leftIsIdent := node.Left.(*ast.Identifier)
	rightStr, rightIsStr := node.Index.(*ast.StringLiteral)
	if leftIsIdent && rightIsStr {
		// Only qualified names produced by a module compile can resolve here, so a
		// hit means this really is a module member. Underscore prefixed members
		// are private to their module and must not be reachable through the
		// namespace any more than through an explicit import. Map keys such as
		// `this._x` or `obj._x` do not resolve this way and keep working.
		qualified := fmt.Sprintf("%s.%s", leftIdent.Value, rightStr.Value)
		if sym, ok := c.symbolTable.Resolve(qualified); ok {
			if strings.HasPrefix(rightStr.Value, "_") && !c.isCompilingModule(leftIdent.Value) {
				return fmt.Errorf("module member '%s' is private and cannot be accessed", qualified)
			}
			c.loadSymbol(sym)
			return nil
		}
	}
	isDotCall := node.Token.Literal == "."
	// Support uniform function call syntax "".println()
	var symbolToIndex *Symbol = nil
	useSpecialIndexHelper := false
	if rightIsStr {
		if sym, ok := c.symbolTable.Resolve(c.getName(rightStr.Value)); ok {
			// Allow enclosing function to use 'str' version of index var instead of
			// what it would resolve to in parent/higher scope
			// e.g. var m = {}; var a = 1; m['a'] = a; fun() { m.a + 1 }
			// Here, m.a would refer to the map's version of 'a', and not the value 1.
			if isDotCall && sym.Scope != FreeScope {
				symbolToIndex = &sym
				useSpecialIndexHelper = sym.Scope == GlobalScope || sym.Scope == BuiltinScope
			}
		} else if sym, ok1 := c.symbolTable.Resolve(rightStr.Value); ok1 {
			// When inside a module, we still want to be able to resolve dot calls
			// using builtin functions
			if isDotCall && (sym.Scope == BuiltinScope || sym.Scope == GlobalScope) {
				symbolToIndex = &sym
				useSpecialIndexHelper = sym.Scope == GlobalScope || sym.Scope == BuiltinScope
			}
		}
	}

	err := c.Compile(node.Left)
	if err != nil {
		return err
	}
	if useSpecialIndexHelper {
		c.emit(code.OpConstant, c.addConstant(&object.Stringo{Value: node.Index.(*ast.StringLiteral).Value}))
		posToChange := c.emit(code.OpSpecialIndexHelper, 9999)
		c.loadSymbolOrSpecialCaseForProcess(*symbolToIndex)
		c.changeOperand(posToChange, len(c.currentInstructions()))
	} else {
		if symbolToIndex == nil {
			err = c.Compile(node.Index)
			if err != nil {
				return err
			}
		} else {
			c.loadSymbolOrSpecialCaseForProcess(*symbolToIndex)
		}
	}
	c.emit(code.OpIndex)
	return nil
}

func (c *Compiler) loadSymbolOrSpecialCaseForProcess(s Symbol) {
	if s.Immutable && s.Scope == GlobalScope {
		processKeyIndex := object.GetProcessKeyIndex(s.Name)
		if processKeyIndex != 0 {
			c.emit(code.OpGetGlobalImmOrSpecial, s.Index, int(processKeyIndex))
			return
		}
	}
	c.loadSymbol(s)
}

func isInfix(node ast.Expression) *ast.InfixExpression {
	if inf, ok := node.(*ast.InfixExpression); ok {
		return inf
	}
	return nil
}

func (c *Compiler) compileInfixRangeForSlice(node *ast.InfixExpression) error {
	err := c.Compile(node.Left) // start
	if err != nil {
		return err
	}
	err = c.Compile(node.Right) // stop
	if err != nil {
		return err
	}
	if node.Operator == "..<" {
		c.emit(code.OpConstant, c.addConstant(object.NewInteger(1)))
		c.emit(code.OpMinus)
	}
	return nil
}

func (c *Compiler) compileSliceWithStep(node *ast.InfixExpression) (ok bool, err error) {
	// If left is an infix expression with range as the operator
	// and this operator is a range operator
	// Then we have to build a slice with end
	ok = false
	err = nil
	compileLeft := false
	leftSide := isInfix(node.Left)
	if leftSide != nil {
		if leftSide.Operator == ".." || leftSide.Operator == "..<" {
			compileLeft = true
		}
	}
	if compileLeft && node.Operator == ".." {
		err = c.compileInfixRangeForSlice(leftSide)
		if err != nil {
			return
		}
		err = c.Compile(node.Right)
		if err == nil {
			ok = true
		}
	}
	return
}

func (c *Compiler) compileSliceExpression(node *ast.IndexExpression) error {
	err := c.Compile(node.Left)
	if err != nil {
		return err
	}
	infixExpr := node.Index.(*ast.InfixExpression)
	ok, err := c.compileSliceWithStep(infixExpr)
	if ok && err == nil {
		c.emit(code.OpSlice, 2)
		return nil
	} else if err != nil {
		return err
	}
	err = c.compileInfixRangeForSlice(infixExpr)
	if err != nil {
		return err
	}
	c.emit(code.OpSlice, 1)
	return nil
}

func newCompToken(typ token.Type, literal string) token.Token {
	return token.Token{Type: typ, Literal: literal}
}

func newCompIdent(name string) *ast.Identifier {
	return &ast.Identifier{Token: newCompToken(token.IDENT, name), Value: name}
}

func compBlock(statements ...ast.Statement) *ast.BlockStatement {
	return &ast.BlockStatement{
		Token:         newCompToken(token.LBRACE, "{"),
		Statements:    statements,
		HelpStrTokens: []string{},
	}
}

func buildCompProgram(kind string, clauses []ast.CompClause, key, value ast.Expression, symName string) *ast.Program {
	var initial ast.Expression
	if kind == "MapCompLiteral" {
		initial = &ast.MapLiteral{
			Token:      newCompToken(token.LBRACE, "{"),
			Pairs:      map[ast.Expression]ast.Expression{},
			PairsIndex: map[int]ast.Expression{},
		}
	} else {
		initial = &ast.ListLiteral{
			Token:    newCompToken(token.LBRACKET, "["),
			Elements: []ast.Expression{},
		}
	}
	varStmt := &ast.VarStatement{
		Token:           newCompToken(token.VAR, "var"),
		Names:           []*ast.Identifier{newCompIdent(symName)},
		Value:           initial,
		AssignmentToken: newCompToken(token.ASSIGN, "="),
	}
	var bodyStmt ast.Statement
	if kind == "MapCompLiteral" {
		index := &ast.IndexExpression{
			Token: newCompToken(token.LBRACKET, "["),
			Left:  newCompIdent(symName),
			Index: key,
		}
		assign := &ast.AssignmentExpression{
			Token: newCompToken(token.ASSIGN, "="),
			Left:  index,
			Value: value,
		}
		bodyStmt = &ast.ExpressionStatement{
			Token:      newCompToken(token.IDENT, symName),
			Expression: assign,
		}
	} else {
		appendExpr := &ast.InfixExpression{
			Token:    newCompToken(token.LSHIFT, "<<"),
			Operator: "<<",
			Left:     newCompIdent(symName),
			Right:    value,
		}
		bodyStmt = &ast.ExpressionStatement{
			Token:      newCompToken(token.IDENT, symName),
			Expression: appendExpr,
		}
	}
	for _, clause := range slices.Backward(clauses) {

		if clause.IfCondition != nil {
			neg := &ast.PrefixExpression{
				Token:    newCompToken(token.NOT, "!"),
				Operator: "!",
				Right: &ast.PrefixExpression{
					Token:    newCompToken(token.NOT, "!"),
					Operator: "!",
					Right:    clause.IfCondition,
				},
			}
			ifExpr := &ast.IfExpression{
				Token:        newCompToken(token.IF, "if"),
				Conditions:   []ast.Expression{neg},
				Consequences: []*ast.BlockStatement{compBlock(bodyStmt)},
			}
			bodyStmt = &ast.ExpressionStatement{
				Token:      newCompToken(token.IF, "if"),
				Expression: ifExpr,
			}
		}
		forStmt := &ast.ForStatement{
			Token:       newCompToken(token.FOR, "for"),
			Condition:   clause.Condition,
			Consequence: compBlock(bodyStmt),
		}
		if clause.Initializer != nil {
			forStmt.UsesVar = true
			forStmt.Initializer = clause.Initializer
			forStmt.PostExp = clause.PostExpression
		}
		bodyStmt = forStmt
	}
	statements := []ast.Statement{varStmt, bodyStmt}
	if kind == "SetCompLiteral" {
		call := &ast.CallExpression{
			Token:     newCompToken(token.LPAREN, "("),
			Function:  &ast.Identifier{Token: newCompToken(token.IDENT, "set"), Value: "set"},
			Arguments: []ast.Expression{newCompIdent(symName)},
		}
		setAssign := &ast.AssignmentExpression{
			Token: newCompToken(token.ASSIGN, "="),
			Left:  newCompIdent(symName),
			Value: call,
		}
		statements = append(statements, &ast.ExpressionStatement{
			Token:      newCompToken(token.IDENT, symName),
			Expression: setAssign,
		})
	}
	return &ast.Program{Statements: statements, HelpStrTokens: []string{}}
}

func (c *Compiler) compileCompLiteral(kind, nonEvaluatedProgram string, build func(symName string) *ast.Program) error {
	symName := fmt.Sprintf("__internal__%d", c.listSetMapCompLiteralIndex)
	c.listSetMapCompLiteralIndex++
	var rootNode *ast.Program
	if build != nil {
		rootNode = build(symName)
	} else {
		s := strings.ReplaceAll(nonEvaluatedProgram, "__internal__", symName)
		l := lexer.New(s, fmt.Sprintf("<internal:%s>", kind))
		p := parser.New(l)
		rootNode = p.ParseProgram()
		if len(rootNode.Statements) < 1 {
			return fmt.Errorf("%s error:, not enough statements", kind)
		}
		if p.HasErrors() {
			return fmt.Errorf("%s error: %s", kind, p.JoinedErrors())
		}
	}
	if len(rootNode.Statements) < 1 {
		return fmt.Errorf("%s error:, not enough statements", kind)
	}
	// Comprehensions are self contained programs so '_' inside of them must not
	// be treated as a match wildcard even if we are currently compiling a match condition
	prevInMatch := c.inMatch
	c.inMatch = false
	err := c.Compile(rootNode)
	c.inMatch = prevInMatch
	if err != nil {
		return err
	}
	// The accumulator is defined through getName like any other local, so inside
	// an imported module it lives under the module prefix. Resolve it the same
	// way instead of looking for the bare __internal__ name.
	sym, ok := c.symbolTable.Resolve(c.getName(symName))
	if !ok {
		return fmt.Errorf("this should never occur, failed to resolve: %s", symName)
	}
	c.loadSymbol(sym)
	return nil
}

// compileListCompLiteral, compileSetCompLiteral and compileMapCompLiteral all
// compile the comprehension's deferred program. They used to emit a
// OpListCompLiteral/OpSetCompLiteral/OpMapCompLiteral marker that an enclosing
// list/set literal looked for to avoid adding a wrapper. Comprehensions are now
// returned as expression nodes by the parser, so there is no wrapper to skip and
// no marker to emit. The opcodes are kept in code/VM for older .bluec images,
// where they decode as no-ops.
func (c *Compiler) compileListCompLiteral(node *ast.ListCompLiteral) error {
	if node.Body != nil || len(node.Clauses) > 0 {
		return c.compileCompLiteral("ListCompLiteral", "", func(symName string) *ast.Program {
			return buildCompProgram("ListCompLiteral", node.Clauses, nil, node.Body, symName)
		})
	}
	return c.compileCompLiteral("ListCompLiteral", node.NonEvaluatedProgram, nil)
}

func (c *Compiler) compileSetCompLiteral(node *ast.SetCompLiteral) error {
	if node.Value != nil || len(node.Clauses) > 0 {
		return c.compileCompLiteral("SetCompLiteral", "", func(symName string) *ast.Program {
			return buildCompProgram("SetCompLiteral", node.Clauses, nil, node.Value, symName)
		})
	}
	return c.compileCompLiteral("SetCompLiteral", node.NonEvaluatedProgram, nil)
}

func (c *Compiler) compileMapCompLiteral(node *ast.MapCompLiteral) error {
	if node.Key != nil || node.Value != nil || len(node.Clauses) > 0 {
		return c.compileCompLiteral("MapCompLiteral", "", func(symName string) *ast.Program {
			return buildCompProgram("MapCompLiteral", node.Clauses, node.Key, node.Value, symName)
		})
	}
	return c.compileCompLiteral("MapCompLiteral", node.NonEvaluatedProgram, nil)
}

func (c *Compiler) compileMatchExpression(node *ast.MatchExpression) error {
	if c.inMatch {
		return fmt.Errorf("cannot nest a match expression inside of another match expression's condition\n%s", lexer.GetErrorLineMessage(node.Token))
	}
	conditionLen := len(node.Conditions)
	consequenceLen := len(node.Consequences)
	if conditionLen != consequenceLen {
		return fmt.Errorf("conditions length is not equal to consequences length in match expression")
	}
	allEndingJumpPos := []int{}
	var matchValueIdent *ast.Identifier
	for i := range node.Conditions {
		var err error
		// All of an arm's conditions share one copy of its consequence. Each
		// condition that is true jumps past the remaining tests straight to it,
		// so the first true condition wins and the ones after it are skipped.
		truthyJumps := []int{}
		hasDefault := false
		for j := range node.Conditions[i] {
			condition := node.Conditions[i][j]
			condIsDefault := false
			if ident, ok := condition.(*ast.Identifier); ok && ident.Value == "_" {
				condIsDefault = true
			}
			if condIsDefault {
				// A default always matches, so nothing after it can be reached.
				hasDefault = true
				break
			}
			// Save/restore around the condition so that an error partway through
			// compiling it cannot leave the compiler stuck in 'match' context
			prevInMatch := c.inMatch
			c.inMatch = true
			err = c.Compile(condition)
			c.inMatch = prevInMatch
			if err != nil {
				return err
			}
			if node.OptionalValue != nil && !c.lastInstructionReturnsBool() {
				if matchValueIdent == nil {
					matchValueIdent = &ast.Identifier{Token: token.Token{Type: token.IDENT, Literal: fmt.Sprintf("__match_value_%d", c.matchValueIndex)}, Value: fmt.Sprintf("__match_value_%d", c.matchValueIndex)}
					c.matchValueIndex++
					err = c.Compile(&ast.VarStatement{
						Token:           token.Token{Type: token.VAR, Literal: "var"},
						Names:           []*ast.Identifier{matchValueIdent},
						Value:           node.OptionalValue,
						AssignmentToken: token.Token{Type: token.ASSIGN, Literal: "="},
					})
					if err != nil {
						return err
					}
				}
				err = c.Compile(matchValueIdent)
				if err != nil {
					return err
				}
				c.emit(code.OpMatchValue)
			}
			// Not truthy: try the next condition. Truthy: jump to the shared
			// consequence, which starts after every condition has been tested.
			jumpNotTruthyPos := c.emit(code.OpJumpNotTruthy, 9999)
			truthyJumps = append(truthyJumps, c.emit(code.OpJump, 9999))
			c.changeOperand(jumpNotTruthyPos, len(c.currentInstructions()))
		}
		// No condition matched and the arm has no default: skip the consequence.
		skipConsequencePos := -1
		if !hasDefault {
			skipConsequencePos = c.emit(code.OpJump, 9999)
		}
		afterConditionsPos := len(c.currentInstructions())
		for _, jumpPos := range truthyJumps {
			c.changeOperand(jumpPos, afterConditionsPos)
		}
		err = c.Compile(node.Consequences[i])
		if err != nil {
			return err
		}
		c.leaveBranchValue(node.Consequences[i])
		allEndingJumpPos = append(allEndingJumpPos, c.emit(code.OpJump, 9999))
		if skipConsequencePos >= 0 {
			c.changeOperand(skipConsequencePos, len(c.currentInstructions()))
		}
	}
	afterAlternativePos := len(c.currentInstructions())
	for _, jumpPos := range allEndingJumpPos {
		c.changeOperand(jumpPos, afterAlternativePos)
	}
	return nil
}

var _ignore_str = &ast.StringLiteral{Value: object.USE_PARAM_STR}

func (c *Compiler) compileParameterDefaultExpression(node *ast.ParameterDefaultExpression) error {
	symbol, ok := c.symbolTable.store[node.ParameterName]
	if !ok {
		return c.Compile(node.Value)
	}
	// Allows resolving to enclosing scope as opposed to local scope where weve set the default expression parameter
	delete(c.symbolTable.store, node.ParameterName)
	defer func() {
		c.symbolTable.store[node.ParameterName] = symbol
	}()
	return c.Compile(node.Value)
}

func (c *Compiler) setupFunction(parameters []*ast.Identifier, parameterExpressions []ast.Expression, body *ast.BlockStatement, astStr string) (*object.CompiledFunction, *ast.BlockStatement) {
	specialFunctionParameters := c.setupFunctionParameters(parameters, parameterExpressions)
	compiledFun := &object.CompiledFunction{
		Parameters:          make([]string, len(parameters)),
		ParameterHasDefault: make([]bool, len(parameters)),
		NumParameters:       len(parameters),
		DisplayString:       astStr,

		SpecialFunctionParameters: specialFunctionParameters,
	}
	defaultParamCount := 0
	for _, param := range parameterExpressions {
		if param != nil {
			defaultParamCount++
		}
	}
	var statementsToPrepend []ast.Statement
	if defaultParamCount > 0 {
		statementsToPrepend = make([]ast.Statement, defaultParamCount)
	}
	defaultParams := 0
	for i, param := range parameterExpressions {
		compiledFun.Parameters[i] = parameters[i].Value
		if param != nil {
			defaultParams++
			compiledFun.ParameterHasDefault[i] = true
			compiledFun.NumDefaultParams++
			paramIdent := parameters[i]
			paramIsProvidedExpr := &ast.InfixExpression{Operator: "==", Left: paramIdent, Right: _ignore_str}
			defaultValue := &ast.ParameterDefaultExpression{Token: param.TokenToken(), ParameterName: parameters[i].Value, Value: param}
			assignmentExpr := &ast.AssignmentExpression{Token: token.Token{Type: token.EQ, Literal: "="}, Left: paramIdent, Value: defaultValue}
			ifExpr := &ast.IfExpression{
				Conditions:   []ast.Expression{paramIsProvidedExpr},
				Consequences: []*ast.BlockStatement{{Statements: []ast.Statement{&ast.ExpressionStatement{Expression: assignmentExpr}}}},
			}
			statementsToPrepend[defaultParamCount-defaultParams] = &ast.ExpressionStatement{Expression: ifExpr}
		} else {
			compiledFun.ParameterHasDefault[i] = false
		}
	}
	if statementsToPrepend != nil {
		prepared := make([]ast.Statement, 0, len(statementsToPrepend)+len(body.Statements))
		prepared = append(prepared, statementsToPrepend...)
		prepared = append(prepared, body.Statements...)
		bodyCopy := *body
		bodyCopy.Statements = prepared
		body = &bodyCopy
	}
	return compiledFun, body
}

func (c *Compiler) setupFunctionParameters(parameters []*ast.Identifier, parameterExpressions []ast.Expression) map[object.NameIndexKey]map[object.NameIndexKey]object.Object {
	var specialFunctionParameters map[object.NameIndexKey]map[object.NameIndexKey]object.Object = nil
	lensEqual := len(parameters) == len(parameterExpressions)
	for i, p := range parameters {
		c.symbolTable.Define(p.Value, false)
		if !lensEqual {
			continue
		}
		defaultExpression := parameterExpressions[i]
		if defaultExpression != nil {
			if l, ok := defaultExpression.(*ast.ListLiteral); ok {
				allStr := true
				for _, elem := range l.Elements {
					_, isStr := elem.(*ast.StringLiteral)
					allStr = allStr && isStr
				}
				if !allStr {
					continue
				}
				if specialFunctionParameters == nil {
					specialFunctionParameters = make(map[object.NameIndexKey]map[object.NameIndexKey]object.Object)
				}
				key := object.NameIndexKey{Name: p.Value, Index: i}
				if _, ok := specialFunctionParameters[key]; !ok {
					specialFunctionParameters[key] = make(map[object.NameIndexKey]object.Object)
				}
				for ii, elem := range l.Elements {
					s := elem.(*ast.StringLiteral).Value
					c.symbolTable.defineSpecial(s, c.scopeIndex, i, ii)
					specialFunctionParameters[key][object.NameIndexKey{Name: s, Index: ii}] = nil
				}
			}
		}
	}
	return specialFunctionParameters
}

func (c *Compiler) compileCallExpression(node *ast.CallExpression) error {
	err := c.Compile(node.Function)
	if err != nil {
		return c.addNodeToErrorTrace(err, node.Token)
	}
	for _, arg := range node.Arguments {
		err := c.Compile(arg)
		if err != nil {
			return c.addNodeToErrorTrace(err, node.Token)
		}
	}
	if len(node.DefaultArguments) != 0 {
		for k, v := range node.DefaultArguments {
			err = c.Compile(&ast.StringLiteral{Value: k})
			if err != nil {
				return c.addNodeToErrorTrace(err, v.TokenToken())
			}
			err = c.Compile(v)
			if err != nil {
				return c.addNodeToErrorTrace(err, v.TokenToken())
			}
		}
		c.emit(code.OpDefaultArgs, len(node.DefaultArguments)*2)
	}
	argLen := len(node.Arguments)
	if len(node.DefaultArguments) != 0 {
		argLen++
	}
	c.emitNode(node)
	c.emit(code.OpCall, argLen)
	return nil
}

func (c *Compiler) compileVarValStatements(node ast.VarValStatement) error {
	err := c.Compile(node.VVValue())
	if err != nil {
		return c.addNodeToErrorTrace(err, node.VVToken())
	}
	names := node.VVNames()
	if len(names) > 255 {
		return c.addNodeToErrorTrace(fmt.Errorf("destructor does not support more than 255 names"), node.VVToken())
	}
	for keyName, newName := range node.VVKeyValueNames() {
		var key string
		if ss, ok := keyName.(*ast.StringLiteral); ok {
			key = ss.Value
		} else if ss, ok := keyName.(*ast.Identifier); ok {
			key = ss.Value
		}
		if c.importNestLevel == -1 {
			if existing, ok := c.symbolTable.LookupInCurrentBlockLevel(c.getName(newName.Value)); ok && (existing.Scope == GlobalScope || existing.Scope == LocalScope) {
				return c.addNodeToErrorTrace(fmt.Errorf("'%s' is already defined in current scope", newName.Value), node.VVToken())
			}
		}
		c.emit(code.OpConstant, c.addConstant(&object.Stringo{Value: key}))
		c.emit(code.OpGetMapKey)
		symbol, immutable := c.defineSymbolForVarValStatement(node, newName.Value)
		c.emitSetSymbolOpcode(symbol, immutable)
		c.emit(code.OpPop)
	}
	for i, name := range names {
		if c.importNestLevel == -1 {
			if existing, ok := c.symbolTable.LookupInCurrentBlockLevel(c.getName(name.Value)); ok && (existing.Scope == GlobalScope || existing.Scope == LocalScope) {
				return c.addNodeToErrorTrace(fmt.Errorf("'%s' is already defined in current scope", name.Value), node.VVToken())
			}
		}
		if node.VVIsListDestructor() {
			c.emit(code.OpGetListIndex, i)
		} else if node.VVIsMapDestructor() {
			c.emit(code.OpConstant, c.addConstant(&object.Stringo{Value: name.Value}))
			c.emit(code.OpGetMapKey)
		}
		symbol, immutable := c.defineSymbolForVarValStatement(node, name.Value)
		c.emitSetSymbolOpcode(symbol, immutable)
		if node.VVIsMapDestructor() {
			c.emit(code.OpPop)
		}
	}
	return nil
}

func (c *Compiler) defineSymbolForVarValStatement(node ast.VarValStatement, name string) (Symbol, bool) {
	var symbol Symbol
	immutable := node.IsValStatement()
	if fun, isFun := node.VVValue().(*ast.FunctionLiteral); isFun {
		source, ok := c.functionSources[fun]
		if !ok {
			source = fun.String()
		}
		helpStr, _ := createFunctionHelpAndDisplay(name, source, fun.Body.HelpStrTokens)
		symbol = c.symbolTable.DefineFun(c.getName(name), immutable, fun.Parameters, fun.ParameterExpressions, helpStr)
	} else {
		symbol = c.symbolTable.Define(c.getName(name), immutable)
	}
	return symbol, immutable
}

func hasDefaultParameters(parameterExpressions []ast.Expression) bool {
	for _, expression := range parameterExpressions {
		if expression != nil {
			return true
		}
	}
	return false
}

func createFunctionHelpAndDisplay(functionName, source string, helpStrTokens []string) (string, string) {
	if len(helpStrTokens) > 0 && helpStrTokens[0] == "core:ignore" {
		return "", source
	}
	explanation := ""
	if len(helpStrTokens) == 1 {
		explanation = helpStrTokens[0]
	} else if len(helpStrTokens) > 1 {
		explanation = strings.Join(helpStrTokens, "\n")
	}
	var b strings.Builder
	b.Grow(len(explanation) + len(functionName)*2 + len(source) + 64)
	b.WriteString(explanation)
	b.WriteString("\n\ntype(")
	b.WriteString(functionName)
	b.WriteString(") = '")
	b.WriteString(string(object.FUNCTION_OBJ))
	b.WriteString("'\ninspect(")
	b.WriteString(functionName)
	b.WriteString(") = '")
	start := b.Len()
	b.WriteString(source)
	b.WriteByte('\'')
	helpStr := b.String()
	return helpStr, helpStr[start : start+len(source)]
}

func (c *Compiler) emitSetSymbolOpcode(symbol Symbol, immutable bool) {
	var opcode code.Opcode
	switch symbol.Scope {
	case GlobalScope:
		if immutable {
			opcode = code.OpSetGlobalImm
		} else {
			opcode = code.OpSetGlobal
		}
	case LocalScope:
		if immutable {
			opcode = code.OpSetLocalImm
		} else {
			opcode = code.OpSetLocal
		}
	case FreeScope:
		opcode = code.OpSetFree
	}
	c.emit(opcode, symbol.Index)
}

func (c *Compiler) compileStringLiteral(node *ast.StringLiteral) error {
	var literal *object.Stringo
	if node.Value == object.USE_PARAM_STR {
		literal = object.USE_PARAM_STR_OBJ
	} else {
		literal = &object.Stringo{Value: node.Value}
	}
	origStrIndex := c.addConstant(literal)
	c.emit(code.OpConstant, origStrIndex)
	if len(node.InterpolationValues) != 0 {
		for i, interp := range node.InterpolationValues {
			err := c.Compile(interp)
			if err != nil {
				return c.addNodeToErrorTrace(err, node.Token)
			}
			s := node.OriginalInterpolationString[i]
			c.emit(code.OpConstant, c.addConstant(&object.Stringo{Value: s}))
		}
		c.emit(code.OpStringInterp, origStrIndex, len(node.InterpolationValues)*2)
	}
	return nil
}

type cachedModuleAST struct {
	modTime int64
	size    int64
	program *ast.Program
}

var moduleASTCache = struct {
	sync.RWMutex
	entries map[string]cachedModuleAST
}{entries: map[string]cachedModuleAST{}}

func loadCachedModuleAST(path string, info os.FileInfo) *ast.Program {
	if info == nil {
		return nil
	}
	moduleASTCache.RLock()
	entry, ok := moduleASTCache.entries[path]
	moduleASTCache.RUnlock()
	if !ok || entry.modTime != info.ModTime().UnixNano() || entry.size != info.Size() {
		return nil
	}
	return entry.program
}

func storeCachedModuleAST(path string, info os.FileInfo, program *ast.Program) {
	if info == nil || program == nil {
		return
	}
	moduleASTCache.Lock()
	moduleASTCache.entries[path] = cachedModuleAST{
		modTime: info.ModTime().UnixNano(),
		size:    info.Size(),
		program: program,
	}
	moduleASTCache.Unlock()
}
