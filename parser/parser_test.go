package parser

import (
	"blue/ast"
	"blue/lexer"
	"blue/token"
	"fmt"
	"github.com/shopspring/decimal"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// checkParserErrors prints out any and all error messages
// that happened after parsing otherwise it will return
// and the program will continue
func checkParserErrors(t *testing.T, p *Parser) {
	errors := p.ErrorMessages()
	if len(errors) == 0 {
		return
	}

	t.Errorf("parser has %d errors", len(errors))
	for _, msg := range errors {
		t.Errorf("parser error: %q", msg)
	}
	t.FailNow()
}

func TestVarStatements(t *testing.T) {
	input := `
	var x = 5;
	var y = 10;
	var foobar = 100;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if program == nil {
		t.Fatalf("ParseProgram() returned nil")
	}
	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements. got=%d", len(program.Statements))
	}

	tests := []struct {
		expectedIdentifier string
	}{
		{"x"},
		{"y"},
		{"foobar"},
	}
	for i, tt := range tests {
		stmt := program.Statements[i]
		if !testVarStatement(t, stmt, tt.expectedIdentifier) {
			return
		}
	}
}

func testVarStatement(t *testing.T, s ast.Statement, name string) bool {
	if s.TokenLiteral() != "var" {
		t.Errorf("s.TokenLiteral not `var`. got=%q", s.TokenLiteral())
		return false
	}

	varStmt, ok := s.(*ast.VarStatement)
	if !ok {
		t.Errorf("s not *ast.VarStatement. got=%T", s)
		return false
	}

	if varStmt.Names[0].Value != name {
		t.Errorf("varStmt.Names[0].Value not `%s`. got=%s", name, varStmt.Names[0].Value)
		return false
	}

	if varStmt.Names[0].TokenLiteral() != name {
		t.Errorf("s.Name not `%s`. got=%s", name, varStmt.Names[0])
		return false
	}

	return true
}

func TestValStatements(t *testing.T) {
	input := `
	val x = 5;
	val y = 10;
	val foobar = 100;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if program == nil {
		t.Fatalf("ParseProgram() returned nil")
	}
	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements. got=%d", len(program.Statements))
	}

	tests := []struct {
		expectedIdentifier string
	}{
		{"x"},
		{"y"},
		{"foobar"},
	}
	for i, tt := range tests {
		stmt := program.Statements[i]
		if !testValStatement(t, stmt, tt.expectedIdentifier) {
			return
		}
	}
}

func testValStatement(t *testing.T, s ast.Statement, name string) bool {
	if s.TokenLiteral() != "val" {
		t.Errorf("s.TokenLiteral not `val`. got=%q", s.TokenLiteral())
		return false
	}

	valStmt, ok := s.(*ast.ValStatement)
	if !ok {
		t.Errorf("s not *ast.ValStatement. got=%T", s)
		return false
	}

	if valStmt.Names[0].Value != name {
		t.Errorf("valStmt.Names[0].Value not `%s`. got=%s", name, valStmt.Names[0].Value)
		return false
	}

	if valStmt.Names[0].TokenLiteral() != name {
		t.Errorf("s.Name not `%s`. got=%s", name, valStmt.Names[0])
		return false
	}

	return true
}

func TestAssignmentExpression(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"x = 5", "x = 5"},
		{"y = true", "y = true"},
		{"foobar = y", "foobar = y"},
		{"[1, 2, 3][1] = 4", "([1, 2, 3][1]) = 4"},
		{`{"a": 1}["b"] = 2`, `({"a": 1}["b"]) = 2` + ""},
		{"x += 5", "x += 5"},
		{"y += true", "y += true"},
		{"foobar += y", "foobar += y"},
		{"[1, 2, 3][1] += 4", "([1, 2, 3][1]) += 4"},
		{`{"a": 1}["b"] += 2`, `({"a": 1}["b"]) += 2` + ""},
		{"x -= 5", "x -= 5"},
		{"y -= true", "y -= true"},
		{"foobar -= y", "foobar -= y"},
		{"[1, 2, 3][1] -= 4", "([1, 2, 3][1]) -= 4"},
		{`{"a": 1}["b"] -= 2`, `({"a": 1}["b"]) -= 2` + ""},
		{"x *= 5", "x *= 5"},
		{"y *= true", "y *= true"},
		{"foobar *= y", "foobar *= y"},
		{"[1, 2, 3][1] *= 4", "([1, 2, 3][1]) *= 4"},
		{`{"a": 1}["b"] *= 2`, `({"a": 1}["b"]) *= 2` + ""},
		{"x /= 5", "x /= 5"},
		{"y /= true", "y /= true"},
		{"foobar /= y", "foobar /= y"},
		{"[1, 2, 3][1] /= 4", "([1, 2, 3][1]) /= 4"},
		{`{"a": 1}["b"] /= 2`, `({"a": 1}["b"]) /= 2` + ""},
		{"x //= 5", "x //= 5"},
		{"y //= true", "y //= true"},
		{"foobar //= y", "foobar //= y"},
		{"[1, 2, 3][1] //= 4", "([1, 2, 3][1]) //= 4"},
		{`{"a": 1}["b"] //= 2`, `({"a": 1}["b"]) //= 2` + ""},
		{"x **= 5", "x **= 5"},
		{"y **= true", "y **= true"},
		{"foobar **= y", "foobar **= y"},
		{"[1, 2, 3][1] **= 4", "([1, 2, 3][1]) **= 4"},
		{`{"a": 1}["b"] **= 2`, `({"a": 1}["b"]) **= 2` + ""},
		{"x &= 5", "x &= 5"},
		{"y &= true", "y &= true"},
		{"foobar &= y", "foobar &= y"},
		{"[1, 2, 3][1] &= 4", "([1, 2, 3][1]) &= 4"},
		{`{"a": 1}["b"] &= 2`, `({"a": 1}["b"]) &= 2` + ""},
		{"x |= 5", "x |= 5"},
		{"y |= true", "y |= true"},
		{"foobar |= y", "foobar |= y"},
		{"[1, 2, 3][1] |= 4", "([1, 2, 3][1]) |= 4"},
		{`{"a": 1}["b"] |= 2`, `({"a": 1}["b"]) |= 2` + ""},
		{"x >>= 5", "x >>= 5"},
		{"y >>= true", "y >>= true"},
		{"foobar >>= y", "foobar >>= y"},
		{"[1, 2, 3][1] >>= 4", "([1, 2, 3][1]) >>= 4"},
		{`{"a": 1}["b"] >>= 2`, `({"a": 1}["b"]) >>= 2` + ""},
		{"x <<= 5", "x <<= 5"},
		{"y <<= true", "y <<= true"},
		{"foobar <<= y", "foobar <<= y"},
		{"[1, 2, 3][1] <<= 4", "([1, 2, 3][1]) <<= 4"},
		{`{"a": 1}["b"] <<= 2`, `({"a": 1}["b"]) <<= 2` + ""},
		{"x %= 5", "x %= 5"},
		{"y %= true", "y %= true"},
		{"foobar %= y", "foobar %= y"},
		{"[1, 2, 3][1] %= 4", "([1, 2, 3][1]) %= 4"},
		{`{"a": 1}["b"] %= 2`, `({"a": 1}["b"]) %= 2` + ""},
		{"x ^= 5", "x ^= 5"},
		{"y ^= true", "y ^= true"},
		{"foobar ^= y", "foobar ^= y"},
		{"[1, 2, 3][1] ^= 4", "([1, 2, 3][1]) ^= 4"},
		{`{"a": 1}["b"] ^= 2`, `({"a": 1}["b"]) ^= 2` + ""},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if tt.expected != program.String() {
			t.Errorf("tt.expected != program.String(). want=%q, got=%q", tt.expected, program.String())
		}
	}
}

func TestVarStatementsWithOtherAssignmentTokens(t *testing.T) {
	input := `
	var x += 1;
	var y -= 2;
	var z /= 3;
	var a //= 4;
	var b *= 5;
	var c **= 6;
	var d &= 7;
	var e |= 8;
	var g >>= 10;
	var h <<= 11;
	var i %= 12;
	var j ^= 13;
	`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if program == nil {
		t.Fatalf("ParseProgram() returned nil")
	}
	if len(program.Statements) != 12 {
		t.Fatalf("program.Statements does not contain 12 statements. got=%d", len(program.Statements))
	}

	tests := []struct {
		expectedIdentifier string
	}{
		{"x"},
		{"y"},
		{"z"},
		{"a"},
		{"b"},
		{"c"},
		{"d"},
		{"e"},
		{"g"},
		{"h"},
		{"i"},
		{"j"},
	}
	for i, tt := range tests {
		stmt := program.Statements[i]
		if !testVarStatement(t, stmt, tt.expectedIdentifier) {
			return
		}
	}
}

