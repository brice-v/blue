package compiler

import (
	"blue/ast"
	"blue/lexer"
	"blue/parser"
	"fmt"
)

// importDepScan collects the identifiers a piece of a module references. A
// selective import keeps the declaration bound to every requested name plus
// whatever those declarations reach transitively, so the scan is deliberately
// an over approximation: a local variable that happens to share a name with a
// top level declaration only ever causes an extra declaration to be kept.
type importDepScan struct {
	names    map[string]struct{}
	usesEval bool
}

func newImportDepScan() *importDepScan {
	return &importDepScan{names: map[string]struct{}{}}
}

func (s *importDepScan) walk(node ast.Node) {
	// Optional AST fields are frequently a typed nil pointer (for example an
	// if expression's alternative), which a plain nil check does not catch.
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Program:
		if n == nil {
			return
		}
		for _, statement := range n.Statements {
			s.walk(statement)
		}
	case *ast.BlockStatement:
		if n == nil {
			return
		}
		for _, statement := range n.Statements {
			s.walk(statement)
		}
	case *ast.ExpressionStatement:
		if n == nil {
			return
		}
		s.walk(n.Expression)
	case *ast.ImportStatement:
		if n == nil {
			return
		}
		// Imports are always kept, so nothing to collect here.
	case *ast.BreakStatement, *ast.ContinueStatement:
	case *ast.VarStatement:
		if n == nil {
			return
		}
		s.walkNames(n.Names, n.KeyValueNames)
		s.walk(n.Value)
	case *ast.ValStatement:
		if n == nil {
			return
		}
		s.walkNames(n.Names, n.KeyValueNames)
		s.walk(n.Value)
	case *ast.FunctionStatement:
		if n == nil {
			return
		}
		for _, e := range n.ParameterExpressions {
			s.walk(e)
		}
		s.walk(n.Body)
	case *ast.ReturnStatement:
		if n == nil {
			return
		}
		s.walk(n.ReturnValue)
	case *ast.TryCatchStatement:
		if n == nil {
			return
		}
		s.walk(n.TryBlock)
		s.walk(n.CatchBlock)
		s.walk(n.FinallyBlock)
	case *ast.ForStatement:
		if n == nil {
			return
		}
		s.walk(n.Condition)
		s.walk(n.Consequence)
		s.walk(n.Initializer)
		s.walk(n.PostExp)
		for _, setter := range n.IterableSetters {
			s.walk(setter)
		}
	case *ast.Identifier:
		if n == nil {
			return
		}
		s.names[n.Value] = struct{}{}
	case *ast.PrefixExpression:
		if n == nil {
			return
		}
		s.walk(n.Right)
	case *ast.PostfixExpression:
		if n == nil {
			return
		}
		s.walk(n.Left)
	case *ast.InfixExpression:
		if n == nil {
			return
		}
		s.walk(n.Left)
		s.walk(n.Right)
	case *ast.IfExpression:
		if n == nil {
			return
		}
		for _, condition := range n.Conditions {
			s.walk(condition)
		}
		for _, consequence := range n.Consequences {
			s.walk(consequence)
		}
		s.walk(n.Alternative)
	case *ast.MatchExpression:
		if n == nil {
			return
		}
		s.walk(n.OptionalValue)
		for _, conditions := range n.Conditions {
			for _, condition := range conditions {
				s.walk(condition)
			}
		}
		for _, consequence := range n.Consequences {
			s.walk(consequence)
		}
	case *ast.CallExpression:
		if n == nil {
			return
		}
		s.walk(n.Function)
		for _, arg := range n.Arguments {
			s.walk(arg)
		}
		for _, arg := range n.DefaultArguments {
			s.walk(arg)
		}
	case *ast.IndexExpression:
		if n == nil {
			return
		}
		s.walk(n.Left)
		s.walk(n.Index)
	case *ast.AssignmentExpression:
		if n == nil {
			return
		}
		s.walk(n.Left)
		s.walk(n.Value)
	case *ast.EvalExpression:
		if n == nil {
			return
		}
		s.usesEval = true
		s.walk(n.StrToEval)
	case *ast.SpawnExpression:
		if n == nil {
			return
		}
		for _, arg := range n.Arguments {
			s.walk(arg)
		}
	case *ast.DeferExpression:
		if n == nil {
			return
		}
		for _, arg := range n.Arguments {
			s.walk(arg)
		}
	case *ast.FunctionLiteral:
		if n == nil {
			return
		}
		for _, e := range n.ParameterExpressions {
			s.walk(e)
		}
		s.walk(n.Body)
	case *ast.StringLiteral:
		if n == nil {
			return
		}
		for _, e := range n.InterpolationValues {
			s.walk(e)
		}
	case *ast.ListLiteral:
		if n == nil {
			return
		}
		for _, e := range n.Elements {
			s.walk(e)
		}
	case *ast.SetLiteral:
		if n == nil {
			return
		}
		for _, e := range n.Elements {
			s.walk(e)
		}
	case *ast.MapLiteral:
		if n == nil {
			return
		}
		for key, value := range n.Pairs {
			s.walk(key)
			s.walk(value)
		}
	case *ast.StructLiteral:
		if n == nil {
			return
		}
		for _, value := range n.Values {
			s.walk(value)
		}
	case *ast.ListCompLiteral:
		if n == nil {
			return
		}
		if n.Body != nil || len(n.Clauses) > 0 {
			s.walkCompClauses(n.Clauses)
			s.walk(n.Body)
		} else {
			s.walkCompProgram(n.NonEvaluatedProgram)
		}
	case *ast.SetCompLiteral:
		if n == nil {
			return
		}
		if n.Value != nil || len(n.Clauses) > 0 {
			s.walkCompClauses(n.Clauses)
			s.walk(n.Value)
		} else {
			s.walkCompProgram(n.NonEvaluatedProgram)
		}
	case *ast.MapCompLiteral:
		if n == nil {
			return
		}
		if n.Key != nil || n.Value != nil || len(n.Clauses) > 0 {
			s.walkCompClauses(n.Clauses)
			s.walk(n.Key)
			s.walk(n.Value)
		} else {
			s.walkCompProgram(n.NonEvaluatedProgram)
		}
	default:
		// Literals, null, booleans, self, regex and exec strings reference
		// nothing that could be a top level declaration.
	}
}

