package compiler

import (
	"blue/ast"
	"blue/code"
	"blue/lexer"
	"blue/object"
	"blue/parser"
	"fmt"
	"strings"
	"testing"
)

func parse(input string) *ast.Program {
	l := lexer.New(input, "<test>")
	p := parser.New(l)
	return p.ParseProgram()
}

func testInstructions(expected []code.Instructions, actual code.Instructions) error {
	concatted := concatInstructions(expected)
	if len(actual) != len(concatted) {
		return fmt.Errorf("wrong instructions length.\nwant=%q\ngot =%q", concatted, actual)
	}
	for i, ins := range concatted {
		if actual[i] != ins {
			return fmt.Errorf("wrong instruction at %d.\nwant=%q\ngot =%q", i, concatted, actual)
		}
	}
	return nil
}

func concatInstructions(s []code.Instructions) code.Instructions {
	out := code.Instructions{}
	for _, ins := range s {
		out = append(out, ins...)
	}
	return out
}

func testConstants(t *testing.T, expected []any, actual []object.Object) error {
	if len(expected) != len(actual)-constOffset {
		return fmt.Errorf("wrong number of constants. got=%d, want=%d", len(actual), len(expected))
	}
	for i, constant := range expected {
		ii := i + constOffset
		switch constant := constant.(type) {
		case int:
			err := testIntegerObject(int64(constant), actual[ii])
			if err != nil {
				return fmt.Errorf("constant %d - testIntegerObject failed: %s", ii, err)
			}
		case uint64:
			err := testUIntegerObject(constant, actual[ii])
			if err != nil {
				return fmt.Errorf("constant %d - testUIntegerObject failed: %s", ii, err)
			}
		case []code.Instructions:
			fun, ok := actual[ii].(*object.CompiledFunction)
			if !ok {
				return fmt.Errorf("constant %d - not a function: %T", ii, actual[ii])
			}
			err := testInstructions(constant, fun.Instructions)
			if err != nil {
				return fmt.Errorf("constant %d - testInstructions failed: %s", ii, err)
			}
		}
	}
	return nil
}

func testIntegerObject(expected int64, actual object.Object) error {
	result, ok := actual.(*object.Integer)
	if !ok {
		return fmt.Errorf("object is not Integer. got=%T (%+v)", actual, actual)
	}
	if result.Value != expected {
		return fmt.Errorf("object has wrong value. got=%d, want=%d", result.Value, expected)
	}
	return nil
}

func testUIntegerObject(expected uint64, actual object.Object) error {
	result, ok := actual.(*object.UInteger)
	if !ok {
		return fmt.Errorf("object is not UInteger. got=%T (%+v)", actual, actual)
	}
	if result.Value != expected {
		return fmt.Errorf("object has wrong value. got=%d, want=%d", result.Value, expected)
	}
	return nil
}

type compilerTestCase struct {
	input                string
	expectedConstants    []any
	expectedInstructions []code.Instructions
}

var constOffset = len(object.OBJECT_CONSTANTS)

func TestIntegerArithmetic(t *testing.T) {
	tests := []compilerTestCase{
		{
			input:             "1 + 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpAdd),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1; 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpPop),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1 - 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpMinus),
				code.Make(code.OpPop),
			},
		},
		{
			input: "1 * 2", expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpStar),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "2 / 1",
			expectedConstants: []any{2, 1},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpDiv),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestBooleanExpressions(t *testing.T) {
	tests := []compilerTestCase{
		{
			input:             "true",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpTrue),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "false",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpFalse),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1 > 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpGreaterThan),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1 < 2",
			expectedConstants: []any{2, 1},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpGreaterThan),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1 == 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpEqual),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "1 != 2",
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpNotEqual),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "true == false",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpTrue),
				code.Make(code.OpFalse),
				code.Make(code.OpEqual),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "true != false",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpTrue),
				code.Make(code.OpFalse),
				code.Make(code.OpNotEqual),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func runCompilerTests(t *testing.T, tests []compilerTestCase) {
	t.Helper()
	for i, tt := range tests {
		program := parse(tt.input)
		compiler := New()
		err := compiler.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: tc %d %s", i, err)
		}
		bytecode := compiler.Bytecode()
		err = testInstructions(tt.expectedInstructions, bytecode.Instructions)
		if err != nil {
			t.Fatalf("testInstructions failed: tc %d %s", i, err)
		}
		err = testConstants(t, tt.expectedConstants, bytecode.Constants)
		if err != nil {
			t.Fatalf("testConstants failed: tc %d %s", i, err)
		}
	}
}