func TestReturnStatements(t *testing.T) {
	input := `return 5;
	return 10;
	return 999_12.1234;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements. got=%d", len(program.Statements))
	}

	for _, stmt := range program.Statements {
		returnStmt, ok := stmt.(*ast.ReturnStatement)
		if !ok {
			t.Errorf("stmt not *ast.ReturnStatement. got=%T", stmt)
			continue
		}
		if returnStmt.TokenLiteral() != "return" {
			t.Errorf("returnStmt.TokenLiteral() not `return` got `%q`", returnStmt.TokenLiteral())
		}
	}
}

func TestIdentifierExpressions(t *testing.T) {
	input := "foobar;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an *ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	ident, ok := stmt.Expression.(*ast.Identifier)
	if !ok {
		t.Fatalf("expression not *ast.Identifier. got=%T", stmt.Expression)
	}

	if ident.Value != "foobar" {
		t.Errorf("ident.Value not %s. got=%s", "foobar", ident.Value)
	}
	if ident.TokenLiteral() != "foobar" {
		t.Errorf("ident.TokenLiteral() not %s. got=%s", "foobar", ident.TokenLiteral())
	}
}

func TestIntegerLiteralExpression(t *testing.T) {
	input := "5_5;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.IntegerLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != 55 {
		t.Fatalf("literal.Value not %d. got %d", 55, literal.Value)
	}
}

func TestFloatLiteralExpression(t *testing.T) {
	input := "5.0_1;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.FloatLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.FloatLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != 5.01 {
		t.Fatalf("literal.Value not %f. got %f", 5.01, literal.Value)
	}
}

func TestFloatLiteralExpressionWithE(t *testing.T) {
	inputs := []struct {
		input    string
		expected float64
	}{
		{"5.0_1;", 5.01},
		{"2E-3", 2e-3},
		{"3.14e+2", 3.14e+2},
	}

	for _, tc := range inputs {
		l := lexer.New(tc.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if len(program.Statements) != 1 {
			t.Fatalf("program has wrong # of statements. got=%d, want=1", len(program.Statements))
		}
		stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
		}

		literal, ok := stmt.Expression.(*ast.FloatLiteral)
		if !ok {
			t.Fatalf("exp is not an *ast.FloatLiteral. got=%T", stmt.Expression)
		}
		if literal.Value != tc.expected {
			t.Fatalf("literal.Value not %f. got %f", tc.expected, literal.Value)
		}
	}
}

func TestHexLiteralExpression(t *testing.T) {
	input := "0x1234_1234;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.HexLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.HexLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != 0x12341234 {
		t.Fatalf("literal.Value not %x. got %x", 0x12341234, literal.Value)
	}

}

func TestOctalLiteralExpression(t *testing.T) {
	input := "0o777_111;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.OctalLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.OctalLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != 0777111 {
		t.Fatalf("literal.Value not %o. got %o", 0777111, literal.Value)
	}

}

func TestBinaryLiteralExpression(t *testing.T) {
	input := "0b1111_0000;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.BinaryLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.BinaryLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != 240 {
		t.Fatalf("literal.Value not %b. got %b", 240, literal.Value)
	}
}

func TestUIntLiteralExpression(t *testing.T) {
	input := "0u1234;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.UIntegerLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.UIntegerLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != uint64(1234) {
		t.Fatalf("literal.Value not %d. got %d", uint64(1234), literal.Value)
	}
}

func TestBigIntLiteralExpression(t *testing.T) {
	input := "2134n;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.BigIntegerLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.BigIntegerLiteral. got=%T", stmt.Expression)
	}
	bi := new(big.Int).SetInt64(2134)
	if !reflect.DeepEqual(literal.Value, bi) {
		t.Fatalf("literal.Value not %d. got %d", bi, literal.Value)
	}
}

func TestBigFloatLiteralExpression(t *testing.T) {
	input := "2134.1234n ;"
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.BigFloatLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.BigFloatLiteral. got=%T", stmt.Expression)
	}
	bf := decimal.NewFromFloat(2134.1234)
	if !reflect.DeepEqual(literal.Value, bf) {
		t.Fatalf("literal.Value not %d. got %d", bf, literal.Value)
	}
}

func TestParsingPrefixExpressions(t *testing.T) {
	prefixTests := []struct {
		input    string
		operator string
		value    any
	}{
		{"not 5;", "not", 5},
		{"-15;", "-", 15},
		{"~1;", "~", 1},
		{"not true;", "not", true},
	}

	for _, tt := range prefixTests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if len(program.Statements) != 1 {
			t.Fatalf("program.Statements does not contain %d statements. got=%d", 1, len(program.Statements))
		}

		stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
		}

		exp, ok := stmt.Expression.(*ast.PrefixExpression)
		if !ok {
			t.Fatalf("stmt is not an ast.PrefixExpression. got=%T", stmt.Expression)
		}
		if exp.Operator != tt.operator {
			t.Fatalf("exp.Operator is not `%s`. got `%s`", tt.operator, exp.Operator)
		}
		if !testLiteralExpression(t, exp.Right, tt.value) {
			return
		}
	}
}

func testIntegerLiteral(t *testing.T, il ast.Expression, value int64) bool {
	integ, ok := il.(*ast.IntegerLiteral)
	if !ok {
		t.Errorf("il not *ast.IntegerLiteral. got=%T", il)
		return false
	}
	if integ.Value != value {
		t.Errorf("integ.Value not %d. got=%d", value, integ.Value)
		return false
	}
	tokenLiteral := strings.ReplaceAll(integ.TokenLiteral(), "_", "")
	if tokenLiteral != fmt.Sprintf("%d", value) {
		t.Errorf("integ.TokenLiteral() not %d. got=%s", value, integ.TokenLiteral())
		return false
	}
	return true
}

func TestParsingInfixExpressions(t *testing.T) {
	infixTests := []struct {
		input      string
		leftValue  int64
		operator   string
		rightValue int64
	}{
		{"5 + 5;", 5, "+", 5},
		{"5 - 5;", 5, "-", 5},
		{"5 / 5;", 5, "/", 5},
		{"5 * 5;", 5, "*", 5},
		{"5 > 5;", 5, ">", 5},
		{"5 < 5;", 5, "<", 5},
		{"5 ^ 5;", 5, "^", 5},
		{"5 & 5;", 5, "&", 5},
		{"5 | 5;", 5, "|", 5},
		{"5 % 5;", 5, "%", 5},
		{"5 and 5;", 5, "and", 5},
		{"5 or 5;", 5, "or", 5},
		{"5 != 5;", 5, "!=", 5},
		{"5 <= 5;", 5, "<=", 5},
		{"5 >= 5;", 5, ">=", 5},
		{"5 // 5;", 5, "//", 5},
		{"5 == 5;", 5, "==", 5},
		{"5..5;", 5, "..", 5},
		{"5..<5;", 5, "..<", 5},
		{"5 in 5", 5, "in", 5},
	}
	for _, tt := range infixTests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if len(program.Statements) != 1 {
			t.Fatalf("program.Statements does not contain %d statements. got=%d", 1, len(program.Statements))
		}

		stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
		}

		exp, ok := stmt.Expression.(*ast.InfixExpression)
		if !ok {
			t.Fatalf("stmt is not an ast.InfixExpression. got=%T", stmt.Expression)
		}

		if !testInfixExpression(t, exp, tt.leftValue, tt.operator, tt.rightValue) {
			return
		}
		if !testInfixExpression(t, exp, tt.rightValue, tt.operator, tt.rightValue) {
			return
		}
	}
}

func TestOperatorPrecedenceParsing(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			"-a * b",
			"((-a) * b)",
		},
		{
			"not-a",
			"(not(-a))",
		},
		{
			"a + b + c",
			"((a + b) + c)",
		},
		{
			"a + b - c",
			"((a + b) - c)",
		},
		{
			"a * b * c",
			"((a * b) * c)",
		},
		{
			"a * b / c",
			"((a * b) / c)",
		},
		{
			"a + b / c",
			"(a + (b / c))",
		},
		{
			"a + b * c + d / e - f",
			"(((a + (b * c)) + (d / e)) - f)",
		},
		{
			"3 + 4; -5 * 5",
			"(3 + 4)\n((-5) * 5)",
		},
		{
			"5 > 4 == 3 < 4",
			"((5 > 4) == (3 < 4))",
		},
		{
			"5 < 4 != 3 > 4",
			"((5 < 4) != (3 > 4))",
		},
		{
			"5 >= 4 == 3 <= 4",
			"((5 >= 4) == (3 <= 4))",
		},
		{
			"5 <= 4 != 3 >= 4",
			"((5 <= 4) != (3 >= 4))",
		},
		{
			"3 + 4 * 5 == 3 * 1 + 4 * 5",
			"((3 + (4 * 5)) == ((3 * 1) + (4 * 5)))",
		},
		{
			"true",
			"true",
		},
		{
			"false",
			"false",
		},
		{
			"3 > 5 == false",
			"((3 > 5) == false)",
		},
		{
			"3 < 5 == true",
			"((3 < 5) == true)",
		},
		{
			"1 + (2 + 3) + 4",
			"((1 + (2 + 3)) + 4)",
		},
		{
			"(5 + 5) * 2",
			"((5 + 5) * 2)",
		},
		{
			"2 / (5 + 5)",
			"(2 / (5 + 5))",
		},
		{
			"(5 + 5) * 2 * (5 + 5)",
			"(((5 + 5) * 2) * (5 + 5))",
		},
		{
			"-(5 + 5)",
			"(-(5 + 5))",
		},
		{
			"not(true == true)",
			"(not(true == true))",
		},
		{
			"a + add(b * c) + d",
			"((a + add((b * c))) + d)",
		},
		{
			"add(a, b, 1, 2 * 3, 4 + 5, add(6, 7 * 8))",
			"add(a, b, 1, (2 * 3), (4 + 5), add(6, (7 * 8)))",
		},
		{
			"add(a + b + c * d / f + g)",
			"add((((a + b) + ((c * d) / f)) + g))",
		},
	}
	for i, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		actual := program.String()
		if actual != tt.expected {
			t.Errorf("[%d] expected=%q, got=%q", i, tt.expected, actual)
		}
	}
}

// testIdentifier is a helper expression to test for an identifier
func testIdentifier(t *testing.T, exp ast.Expression, value string) bool {
	ident, ok := exp.(*ast.Identifier)
	if !ok {
		t.Fatalf("exp not *ast.Identifier. got=%T", exp)
		return false
	}

	if ident.Value != value {
		t.Errorf("value not %s. got=%s", value, ident.Value)
		return false
	}

	if ident.TokenLiteral() != value {
		t.Errorf("ident.TokenLiteral() not %s. got=%s", value, ident.TokenLiteral())
		return false
	}
	return true
}

// testLiteralExpression switches on the expression type
// and tries to test a variety of literal tests (if they
// exist for the type)
func testLiteralExpression(
	t *testing.T,
	exp ast.Expression,
	expected any,
) bool {
	switch v := expected.(type) {
	case int:
		return testIntegerLiteral(t, exp, int64(v))
	case int64:
		return testIntegerLiteral(t, exp, v)
	case string:
		return testIdentifier(t, exp, v)
	case bool:
		return testBooleanLiteral(t, exp, v)
	}
	t.Errorf("type of exp not handled. got=%T", exp)
	return false
}

func testInfixExpression(
	t *testing.T,
	exp ast.Expression,
	left any,
	operator string,
	right any,
) bool {
	opExp, ok := exp.(*ast.InfixExpression)
	if !ok {
		t.Errorf("exp is not ast.OperatorExpression. got=%T(%s)", exp, exp)
		return false
	}

	if !testLiteralExpression(t, opExp.Left, left) {
		return false
	}

	if opExp.Operator != operator {
		t.Errorf("exp.Operator is not `%s`. got=%q", operator, opExp.Operator)
		return false
	}

	if !testLiteralExpression(t, opExp.Right, right) {
		return false
	}
	return true
}

func testBooleanLiteral(t *testing.T, exp ast.Expression, value bool) bool {
	bo, ok := exp.(*ast.Boolean)
	if !ok {
		t.Errorf("exp not *ast.Boolean. got=%T", exp)
		return false
	}

	if bo.Value != value {
		t.Errorf("bo.Value not %t. got=%t", value, bo.Value)
		return false
	}

	if bo.TokenLiteral() != fmt.Sprintf("%t", value) {
		t.Errorf("bo.TokenLiteral() not %t. got=%s", value, bo.TokenLiteral())
		return false
	}
	return true
}

func TestIfExpression(t *testing.T) {
	input := `if (x < y) { x }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d\n", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.ExpressionStatement. got=%T",
			program.Statements[0])
	}

	exp, ok := stmt.Expression.(*ast.IfExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.IfExpression. got=%T",
			stmt.Expression)
	}

	if !testInfixExpression(t, exp.Conditions[0], "x", "<", "y") {
		return
	}

	if len(exp.Consequences[0].Statements) != 1 {
		t.Errorf("consequence is not 1 statements. got=%d\n",
			len(exp.Consequences[0].Statements))
	}

	consequence, ok := exp.Consequences[0].Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("Statements[0] is not ast.ExpressionStatement. got=%T",
			exp.Consequences[0].Statements[0])
	}

	if !testIdentifier(t, consequence.Expression, "x") {
		return
	}

	if exp.Alternative != nil {
		t.Errorf("exp.Alternative.Statements was not nil. got=%+v", exp.Alternative)
	}
}

func TestIfElseExpression(t *testing.T) {
	input := `if (x < y) { x } else { y }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d\n",
			1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.ExpressionStatement. got=%T",
			program.Statements[0])
	}

	exp, ok := stmt.Expression.(*ast.IfExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.IfExpression. got=%T", stmt.Expression)
	}

	if !testInfixExpression(t, exp.Conditions[0], "x", "<", "y") {
		return
	}

	if len(exp.Consequences[0].Statements) != 1 {
		t.Errorf("consequence is not 1 statements. got=%d\n",
			len(exp.Consequences[0].Statements))
	}

	consequence, ok := exp.Consequences[0].Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("Statements[0] is not ast.ExpressionStatement. got=%T",
			exp.Consequences[0].Statements[0])
	}

	if !testIdentifier(t, consequence.Expression, "x") {
		return
	}

	if len(exp.Alternative.Statements) != 1 {
		t.Errorf("exp.Alternative.Statements does not contain 1 statements. got=%d\n",
			len(exp.Alternative.Statements))
	}

	alternative, ok := exp.Alternative.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("Statements[0] is not ast.ExpressionStatement. got=%T",
			exp.Alternative.Statements[0])
	}

	if !testIdentifier(t, alternative.Expression, "y") {
		return
	}
}

func TestFunctionLiteralParsing(t *testing.T) {
	input := `fun(x, y) { x + y; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Body does not contain %d statements. got=%d", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	function, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.FunctionLiteral. got=%T", stmt.Expression)
	}

	if len(function.Parameters) != 2 {
		t.Fatalf("function literal parameters wrong. want 2, got=%d", len(function.Parameters))
	}

	testLiteralExpression(t, function.Parameters[0], "x")
	testLiteralExpression(t, function.Parameters[1], "y")

	if len(function.Body.Statements) != 1 {
		t.Fatalf("function.Body.Statements does not have 1 statement. got=%d", len(function.Body.Statements))
	}

	bodyStmt, ok := function.Body.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("function body stmt is not ast.ExpressionStatement. got=%T", function.Body.Statements[0])
	}

	testInfixExpression(t, bodyStmt.Expression, "x", "+", "y")
}