func (s *importDepScan) walkNames(names []*ast.Identifier, keyValueNames map[ast.Expression]*ast.Identifier) {
	for _, name := range names {
		s.walk(name)
	}
	for _, name := range keyValueNames {
		s.walk(name)
	}
}

func (s *importDepScan) walkCompClauses(clauses []ast.CompClause) {
	for _, clause := range clauses {
		if clause.Initializer != nil {
			s.walk(clause.Initializer)
		}
		s.walk(clause.Condition)
		s.walk(clause.PostExpression)
		s.walk(clause.IfCondition)
	}
}

// walkCompProgram scans the deferred source of a list/set/map comprehension.
// The compiler parses that string at compile time, so a declaration referenced
// only from inside a comprehension still has to be kept. Parse failures are
// ignored here and reported later when the comprehension is actually compiled.
func (s *importDepScan) walkCompProgram(nonEvaluatedProgram string) {
	if nonEvaluatedProgram == "" {
		return
	}
	l := lexer.New(nonEvaluatedProgram, "<import-dep-scan>")
	p := parser.New(l)
	program := p.ParseProgram()
	if p.HasErrors() {
		return
	}
	s.walk(program)
}

// compileModuleForImportRoots compiles only the part of a module that a
// `from mod import {a, b}` needs. It keeps the declarations bound to the
// requested names, every top level declaration those reference transitively, and
// the module's top level imports and other non declaration statements so that
// module initialisation still runs.
//
// Modules that use eval are compiled in full: a dynamically built program can
// reach any name, which static analysis cannot see.
func (c *Compiler) compileModuleForImportRoots(program *ast.Program, roots []*ast.Identifier, modName string) error {
	wholeProgramScan := newImportDepScan()
	wholeProgramScan.walk(program)
	if wholeProgramScan.usesEval {
		return c.Compile(program)
	}

	declIndex := map[string]int{}
	for i, statement := range program.Statements {
		switch node := statement.(type) {
		case *ast.FunctionStatement:
			if node.Name != nil {
				declIndex[node.Name.Value] = i
			}
		case ast.VarValStatement:
			for _, name := range node.VVNames() {
				declIndex[name.Value] = i
			}
			for _, name := range node.VVKeyValueNames() {
				declIndex[name.Value] = i
			}
		}
	}

	needed := map[int]struct{}{}
	queue := []int{}
	for _, ident := range roots {
		index, ok := declIndex[ident.Value]
		if !ok {
			return fmt.Errorf("failed to import '%s' from '%s': no such top level declaration", ident.Value, modName)
		}
		queue = append(queue, index)
	}
	// Keep every statement that is not a declaration so the module body (imports
	// and initialisation code) still runs, and scan it like any other retained
	// statement so the declarations it uses come along too.
	for i, statement := range program.Statements {
		switch statement.(type) {
		case *ast.FunctionStatement, ast.VarValStatement:
		default:
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		index := queue[0]
		queue = queue[1:]
		if _, ok := needed[index]; ok {
			continue
		}
		needed[index] = struct{}{}
		deps := newImportDepScan()
		deps.walk(program.Statements[index])
		for name := range deps.names {
			if depIndex, ok := declIndex[name]; ok {
				if _, has := needed[depIndex]; !has {
					queue = append(queue, depIndex)
				}
			}
		}
	}

	filtered := make([]ast.Statement, 0, len(needed))
	for i, statement := range program.Statements {
		if _, ok := needed[i]; ok {
			filtered = append(filtered, statement)
		}
	}
	return c.Compile(&ast.Program{Statements: filtered, HelpStrTokens: program.HelpStrTokens})
}
