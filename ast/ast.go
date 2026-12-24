package ast

import (
	"blue/token"
	"fmt"
	"sort"
	"strings"
)

// Node asserts that to be a node their must be a method
// that returns the token name as a string
type Node interface {
	// TokenLiteral is used for debugging and testing
	TokenLiteral() string
	TokenToken() token.Token
	// String
	String() string // String will allow the printing of ast nodes
}

// Statement is a node with a statementNode method
type Statement interface {
	Node
	statementNode()
}

// Expression is a node with an expressionNode method
type Expression interface {
	Node
	expressionNode()
}

// Program defines a struct that contains a slice of statement nodes
// any valid program is a slice of statements
type Program struct {
	Statements    []Statement
	HelpStrTokens []string
}

func (p *Program) TokenToken() token.Token {
	return token.Token{}
}

// TokenLiteral makes the Program struct a Node and becomes
// the root node of the ast
func (p *Program) TokenLiteral() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].TokenLiteral()
	}
	return ""
}

// String will return the entire program ast as a string
func (p *Program) String() string {
	return renderNode(p)
}
func Render(node Node) string {
	return renderNode(node)
}

func renderNode(node Node) string {
	if node == nil {
		return ""
	}
	var b strings.Builder
	writeNode(&b, node)
	return b.String()
}