func TestFunctionStatementParsing(t *testing.T) {
	input := `fun name(x, y) { x + y; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Body does not contain %d statements. got=%d", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.FunctionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.FunctionStatement. got=%T", program.Statements[0])
	}

	name := stmt.Name.String()
	if name != "name" {
		t.Fatalf("stmt.Name is not %s. got=%s", "name", stmt.Name.String())
	}

	if len(stmt.Parameters) != 2 {
		t.Fatalf("function literal parameters wrong. want 2, got=%d", len(stmt.Parameters))
	}

	testLiteralExpression(t, stmt.Parameters[0], "x")
	testLiteralExpression(t, stmt.Parameters[1], "y")

	if len(stmt.Body.Statements) != 1 {
		t.Fatalf("stmt.Body.Statements does not have 1 statement. got=%d", len(stmt.Body.Statements))
	}

	bodyStmt, ok := stmt.Body.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt body stmt is not ast.ExpressionStatement. got=%T", stmt.Body.Statements[0])
	}

	testInfixExpression(t, bodyStmt.Expression, "x", "+", "y")
}

func TestFunctionParameterParsing(t *testing.T) {
	tests := []struct {
		input          string
		expectedParams []string
	}{
		{input: "fun() {};", expectedParams: []string{}},
		{input: "fun(x) {};", expectedParams: []string{"x"}},
		{input: "fun(x, y, z) {};", expectedParams: []string{"x", "y", "z"}},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		function := stmt.Expression.(*ast.FunctionLiteral)

		if len(function.Parameters) != len(tt.expectedParams) {
			t.Errorf("length parameters wrong. want %d, got=%d\n", len(tt.expectedParams), len(function.Parameters))
		}

		for i, ident := range tt.expectedParams {
			testLiteralExpression(t, function.Parameters[i], ident)
		}
	}
}

func TestLambdaLiteralParsing(t *testing.T) {
	input := `|x, y| => { x + y; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Body does not contain %d statements. got=%d", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	function, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.FunctionLiteral. got=%T", stmt.Expression)
	}

	if len(function.Parameters) != 2 {
		t.Fatalf("function literal parameters wrong. want 2, got=%d", len(function.Parameters))
	}

	testLiteralExpression(t, function.Parameters[0], "x")
	testLiteralExpression(t, function.Parameters[1], "y")

	if len(function.Body.Statements) != 1 {
		t.Fatalf("function.Body.Statements does not have 1 statement. got=%d", len(function.Body.Statements))
	}

	bodyStmt, ok := function.Body.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("function body stmt is not ast.ExpressionStatement. got=%T", function.Body.Statements[0])
	}

	testInfixExpression(t, bodyStmt.Expression, "x", "+", "y")
}

func TestCallExpressionParsing(t *testing.T) {
	input := "add(1, 2 * 3, 4 + 5);"

	l := lexer.New(input, "<internal:test>")
	p := New(l)

	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d\n", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	exp, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.CallExpression. got=%T", stmt.Expression)
	}

	if !testIdentifier(t, exp.Function, "add") {
		return
	}

	if len(exp.Arguments) != 3 {
		t.Fatalf("wrong length of arguments. got=%d", len(exp.Arguments))
	}

	testLiteralExpression(t, exp.Arguments[0], 1)
	testInfixExpression(t, exp.Arguments[1], 2, "*", 3)
	testInfixExpression(t, exp.Arguments[2], 4, "+", 5)
}

func TestBrokenParsing(t *testing.T) {
	input := `fun abc(x) { x + y };  abc(4);`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)
	if len(program.Statements) != 2 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d\n", 2, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.FunctionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast.FunctionStatement. got=%T", program.Statements[0])
	}

	stmt2, ok := program.Statements[1].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt2 is not *ast.ExpressionStatement. got=%T", program.Statements[1])
	}

	name := stmt.Name.String()
	if name != "abc" {
		t.Fatalf("stmt.Name is not %s. got=%s", "abc", stmt.Name.String())
	}

	if len(stmt.Parameters) != 1 {
		t.Fatalf("function literal parameters wrong. want 1, got=%d", len(stmt.Parameters))
	}

	testLiteralExpression(t, stmt.Parameters[0], "x")

	if len(stmt.Body.Statements) != 1 {
		t.Fatalf("stmt.Body.Statements does not have 1 statement. got=%d", len(stmt.Body.Statements))
	}

	bodyStmt, ok := stmt.Body.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt body stmt is not ast.ExpressionStatement. got=%T", stmt.Body.Statements[0])
	}

	testInfixExpression(t, bodyStmt.Expression, "x", "+", "y")

	exp, ok := stmt2.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not ast.CallExpression. got=%T", stmt2.Expression)
	}

	if !testIdentifier(t, exp.Function, "abc") {
		return
	}

	if len(exp.Arguments) != 1 {
		t.Fatalf("wrong length of arguments. got=%d", len(exp.Arguments))
	}

	testLiteralExpression(t, exp.Arguments[0], 4)
}

func TestStringLiteralExpression(t *testing.T) {
	input := `"Hello #{world}";`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.StringLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != `Hello #{world}` {
		t.Fatalf("literal.Value not %s. got %s", `Hello #{world}`, literal.Value)
	}
	if len(literal.InterpolationValues) != 1 {
		t.Fatalf("literal.InterpolationValues not %d. got=%d", 1, len(literal.InterpolationValues))
	}
	ident, ok := literal.InterpolationValues[0].(*ast.Identifier)
	if !ok {
		t.Fatalf("literal.InterpolationValues[0] is not *ast.Identifier. got=%T", literal.InterpolationValues[0])
	}
	if ident.Value != "world" {
		t.Fatalf("ident.Literal is not %s. got %s", "world", ident.Value)
	}
}

func TestStringLiteralExpression1(t *testing.T) {
	input := `"Hello #{x + y}";`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.StringLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != `Hello #{x + y}` {
		t.Fatalf("literal.Value not %s. got %s", `Hello #{x + y}`, literal.Value)
	}
	if len(literal.InterpolationValues) != 1 {
		t.Fatalf("literal.InterpolationValues not %d. got=%d", 1, len(literal.InterpolationValues))
	}
	exp, ok := literal.InterpolationValues[0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("literal.InterpolationValues[0] is not *ast.InfixExpression. got=%T", literal.InterpolationValues[0])
	}
	if !testInfixExpression(t, exp, "x", "+", "y") {
		return
	}
}

func TestStringLiteralExpression2(t *testing.T) {
	input := `"Hello #{x + y}  #{world}";`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program does not have enough statements. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	literal, ok := stmt.Expression.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("exp is not an *ast.StringLiteral. got=%T", stmt.Expression)
	}
	if literal.Value != `Hello #{x + y}  #{world}` {
		t.Fatalf("literal.Value not %s. got %s", `Hello #{x + y}  #{world}`, literal.Value)
	}
	if len(literal.InterpolationValues) != 2 {
		t.Fatalf("literal.InterpolationValues not %d. got=%d", 2, len(literal.InterpolationValues))
	}
	exp, ok := literal.InterpolationValues[0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("literal.InterpolationValues[0] is not *ast.InfixExpression. got=%T", literal.InterpolationValues[0])
	}
	if !testInfixExpression(t, exp, "x", "+", "y") {
		return
	}
	exp1, ok := literal.InterpolationValues[1].(*ast.Identifier)
	if !ok {
		t.Fatalf("literal.InterpolationValues[1] is not an identifier. got=%T", literal.InterpolationValues[1])
	}
	if !testIdentifier(t, exp1, "world") {
		return
	}
}

func TestParsingListLiterals(t *testing.T) {
	input := "[1, 2 * 2, 3 + 3]"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not ast *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	list, ok := stmt.Expression.(*ast.ListLiteral)
	if !ok {
		t.Fatalf("exp not ast.ListLiteral. got=%T", stmt.Expression)
	}

	if len(list.Elements) != 3 {
		t.Fatalf("len(list.Elements) not 3. got=%d", len(list.Elements))
	}

	testIntegerLiteral(t, list.Elements[0], 1)
	testInfixExpression(t, list.Elements[1], 2, "*", 2)
	testInfixExpression(t, list.Elements[2], 3, "+", 3)
}

func TestParsingMapLiteralsStringKeys(t *testing.T) {
	input := `{"one": 1, "two": 2, "three": 3}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	if len(myMap.Pairs) != 3 {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}

	expected := map[string]int64{
		"one":   1,
		"two":   2,
		"three": 3,
	}

	for key, value := range myMap.Pairs {
		literal, ok := key.(*ast.StringLiteral)
		if !ok {
			t.Errorf("key is not ast.StringLiteral. got=%T", key)
		}

		expectedValue := expected[literal.StringWithoutQuotes()]

		testIntegerLiteral(t, value, expectedValue)
	}
}

func TestParsingMapLiteralsIdentifierKeys(t *testing.T) {
	input := "{one: 1, two: 2, three: 3}"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	if len(myMap.Pairs) != 3 {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}

	expected := map[string]int64{
		"one":   1,
		"two":   2,
		"three": 3,
	}

	for key, value := range myMap.Pairs {
		literal, ok := key.(*ast.Identifier)
		if !ok {
			t.Errorf("key is not ast.Identifier. got=%T", key)
		}

		expectedValue := expected[literal.String()]

		testIntegerLiteral(t, value, expectedValue)
	}
}

func TestParsingMapLiteralsBooleanKeys(t *testing.T) {
	input := `{true: 1, false: 2}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	expected := map[string]int64{
		"true":  1,
		"false": 2,
	}

	if len(myMap.Pairs) != len(expected) {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}

	for key, value := range myMap.Pairs {
		boolean, ok := key.(*ast.Boolean)
		if !ok {
			t.Errorf("key is not ast.BooleanLiteral. got=%T", key)
			continue
		}

		expectedValue := expected[boolean.String()]
		testIntegerLiteral(t, value, expectedValue)
	}
}

func TestParsingMapLiteralsIntegerKeys(t *testing.T) {
	input := `{1: 1, 2: 2, 3: 3}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	expected := map[string]int64{
		"1": 1,
		"2": 2,
		"3": 3,
	}

	if len(myMap.Pairs) != len(expected) {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}

	for key, value := range myMap.Pairs {
		integer, ok := key.(*ast.IntegerLiteral)
		if !ok {
			t.Errorf("key is not ast.IntegerLiteral. got=%T", key)
			continue
		}

		expectedValue := expected[integer.String()]

		testIntegerLiteral(t, value, expectedValue)
	}
}

func TestParsingEmptyMapLiteral(t *testing.T) {
	input := "{}"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	if len(myMap.Pairs) != 0 {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}
}

func TestParsingMapLiteralsWithExpressions(t *testing.T) {
	input := `{"one": 0 + 1, "two": 10 - 8, "three": 15 / 5}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myMap, ok := stmt.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("exp is not ast.MapLiteral. got=%T", stmt.Expression)
	}

	if len(myMap.Pairs) != 3 {
		t.Errorf("myMap.Pairs has wrong length. got=%d", len(myMap.Pairs))
	}

	tests := map[string]func(ast.Expression){
		"one": func(e ast.Expression) {
			testInfixExpression(t, e, 0, "+", 1)
		},
		"two": func(e ast.Expression) {
			testInfixExpression(t, e, 10, "-", 8)
		},
		"three": func(e ast.Expression) {
			testInfixExpression(t, e, 15, "/", 5)
		},
	}

	for key, value := range myMap.Pairs {
		literal, ok := key.(*ast.StringLiteral)
		if !ok {
			t.Errorf("key is not ast.StringLiteral. got=%T", key)
			continue
		}

		testFunc, ok := tests[literal.StringWithoutQuotes()]
		if !ok {
			t.Errorf("No test function for key %q found", literal.String())
			continue
		}

		testFunc(value)
	}
}

func TestParsingStructLiteralsIdentifierKeys(t *testing.T) {
	input := "@{one: 1, two: 2, three: 3}"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	myStruct, ok := stmt.Expression.(*ast.StructLiteral)
	if !ok {
		t.Fatalf("exp is not ast.StructLiteral. got=%T", stmt.Expression)
	}

	if len(myStruct.Fields) != 3 {
		t.Errorf("myStruct.Fields has wrong length. got=%d", len(myStruct.Fields))
	}

	expected := map[string]int64{
		"one":   1,
		"two":   2,
		"three": 3,
	}

	for i := range myStruct.Fields {
		expectedValue := expected[myStruct.Fields[i]]
		value := myStruct.Values[i]

		testIntegerLiteral(t, value, expectedValue)
	}
}