func TestConditionals(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `
			if (true) { 10 }; 3333;
			`,
			expectedConstants: []any{10, 3333},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpTrue),
				code.Make(code.OpJumpNotTruthy, 13),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpJump, 14),
				code.Make(code.OpNull),
				code.Make(code.OpPop),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			if (true) { 10 } else { 20 }; 3333;
			`,
			expectedConstants: []any{10, 20, 3333},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpTrue),
				code.Make(code.OpJumpNotTruthy, 13),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpJump, 16),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpPop),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			if (true) { } else { }; 3333;
			`,
			expectedConstants: []any{3333},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpTrue),
				code.Make(code.OpJumpNotTruthy, 11),
				code.Make(code.OpNull),
				code.Make(code.OpJump, 12),
				code.Make(code.OpNull),
				code.Make(code.OpPop),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestGlobalVarStatements(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `
			var one = 1;
			var two = 2;
			`,
			expectedConstants: []any{1, 2},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpSetGlobal, 1),
			},
		},
		{
			input: `
			var one = 1;
			one;
			`,
			expectedConstants: []any{1},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var one = 1;
			var two = one;
			two;
			`,
			expectedConstants: []any{1},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpSetGlobal, 1),
				code.Make(code.OpNode, 1),
				code.Make(code.OpGetGlobal, 1),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestMapLiterals(t *testing.T) {
	tests := []compilerTestCase{
		{
			input:             "{}",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpMap, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "{1: 2, 3: 4, 5: 6}",
			expectedConstants: []any{1, 2, 3, 4, 5, 6},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpConstant, constOffset+3),
				code.Make(code.OpConstant, constOffset+4),
				code.Make(code.OpConstant, constOffset+5),
				code.Make(code.OpMap, 6),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "{1: 2 + 3, 4: 5 * 6}",
			expectedConstants: []any{1, 2, 3, 4, 5, 6},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpNode, 1),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpAdd),
				code.Make(code.OpConstant, constOffset+3),
				code.Make(code.OpNode, 2),
				code.Make(code.OpConstant, constOffset+4),
				code.Make(code.OpConstant, constOffset+5),
				code.Make(code.OpStar),
				code.Make(code.OpMap, 4),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestListLiterals(t *testing.T) {
	tests := []compilerTestCase{
		{
			input:             "[]",
			expectedConstants: []any{},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpList, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "[1, 2, 3]",
			expectedConstants: []any{1, 2, 3},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpList, 3),
				code.Make(code.OpPop),
			},
		},
		{
			input:             "[1 + 2, 3 - 4, 5 * 6]",
			expectedConstants: []any{1, 2, 3, 4, 5, 6},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpAdd),
				code.Make(code.OpNode, 1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpConstant, constOffset+3),
				code.Make(code.OpMinus),
				code.Make(code.OpNode, 2),
				code.Make(code.OpConstant, constOffset+4),
				code.Make(code.OpConstant, constOffset+5),
				code.Make(code.OpStar),
				code.Make(code.OpList, 3),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestFunctions(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `fun() { return 5 + 10 }`,
			expectedConstants: []any{
				5,
				10,
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpConstant, constOffset+1),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+2, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `fun() { 5 + 10 }`, expectedConstants: []any{
				5,
				10,
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpConstant, constOffset+1),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+2, 0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestFunctionsWithoutReturnValue(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `fun() { }`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpReturn),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0, 0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestCompilerScopes(t *testing.T) {
	compiler := New()
	if compiler.scopeIndex != 0 {
		t.Errorf("scopeIndex wrong. got=%d, want=%d", compiler.scopeIndex, 0)
	}
	globalSymbolTable := compiler.symbolTable
	compiler.emit(code.OpStar)
	compiler.enterScope()
	if compiler.scopeIndex != 1 {
		t.Errorf("scopeIndex wrong. got=%d, want=%d", compiler.scopeIndex, 1)
	}
	compiler.emit(code.OpMinus)
	if len(compiler.scopes[compiler.scopeIndex].instructions) != 1 {
		t.Errorf("instructions length wrong. got=%d", len(compiler.scopes[compiler.scopeIndex].instructions))
	}
	last := compiler.scopes[compiler.scopeIndex].lastInstruction
	if last.Opcode != code.OpMinus {
		t.Errorf("lastInstruction.Opcode wrong. got=%d, want=%d", last.Opcode, code.OpMinus)
	}
	if compiler.symbolTable.Outer != globalSymbolTable {
		t.Errorf("compiler did not enclose symbolTable")
	}
	compiler.leaveScope()
	if compiler.scopeIndex != 0 {
		t.Errorf("scopeIndex wrong. got=%d, want=%d", compiler.scopeIndex, 0)
	}
	if compiler.symbolTable != globalSymbolTable {
		t.Errorf("compiler did not restore global symbol table")
	}
	if compiler.symbolTable.Outer != nil {
		t.Errorf("compiler modified global symbol table incorrectly")
	}
	compiler.emit(code.OpAdd)
	if len(compiler.scopes[compiler.scopeIndex].instructions) != 2 {
		t.Errorf("instructions length wrong. got=%d", len(compiler.scopes[compiler.scopeIndex].instructions))
	}
	last = compiler.scopes[compiler.scopeIndex].lastInstruction
	if last.Opcode != code.OpAdd {
		t.Errorf("lastInstruction.Opcode wrong. got=%d, want=%d", last.Opcode, code.OpAdd)
	}
	previous := compiler.scopes[compiler.scopeIndex].previousInstruction
	if previous.Opcode != code.OpStar {
		t.Errorf("previousInstruction.Opcode wrong. got=%d, want=%d", previous.Opcode, code.OpStar)
	}
}

func TestFunctionCalls(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `fun() { 24 }();`,
			expectedConstants: []any{
				24,
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+1, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpCall, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var noArg = fun() { 24 };
			noArg();
			`,
			expectedConstants: []any{
				24,
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+1, 0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpNode, 1),
				code.Make(code.OpCall, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var oneArg = fun(a) { };
			oneArg(24);
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpReturn),
				},
				24,
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0, 0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpNode, 1),
				code.Make(code.OpCall, 1),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var manyArg = fun(a, b, c) { };
			manyArg(24, 25, 26);
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpReturn),
				},
				24,
				25,
				26,
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0, 0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpConstant, constOffset+3),
				code.Make(code.OpNode, 1),
				code.Make(code.OpCall, 3),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var oneArg = fun(a) { a };oneArg(24);
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpReturnValue),
				},
				24,
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0, 0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 1),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpNode, 2),
				code.Make(code.OpCall, 1),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var manyArg = fun(a, b, c) { a; b; c };
			manyArg(24, 25, 26);
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpPop),
					code.Make(code.OpNode, 1),
					code.Make(code.OpGetLocal, 1),
					code.Make(code.OpPop),
					code.Make(code.OpNode, 2),
					code.Make(code.OpGetLocal, 2),
					code.Make(code.OpReturnValue),
				},
				24,
				25,
				26,
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0, 0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpNode, 3),
				code.Make(code.OpGetGlobal, 0),
				code.Make(code.OpConstant, constOffset+1),
				code.Make(code.OpConstant, constOffset+2),
				code.Make(code.OpConstant, constOffset+3),
				code.Make(code.OpNode, 4),
				code.Make(code.OpCall, 3),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestVarStatementScopes(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `
			var num = 55;
			fun() { num }
			`,
			expectedConstants: []any{
				55,
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpGetGlobal, 0),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpClosure, constOffset+1, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			fun() {
				var num = 55;
				num
			}
			`,
			expectedConstants: []any{
				55,
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpSetLocal, 0),
					code.Make(code.OpNode, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+1, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			fun() {
				var a = 55;
				var b = 77;
				a + b
			}
			`,
			expectedConstants: []any{
				55,
				77,
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+0),
					code.Make(code.OpSetLocal, 0),
					code.Make(code.OpConstant, constOffset+1),
					code.Make(code.OpSetLocal, 1),
					code.Make(code.OpNode, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpNode, 2),
					code.Make(code.OpGetLocal, 1),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+2, 0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestClosures(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `
			fun(a) {
				fun(b) {
					a + b
				}
			}
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpGetFree, 0),
					code.Make(code.OpNode, 2),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				}, []code.Instructions{
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpClosure, constOffset+0, 1),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+1, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			fun(a) {
				fun(b) {
					fun(c) {
						a + b + c
					}
				}
			};
			`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpNode, 2),
					code.Make(code.OpGetFree, 0),
					code.Make(code.OpNode, 3),
					code.Make(code.OpGetFree, 1),
					code.Make(code.OpAdd),
					code.Make(code.OpNode, 4),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				},
				[]code.Instructions{
					code.Make(code.OpGetFree, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpClosure, constOffset+0, 2),
					code.Make(code.OpReturnValue),
				},
				[]code.Instructions{
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpClosure, constOffset+1, 1),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+2, 0),
				code.Make(code.OpPop),
			},
		},
		{
			input: `
			var global = 55;
			fun() {
				var a = 66;
				fun() {
					var b = 77;
					fun() {
						var c = 88;
						global + a + b + c;
					}
				}
			}
			`,
			expectedConstants: []any{
				55,
				66,
				77,
				88,
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+3),
					code.Make(code.OpSetLocal, 0),
					code.Make(code.OpNode, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpNode, 2),
					code.Make(code.OpNode, 3),
					code.Make(code.OpGetGlobal, 0),
					code.Make(code.OpNode, 4),
					code.Make(code.OpGetFree, 0),
					code.Make(code.OpAdd),
					code.Make(code.OpNode, 5),
					code.Make(code.OpGetFree, 1),
					code.Make(code.OpAdd),
					code.Make(code.OpNode, 6),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpAdd),
					code.Make(code.OpReturnValue),
				},
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+2),
					code.Make(code.OpSetLocal, 0),
					code.Make(code.OpGetFree, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpClosure, constOffset+4, 2),
					code.Make(code.OpReturnValue),
				},
				[]code.Instructions{
					code.Make(code.OpConstant, constOffset+1),
					code.Make(code.OpSetLocal, 0),
					code.Make(code.OpGetLocal, 0),
					code.Make(code.OpClosure, constOffset+5, 1),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpSetGlobal, 0),
				code.Make(code.OpClosure, constOffset+6, 0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestBuiltins(t *testing.T) {
	tests := []compilerTestCase{
		{
			input: `
			len([]);
			push([], 1);
			`,
			expectedConstants: []any{1},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpNode, 0),
				code.Make(code.OpGetBuiltin, 0, 8),
				code.Make(code.OpList, 0),
				code.Make(code.OpNode, 1),
				code.Make(code.OpCall, 1),
				code.Make(code.OpPop),
				code.Make(code.OpNode, 2),
				code.Make(code.OpGetBuiltin, 0, 11),
				code.Make(code.OpList, 0),
				code.Make(code.OpConstant, constOffset+0),
				code.Make(code.OpNode, 3),
				code.Make(code.OpCall, 2),
				code.Make(code.OpPop),
			},
		},
		{
			input: `fun() { len([]) }`,
			expectedConstants: []any{
				[]code.Instructions{
					code.Make(code.OpNode, 0),
					code.Make(code.OpGetBuiltin, 0, 8),
					code.Make(code.OpList, 0),
					code.Make(code.OpNode, 1),
					code.Make(code.OpCall, 1),
					code.Make(code.OpReturnValue),
				},
			},
			expectedInstructions: []code.Instructions{
				code.Make(code.OpClosure, constOffset+0),
				code.Make(code.OpPop),
			},
		},
	}
	runCompilerTests(t, tests)
}

func TestDefineAllBuiltinSymbolsKeepsHelpLazy(t *testing.T) {
	st := NewSymbolTable()
	DefineAllBuiltinSymbols(st)
	sym, ok := st.Resolve("len")
	if !ok {
		t.Fatal("len builtin symbol not defined")
	}
	if sym.HelpStr != "" {
		t.Fatalf("len builtin eagerly formatted help: %q", sym.HelpStr)
	}
	if !sym.hasHelp() {
		t.Fatal("len builtin should report lazy help")
	}
	help := sym.GetHelp()
	if !strings.Contains(help, "`len` returns") || !strings.Contains(help, "type = 'BUILTIN'") {
		t.Fatalf("len GetHelp() = %q, want formatted builtin help", help)
	}
	custom := st.DefineBuiltin(0, "custom", 0, "custom help")
	if got := custom.GetHelp(); got != "custom help" {
		t.Fatalf("explicit builtin help = %q, want %q", got, "custom help")
	}
}