func writeNode(b *strings.Builder, node Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *Program:
		for i, s := range n.Statements {
			writeNode(b, s)
			if i != len(n.Statements)-1 {
				b.WriteByte('\n')
			}
		}
	case *Identifier:
		b.WriteString(n.Value)
	case *Null:
		b.WriteString("null")
	case *Boolean:
		b.WriteString(n.Token.Literal)
	case *PrefixExpression:
		b.WriteByte('(')
		b.WriteString(n.Operator)
		writeNode(b, n.Right)
		b.WriteByte(')')
	case *PostfixExpression:
		b.WriteByte('(')
		writeNode(b, n.Left)
		b.WriteString(n.Operator)
		b.WriteByte(')')
	case *InfixExpression:
		b.WriteByte('(')
		writeNode(b, n.Left)
		b.WriteByte(' ')
		b.WriteString(n.Operator)
		b.WriteByte(' ')
		writeNode(b, n.Right)
		b.WriteByte(')')
	case *IfExpression:
		for i := range n.Conditions {
			if i == 0 {
				b.WriteString("if (")
			} else {
				b.WriteString("else if (")
			}
			writeNode(b, n.Conditions[i])
			b.WriteString(") { ")
			writeExpressionBlock(b, n.Consequences[i])
			b.WriteString(" } ")
		}
		if n.Alternative != nil {
			b.WriteString("else { ")
			writeExpressionBlock(b, n.Alternative)
			b.WriteString(" }")
		}
	case *MatchExpression:
		b.WriteString("match ")
		if n.OptionalValue != nil {
			writeNode(b, n.OptionalValue)
		}
		b.WriteString(" { ")
		for i, conditions := range n.Conditions {
			for ii, condition := range conditions {
				writeNode(b, condition)
				if ii != len(conditions)-1 {
					b.WriteByte(',')
				}
			}
			b.WriteString(" => { ")
			writeExpressionBlock(b, n.Consequences[i])
			b.WriteString(" }")
			if i != len(n.Conditions)-1 {
				b.WriteString(", ")
			}
		}
		b.WriteString(" } ")
	case *CallExpression:
		writeNode(b, n.Function)
		b.WriteByte('(')
		for i, arg := range n.Arguments {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, arg)
		}
		b.WriteByte(')')
	case *IndexExpression:
		isDotCall := n.Token.Literal == "."
		b.WriteByte('(')
		writeNode(b, n.Left)
		if isDotCall {
			b.WriteByte('.')
			var index strings.Builder
			writeNode(&index, n.Index)
			b.WriteString(strings.ReplaceAll(index.String(), "'", ""))
		} else {
			b.WriteByte('[')
			writeNode(b, n.Index)
			b.WriteByte(']')
		}
		b.WriteByte(')')
	case *AssignmentExpression:
		writeNode(b, n.Left)
		b.WriteByte(' ')
		b.WriteString(n.TokenLiteral())
		b.WriteByte(' ')
		writeNode(b, n.Value)
	case *EvalExpression:
		b.WriteString("eval(\"")
		writeNode(b, n.StrToEval)
		b.WriteString("\")")
	case *SpawnExpression:
		b.WriteString("spawn(")
		for i, arg := range n.Arguments {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, arg)
		}
		b.WriteByte(')')
	case *DeferExpression:
		b.WriteString("defer(")
		for i, arg := range n.Arguments {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, arg)
		}
		b.WriteByte(')')
	case *SelfExpression:
		b.WriteString("self()")
	case *BigIntegerLiteral:
		b.WriteString(n.Token.Literal)
	case *IntegerLiteral:
		b.WriteString(n.Token.Literal)
	case *BigFloatLiteral:
		b.WriteString(n.Token.Literal)
	case *FloatLiteral:
		b.WriteString(n.Token.Literal)
	case *HexLiteral:
		b.WriteString(n.Token.Literal)
	case *OctalLiteral:
		b.WriteString(n.Token.Literal)
	case *BinaryLiteral:
		b.WriteString(n.Token.Literal)
	case *UIntegerLiteral:
		b.WriteString(n.Token.Literal)
	case *FunctionLiteral:
		b.WriteString(n.TokenLiteral())
		b.WriteByte('(')
		for i, p := range n.Parameters {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, p)
		}
		b.WriteString(" ) { ")
		writeNode(b, n.Body)
		b.WriteString(" } ")
	case *ParameterDefaultExpression:
		writeNode(b, n.Value)
	case *ExecStringLiteral:
		b.WriteByte('`')
		b.WriteString(n.Value)
		b.WriteByte('`')
	case *StringLiteral:
		if n.Token.Type == token.STRING_DOUBLE_QUOTE {
			b.WriteByte('"')
			b.WriteString(n.Value)
			b.WriteByte('"')
		} else {
			b.WriteByte('\'')
			b.WriteString(n.Value)
			b.WriteByte('\'')
		}
	case *RegexLiteral:
		b.WriteString("r/")
		b.WriteString(strings.ReplaceAll(n.Value, "\\", "\\\\"))
		b.WriteByte('/')
		b.WriteString(n.Flags)
	case *ByteStringLiteral:
		val := fmt.Sprintf("%q", n.Value)
		if n.Token.Type == token.BYTE_STRING_DOUBLE_QUOTE {
			b.WriteByte('b')
			b.WriteString(val)
		} else {
			val = string([]byte(val)[1 : len(val)-1])
			b.WriteString("b'")
			b.WriteString(val)
			b.WriteByte('\'')
		}
	case *ListLiteral:
		b.WriteByte('[')
		for i, el := range n.Elements {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, el)
		}
		b.WriteByte(']')
	case *ListCompLiteral:
		if n.Source != "" {
			b.WriteString(n.Source)
		} else {
			b.WriteString(n.NonEvaluatedProgram)
		}
	case *MapLiteral:
		indices := make([]int, 0, len(n.PairsIndex))
		for k := range n.PairsIndex {
			indices = append(indices, k)
		}
		sort.Ints(indices)
		b.WriteByte('{')
		for i, index := range indices {
			if i != 0 {
				b.WriteString(", ")
			}
			key := n.PairsIndex[index]
			value := n.Pairs[key]
			writeNode(b, key)
			b.WriteString(": ")
			writeNode(b, value)
		}
		b.WriteByte('}')
	case *MapCompLiteral:
		if n.Source != "" {
			b.WriteString(n.Source)
		} else {
			b.WriteString(n.NonEvaluatedProgram)
		}
	case *SetLiteral:
		b.WriteByte('{')
		for i, el := range n.Elements {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, el)
		}
		b.WriteByte('}')
	case *SetCompLiteral:
		if n.Source != "" {
			b.WriteString(n.Source)
		} else {
			b.WriteString(n.NonEvaluatedProgram)
		}
	case *StructLiteral:
		pairs := make([]string, len(n.Fields))
		for i := range n.Fields {
			var value strings.Builder
			writeNode(&value, n.Values[i])
			pairs = append(pairs, fmt.Sprintf("%s: %s", n.Fields[i], value.String()))
		}
		b.WriteString("@{")
		b.WriteString(strings.Join(pairs, ", "))
		b.WriteByte('}')
	case *VarStatement:
		b.WriteString(n.TokenLiteral())
		b.WriteByte(' ')
		if n.IsListDestructor {
			b.WriteByte('[')
		} else if n.IsMapDestructor {
			b.WriteByte('{')
		}
		for i, name := range n.Names {
			writeNode(b, name)
			if i != len(n.Names)-1 {
				b.WriteString(", ")
			}
		}
		if n.IsMapDestructor {
			if len(n.KeyValueNames) > 0 {
				b.WriteString(", ")
			}
			i := 0
			for k, v := range n.KeyValueNames {
				writeNode(b, k)
				b.WriteString(": ")
				writeNode(b, v)
				if i != len(n.KeyValueNames)-1 {
					b.WriteString(", ")
				}
				i++
			}
		}
		if n.IsListDestructor {
			b.WriteByte(']')
		} else if n.IsMapDestructor {
			b.WriteByte('}')
		}
		b.WriteByte(' ')
		b.WriteString(n.AssignmentToken.Literal)
		b.WriteByte(' ')
		if n.Value != nil {
			writeNode(b, n.Value)
		}
	case *ValStatement:
		b.WriteString(n.TokenLiteral())
		b.WriteByte(' ')
		if n.IsListDestructor {
			b.WriteByte('[')
		} else if n.IsMapDestructor {
			b.WriteByte('{')
		}
		for i, name := range n.Names {
			writeNode(b, name)
			if i != len(n.Names)-1 {
				b.WriteString(", ")
			}
		}
		if n.IsMapDestructor {
			if len(n.KeyValueNames) > 0 {
				b.WriteString(", ")
			}
			i := 0
			for k, v := range n.KeyValueNames {
				writeNode(b, k)
				b.WriteString(": ")
				writeNode(b, v)
				if i != len(n.KeyValueNames)-1 {
					b.WriteString(", ")
				}
				i++
			}
		}
		if n.IsListDestructor {
			b.WriteByte(']')
		} else if n.IsMapDestructor {
			b.WriteByte('}')
		}
		b.WriteString(" = ")
		if n.Value != nil {
			writeNode(b, n.Value)
		}
	case *FunctionStatement:
		b.WriteString("fun ")
		writeNode(b, n.Name)
		b.WriteByte('(')
		for i, p := range n.Parameters {
			if i != 0 {
				b.WriteString(", ")
			}
			writeNode(b, p)
		}
		b.WriteString(") { ")
		writeNode(b, n.Body)
		b.WriteString(" } ")
	case *ReturnStatement:
		b.WriteString(n.TokenLiteral())
		b.WriteByte(' ')
		if n.ReturnValue != nil {
			writeNode(b, n.ReturnValue)
		}
	case *TryCatchStatement:
		b.WriteString("try { ")
		writeExpressionBlock(b, n.TryBlock)
		b.WriteString(" } ")
		if n.CatchBlock != nil {
			b.WriteString("catch (")
			if n.CatchIdentifier != nil {
				b.WriteString(n.CatchIdentifier.Value)
			}
			b.WriteString(") { ")
			writeExpressionBlock(b, n.CatchBlock)
			b.WriteString(" } ")
		}
		if n.FinallyBlock != nil {
			b.WriteString(" finally { ")
			writeExpressionBlock(b, n.FinallyBlock)
			b.WriteString(" } ")
		}
	case *ExpressionStatement:
		if n.Expression != nil {
			writeNode(b, n.Expression)
		}
	case *BlockStatement:
		for i, s := range n.Statements {
			writeNode(b, s)
			if i != len(n.Statements)-1 {
				b.WriteByte('\n')
			}
		}
	case *ImportStatement:
		if len(n.IdentsToImport) == 0 {
			if n.ImportAll {
				b.WriteString("from ")
				writeNode(b, n.Path)
				b.WriteString(" import *")
			} else if n.Alias == nil {
				b.WriteString(n.Token.Literal)
				b.WriteByte(' ')
				writeNode(b, n.Path)
			} else {
				b.WriteString(n.Token.Literal)
				b.WriteByte(' ')
				writeNode(b, n.Path)
				b.WriteString(" as ")
				b.WriteString(n.Alias.Value)
			}
		} else {
			b.WriteString("from ")
			writeNode(b, n.Path)
			b.WriteString(" import [")
			for i, e := range n.IdentsToImport {
				if i != 0 {
					b.WriteString(", ")
				}
				b.WriteString(e.Value)
			}
			b.WriteByte(']')
		}
	case *BreakStatement:
		b.WriteString(n.TokenLiteral())
	case *ContinueStatement:
		b.WriteString(n.TokenLiteral())
	case *ForStatement:
		b.WriteString("for (")
		if !n.UsesVar {
			writeNode(b, n.Condition)
		} else {
			writeNode(b, n.Initializer)
			b.WriteString("; ")
			writeNode(b, n.Condition)
			b.WriteString("; ")
			writeNode(b, n.PostExp)
		}
		b.WriteString(") { ")
		writeExpressionBlock(b, n.Consequence)
		b.WriteString(" } ")
	}
}

func writeExpressionBlock(b *strings.Builder, block *BlockStatement) {
	for i, s := range block.Statements {
		writeNode(b, s)
		b.WriteByte(';')
		if i != len(block.Statements)-1 {
			b.WriteString(", ")
		}
	}
}