func TestParsingStructLiteralsIdentifierKeysWithDuplicateKeyError(t *testing.T) {
	input := "@{one: 1, two: 2, three: 3, one: 5}"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	_ = p.ParseProgram()
	if !p.HasErrors() {
		t.Fatalf("Expected at least one program parser error. got=%d", len(p.ErrorMessages()))
	}
	expected := "struct literal keys must be unique, current identifier one"
	error1 := p.ErrorMessages()[0]
	if expected != error1 {
		t.Fatalf("parser error message did not match expected.\ngot=%s\nwant=%s", error1, expected)
	}
}

func TestParsingIndexExpressions(t *testing.T) {
	input := "mylist[1_1 + 1_1]"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an *ast.ExpressionStatment. got=%T", program.Statements[0])
	}
	indexExp, ok := stmt.Expression.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("indxExp not *ast.IndexExpression. got=%T", stmt.Expression)
	}

	if !testIdentifier(t, indexExp.Left, "mylist") {
		return
	}

	if !testInfixExpression(t, indexExp.Index, 11, "+", 11) {
		return
	}
}

func TestParsingMemberAccessExpression(t *testing.T) {
	input := "test.foo"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not an *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	t.Logf("stmt: %#v", stmt)

	exp, ok := stmt.Expression.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("exp not *ast.IndexExpression. got=%T", stmt.Expression)
	}

	ident, ok := exp.Left.(*ast.Identifier)
	if !ok {
		t.Fatalf("exp.Left not *ast.Identifier. got=%T", stmt.Expression)
	}

	if !testIdentifier(t, ident, "test") {
		return
	}

	index, ok := exp.Index.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("exp.Index not *ast.StringLiteral. got=%T", stmt.Expression)
	}

	if index.Value != "foo" {
		t.Fatalf("index.Value != \"foo\"")
	}
}

func TestForStatement(t *testing.T) {
	input := `for (x < y) { var z = x + y; };`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d", 1, len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ForStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not *ast.ForStatement. got=%T", program.Statements[0])
	}

	if !testInfixExpression(t, stmt.Condition, "x", "<", "y") {
		return
	}

	if len(stmt.Consequence.Statements) != 1 {
		t.Fatalf("stmt.Consequence.Statements does not contain %d statements. got=%d", 1, len(stmt.Consequence.Statements))
	}

	cons, ok := stmt.Consequence.Statements[0].(*ast.VarStatement)
	if !ok {
		t.Fatalf("stmt.Consequence.Statements[0] is not *ast.VarStatement. got=%T", stmt.Consequence.Statements[0])
	}

	if !testVarStatement(t, cons, "z") {
		return
	}

}

func TestBrokenParsingOfFile(t *testing.T) {
	input := `import time
	import psutil
	
	fun handle_ws_realtime_cpus(ws) {
		var sub = pubsub.subscribe('/realtime/cpus');
		println("ws = #{ws}, sub = #{sub}")
		for (true) {
			val topic_msg = sub.recv();
			match topic_msg {
				{topic: '/realtime/cpus', msg: _} => {
					ws.send(topic_msg.msg);
				},
				_ => {
					println("exiting /realtime/cpus");
					sub.unsubscribe();
					return NULL;
				},
			}
		}
	}
	
	fun cpus() {
		val usage = psutil.cpu.percent();
		println("/cpus called: usage = #{usage}")
		usage.to_json()
	}
	
	fun realtime_cpus(ws) {
		println("/realtime/cpus called: ws=#{ws}");
		val y = spawn(handle_ws_realtime_cpus, [ws]);
		println(y);
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 5 {
		t.Fatalf("program.Statements does not contain %d statements. got=%d", 5, len(program.Statements))
	}
}

func TestMatchExpression(t *testing.T) {
	input := `match x {
		1 => { 10 },
		2 => { 20 },
		_ => { 0 },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("program.Statements[0] is not *ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	match, ok := stmt.Expression.(*ast.MatchExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.MatchExpression. got=%T", stmt.Expression)
	}

	if len(match.Conditions) != 3 {
		t.Fatalf("match.Conditions has wrong length. got=%d", len(match.Conditions))
	}

	if len(match.Consequences) != 3 {
		t.Fatalf("match.Consequences has wrong length. got=%d", len(match.Consequences))
	}

	integer, ok := match.Conditions[0][0].(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("match.Conditions[0][0] is not *ast.IntegerLiteral. got=%T", match.Conditions[0])
	}
	if integer.Value != 1 {
		t.Errorf("match.Conditions[0].Value not 1. got=%d", integer.Value)
	}
}

func TestMatchExpressionWithValue(t *testing.T) {
	input := `match {
		true => { 1 },
		false => { 0 },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	if match.OptionalValue != nil {
		t.Fatalf("match.OptionalValue should be nil for match without value")
	}
}

func TestMatchExpressionNoTrailingComma(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantConds int
		wantCons  int
	}{
		{
			name: "single arm, no trailing comma",
			input: `match 999 {
				1 => { "one" }
			}`,
			wantConds: 2,
			wantCons:  2,
		},
		{
			name: "single arm, trailing comma",
			input: `match 999 {
				1 => { "one" },
			}`,
			wantConds: 2,
			wantCons:  2,
		},
		{
			name: "multiple arms, no trailing comma on last",
			input: `match x {
				1 => { "one" },
				2 => { "two" }
			}`,
			wantConds: 3,
			wantCons:  3,
		},
		{
			name: "multiple arms, trailing comma on last",
			input: `match x {
				1 => { "one" },
				2 => { "two" },
			}`,
			wantConds: 3,
			wantCons:  3,
		},
		{
			name: "wildcard arm, no trailing comma",
			input: `match x {
				"hello" => { 1 },
				_ => { 0 }
			}`,
			wantConds: 2,
			wantCons:  2,
		},
		{
			name: "match without value, no trailing comma",
			input: `match {
				true => { 1 },
				false => { 0 }
			}`,
			wantConds: 3,
			wantCons:  3,
		},
		{
			name: "destructuring pattern, no trailing comma",
			input: `match obj {
				{name: "foo", _} => { 1 },
				_ => { 0 }
			}`,
			wantConds: 2,
			wantCons:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New(tt.input, "<internal:test>")
			p := New(l)
			program := p.ParseProgram()
			checkParserErrors(t, p)

			if len(program.Statements) != 1 {
				t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
			}

			stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
			if !ok {
				t.Fatalf("program.Statements[0] is not *ast.ExpressionStatement. got=%T", program.Statements[0])
			}

			match, ok := stmt.Expression.(*ast.MatchExpression)
			if !ok {
				t.Fatalf("stmt.Expression is not *ast.MatchExpression. got=%T", stmt.Expression)
			}

			if len(match.Conditions) != tt.wantConds {
				t.Errorf("match.Conditions has wrong length. got=%d, want=%d", len(match.Conditions), tt.wantConds)
			}

			if len(match.Consequences) != tt.wantCons {
				t.Errorf("match.Consequences has wrong length. got=%d, want=%d", len(match.Consequences), tt.wantCons)
			}
		})
	}
}

func TestFromImportStatement(t *testing.T) {
	tests := []struct {
		input          string
		expectedPath   string
		importAll      bool
		expectedIdents []string
	}{
		{`from foo import *`, "foo", true, nil},
		{`from abc import {hello, doSomething}`, "abc", false, []string{"hello", "doSomething"}},
		{`from a.b.c import {x}`, "a.b.c", false, []string{"x"}},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if len(program.Statements) != 1 {
			t.Fatalf("input=%q: program.Statements does not contain 1 statement. got=%d", tt.input, len(program.Statements))
		}

		importStmt, ok := program.Statements[0].(*ast.ImportStatement)
		if !ok {
			t.Fatalf("input=%q: statement is not *ast.ImportStatement. got=%T", tt.input, program.Statements[0])
		}

		if importStmt.Path.Value != tt.expectedPath {
			t.Errorf("input=%q: importStmt.Path.Value not %s. got=%s", tt.input, tt.expectedPath, importStmt.Path.Value)
		}

		if importStmt.ImportAll != tt.importAll {
			t.Errorf("input=%q: importStmt.ImportAll not %t. got=%t", tt.input, tt.importAll, importStmt.ImportAll)
		}

		if len(tt.expectedIdents) > 0 {
			if len(importStmt.IdentsToImport) != len(tt.expectedIdents) {
				t.Errorf("input=%q: IdentsToImport length wrong. got=%d, want=%d", tt.input, len(importStmt.IdentsToImport), len(tt.expectedIdents))
			} else {
				for i, ident := range importStmt.IdentsToImport {
					if ident.Value != tt.expectedIdents[i] {
						t.Errorf("input=%q: IdentsToImport[%d] not %s. got=%s", tt.input, i, tt.expectedIdents[i], ident.Value)
					}
				}
			}
		}
	}
}

func TestImportStatement(t *testing.T) {
	tests := []struct {
		input         string
		expectedPath  string
		expectedAlias string
	}{
		{`import foo`, "foo", ""},
		{`import foo as bar`, "foo", "bar"},
		{`import a.b.c as mymod`, "a.b.c", "mymod"},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		if len(program.Statements) != 1 {
			t.Fatalf("input=%q: program.Statements does not contain 1 statement. got=%d", tt.input, len(program.Statements))
		}

		importStmt, ok := program.Statements[0].(*ast.ImportStatement)
		if !ok {
			t.Fatalf("input=%q: statement is not *ast.ImportStatement. got=%T", tt.input, program.Statements[0])
		}

		if importStmt.Path.Value != tt.expectedPath {
			t.Errorf("input=%q: importStmt.Path.Value not %s. got=%s", tt.input, tt.expectedPath, importStmt.Path.Value)
		}

		if tt.expectedAlias != "" {
			if importStmt.Alias == nil {
				t.Errorf("input=%q: importStmt.Alias should not be nil", tt.input)
			} else if importStmt.Alias.Value != tt.expectedAlias {
				t.Errorf("input=%q: importStmt.Alias.Value not %s. got=%s", tt.input, tt.expectedAlias, importStmt.Alias.Value)
			}
		}
	}
}

func TestTryCatchFinally(t *testing.T) {
	input := `try { x } catch (e) { y } finally { z }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	tryCatch, ok := program.Statements[0].(*ast.TryCatchStatement)
	if !ok {
		t.Fatalf("statement is not *ast.TryCatchStatement. got=%T", program.Statements[0])
	}

	if tryCatch.TryBlock == nil {
		t.Fatalf("tryCatch.TryBlock should not be nil")
	}
	if tryCatch.CatchIdentifier == nil {
		t.Fatalf("tryCatch.CatchIdentifier should not be nil")
	}
	if tryCatch.CatchIdentifier.Value != "e" {
		t.Errorf("tryCatch.CatchIdentifier.Value not e. got=%s", tryCatch.CatchIdentifier.Value)
	}
	if tryCatch.CatchBlock == nil {
		t.Fatalf("tryCatch.CatchBlock should not be nil")
	}
	if tryCatch.FinallyBlock == nil {
		t.Fatalf("tryCatch.FinallyBlock should not be nil")
	}
}

func TestTryCatchWithoutFinally(t *testing.T) {
	input := `try { x } catch (e) { y }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	tryCatch := program.Statements[0].(*ast.TryCatchStatement)
	if tryCatch.FinallyBlock != nil {
		t.Fatalf("tryCatch.FinallyBlock should be nil")
	}
}

func TestTryFinallyWithoutCatch(t *testing.T) {
	input := `try { x } finally { z }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	tryCatch := program.Statements[0].(*ast.TryCatchStatement)
	if tryCatch.CatchIdentifier != nil {
		t.Fatalf("tryCatch.CatchIdentifier should be nil")
	}
	if tryCatch.CatchBlock != nil {
		t.Fatalf("tryCatch.CatchBlock should be nil")
	}
	if tryCatch.FinallyBlock == nil {
		t.Fatalf("tryCatch.FinallyBlock should not be nil")
	}
}

func TestForStatementWithVar(t *testing.T) {
	input := `for (var i = 0; i < 10; i += 1) { x }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	forStmt, ok := program.Statements[0].(*ast.ForStatement)
	if !ok {
		t.Fatalf("statement is not *ast.ForStatement. got=%T", program.Statements[0])
	}

	if !forStmt.UsesVar {
		t.Fatalf("forStmt.UsesVar should be true")
	}

	if forStmt.Initializer == nil {
		t.Fatalf("forStmt.Initializer should not be nil")
	}

	if forStmt.PostExp == nil {
		t.Fatalf("forStmt.PostExp should not be nil")
	}
}

func TestBreakStatement(t *testing.T) {
	input := `for (true) { break; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	forStmt := program.Statements[0].(*ast.ForStatement)
	if len(forStmt.Consequence.Statements) != 1 {
		t.Fatalf("forStmt.Consequence.Statements does not contain 1 statement. got=%d", len(forStmt.Consequence.Statements))
	}

	breakStmt, ok := forStmt.Consequence.Statements[0].(*ast.BreakStatement)
	if !ok {
		t.Fatalf("statement is not *ast.BreakStatement. got=%T", forStmt.Consequence.Statements[0])
	}
	if breakStmt.TokenLiteral() != "break" {
		t.Errorf("breakStmt.TokenLiteral() not break. got=%s", breakStmt.TokenLiteral())
	}
}

func TestContinueStatement(t *testing.T) {
	input := `for (true) { continue; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	forStmt := program.Statements[0].(*ast.ForStatement)
	continueStmt := forStmt.Consequence.Statements[0].(*ast.ContinueStatement)
	if continueStmt.TokenLiteral() != "continue" {
		t.Errorf("continueStmt.TokenLiteral() not continue. got=%s", continueStmt.TokenLiteral())
	}
}

func TestSpawnExpression(t *testing.T) {
	input := `spawn(foo, [1, 2]);`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	spawn, ok := stmt.Expression.(*ast.SpawnExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.SpawnExpression. got=%T", stmt.Expression)
	}

	if len(spawn.Arguments) != 2 {
		t.Fatalf("spawn.Arguments has wrong length. got=%d", len(spawn.Arguments))
	}
}

func TestDeferExpression(t *testing.T) {
	input := `defer(foo());`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	deferExpr, ok := stmt.Expression.(*ast.DeferExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.DeferExpression. got=%T", stmt.Expression)
	}

	if len(deferExpr.Arguments) != 1 {
		t.Fatalf("deferExpr.Arguments has wrong length. got=%d", len(deferExpr.Arguments))
	}
}

func TestSelfExpression(t *testing.T) {
	input := `self();`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	self, ok := stmt.Expression.(*ast.SelfExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.SelfExpression. got=%T", stmt.Expression)
	}
	if self.TokenLiteral() != "self" {
		t.Errorf("self.TokenLiteral() not self. got=%s", self.TokenLiteral())
	}
}

func TestEvalExpression(t *testing.T) {
	input := `eval("x + 1");`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	evalExpr, ok := stmt.Expression.(*ast.EvalExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.EvalExpression. got=%T", stmt.Expression)
	}

	if evalExpr.StrToEval == nil {
		t.Fatalf("evalExpr.StrToEval should not be nil")
	}

	strLit, ok := evalExpr.StrToEval.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("evalExpr.StrToEval is not *ast.StringLiteral. got=%T", evalExpr.StrToEval)
	}
	if strLit.Value != "x + 1" {
		t.Errorf("evalExpr.StrToEval.Value not x + 1. got=%s", strLit.Value)
	}
}

func TestRegexLiteral(t *testing.T) {
	input := `r/^[a-z]+$/;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	regex, ok := stmt.Expression.(*ast.RegexLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.RegexLiteral. got=%T", stmt.Expression)
	}
	if regex.Value != "^[a-z]+$" {
		t.Errorf("regex.Value not ^[a-z]+$. got=%s", regex.Value)
	}
}

func TestRegexLiteralWithFlags(t *testing.T) {
	input := `r/^[a-z]+$/igm;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	regex, ok := stmt.Expression.(*ast.RegexLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.RegexLiteral. got=%T", stmt.Expression)
	}
	if regex.Value != "^[a-z]+$" {
		t.Errorf("regex.Value not ^[a-z]+$. got=%s", regex.Value)
	}
	if regex.Flags != "igm" {
		t.Errorf("regex.Flags not igm. got=%s", regex.Flags)
	}
}

func TestByteStringLiteral(t *testing.T) {
	tests := []struct {
		input         string
		expectedValue string
		expectedType  token.Type
	}{
		{`b"hello";`, "hello", token.BYTE_STRING_DOUBLE_QUOTE},
		{`b'hello';`, "hello", token.BYTE_STRING_SINGLE_QUOTE},
		{`b"";`, "", token.BYTE_STRING_DOUBLE_QUOTE},
		{`b'';`, "", token.BYTE_STRING_SINGLE_QUOTE},
		{`b"\x10";`, "\x10", token.BYTE_STRING_DOUBLE_QUOTE},
		{`b'quote"inside';`, `quote"inside`, token.BYTE_STRING_SINGLE_QUOTE},
		{`b"quote'inside";`, "quote'inside", token.BYTE_STRING_DOUBLE_QUOTE},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		bsl, ok := stmt.Expression.(*ast.ByteStringLiteral)
		if !ok {
			t.Fatalf("%s: stmt.Expression is not *ast.ByteStringLiteral. got=%T", tt.input, stmt.Expression)
		}
		if bsl.Value != tt.expectedValue {
			t.Errorf("%s: ByteStringLiteral.Value not %q. got=%q", tt.input, tt.expectedValue, bsl.Value)
		}
		if bsl.Token.Type != tt.expectedType {
			t.Errorf("%s: ByteStringLiteral.Token.Type not %q. got=%q", tt.input, tt.expectedType, bsl.Token.Type)
		}
	}
}

// A byte string is a value like any other literal, so it has to be usable
// everywhere an expression is: assigned, passed along, nested in collections.
func TestByteStringLiteralInExpressions(t *testing.T) {
	input := `val x = b"a";[b"b", b'c'];{"k": b"d"};`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	assign, ok := program.Statements[0].(*ast.ValStatement)
	if !ok {
		t.Fatalf("statement 0 is not *ast.ValStatement. got=%T", program.Statements[0])
	}
	if bsl, ok := assign.Value.(*ast.ByteStringLiteral); !ok || bsl.Value != "a" {
		t.Fatalf("assignment value is not a *ast.ByteStringLiteral of %q. got=%T", "a", assign.Value)
	}

	list, ok := program.Statements[1].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 1 is not *ast.ExpressionStatement. got=%T", program.Statements[1])
	}
	listLit, ok := list.Expression.(*ast.ListLiteral)
	if !ok {
		t.Fatalf("statement 1 is not *ast.ListLiteral. got=%T", list.Expression)
	}
	if len(listLit.Elements) != 2 {
		t.Fatalf("list has wrong length. got=%d", len(listLit.Elements))
	}
	for i, want := range []string{"b", "c"} {
		bsl, ok := listLit.Elements[i].(*ast.ByteStringLiteral)
		if !ok {
			t.Fatalf("element %d is not *ast.ByteStringLiteral. got=%T", i, listLit.Elements[i])
		}
		if bsl.Value != want {
			t.Errorf("element %d value not %q. got=%q", i, want, bsl.Value)
		}
	}

	hash, ok := program.Statements[2].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 2 is not *ast.ExpressionStatement. got=%T", program.Statements[2])
	}
	hashLit, ok := hash.Expression.(*ast.MapLiteral)
	if !ok {
		t.Fatalf("statement 2 is not *ast.MapLiteral. got=%T", hash.Expression)
	}
	if len(hashLit.Pairs) != 1 {
		t.Fatalf("hash has wrong length. got=%d", len(hashLit.Pairs))
	}
	for k, v := range hashLit.Pairs {
		if key, ok := k.(*ast.StringLiteral); !ok || key.Value != "k" {
			t.Errorf("hash key is not the string literal %q. got=%T", "k", k)
		}
		if val, ok := v.(*ast.ByteStringLiteral); !ok || val.Value != "d" {
			t.Errorf("hash value is not a *ast.ByteStringLiteral of %q. got=%T", "d", v)
		}
	}
}

func TestSetLiteral(t *testing.T) {
	input := `{1, 2, 3}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	set, ok := stmt.Expression.(*ast.SetLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.SetLiteral. got=%T", stmt.Expression)
	}

	if len(set.Elements) != 3 {
		t.Fatalf("set.Elements has wrong length. got=%d", len(set.Elements))
	}

	testIntegerLiteral(t, set.Elements[0], 1)
	testIntegerLiteral(t, set.Elements[1], 2)
	testIntegerLiteral(t, set.Elements[2], 3)
}

func TestSetLiteralSingleElement(t *testing.T) {
	input := `{1}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	set := stmt.Expression.(*ast.SetLiteral)

	if len(set.Elements) != 1 {
		t.Fatalf("set.Elements has wrong length. got=%d", len(set.Elements))
	}
}

func TestSetLiteralWithExpression(t *testing.T) {
	input := `{1 + 2, 3 * 4}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	set := stmt.Expression.(*ast.SetLiteral)

	if len(set.Elements) != 2 {
		t.Fatalf("set.Elements has wrong length. got=%d", len(set.Elements))
	}

	infix, ok := set.Elements[0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("set.Elements[0] is not *ast.InfixExpression. got=%T", set.Elements[0])
	}
	if infix.Operator != "+" {
		t.Errorf("set.Elements[0].Operator not +. got=%s", infix.Operator)
	}
}

func TestMapComprehension(t *testing.T) {
	input := `{n: n*2 for (n in 1..4)}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	mapComp, ok := stmt.Expression.(*ast.MapCompLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.MapCompLiteral. got=%T", stmt.Expression)
	}

	if mapComp.NonEvaluatedProgram == "" {
		t.Fatalf("mapComp.NonEvaluatedProgram should not be empty")
	}
}

func TestMapComprehensionWithIf(t *testing.T) {
	input := `{n: n**2 for (n in 0..8) if (n % 2 == 0)}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	mapComp := stmt.Expression.(*ast.MapCompLiteral)

	if mapComp.NonEvaluatedProgram == "" {
		t.Fatalf("mapComp.NonEvaluatedProgram should not be empty")
	}
}

func TestSetComprehension(t *testing.T) {
	input := `{x for (x in 1..10)}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	setComp, ok := stmt.Expression.(*ast.SetCompLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.SetCompLiteral. got=%T", stmt.Expression)
	}

	if setComp.NonEvaluatedProgram == "" {
		t.Fatalf("setComp.NonEvaluatedProgram should not be empty")
	}
}

func TestSetComprehensionWithIf(t *testing.T) {
	input := `{x for (x in 1..10) if (x % 2 == 0)}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	setComp := stmt.Expression.(*ast.SetCompLiteral)

	if setComp.NonEvaluatedProgram == "" {
		t.Fatalf("setComp.NonEvaluatedProgram should not be empty")
	}
}

func TestNestedListComprehensionStringRoundTrips(t *testing.T) {
	input := `[[j for (j in 1..i)] for (i in 1..3)]`

	p := New(lexer.New(input, "<internal:test>"))
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	outer, ok := stmt.Expression.(*ast.ListCompLiteral)
	if !ok {
		t.Fatalf("expression is not *ast.ListCompLiteral. got=%T", stmt.Expression)
	}
	if outer.Source == "" {
		t.Fatal("nested comprehension has no Source")
	}

	// Rendering the outer comprehension must produce source that parses back
	// into a comprehension. Before Source existed it rendered the desugared
	// statement program, which is not valid in expression position.
	reparser := New(lexer.New(outer.String(), "<internal:test>"))
	reparsed := reparser.ParseProgram()
	checkParserErrors(t, reparser)

	reStmt, ok := reparsed.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("reparsed statement is not *ast.ExpressionStatement. got=%T", reparsed.Statements[0])
	}
	if _, ok := reStmt.Expression.(*ast.ListCompLiteral); !ok {
		t.Fatalf("rendered comprehension did not parse back into a comprehension. got=%T", reStmt.Expression)
	}
}

func TestMalformedComprehensionsReportErrorsWithoutPanicking(t *testing.T) {
	cases := []string{
		`[0for`,
		`{0:1for`,
		`{0for`,
		`[? for x in y]`,
		`{? : 1 for x in y}`,
		`{? for x in y}`,
	}
	for _, input := range cases {
		for _, stopAfterFirst := range []bool{false, true} {
			mode := "all-errors"
			var p *Parser
			l := lexer.New(input, "<internal:test>")
			if stopAfterFirst {
				mode = "stop-after-first"
				p = NewWithStopAfterFirst(l)
			} else {
				p = New(l)
			}
			t.Run(input+" ("+mode+")", func(t *testing.T) {
				p.ParseProgram()
				if !p.HasErrors() {
					t.Errorf("%q: expected parser errors, got none", input)
				}
			})
		}
	}
}

func TestElseIfChain(t *testing.T) {
	input := `if (x < y) { x } else if (x == y) { y } else { z }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	ifExpr := stmt.Expression.(*ast.IfExpression)

	if len(ifExpr.Conditions) != 2 {
		t.Fatalf("ifExpr.Conditions has wrong length. got=%d", len(ifExpr.Conditions))
	}

	if len(ifExpr.Consequences) != 2 {
		t.Fatalf("ifExpr.Consequences has wrong length. got=%d", len(ifExpr.Consequences))
	}

	if ifExpr.Alternative == nil {
		t.Fatalf("ifExpr.Alternative should not be nil")
	}
}

func TestElseIfWithoutElse(t *testing.T) {
	input := `if (x < y) { x } else if (x == y) { y }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	ifExpr := stmt.Expression.(*ast.IfExpression)

	if len(ifExpr.Conditions) != 2 {
		t.Fatalf("ifExpr.Conditions has wrong length. got=%d", len(ifExpr.Conditions))
	}

	if ifExpr.Alternative != nil {
		t.Fatalf("ifExpr.Alternative should be nil")
	}
}

func TestMultipleIfElseChains(t *testing.T) {
	input := `if (a) { 1 } else if (b) { 2 } else if (c) { 3 } else { 4 }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	ifExpr := stmt.Expression.(*ast.IfExpression)

	if len(ifExpr.Conditions) != 3 {
		t.Fatalf("ifExpr.Conditions has wrong length. got=%d", len(ifExpr.Conditions))
	}

	if len(ifExpr.Consequences) != 3 {
		t.Fatalf("ifExpr.Consequences has wrong length. got=%d", len(ifExpr.Consequences))
	}

	if ifExpr.Alternative == nil {
		t.Fatalf("ifExpr.Alternative should not be nil")
	}
}

func TestFunctionStatement(t *testing.T) {
	input := `fun add(x, y) { x + y; };`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	funcStmt, ok := program.Statements[0].(*ast.FunctionStatement)
	if !ok {
		t.Fatalf("statement is not *ast.FunctionStatement. got=%T", program.Statements[0])
	}

	if funcStmt.Name.Value != "add" {
		t.Errorf("funcStmt.Name.Value not add. got=%s", funcStmt.Name.Value)
	}

	if len(funcStmt.Parameters) != 2 {
		t.Fatalf("funcStmt.Parameters has wrong length. got=%d", len(funcStmt.Parameters))
	}

	if funcStmt.Body == nil {
		t.Fatalf("funcStmt.Body should not be nil")
	}
}

func TestFunctionStatementWithDefaultParams(t *testing.T) {
	input := `fun add(x=1, y=2) { x + y; };`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	funcStmt := program.Statements[0].(*ast.FunctionStatement)

	if len(funcStmt.Parameters) != 2 {
		t.Fatalf("funcStmt.Parameters has wrong length. got=%d", len(funcStmt.Parameters))
	}

	if len(funcStmt.ParameterExpressions) != 2 {
		t.Fatalf("funcStmt.ParameterExpressions has wrong length. got=%d", len(funcStmt.ParameterExpressions))
	}

	if funcStmt.ParameterExpressions[0] == nil {
		t.Fatalf("funcStmt.ParameterExpressions[0] should not be nil")
	}
}

func TestDestructuringMapPattern(t *testing.T) {
	input := `var {a, b} = obj;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}

	varStmt, ok := program.Statements[0].(*ast.VarStatement)
	if !ok {
		t.Fatalf("statement is not *ast.VarStatement. got=%T", program.Statements[0])
	}

	if len(varStmt.Names) != 2 {
		t.Fatalf("varStmt.Names has wrong length. got=%d", len(varStmt.Names))
	}
}

func TestDestructuringListPattern(t *testing.T) {
	input := `var [a, b] = list;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	varStmt := program.Statements[0].(*ast.VarStatement)

	if len(varStmt.Names) != 2 {
		t.Fatalf("varStmt.Names has wrong length. got=%d", len(varStmt.Names))
	}
}

func TestStringInterpolationExpression(t *testing.T) {
	input := `"Hello #{x + y} world"`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	strLit, ok := stmt.Expression.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.StringLiteral. got=%T", stmt.Expression)
	}

	if len(strLit.InterpolationValues) != 1 {
		t.Fatalf("strLit.InterpolationValues has wrong length. got=%d", len(strLit.InterpolationValues))
	}

	infix, ok := strLit.InterpolationValues[0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("strLit.InterpolationValues[0] is not *ast.InfixExpression. got=%T", strLit.InterpolationValues[0])
	}

	if infix.Operator != "+" {
		t.Errorf("infix.Operator not +. got=%s", infix.Operator)
	}
}

func TestStringInterpolationMultiple(t *testing.T) {
	input := `"#{a} #{b} #{c}"`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	strLit := stmt.Expression.(*ast.StringLiteral)

	if len(strLit.InterpolationValues) != 3 {
		t.Fatalf("strLit.InterpolationValues has wrong length. got=%d", len(strLit.InterpolationValues))
	}
}

func TestNoPrefixParseFunError(t *testing.T) {
	input := `@not_valid;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	p.ParseProgram()

	if !p.HasErrors() {
		t.Fatalf("expected parser errors for @ token, got none")
	}

	found := false
	for _, err := range p.ErrorMessages() {
		if strings.Contains(err, "unexpected") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'unexpected' error, got: %v", p.ErrorMessages())
	}
}

func TestCommentHashSkipping(t *testing.T) {
	input := `# comment
	5;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
}

func TestDocstringComment(t *testing.T) {
	input := `## This is a doc comment
	5;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.HelpStrTokens) != 1 {
		t.Fatalf("program.HelpStrTokens has wrong length. got=%d", len(program.HelpStrTokens))
	}

	if program.HelpStrTokens[0] != "This is a doc comment" {
		t.Errorf("program.HelpStrTokens[0] not 'This is a doc comment'. got=%s", program.HelpStrTokens[0])
	}
}

func TestMultlineCommentSkipping(t *testing.T) {
	input := `### this is a comment ###
	5;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
}

func TestFunctionStatementWithBodyStatements(t *testing.T) {
	input := `fun foo() { var x = 1; var y = 2; x + y };`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	funcStmt := program.Statements[0].(*ast.FunctionStatement)

	if len(funcStmt.Body.Statements) != 3 {
		t.Fatalf("funcStmt.Body.Statements has wrong length. got=%d", len(funcStmt.Body.Statements))
	}
}

func TestMatchExpressionWithComplexConditions(t *testing.T) {
	input := `match x {
		true => { 1 },
		false => { 0 },
		1 + 2 => { 3 },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	if len(match.Conditions) != 4 {
		t.Fatalf("match.Conditions has wrong length. got=%d", len(match.Conditions))
	}

	// Third condition should be an infix expression (1 + 2)
	infix, ok := match.Conditions[2][0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("match.Conditions[2][0] is not *ast.InfixExpression. got=%T", match.Conditions[2])
	}
	if infix.Operator != "+" {
		t.Errorf("match.Conditions[2][0].Operator not +. got=%s", infix.Operator)
	}
}

func TestMatchExpressionString(t *testing.T) {
	input := `match x {
		"hello" => { 1 },
		"world" => { 2 },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	if len(match.Conditions) != 3 {
		t.Fatalf("match.Conditions has wrong length. got=%d", len(match.Conditions))
	}

	strLit, ok := match.Conditions[0][0].(*ast.StringLiteral)
	if !ok {
		t.Fatalf("match.Conditions[0][0] is not *ast.StringLiteral. got=%T", match.Conditions[0])
	}
	if strLit.Value != "hello" {
		t.Errorf("match.Conditions[0][0].Value not hello. got=%s", strLit.Value)
	}
}

func TestMatchExpressionMultipleConditions(t *testing.T) {
	input := `match x {
		1, 2 => { "one or two" },
		3, 4, 5 => { "three to five" },
		_ => { "other" },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	if len(match.Conditions) != 3 {
		t.Fatalf("match.Conditions has wrong length. got=%d", len(match.Conditions))
	}
	if len(match.Consequences) != 3 {
		t.Fatalf("match.Consequences has wrong length. got=%d", len(match.Consequences))
	}

	if len(match.Conditions[0]) != 2 {
		t.Fatalf("match.Conditions[0] has wrong length. got=%d", len(match.Conditions[0]))
	}

	intLit, ok := match.Conditions[0][0].(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("match.Conditions[0][0] is not *ast.IntegerLiteral. got=%T", match.Conditions[0][0])
	}
	if intLit.Value != 1 {
		t.Errorf("match.Conditions[0][0].Value not 1. got=%d", intLit.Value)
	}

	intLit2, ok := match.Conditions[0][1].(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("match.Conditions[0][1] is not *ast.IntegerLiteral. got=%T", match.Conditions[0][1])
	}
	if intLit2.Value != 2 {
		t.Errorf("match.Conditions[0][1].Value not 2. got=%d", intLit2.Value)
	}

	if len(match.Conditions[1]) != 3 {
		t.Fatalf("match.Conditions[1] has wrong length. got=%d", len(match.Conditions[1]))
	}

	for i, expected := range []int{3, 4, 5} {
		val, ok := match.Conditions[1][i].(*ast.IntegerLiteral)
		if !ok {
			t.Fatalf("match.Conditions[1][%d] is not *ast.IntegerLiteral. got=%T", i, match.Conditions[1][i])
		}
		if val.Value != int64(expected) {
			t.Errorf("match.Conditions[1][%d].Value not %d. got=%d", i, expected, val.Value)
		}
	}

	if len(match.Conditions[2]) != 1 {
		t.Fatalf("match.Conditions[2] has wrong length. got=%d", len(match.Conditions[2]))
	}
	ident, ok := match.Conditions[2][0].(*ast.Identifier)
	if !ok {
		t.Fatalf("match.Conditions[2][0] is not *ast.Identifier. got=%T", match.Conditions[2][0])
	}
	if ident.Value != "_" {
		t.Errorf("match.Conditions[2][0].Value not '_'. got=%s", ident.Value)
	}
}

func TestMatchExpressionMultipleConditionsWithoutValue(t *testing.T) {
	input := `match {
		x > 0, y < 10 => { "positive and less than 10" },
		_ => { "else" },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	if match.OptionalValue != nil {
		t.Fatalf("expected no optional value in match expression")
	}
	if len(match.Conditions) != 2 {
		t.Fatalf("match.Conditions has wrong length. got=%d", len(match.Conditions))
	}

	if len(match.Conditions[0]) != 2 {
		t.Fatalf("match.Conditions[0] has wrong length. got=%d", len(match.Conditions[0]))
	}

	infix1, ok := match.Conditions[0][0].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("match.Conditions[0][0] is not *ast.InfixExpression. got=%T", match.Conditions[0][0])
	}
	if infix1.Operator != ">" {
		t.Errorf("match.Conditions[0][0].Operator not >. got=%s", infix1.Operator)
	}

	infix2, ok := match.Conditions[0][1].(*ast.InfixExpression)
	if !ok {
		t.Fatalf("match.Conditions[0][1] is not *ast.InfixExpression. got=%T", match.Conditions[0][1])
	}
	if infix2.Operator != "<" {
		t.Errorf("match.Conditions[0][1].Operator not <. got=%s", infix2.Operator)
	}
}

func TestMatchExpressionMultipleConditionsString(t *testing.T) {
	input := `match x {
		"a", "b", "c" => { "abc" },
		_ => { "other" },
	}`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	match := stmt.Expression.(*ast.MatchExpression)

	str := match.String()
	if !strings.Contains(str, `"a","b","c"`) {
		t.Errorf("match.String() should contain comma-separated string literals. got=%s", str)
	}
	if !strings.Contains(str, " => ") {
		t.Errorf("match.String() should contain ' => '. got=%s", str)
	}
}

func TestCallExpressionWithDefaultArgs(t *testing.T) {
	input := `foo(a=1, b=2);`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	call := stmt.Expression.(*ast.CallExpression)

	if len(call.DefaultArguments) != 2 {
		t.Fatalf("call.DefaultArguments has wrong length. got=%d", len(call.DefaultArguments))
	}

	if _, ok := call.DefaultArguments["a"]; !ok {
		t.Fatalf("call.DefaultArguments should have key 'a'")
	}
	if _, ok := call.DefaultArguments["b"]; !ok {
		t.Fatalf("call.DefaultArguments should have key 'b'")
	}
}

func TestLambdaWithBlockBody(t *testing.T) {
	input := `|x, y| => { x + y; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	funcLit := stmt.Expression.(*ast.FunctionLiteral)

	if len(funcLit.Parameters) != 2 {
		t.Fatalf("funcLit.Parameters has wrong length. got=%d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 1 {
		t.Fatalf("funcLit.Body.Statements has wrong length. got=%d", len(funcLit.Body.Statements))
	}
}

func TestLambdaWithSingleExpressionBody(t *testing.T) {
	input := `|x| => x + 1`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	funcLit := stmt.Expression.(*ast.FunctionLiteral)

	if len(funcLit.Parameters) != 1 {
		t.Fatalf("funcLit.Parameters has wrong length. got=%d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 1 {
		t.Fatalf("funcLit.Body.Statements has wrong length. got=%d", len(funcLit.Body.Statements))
	}
}

func TestIndexExpressionOnCall(t *testing.T) {
	input := `foo()[0];`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	index, ok := stmt.Expression.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.IndexExpression. got=%T", stmt.Expression)
	}

	call, ok := index.Left.(*ast.CallExpression)
	if !ok {
		t.Fatalf("index.Left is not *ast.CallExpression. got=%T", index.Left)
	}
	if call.Function.(*ast.Identifier).Value != "foo" {
		t.Errorf("call.Function value not foo. got=%s", call.Function.(*ast.Identifier).Value)
	}
}

func TestMemberAccessOnCall(t *testing.T) {
	input := `foo().bar;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	index, ok := stmt.Expression.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.IndexExpression. got=%T", stmt.Expression)
	}

	_, ok = index.Left.(*ast.CallExpression)
	if !ok {
		t.Fatalf("index.Left is not *ast.CallExpression. got=%T", index.Left)
	}

	strLit, ok := index.Index.(*ast.StringLiteral)
	if !ok {
		t.Fatalf("index.Index is not *ast.StringLiteral. got=%T", index.Index)
	}
	if strLit.Value != "bar" {
		t.Errorf("index.Index.Value not bar. got=%s", strLit.Value)
	}
}

func TestCompoundAssignmentInList(t *testing.T) {
	input := `var x = 1; x += 2;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 2 {
		t.Fatalf("program.Statements has wrong length. got=%d", len(program.Statements))
	}

	assignStmt := program.Statements[1].(*ast.ExpressionStatement)
	assign, ok := assignStmt.Expression.(*ast.AssignmentExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.AssignmentExpression. got=%T", assignStmt.Expression)
	}
	if assign.TokenLiteral() != "+=" {
		t.Errorf("assign.TokenLiteral() not +=. got=%s", assign.TokenLiteral())
	}
}

func TestNullKeyword(t *testing.T) {
	input := `val x = null;`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	valStmt := program.Statements[0].(*ast.ValStatement)
	if valStmt.Value == nil {
		t.Fatalf("valStmt.Value should not be nil")
	}

	_, ok := valStmt.Value.(*ast.Null)
	if !ok {
		t.Fatalf("valStmt.Value is not *ast.Null. got=%T", valStmt.Value)
	}
}

func TestNestedIndexExpressions(t *testing.T) {
	input := `arr[0][1];`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	outerIndex, ok := stmt.Expression.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("stmt.Expression is not *ast.IndexExpression. got=%T", stmt.Expression)
	}

	innerIndex, ok := outerIndex.Left.(*ast.IndexExpression)
	if !ok {
		t.Fatalf("outerIndex.Left is not *ast.IndexExpression. got=%T", outerIndex.Left)
	}

	ident, ok := innerIndex.Left.(*ast.Identifier)
	if !ok {
		t.Fatalf("innerIndex.Left is not *ast.Identifier. got=%T", innerIndex.Left)
	}
	if ident.Value != "arr" {
		t.Errorf("innerIndex.Left.Value not arr. got=%s", ident.Value)
	}
}

func TestTrailingCommaFunctionParameters(t *testing.T) {
	tests := []struct {
		input          string
		expectedParams []string
	}{
		{input: "fun(a,) { a }", expectedParams: []string{"a"}},
		{input: "fun(a,b,) { a+b }", expectedParams: []string{"a", "b"}},
		{input: "fun(a,b,c,) { a+b+c }", expectedParams: []string{"a", "b", "c"}},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		function := stmt.Expression.(*ast.FunctionLiteral)

		if len(function.Parameters) != len(tt.expectedParams) {
			t.Errorf("trailing comma: expected %d params, got %d", len(tt.expectedParams), len(function.Parameters))
		}

		for i, ident := range tt.expectedParams {
			testLiteralExpression(t, function.Parameters[i], ident)
		}
	}
}

func TestTrailingCommaFunctionStatementParameters(t *testing.T) {
	input := "fun hello(a,b,c,) { a+b+c }"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.FunctionStatement)
	if !ok {
		t.Fatalf("expected FunctionStatement, got %T", program.Statements[0])
	}

	if stmt.Name.Value != "hello" {
		t.Errorf("function name = %q, want %q", stmt.Name.Value, "hello")
	}

	if len(stmt.Parameters) != 3 {
		t.Fatalf("expected 3 parameters, got %d", len(stmt.Parameters))
	}

	testIdentifier(t, stmt.Parameters[0], "a")
	testIdentifier(t, stmt.Parameters[1], "b")
	testIdentifier(t, stmt.Parameters[2], "c")
}

func TestTrailingCommaCallExpression(t *testing.T) {
	tests := []struct {
		input           string
		expectedNumArgs int
		expectedArgs    []int64
	}{
		{input: "f(1,);", expectedNumArgs: 1, expectedArgs: []int64{1}},
		{input: "f(1,2,);", expectedNumArgs: 2, expectedArgs: []int64{1, 2}},
		{input: "f(1,2,3,);", expectedNumArgs: 3, expectedArgs: []int64{1, 2, 3}},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		callExp := stmt.Expression.(*ast.CallExpression)

		fnIdent, fnOk := callExp.Function.(*ast.Identifier)
		if !fnOk {
			t.Fatalf("callExp.Function not *ast.Identifier, got %T", callExp.Function)
		}
		if fnIdent.Value != "f" {
			t.Errorf("function name = %q, want 'f'", fnIdent.Value)
		}

		if len(callExp.Arguments) != tt.expectedNumArgs {
			t.Errorf("trailing comma call: expected %d args, got %d", tt.expectedNumArgs, len(callExp.Arguments))
		} else {
			for i, expected := range tt.expectedArgs {
				testIntegerLiteral(t, callExp.Arguments[i], expected)
			}
		}
	}
}

func TestTrailingCommaListLiteral(t *testing.T) {
	tests := []struct {
		input    string
		numElems int
	}{
		{input: "[1,]", numElems: 1},
		{input: "[1,2,]", numElems: 2},
		{input: "[1,2,3,]", numElems: 3},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		list := stmt.Expression.(*ast.ListLiteral)

		if len(list.Elements) != tt.numElems {
			t.Errorf("trailing comma list: expected %d elems, got %d", tt.numElems, len(list.Elements))
		}
	}
}

func TestTrailingCommaSetLiteral(t *testing.T) {
	tests := []struct {
		input    string
		numElems int
	}{
		{input: "{1,}", numElems: 1},
		{input: "{1,2,}", numElems: 2},
		{input: "{1,2,3,}", numElems: 3},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		set, ok := stmt.Expression.(*ast.SetLiteral)
		if !ok {
			t.Fatalf("expected SetLiteral, got %T. AST: %s", stmt.Expression, program.String())
		}

		if len(set.Elements) != tt.numElems {
			t.Errorf("trailing comma set: expected %d elems, got %d", tt.numElems, len(set.Elements))
		}
	}
}

func TestTrailingCommaMapLiteral(t *testing.T) {
	tests := []struct {
		input    string
		numPairs int
	}{
		{input: `@{a: 1,}`, numPairs: 1},
		{input: `@{a: 1, b: 2,}`, numPairs: 2},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		mapLit, ok := stmt.Expression.(*ast.StructLiteral)
		if !ok {
			t.Fatalf("expected StructLiteral for @{} syntax, got %T. AST: %s", stmt.Expression, program.String())
		}

		if len(mapLit.Values) != tt.numPairs {
			t.Errorf("trailing comma struct/map: expected %d values, got %d", tt.numPairs, len(mapLit.Values))
		}
	}
}

func TestTrailingCommaLambdaParameters(t *testing.T) {
	tests := []struct {
		input          string
		expectedParams []string
	}{
		{input: "|a,| => a", expectedParams: []string{"a"}},
		{input: "|a,b,| => a+b", expectedParams: []string{"a", "b"}},
		{input: "|a,b,c,| => a+b+c", expectedParams: []string{"a", "b", "c"}},
	}

	for _, tt := range tests {
		l := lexer.New(tt.input, "<internal:test>")
		p := New(l)
		program := p.ParseProgram()
		checkParserErrors(t, p)

		stmt := program.Statements[0].(*ast.ExpressionStatement)
		function := stmt.Expression.(*ast.FunctionLiteral)

		if len(function.Parameters) != len(tt.expectedParams) {
			t.Errorf("trailing comma lambda: expected %d params, got %d", len(tt.expectedParams), len(function.Parameters))
		}

		for i, ident := range tt.expectedParams {
			testLiteralExpression(t, function.Parameters[i], ident)
		}
	}
}

func TestTrailingCommaDefaultParameter(t *testing.T) {
	input := "fun(a,b=10,) { a+b }"

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	function := stmt.Expression.(*ast.FunctionLiteral)

	if len(function.Parameters) != 2 {
		t.Fatalf("expected 2 parameters, got %d", len(function.Parameters))
	}

	testIdentifier(t, function.Parameters[0], "a")
	testIdentifier(t, function.Parameters[1], "b")

	if len(function.ParameterExpressions) != 2 {
		t.Fatalf("expected 2 parameter expressions, got %d", len(function.ParameterExpressions))
	}
	_, ok := function.ParameterExpressions[1].(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("parameter 1 default should be IntegerLiteral, got %T", function.ParameterExpressions[1])
	}
}

func TestLambdaWithEmptyArgsAndBlockBody(t *testing.T) {
	input := `|| => { 42; }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ExpressionStatement, got %T", program.Statements[0])
	}

	funcLit, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("expression is not FunctionLiteral, got %T", stmt.Expression)
	}

	if len(funcLit.Parameters) != 0 {
		t.Fatalf("expected 0 parameters, got %d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 1 {
		t.Fatalf("expected 1 body statement, got %d", len(funcLit.Body.Statements))
	}
}

func TestLambdaWithEmptyArgsAndSingleExprBody(t *testing.T) {
	input := `|| => x + 1`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ExpressionStatement, got %T", program.Statements[0])
	}

	funcLit, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("expression is not FunctionLiteral, got %T", stmt.Expression)
	}

	if len(funcLit.Parameters) != 0 {
		t.Fatalf("expected 0 parameters, got %d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 1 {
		t.Fatalf("expected 1 body statement, got %d", len(funcLit.Body.Statements))
	}
}

func TestLambdaWithEmptyArgsAndSimpleExprBody(t *testing.T) {
	input := `|| => x`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	funcLit := stmt.Expression.(*ast.FunctionLiteral)

	if len(funcLit.Parameters) != 0 {
		t.Fatalf("expected 0 parameters, got %d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 1 {
		t.Fatalf("expected 1 body statement, got %d", len(funcLit.Body.Statements))
	}
}

func TestLambdaWithEmptyArgsCallingFunction(t *testing.T) {
	input := `|| => { }`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	funcLit := stmt.Expression.(*ast.FunctionLiteral)

	if len(funcLit.Parameters) != 0 {
		t.Fatalf("expected 0 parameters, got %d", len(funcLit.Parameters))
	}

	if len(funcLit.Body.Statements) != 0 {
		t.Fatalf("expected 0 body statements for empty block, got %d", len(funcLit.Body.Statements))
	}
}

func TestLambdaWithEmptyArgsUsedAsArgument(t *testing.T) {
	input := `map([1,2,3], || => { 42 })`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	callExpr := stmt.Expression.(*ast.CallExpression)

	if len(callExpr.Arguments) != 2 {
		t.Fatalf("expected 2 arguments, got %d", len(callExpr.Arguments))
	}

	success := false
	for _, arg := range callExpr.Arguments {
		if funcLit, ok := arg.(*ast.FunctionLiteral); ok {
			if len(funcLit.Parameters) != 0 {
				t.Fatalf("expected nested lambda to have 0 parameters, got %d", len(funcLit.Parameters))
			}
			success = true
		}
	}
	if !success {
		t.Fatal("expected a lambda as second argument")
	}
}

func TestLambdaWithEmptyArgsMissingArrow(t *testing.T) {
	input := `|| x + 1`

	l := lexer.New(input, "<internal:test>")
	p := New(l)
	p.ParseProgram()

	if len(p.errors) == 0 {
		t.Fatal("expected parser errors for || without =>")
	}

	errFound := false
	for _, err := range p.errors {
		if strings.Contains(err.Message, "=>") {
			errFound = true
		}
	}
	if !errFound {
		t.Fatalf("expected error mentioning '=>', got: %s", p.errors[0].Message)
	}
}

func TestParseStdLibFiles(t *testing.T) {
	matches, err := filepath.Glob("../lib/std/*.b")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no .b files found in ../lib/std/")
	}

	for _, path := range matches {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			l := lexer.New(string(data), path)
			p := New(l)
			p.ParseProgram()
			checkParserErrors(t, p)
		})
	}
}

func TestParseErrorForUnterminatedStringInterp(t *testing.T) {
	input := `println("value=#{1+1");`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	p.ParseProgram()

	if len(p.errors) == 0 {
		t.Fatal("expected parser errors for unterminated string interp")
	}
	got := p.errors[0].Message
	expected := "unterminated string interpolation, expected }"
	if got != expected {
		t.Fatalf("parser error missing: want = %q, got=%q", expected, got)
	}
}

func TestStringLiteralWithoutInterpolationSkipsScanner(t *testing.T) {
	input := `"plain } string"`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	strLit := stmt.Expression.(*ast.StringLiteral)
	if len(strLit.InterpolationValues) != 0 || len(strLit.OriginalInterpolationString) != 0 {
		t.Fatalf("expected no interpolation values, got %d / %d", len(strLit.InterpolationValues), len(strLit.OriginalInterpolationString))
	}
}

func TestStringInterpolationUnicodeExpressions(t *testing.T) {
	input := `"#{'é' + x} 世界 #{y}"`
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt := program.Statements[0].(*ast.ExpressionStatement)
	strLit := stmt.Expression.(*ast.StringLiteral)
	if len(strLit.InterpolationValues) != 2 {
		t.Fatalf("expected 2 interpolation values, got %d", len(strLit.InterpolationValues))
	}
	if _, ok := strLit.InterpolationValues[0].(*ast.InfixExpression); !ok {
		t.Fatalf("expected first interpolation to be InfixExpression, got %T", strLit.InterpolationValues[0])
	}
	if _, ok := strLit.InterpolationValues[1].(*ast.Identifier); !ok {
		t.Fatalf("expected second interpolation to be Identifier, got %T", strLit.InterpolationValues[1])
	}
	if strLit.OriginalInterpolationString[0] != "#{'é' + x}" || strLit.OriginalInterpolationString[1] != "#{y}" {
		t.Fatalf("unexpected original interpolation strings: %v", strLit.OriginalInterpolationString)
	}
}

func TestStringInterpolationUnterminatedReportsError(t *testing.T) {
	l := lexer.New(`"#{x"`, "<internal:test>")
	p := New(l)
	p.ParseProgram()
	if !p.HasErrors() {
		t.Fatal("expected an error for unterminated interpolation")
	}
	found := false
	for _, msg := range p.ErrorMessages() {
		if strings.Contains(msg, "unterminated string interpolation") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected unterminated interpolation error, got %v", p.ErrorMessages())
	}
}

func TestIllegalTokenInsideExpressionReported(t *testing.T) {
	l := lexer.New(`var x = ?;`, "<internal:test>")
	p := New(l)
	p.ParseProgram()
	if !p.HasErrors() {
		t.Fatal("expected parser errors for illegal token")
	}
	found := false
	for _, msg := range p.ErrorMessages() {
		if strings.Contains(msg, "ILLEGAL token encountered") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ILLEGAL token error, got %v", p.ErrorMessages())
	}
}

func TestComprehensionKeepsParsedAst(t *testing.T) {
	list := parseSingleExpression(t, `[x + 1 for (x in 1..5) if (x % 2 == 0)]`)
	listComp, ok := list.(*ast.ListCompLiteral)
	if !ok {
		t.Fatalf("expected ListCompLiteral, got %T", list)
	}
	if len(listComp.Clauses) != 1 || listComp.Body == nil {
		t.Fatalf("list comprehension missing parsed clauses/body")
	}
	if _, ok := listComp.Body.(*ast.InfixExpression); !ok {
		t.Fatalf("expected list body InfixExpression, got %T", listComp.Body)
	}
	if _, ok := listComp.Clauses[0].Condition.(*ast.InfixExpression); !ok {
		t.Fatalf("expected clause condition InfixExpression, got %T", listComp.Clauses[0].Condition)
	}
	if listComp.Clauses[0].IfCondition == nil {
		t.Fatal("expected clause if condition")
	}

	mapExp := parseSingleExpression(t, `{n: n * 2 for (n in 1..3)}`)
	mapComp, ok := mapExp.(*ast.MapCompLiteral)
	if !ok {
		t.Fatalf("expected MapCompLiteral, got %T", mapExp)
	}
	if len(mapComp.Clauses) != 1 || mapComp.Key == nil || mapComp.Value == nil {
		t.Fatal("map comprehension missing parsed fields")
	}

	setExp := parseSingleExpression(t, `{n for (n in 1..3)}`)
	setComp, ok := setExp.(*ast.SetCompLiteral)
	if !ok {
		t.Fatalf("expected SetCompLiteral, got %T", setExp)
	}
	if len(setComp.Clauses) != 1 || setComp.Value == nil {
		t.Fatal("set comprehension missing parsed fields")
	}

	nestedExp := parseSingleExpression(t, `[[j for (j in 1..i)] for (i in 1..3)]`)
	nestedOuter, ok := nestedExp.(*ast.ListCompLiteral)
	if !ok {
		t.Fatalf("expected nested outer ListCompLiteral, got %T", nestedExp)
	}
	nestedInner, ok := nestedOuter.Body.(*ast.ListCompLiteral)
	if !ok {
		t.Fatalf("expected outer body to reuse inner ListCompLiteral, got %T", nestedOuter.Body)
	}
	if len(nestedInner.Clauses) != 1 || nestedInner.Body == nil {
		t.Fatal("nested inner comprehension missing parsed fields")
	}
}

func parseSingleExpression(t *testing.T, input string) ast.Expression {
	t.Helper()
	l := lexer.New(input, "<internal:test>")
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)
	if len(program.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("expected ExpressionStatement, got %T", program.Statements[0])
	}
	return stmt.Expression
}
func parseSingleNumberExpression(t *testing.T, src string) ast.Expression {
	t.Helper()
	l := lexer.New(src, "<test>")
	p := New(l)
	program := p.ParseProgram()
	if p.HasErrors() {
		t.Fatalf("parsing %q failed: %v", src, p.ErrorMessages())
	}
	if len(program.Statements) != 1 {
		t.Fatalf("parsing %q produced %d statements, want 1", src, len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("parsing %q produced %T, want *ast.ExpressionStatement", src, program.Statements[0])
	}
	return stmt.Expression
}

func checkEquivalentNumberLiterals(t *testing.T, src string, want, got ast.Expression) {
	t.Helper()
	switch w := want.(type) {
	case *ast.IntegerLiteral:
		g, ok := got.(*ast.IntegerLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.BigIntegerLiteral:
		g, ok := got.(*ast.BigIntegerLiteral)
		if !ok || g.Value.Cmp(w.Value) != 0 {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.FloatLiteral:
		g, ok := got.(*ast.FloatLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.BigFloatLiteral:
		g, ok := got.(*ast.BigFloatLiteral)
		if !ok || !g.Value.Equal(w.Value) {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.HexLiteral:
		g, ok := got.(*ast.HexLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.OctalLiteral:
		g, ok := got.(*ast.OctalLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.BinaryLiteral:
		g, ok := got.(*ast.BinaryLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	case *ast.UIntegerLiteral:
		g, ok := got.(*ast.UIntegerLiteral)
		if !ok || g.Value != w.Value {
			t.Fatalf("%q: got %#v, want %#v", src, got, want)
		}
	default:
		t.Fatalf("%q: unsupported expected literal %T", src, want)
	}
}

func TestParseNumberLiteralMatchesParser(t *testing.T) {
	valid := []string{
		"0", "123", "1_234", "0123", "08",
		"9223372036854775807", "9223372036854775808",
		"0x1f", "0xFF_FF", "0o777", "0o7_7", "0b1010", "0b10_10",
		"0u123", "0u1_000",
		"1.5", "0.1", "3.14e+2", "5.0_1", "1.234567890123456789",
		"1.5n", "0.10000000000000000555n",
		"123n", "123456789012345678901234567890n",
	}
	for _, src := range valid {
		fast, ok := ParseNumberLiteral(src)
		if !ok {
			t.Errorf("ParseNumberLiteral(%q) returned !ok", src)
			continue
		}
		want := parseSingleNumberExpression(t, src)
		checkEquivalentNumberLiterals(t, src, want, fast)
	}
}

func TestParseNumberLiteralRejectsUnusualForms(t *testing.T) {
	for _, src := range []string{
		"", "+1", "--1", "abc", "1+2", "0x", "1__2", "1_", "1.2.3", "1e", "0b2", "1.2.3n",
	} {
		if got, ok := ParseNumberLiteral(src); ok {
			t.Errorf("ParseNumberLiteral(%q) = %#v, want fallback", src, got)
		}
	}
}

func TestExactFloat64FastPathMatchesDecimal(t *testing.T) {
	cases := []struct {
		input string
		exact bool
	}{
		{"123", true},
		{"-0", true},
		{"1.5", true},
		{"1.50", true},
		{"0.1", true},
		{"3.14e+2", true},
		{"9007199254740992", true},
		{"9007199254740993", false},
		{"0.10000000000000000555", false},
	}
	for _, tc := range cases {
		f, ok, dec := ExactFloat64(tc.input)
		if ok != tc.exact {
			t.Errorf("ExactFloat64(%q) ok=%v, want %v (f=%v dec=%v)", tc.input, ok, tc.exact, f, dec)
		}
		if ok {
			want, err := decimal.NewFromString(tc.input)
			if err == nil && !decimal.NewFromFloat(f).Equal(want) {
				t.Errorf("ExactFloat64(%q) returned inexact float %v", tc.input, f)
			}
		} else if tc.exact {
			t.Errorf("ExactFloat64(%q) unexpectedly fell back", tc.input)
		}
	}
}
