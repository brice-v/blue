package parser

import (
	"blue/ast"
	"blue/consts"
	"blue/lexer"
	"blue/token"
	"bytes"
	"fmt"
	"github.com/shopspring/decimal"
	"io"
	"log"
	"math"
	"math/big"
	"strconv"
	"strings"
)

const (
	_ int = iota
	// LOWEST precedence
	LOWEST
	// COMPOUND_ASSIGNMENT is the precedence for all compund assignment expressions
	COMPOUND_ASSIGNMENT
	// OR_P is the logical or precedence
	OR_P
	// AND_P is the logical and precedence
	AND_P
	// BITWISE_OR is the bitwise or precedence
	BITWISE_OR
	// BITWISE_XOR is the bitwise xor precedence
	BITWISE_XOR
	// BITWISE_ADD is the bitwise and precedence
	BITWISE_ADD
	// EQUALS is the == and != precedence
	EQUALS
	// LESSGREATER < > <= >=
	LESSGREATER
	// BITWISE_SHIFTS is the << and >> precedence
	BITWISE_SHIFTS
	// SUM is the plus and minus precedence
	SUM
	// PRODUCT is the precedence of * / // %
	PRODUCT
	// POW_P is the exponentiation precedence
	POW_P
	// IN_P is the `in` keyword precedence
	IN_P
	// RANGE_P is the precedece for ranges
	RANGE_P
	// PREFIX is the precedence of prefix expressions ie. -x  not x
	PREFIX
	// CALL myFun(x)
	CALL
	// INDEX is for . and [ member access of objects
	INDEX
)

var precedences = map[token.Type]int{
	token.EQ:          EQUALS,
	token.NEQ:         EQUALS,
	token.LT:          LESSGREATER,
	token.GT:          LESSGREATER,
	token.LTEQ:        LESSGREATER,
	token.GTEQ:        LESSGREATER,
	token.AND:         AND_P,
	token.OR:          OR_P,
	token.PLUS:        SUM,
	token.MINUS:       SUM,
	token.FSLASH:      PRODUCT,
	token.STAR:        PRODUCT,
	token.FDIV:        PRODUCT,
	token.ATSIGN:      PRODUCT,
	token.HAT:         BITWISE_XOR,
	token.AMPERSAND:   BITWISE_ADD,
	token.PIPE:        BITWISE_OR,
	token.PERCENT:     PRODUCT,
	token.TILDE:       PREFIX,
	token.LSHIFT:      BITWISE_SHIFTS,
	token.RSHIFT:      BITWISE_SHIFTS,
	token.POW:         POW_P,
	token.ASSIGN:      COMPOUND_ASSIGNMENT,
	token.PLUSEQ:      COMPOUND_ASSIGNMENT,
	token.MINUSEQ:     COMPOUND_ASSIGNMENT,
	token.DIVEQ:       COMPOUND_ASSIGNMENT,
	token.MULEQ:       COMPOUND_ASSIGNMENT,
	token.POWEQ:       COMPOUND_ASSIGNMENT,
	token.FDIVEQ:      COMPOUND_ASSIGNMENT,
	token.ANDANDEQ:    COMPOUND_ASSIGNMENT,
	token.OROREQ:      COMPOUND_ASSIGNMENT,
	token.ANDEQ:       COMPOUND_ASSIGNMENT,
	token.OREQ:        COMPOUND_ASSIGNMENT,
	token.LSHIFTEQ:    COMPOUND_ASSIGNMENT,
	token.RSHIFTEQ:    COMPOUND_ASSIGNMENT,
	token.PERCENTEQ:   COMPOUND_ASSIGNMENT,
	token.XOREQ:       COMPOUND_ASSIGNMENT,
	token.ATSIGNEQ:    COMPOUND_ASSIGNMENT,
	token.RANGE:       RANGE_P,
	token.NONINCRANGE: RANGE_P,
	token.IN:          IN_P,
	token.NOTIN:       IN_P,
	token.LPAREN:      CALL,
	token.LBRACKET:    INDEX,
	token.DOT:         INDEX,
}

type parserError struct {
	Message        string
	FileLineColumn string
	PointerPos     string
	SourceLine     string
	LineNumber     int
	Hints          []string
	srcTok         token.Token // the offending token, kept for structured consumers
}

// parseErrorString turns the message plus the lexer's error block into a
// parserError. The message comes first, then the "path:line:col source" line,
// then the caret line. Every index is checked because a message can contain
// newlines of its own ("unexpected \"" for an unterminated string) and the
// lexer block is absent entirely when no source text is available.
func parseErrorString(errStr string, lineNumber int) parserError {
	lines := strings.SplitN(errStr, "\n", 4)
	err := parserError{}
	if len(lines) >= 1 {
		err.Message = lines[0]
	}
	if len(lines) >= 3 {
		posToSplit := strings.Index(lines[1], " ")
		if posToSplit == -1 {
			err.FileLineColumn = lines[1]
			err.SourceLine = lines[2]
		} else {
			err.FileLineColumn = lines[1][:posToSplit]
			err.SourceLine = lines[1][posToSplit+1:]
		}
		if len(lines) >= 4 {
			pointerPos := strings.Index(lines[3], "^")
			if pointerPos != -1 {
				if posToSplit == -1 {
					err.PointerPos = lines[3][:pointerPos+1]
				} else {
					err.PointerPos = lines[3][posToSplit+1 : pointerPos+1]
				}
			} else {
				err.PointerPos = "^"
			}
		}
	}
	err.LineNumber = lineNumber + 1

	return err
}

func (p *Parser) JoinedErrors() string {
	var out bytes.Buffer
	for _, err := range p.errors {
		fmt.Fprintf(&out, "|%#+v|", err)
	}
	return out.String()
}

// hintPattern is a pattern-to-hints mapping for error suggestions.
// Patterns are matched using strings.Contains against the error message.
type hintPattern struct {
	Pattern string
	Hints   []string
}

// parserHints is the ordered list of hint patterns. Earlier entries
// take priority when multiple patterns match the same message.
var parserHints = []hintPattern{
	{
		"expected = got for",
		[]string{"Did you mean to use '=' for assignment? e.g. val x = 42"},
	},
	{
		"expected = got if",
		[]string{"Did you mean to use '=' for assignment? e.g. val x = 42"},
	},
	{
		"expected = got while",
		[]string{"Did you mean to use '=' for assignment? e.g. val x = 42"},
	},
	{
		"unexpected }",
		[]string{"Unmatched closing brace - check for a missing '{' earlier"},
	},
	{
		"expected : got }",
		[]string{"Expected ':' after the key in a map or struct literal"},
	},
	{
		"expected : got for",
		[]string{"Expected ':' after the key in a map or struct literal"},
	},
	{
		"expected : got in",
		[]string{"Expected ':' after the key in a map or struct literal"},
	},
	{
		"expected : got an",
		[]string{"Expected ':' after the key in a map or struct literal"},
	},
	{
		"expected : got a",
		[]string{"Expected ':' after the key in a map or struct literal"},
	},
	{
		"expected ) got }",
		[]string{"Missing closing parenthesis"},
	},
	{
		"expected ) got for",
		[]string{"Missing closing parenthesis"},
	},
	{
		"expected ) got while",
		[]string{"Missing closing parenthesis"},
	},
	{
		"expected , got }",
		[]string{"Missing comma between elements"},
	},
	{
		"expected ; here got }",
		[]string{"Missing semicolon - did you forget to separate the loop parts?"},
	},
	{
		"expected ; here got for",
		[]string{"Missing semicolon - did you forget to separate the loop parts?"},
	},
	{
		"expected { got }",
		[]string{"Missing opening brace - check for a missing '{' earlier"},
	},
	{
		"invalid type for destructuring",
		[]string{"Destructuring expects identifiers or string keys, e.g. {key: value}"},
	},
	{
		"struct literal keys must be unique",
		[]string{"Each key in a struct literal must be unique"},
	},
	{
		"unexpected while",
		[]string{"blue does not have a 'while' keyword - use 'for' instead"},
	},
	{
		"unexpected do",
		[]string{"blue does not have a 'do' keyword - use 'for' instead"},
	},
}

// lookupHints checks the error message against known patterns and
// returns matching hints. Returns nil if no hints apply.
func lookupHints(message string) []string {
	for _, hp := range parserHints {
		if strings.Contains(message, hp.Pattern) {
			return hp.Hints
		}
	}
	return nil
}

func (p *Parser) ErrorMessages() []string {
	result := make([]string, len(p.errors))
	for i, err := range p.errors {
		result[i] = err.Message
	}
	return result
}

// ErrorDetail is a structured view of one recorded parse error. It carries the
// position of the offending token so programmatic consumers (editors, the `lsp`
// command) do not have to re-parse printed error output or read files back.
type ErrorDetail struct {
	Message      string
	Filepath     string
	Line         int // 0 based line of the offending token
	Column       int // 0 based column of the offending token within that line
	TokenLiteral string
	Hints        []string
}

// ErrorDetails returns every recorded parse error as structured data without
// printing anything. Positions are relative to the input handed to the lexer.
func (p *Parser) ErrorDetails() []ErrorDetail {
	details := make([]ErrorDetail, 0, len(p.errors))
	for i := range p.errors {
		err := p.errors[i]
		detail := ErrorDetail{
			Message:  err.Message,
			Filepath: err.FileLineColumn,
			Line:     err.LineNumber - 1,
			Hints:    err.Hints,
		}
		tok := err.srcTok
		if tok.Type != "" {
			detail.Filepath = tok.Filepath
			detail.Line = tok.LineNumber
			detail.Column = tok.PositionInLine
			detail.TokenLiteral = tok.Literal
		}
		details = append(details, detail)
	}
	return details
}

func (p *Parser) PrintParserErrors(out io.Writer) {
	// First pass: count duplicates keyed by (Message, FileLineColumn)
	// and track the index of the last occurrence of each key.
	dedupMap := make(map[string]int)       // key -> count
	lastOccurrence := make(map[string]int) // key -> index of last occurrence
	for i, err := range p.errors {
		key := err.Message + "|" + err.FileLineColumn
		dedupMap[key]++
		lastOccurrence[key] = i
	}

	for i, err := range p.errors {
		key := err.Message + "|" + err.FileLineColumn
		count := dedupMap[key]
		isLast := i == lastOccurrence[key]

		consts.ErrorPrinter("%s%s\n", consts.PARSER_ERROR_PREFIX, err.Message)
		if err.FileLineColumn != "" {
			_, errr := fmt.Fprintf(out, "   %s\n", err.FileLineColumn)
			if errr != nil {
				log.Printf("Failed to write parser error output, error: %s", errr.Error())
			}
		}
		if err.SourceLine != "" {
			_, errr := fmt.Fprintf(out, "    %d │ %s\n", err.LineNumber, err.SourceLine)
			if errr != nil {
				log.Printf("Failed to write parser error output, error: %s", errr.Error())
			}
			// Compute the line number prefix width so the pointer line
			// aligns with the source content (not the line number)
			lineNumWidth := len(fmt.Sprintf("%d", err.LineNumber))
			prefix := "    " + strings.Repeat(" ", lineNumWidth) + " │ "
			_, errr = fmt.Fprintf(out, "%s%s", prefix, err.PointerPos)
			if errr != nil {
				log.Printf("Failed to write parser error output, error: %s", errr.Error())
			}
			if err.Message != "" {
				_, errr = fmt.Fprintf(out, " %s", err.Message)
				if errr != nil {
					log.Printf("Failed to write parser error output, error: %s", errr.Error())
				}
			}
			_, errr = fmt.Fprintln(out)
			if errr != nil {
				log.Printf("Failed to write parser error output, error: %s", errr.Error())
			}
		}

		if len(err.Hints) > 0 {
			for _, hint := range err.Hints {
				_, errr := fmt.Fprintf(out, "  [HINT] %s\n", hint)
				if errr != nil {
					log.Printf("Failed to write parser error output, error: %s", errr.Error())
				}
			}
		}

		if count > 1 && isLast {
			_, errr := fmt.Fprintf(out, "  [%d more similar error(s) omitted]\n", count-1)
			if errr != nil {
				log.Printf("Failed to write parser error output, error: %s", errr.Error())
			}
		}

		_, errr := fmt.Fprintln(out)
		if errr != nil {
			log.Printf("Failed to write parser error output, error: %s", errr.Error())
		}
	}
}

// Parser is the struct containing information relevant to parsing
type Parser struct {
	l *lexer.Lexer

	tokenStream []token.Token
	tokenIndex  int

	curToken  token.Token
	peekToken token.Token

	errors []parserError

	// StopAfterFirstError causes the parser to stop immediately after
	// the first error is encountered, preventing cascade errors.
	StopAfterFirstError bool
	// stopParsing is set internally when StopAfterFirstError triggers.
	stopParsing bool

	// depth is used to determine if its time to cutoff/stop early while parsing
	depth int
}

const maxParseDepth = 512

// helper functions at bottom
type (
	prefixParseFun func(*Parser) ast.Expression
	infixParseFun  func(*Parser, ast.Expression) ast.Expression
)

var prefixParseFuns map[token.Type]prefixParseFun

var infixParseFuns map[token.Type]infixParseFun

func init() {
	prefixParseFuns = map[token.Type]prefixParseFun{
		token.IDENT:                    (*Parser).parseIdentifier,
		token.INT:                      (*Parser).parseIntegerLiteral,
		token.FLOAT:                    (*Parser).parseFloatLiteral,
		token.HEX:                      (*Parser).parseHexLiteral,
		token.OCTAL:                    (*Parser).parseOctalLiteral,
		token.BINARY:                   (*Parser).parseBinaryLiteral,
		token.UINT:                     (*Parser).parseUIntegerLiteral,
		token.BIGINT:                   (*Parser).parseBigIntegerLiteral,
		token.BIGFLOAT:                 (*Parser).parseBigFloatLiteral,
		token.NOT:                      (*Parser).parsePrefixExpression,
		token.MINUS:                    (*Parser).parsePrefixExpression,
		token.TILDE:                    (*Parser).parsePrefixExpression,
		token.TRUE:                     (*Parser).parseBoolean,
		token.FALSE:                    (*Parser).parseBoolean,
		token.LPAREN:                   (*Parser).parseParenGroupExpresion,
		token.IF:                       (*Parser).parseIfExpression,
		token.FUNCTION:                 (*Parser).parseFunctionLiteral,
		token.PIPE:                     (*Parser).parseLambdaLiteral,
		token.OR:                       (*Parser).parseLambdaLiteralWithEmptyArgs,
		token.STRING_DOUBLE_QUOTE:      (*Parser).parseStringLiteral,
		token.STRING_SINGLE_QUOTE:      (*Parser).parseStringLiteral,
		token.RAW_STRING:               (*Parser).parseRawStringLiteral,
		token.BACKTICK:                 (*Parser).parseExecStringLiteral,
		token.LBRACKET:                 (*Parser).parseListLiteral,
		token.LBRACE:                   (*Parser).parseMapOrSetLiteral,
		token.ATLBRACE:                 (*Parser).parseStructLiteral,
		token.MATCH:                    (*Parser).parseMatchExpression,
		token.NULL_KW:                  (*Parser).parseNullKeyword,
		token.EVAL:                     (*Parser).parseEvalExpression,
		token.SPAWN:                    (*Parser).parseSpawnExpression,
		token.DEFER:                    (*Parser).parseDeferExpression,
		token.SELF:                     (*Parser).parseSelfExpression,
		token.LSHIFT:                   (*Parser).parsePrefixExpression,
		token.REGEX:                    (*Parser).parseRegexLiteral,
		token.BYTE_STRING_SINGLE_QUOTE: (*Parser).parseByteStringLiteral,
		token.BYTE_STRING_DOUBLE_QUOTE: (*Parser).parseByteStringLiteral,
	}
	infixParseFuns = map[token.Type]infixParseFun{
		token.PLUS:        (*Parser).parseInfixExpression,
		token.MINUS:       (*Parser).parseInfixExpression,
		token.FSLASH:      (*Parser).parseInfixExpression,
		token.FDIV:        (*Parser).parseInfixExpression,
		token.STAR:        (*Parser).parseInfixExpression,
		token.ATSIGN:      (*Parser).parseInfixExpression,
		token.LT:          (*Parser).parseInfixExpression,
		token.GT:          (*Parser).parseInfixExpression,
		token.LTEQ:        (*Parser).parseInfixExpression,
		token.GTEQ:        (*Parser).parseInfixExpression,
		token.HAT:         (*Parser).parseInfixExpression,
		token.AMPERSAND:   (*Parser).parseInfixExpression,
		token.PIPE:        (*Parser).parseInfixExpression,
		token.AND:         (*Parser).parseInfixExpression,
		token.OR:          (*Parser).parseInfixExpression,
		token.NEQ:         (*Parser).parseInfixExpression,
		token.EQ:          (*Parser).parseInfixExpression,
		token.PERCENT:     (*Parser).parseInfixExpression,
		token.RANGE:       (*Parser).parseInfixExpression,
		token.NONINCRANGE: (*Parser).parseInfixExpression,
		token.IN:          (*Parser).parseInfixExpression,
		token.NOTIN:       (*Parser).parseInfixExpression,
		token.LPAREN:      (*Parser).parseCallExpression,
		token.LBRACKET:    (*Parser).parseIndexExpression,
		token.DOT:         (*Parser).parseMemberAccessExpression,
		token.POW:         (*Parser).parseInfixExpression,
		token.LSHIFT:      (*Parser).parseInfixExpression,
		token.RSHIFT:      (*Parser).parseInfixExpression,
		token.ASSIGN:      (*Parser).parseAssignmentExpression,
		token.PLUSEQ:      (*Parser).parseAssignmentExpression,
		token.MINUSEQ:     (*Parser).parseAssignmentExpression,
		token.MULEQ:       (*Parser).parseAssignmentExpression,
		token.DIVEQ:       (*Parser).parseAssignmentExpression,
		token.FDIVEQ:      (*Parser).parseAssignmentExpression,
		token.POWEQ:       (*Parser).parseAssignmentExpression,
		token.ANDEQ:       (*Parser).parseAssignmentExpression,
		token.OREQ:        (*Parser).parseAssignmentExpression,
		token.ANDANDEQ:    (*Parser).parseAssignmentExpression,
		token.OROREQ:      (*Parser).parseAssignmentExpression,
		token.PERCENTEQ:   (*Parser).parseAssignmentExpression,
		token.LSHIFTEQ:    (*Parser).parseAssignmentExpression,
		token.RSHIFTEQ:    (*Parser).parseAssignmentExpression,
		token.XOREQ:       (*Parser).parseAssignmentExpression,
		token.ATSIGNEQ:    (*Parser).parseAssignmentExpression,
	}
}

// New takes a lexer and returns a Parser object
func New(l *lexer.Lexer) *Parser {
	return newParser(l, nil, false)
}

func newParserFromTokens(tokens []token.Token) *Parser {
	return newParser(nil, tokens, false)
}

func newParser(l *lexer.Lexer, tokens []token.Token, stopAfterFirst bool) *Parser {
	p := &Parser{l: l, tokenStream: tokens, errors: []parserError{}, StopAfterFirstError: stopAfterFirst}

	// Read two tokens to give values to curToken and peekToken
	p.nextToken()
	p.nextToken()

	return p
}

// NewWithStopAfterFirst creates a Parser that stops immediately after
// the first error is encountered, preventing cascade errors.
func NewWithStopAfterFirst(l *lexer.Lexer) *Parser {
	return newParser(l, nil, true)
}

// Errors returns a list of all the parser errors
func (p *Parser) HasErrors() bool {
	return len(p.errors) > 0
}

// error is a unified error method that appends a formatted error
// message to the parser's error list. It uses UserFriendlyName() for
// token types so error messages display human-readable names like '}'
// instead of raw token constants like RBRACE.
//
// The errorLine parameter determines which token's context to include:
//   - "peek" uses p.peekToken (for "expected next token" messages)
//   - "cur" uses p.curToken (for "got" messages)
//   - "tok" uses the provided token
//
// If StopAfterFirstError is true, this also sets stopParsing to signal
// that parsing should halt after the current call returns.
//
// Hints are automatically attached based on the error message content.
func (p *Parser) error(msg string, tokenContext token.Token) {
	errorLine := lexer.GetErrorLineMessage(tokenContext)
	fullMsg := msg + "\n" + errorLine
	pe := parseErrorString(fullMsg, tokenContext.LineNumber)
	pe.srcTok = tokenContext
	// Attach contextual hints based on the error message
	pe.Hints = lookupHints(msg)
	p.errors = append(p.errors, pe)
	if p.StopAfterFirstError {
		p.stopParsing = true
	}
}

// nextToken is a helper function to advance the tokens
func (p *Parser) nextToken() {
	next := func() token.Token {
		if p.tokenStream == nil {
			return p.l.NextToken()
		}
		if p.tokenIndex >= len(p.tokenStream) {
			return token.Token{Type: token.EOF}
		}
		tok := p.tokenStream[p.tokenIndex]
		p.tokenIndex++
		return tok
	}
	p.curToken = p.peekToken
	if p.curToken.Type == token.HASH || p.curToken.Type == token.MULTLINE_COMMENT {
		for p.curToken.Type == token.HASH || p.curToken.Type == token.MULTLINE_COMMENT {
			p.curToken = next()
		}
	}
	p.peekToken = next()
	if p.peekToken.Type == token.HASH || p.peekToken.Type == token.MULTLINE_COMMENT {
		for p.peekToken.Type == token.HASH || p.peekToken.Type == token.MULTLINE_COMMENT {
			p.peekToken = next()
		}
	}
	if p.tokenStream == nil && p.peekToken.Type == token.ILLEGAL {
		p.error(fmt.Sprintf("%s token encountered. got=%q", p.peekToken.Type, p.peekToken.Literal), p.peekToken)
	}
}

// ParseProgram parses the program and returns a program as an ast
func (p *Parser) ParseProgram() *ast.Program {
	// initializing empty program with empty statement structs
	// aka constructing the root node
	program := &ast.Program{}
	program.Statements = []ast.Statement{}
	program.HelpStrTokens = []string{}

	for !p.curTokenIs(token.EOF) {
		if p.stopParsing {
			break
		}
		if p.curTokenIs(token.HASH) || p.curTokenIs(token.MULTLINE_COMMENT) {
			p.nextToken()
			if p.curTokenIs(token.EOF) {
				break
			}
		} else if p.curTokenIs(token.DOCSTRING_COMMENT) {
			program.HelpStrTokens = append(program.HelpStrTokens, strings.TrimLeft(p.curToken.Literal, " \t"))
			p.nextToken()
		} else {
			stmt := p.parseStatement()
			if stmt != nil {
				program.Statements = append(program.Statements, stmt)
			}
			p.nextToken()
			if p.curTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
		}
	}

	return program
}

// parseStatement will parse any potential statement nodes and
// return a statement node otherwise nil
func (p *Parser) parseStatement() ast.Statement {
	if p.stopParsing {
		return nil
	}
	switch p.curToken.Type {
	case token.VAR:
		return p.parseVarStatement()
	case token.VAL:
		return p.parseValStatement()
	case token.RETURN:
		return p.parseReturnStatement()
	case token.FOR:
		return p.parseForStatement()
	case token.FROM:
		return p.parseFromStatement()
	case token.IMPORT:
		return p.parseImportStatement()
	case token.TRY:
		return p.parseTryCatchBlock()
	case token.BREAK:
		return p.parseBreakStatement()
	case token.CONTINUE:
		return p.parseContinueStatement()
	default:
		// This is how im handling a function statement becuase otherwise all function literals
		// will get confused and not be able to parse (due to the "fun" prefixed token)
		if p.curToken.Type == token.FUNCTION && p.peekTokenIs(token.IDENT) {
			return p.parseFunctionLiteralStatement()
		}
		return p.parseExpressionStatement()
	}
}

func (p *Parser) parseDestructorIdents(isMapDestructor, isListDestructor bool) ([]*ast.Identifier, map[ast.Expression]*ast.Identifier, bool) {
	names := []*ast.Identifier{}
	kvNames := make(map[ast.Expression]*ast.Identifier)
	if isMapDestructor {
		for !p.curTokenIs(token.RBRACE) {
			p.nextToken()
			exp := p.parseExpression(LOWEST)
			ident, isExpIdent := exp.(*ast.Identifier)
			if !p.peekTokenIs(token.COLON) && isExpIdent {
				p.nextToken()
				names = append(names, ident)
			} else if p.peekTokenIs(token.COMMA) {
				continue
			} else if p.peekTokenIs(token.COLON) {
				keyExp := p.parseExpression(LOWEST)
				// Check KeyExp is string or ident
				_, ok1 := keyExp.(*ast.Identifier)
				_, ok2 := keyExp.(*ast.StringLiteral)
				if !ok1 && !ok2 {
					p.error(fmt.Sprintf("invalid type for destructuring, expected identifier or string got %T instead", keyExp), p.peekToken)
					return nil, nil, true
				}
				// Skip key exp
				p.nextToken()
				// skip colon
				p.nextToken()
				valueExp := p.parseExpression(LOWEST)
				// skip valueExp
				p.nextToken()
				ident, isIdent := valueExp.(*ast.Identifier)
				if isIdent {
					kvNames[keyExp] = ident
				} else {
					p.error(fmt.Sprintf("invalid type for destructuring, expected identifier or string got %T instead", keyExp), p.peekToken)
					return nil, nil, true
				}
			}
			if p.peekTokenIs(token.RBRACE) {
				break
			}
		}
	} else if isListDestructor {
		p.nextToken()
		for !p.curTokenIs(token.RBRACKET) {
			names = append(names, p.parseIdentifier().(*ast.Identifier))
			if p.peekTokenIs(token.RBRACKET) {
				p.nextToken()
				continue
			}
			if !p.expectPeekIs(token.COMMA) {
				return nil, nil, true
			}
			p.nextToken()
		}
	} else {
		p.error("destructuring needs to be used with [ or { as first token", p.peekToken)
		return nil, nil, true
	}
	return names, kvNames, false
}

// parseVarStatement will try to parse a var statement and if
// successful will return the constructed ast node otherwise nil
func (p *Parser) parseVarStatement() *ast.VarStatement {
	// initialize the var statement with the current var token
	stmt := &ast.VarStatement{Token: p.curToken}

	if p.peekTokenIs(token.LBRACE) || p.peekTokenIs(token.LBRACKET) {
		// This will be supported for parsing destructuring
		p.nextToken()
		stmt.IsListDestructor = p.curTokenIs(token.LBRACKET)
		stmt.IsMapDestructor = p.curTokenIs(token.LBRACE)
		stmtIdents, stmtKVIdents, isErr := p.parseDestructorIdents(stmt.IsMapDestructor, stmt.IsListDestructor)
		if isErr {
			return nil
		}
		stmt.Names = stmtIdents
		stmt.KeyValueNames = stmtKVIdents
	} else if p.peekTokenIs(token.IDENT) {
		p.nextToken()
		stmt.Names = []*ast.Identifier{{Token: p.curToken, Value: p.curToken.Literal}}
	}

	if stmt.IsListDestructor || stmt.IsMapDestructor {
		if !p.expectPeekIs(token.ASSIGN) {
			return nil
		}
	} else {
		if !p.peekTokenIsAssignmentToken() {
			p.error(fmt.Sprintf("expected '%s' got %s instead", token.ASSIGN.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
			return nil
		}
		if p.peekTokenIsAssignmentToken() {
			// nextToken used to be in the peekTokenIsAssignmentToken method which meant it would assign this to nothing
			p.nextToken()
			stmt.AssignmentToken = p.curToken
		}
	}

	p.nextToken()

	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

// parseValStatement will try to parse a val statement and if
// successful will return the constructed ast node otherwise nil
func (p *Parser) parseValStatement() *ast.ValStatement {
	// initialize the val statement with the current val token
	stmt := &ast.ValStatement{Token: p.curToken}

	if p.peekTokenIs(token.LBRACE) || p.peekTokenIs(token.LBRACKET) {
		// This will be supported for parsing destructuring
		p.nextToken()
		stmt.IsListDestructor = p.curTokenIs(token.LBRACKET)
		stmt.IsMapDestructor = p.curTokenIs(token.LBRACE)
		stmtIdents, stmtKVIdents, isErr := p.parseDestructorIdents(stmt.IsMapDestructor, stmt.IsListDestructor)
		if isErr {
			return nil
		}
		stmt.Names = stmtIdents
		stmt.KeyValueNames = stmtKVIdents
	} else if p.peekTokenIs(token.IDENT) {
		p.nextToken()
		stmt.Names = []*ast.Identifier{{Token: p.curToken, Value: p.curToken.Literal}}
	}

	if !p.expectPeekIs(token.ASSIGN) {
		return nil
	}

	p.nextToken()

	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseReturnStatement() *ast.ReturnStatement {
	// initialize a return statement node with the current token.RETURN
	stmt := &ast.ReturnStatement{Token: p.curToken}

	// skip over the token.RETURN
	p.nextToken()

	stmt.ReturnValue = p.parseExpression(LOWEST)

	for p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseFunctionLiteralStatement() *ast.FunctionStatement {
	lit := &ast.FunctionStatement{Token: p.curToken}

	if !p.expectPeekIs(token.IDENT) {
		return nil
	}

	lit.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeekIs(token.LPAREN) {
		return nil
	}

	lit.Parameters, lit.ParameterExpressions = p.parseFunctionParameters()

	if !p.expectPeekIs(token.LBRACE) {
		return nil
	}

	lit.Body = p.parseBlockStatement()

	return lit
}

// Expressions

// parseExpression will see if their is an associated parsing function
// with a token and return the parsed ast.Expression
func (p *Parser) parseExpression(precedence int) ast.Expression {
	if p.depth >= maxParseDepth {
		p.error("expression nested too deeply", p.curToken)
		return nil
	}
	p.depth++
	prefix := prefixParseFuns[p.curToken.Type]
	if prefix == nil {
		p.error(fmt.Sprintf("unexpected %s", p.curToken.Literal), p.curToken)
		p.depth--
		return nil
	}
	leftExp := prefix(p)

	// TODO: I think if we want mandatory semicolons this is where wed put it
	for !p.peekTokenIs(token.SEMICOLON) && precedence < p.peekPrecedence() {
		infix := infixParseFuns[p.peekToken.Type]
		if infix == nil {
			break
		}

		p.nextToken()
		leftExp = infix(p, leftExp)
	}
	p.depth--
	return leftExp
}

// parseExpressionStatement will create an ast.ExpressionStatement
// and return it with the properly fully parsed Expression
func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	stmt := &ast.ExpressionStatement{Token: p.curToken}
	stmt.Expression = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return stmt
}

// parseIdentifier will return the identifier expression node
func (p *Parser) parseIdentifier() ast.Expression {
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
}

// parseIntegerLiteral will return the integer literal ast node
func (p *Parser) parseIntegerLiteral() ast.Expression {
	lit := &ast.IntegerLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	value, err := strconv.ParseInt(tokenLiteral, 0, 64)
	if err != nil {
		bigInt := new(big.Int)
		bigValue, ok := bigInt.SetString(tokenLiteral, 10)
		if ok {
			bigLit := &ast.BigIntegerLiteral{Token: p.curToken}
			bigLit.Value = bigValue
			return bigLit
		}
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.INT.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// ExactFloat64 uses decimal package to convert both numbers simultaneously to see if they
// are equal when rounded by default
func ExactFloat64(s string) (float64, bool, *decimal.Decimal) {
	if i, err := strconv.ParseInt(s, 10, 64); err == nil && (i != 0 || !strings.HasPrefix(s, "-")) {
		if i >= -(1<<53) && i <= 1<<53 {
			return float64(i), true, nil
		}
	}
	trimmed := strings.TrimSpace(s)
	f, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, false, nil
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return f, true, nil
	}
	if s == trimmed && !strings.ContainsRune(s, '_') {
		if inNeg, inDigits, inExp, inOk := canonicalDecimal(s); inOk {
			if fNeg, fDigits, fExp, fOk := canonicalDecimal(strconv.FormatFloat(f, 'g', -1, 64)); fOk && inNeg == fNeg && inDigits == fDigits && inExp == fExp {
				return f, true, nil
			}
		}
	}
	fromPotentiallyRoundedFloat := decimal.NewFromFloat(f)
	fromString, err := decimal.NewFromString(s)
	if err != nil {
		return 0, false, nil
	}

	if fromPotentiallyRoundedFloat.Equal(fromString) {
		return f, true, nil
	}
	return 0, false, &fromString
}

// parseFloatLiteral will return the float literal ast node
func (p *Parser) parseFloatLiteral() ast.Expression {
	lit := &ast.FloatLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	exactF, ok, maybeDecimal := ExactFloat64(tokenLiteral)
	if ok {
		lit.Value = exactF
		return lit
	}
	if maybeDecimal != nil {
		bigLit := &ast.BigFloatLiteral{Token: p.curToken}
		bigLit.Value = *maybeDecimal
		return bigLit
	}
	p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.FLOAT.UserFriendlyName()), p.curToken)
	return nil
}

// parseHexLiteral will return the Hex literal ast node
func (p *Parser) parseHexLiteral() ast.Expression {
	lit := &ast.HexLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "0x", "")
	value, err := strconv.ParseUint(tokenLiteral, 16, 64)
	if err != nil {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.HEX.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parseOctalLiteral will return the Octal literal ast node
func (p *Parser) parseOctalLiteral() ast.Expression {
	lit := &ast.OctalLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "0o", "")
	value, err := strconv.ParseUint(tokenLiteral, 8, 64)
	if err != nil {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.OCTAL.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parseBinaryLiteral will return the Binary literal ast node
func (p *Parser) parseBinaryLiteral() ast.Expression {
	lit := &ast.BinaryLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "0b", "")
	value, err := strconv.ParseUint(tokenLiteral, 2, 64)
	if err != nil {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.BINARY.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parseUIntegerLiteral will return the UInteger literal ast node
func (p *Parser) parseUIntegerLiteral() ast.Expression {
	lit := &ast.UIntegerLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "0u", "")
	value, err := strconv.ParseUint(tokenLiteral, 10, 64)
	if err != nil {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.UINT.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parseBigIntegerLiteral will return the BigInteger literal ast node
func (p *Parser) parseBigIntegerLiteral() ast.Expression {
	lit := &ast.BigIntegerLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "n", "")
	bi := new(big.Int)
	value, ok := bi.SetString(tokenLiteral, 10)
	if !ok {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.BIGINT.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parseBigFloatLiteral will return the BigFloat literal ast node
func (p *Parser) parseBigFloatLiteral() ast.Expression {
	lit := &ast.BigFloatLiteral{Token: p.curToken}
	tokenLiteral := stripNumericUnderscores(p.curToken.Literal)
	tokenLiteral = strings.ReplaceAll(tokenLiteral, "n", "")
	value, err := decimal.NewFromString(tokenLiteral)
	if err != nil {
		p.error(fmt.Sprintf("could not parse %q as %s", p.curToken.Literal, token.BIGFLOAT.UserFriendlyName()), p.curToken)
		return nil
	}
	lit.Value = value
	return lit
}

// parsePrefixExpression parses the prefix expression and returns the ast node
func (p *Parser) parsePrefixExpression() ast.Expression {
	expression := &ast.PrefixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
	}
	// once we assign the prefix token we skip over it
	p.nextToken()
	expression.Right = p.parseExpression(PREFIX)
	return expression
}

// parseInfixExpression parses the infix expression and returns the ast node
func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	expression := &ast.InfixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
		Left:     left,
	}

	precedence := p.curPrecedence()
	if p.curTokenIs(token.RSHIFT) && p.peekTokenIs(token.SEMICOLON) {
		expression := &ast.PostfixExpression{
			Operator: p.curToken.Literal,
			Token:    p.curToken,
			Left:     left,
		}
		if !p.expectPeekIs(token.SEMICOLON) {
			return nil
		}
		return expression
	}
	p.nextToken()

	expression.Right = p.parseExpression(precedence)
	return expression
}

// parseBoolean returns a boolean ast node (which is an expression) with the
// value coming from testing if it is true
func (p *Parser) parseBoolean() ast.Expression {
	return &ast.Boolean{Token: p.curToken, Value: p.curTokenIs(token.TRUE)}
}

var AST_NULL = &ast.Null{}

func (p *Parser) parseNullKeyword() ast.Expression {
	return AST_NULL
}

func (p *Parser) parseEvalExpression() ast.Expression {
	ee := &ast.EvalExpression{
		Token: p.curToken,
	}
	if !p.expectPeekIs(token.LPAREN) {
		return nil
	}
	strToEvalExpression := p.parseExpression(LOWEST)
	ee.StrToEval = strToEvalExpression
	if !p.curTokenIs(token.RPAREN) {
		p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
		return nil
	}
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return ee
}

func (p *Parser) parseSpawnExpression() ast.Expression {
	se := &ast.SpawnExpression{
		Token: p.curToken,
	}
	p.nextToken()
	se.Arguments, _, _ = p.parseExpressionList(token.RPAREN)
	return se
}

func (p *Parser) parseDeferExpression() ast.Expression {
	se := &ast.DeferExpression{
		Token: p.curToken,
	}
	p.nextToken()
	se.Arguments, _, _ = p.parseExpressionList(token.RPAREN)
	return se
}

func (p *Parser) parseSelfExpression() ast.Expression {
	se := &ast.SelfExpression{
		Token: p.curToken,
	}
	if !p.expectPeekIs(token.LPAREN) {
		return nil
	}
	if !p.expectPeekIs(token.RPAREN) {
		return nil
	}
	return se
}

func (p *Parser) parseFromStatement() ast.Statement {
	stmt := &ast.ImportStatement{
		Token: p.curToken,
		Alias: nil,

		IdentsToImport: []*ast.Identifier{},
		ImportAll:      false,
	}

	// return nil if the next token is not an import token
	if !p.expectPeekIs(token.IMPORT_PATH) {
		return nil
	}

	// set the statement name to the identifier with the current token being
	// token.IDENT and the value being the actual string of the identifier
	stmt.Path = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	if !p.expectPeekIs(token.IMPORT) {
		return nil
	}
	// skip over import
	p.nextToken()

	if p.curTokenIs(token.STAR) {
		// p.nextToken()
		// For some reason we dont need to call next token here?
		stmt.ImportAll = true
		return stmt
	}
	savedPoint := p.peekToken
	// Because we want to use {} we now do this via parseMapOrSet and hope its a set of idents
	list := p.parseMapOrSetLiteral()
	if _, ok := list.(*ast.SetLiteral); !ok {
		p.error(fmt.Sprintf("expected {brackets} to import multiple identifiers got %T instead", list), savedPoint)
		return nil
	}
	for _, e := range list.(*ast.SetLiteral).Elements {
		v, ok := e.(*ast.Identifier)
		if !ok {
			p.error(fmt.Sprintf("expected import elements to be identifiers got %s instead", v), savedPoint)
			return nil
		}
		stmt.IdentsToImport = append(stmt.IdentsToImport, v)
	}

	return stmt
}

func (p *Parser) parseImportStatement() ast.Statement {
	stmt := &ast.ImportStatement{
		Token: p.curToken,
		Alias: nil,

		IdentsToImport: []*ast.Identifier{},
		ImportAll:      false,
	}

	// return nil if the next token is not an import token
	if !p.expectPeekIs(token.IMPORT_PATH) {
		return nil
	}

	// set the statement name to the identifier with the current token being
	// token.IDENT and the value being the actual string of the identifier
	stmt.Path = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	if p.peekTokenIs(token.AS) {
		p.nextToken()
		if !p.expectPeekIs(token.IDENT) {
			return nil
		}
		stmt.Alias = &ast.Identifier{Value: p.curToken.Literal}
		// TODO: p.nextToken()?
	}
	// p.nextToken()
	return stmt
}

func (p *Parser) parseBreakStatement() ast.Statement {
	bks := &ast.BreakStatement{
		Token: p.curToken,
	}
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return bks
}

func (p *Parser) parseContinueStatement() ast.Statement {
	cs := &ast.ContinueStatement{
		Token: p.curToken,
	}
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return cs
}

// parseParenGroupExpression parses a parenthesis grouped expression
func (p *Parser) parseParenGroupExpresion() ast.Expression {
	// skip the paren
	p.nextToken()

	exp := p.parseExpression(LOWEST)

	if !p.expectPeekIs(token.RPAREN) {
		return nil
	}

	return exp
}

// parseIfExpression parses an if expression
func (p *Parser) parseIfExpression() ast.Expression {
	expression := &ast.IfExpression{Token: p.curToken, Conditions: []ast.Expression{}, Consequences: []*ast.BlockStatement{}}
	for {
		if p.curTokenIs(token.IF) {
			p.nextToken()
		}
		// parse the (group) expression as the condition
		expression.Conditions = append(expression.Conditions, p.parseExpression(LOWEST))
		if !p.expectPeekIs(token.LBRACE) {
			return nil
		}
		expression.Consequences = append(expression.Consequences, p.parseBlockStatement())
		if p.peekTokenIs(token.ELSE) {
			// if token == ELSE skip over it and parse the other block
			p.nextToken()

			if p.peekTokenIs(token.IF) {
				p.nextToken()
				continue
			}
			if !p.expectPeekIs(token.LBRACE) {
				return nil
			}
			expression.Alternative = p.parseBlockStatement()
			break
		} else {
			break
		}
	}

	return expression
}

// parseBlockStatement parses a block statement and returns a block statement ast node
func (p *Parser) parseBlockStatement() *ast.BlockStatement {
	block := &ast.BlockStatement{Token: p.curToken}
	block.Statements = []ast.Statement{}
	block.HelpStrTokens = []string{}

	// skip over the LBRACE
	p.nextToken()

	for p.curTokenIs(token.DOCSTRING_COMMENT) {
		block.HelpStrTokens = append(block.HelpStrTokens, strings.TrimLeft(p.curToken.Literal, " \t"))
		p.nextToken()
	}

	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		// consume tokens and parse statements as necessary
		p.nextToken()
	}
	return block
}

func (p *Parser) parseFunctionLiteral() ast.Expression {
	lit := &ast.FunctionLiteral{Token: p.curToken}

	if !p.expectPeekIs(token.LPAREN) {
		return nil
	}

	lit.Parameters, lit.ParameterExpressions = p.parseFunctionParameters()

	if !p.expectPeekIs(token.LBRACE) {
		return nil
	}

	lit.Body = p.parseBlockStatement()

	return lit
}

// parseFunctionParameters parses function parameters
func (p *Parser) parseFunctionParameters() ([]*ast.Identifier, []ast.Expression) {
	identifiers := []*ast.Identifier{}
	defaultParameters := []ast.Expression{}

	if p.peekTokenIs(token.RPAREN) {
		p.nextToken()
		return identifiers, defaultParameters
	}

	p.nextToken()
	val := p.parseExpression(LOWEST)
	switch val.(type) {
	case *ast.AssignmentExpression:
		assignedExpression := val.(*ast.AssignmentExpression)
		ident := assignedExpression.Left.(*ast.Identifier)
		identifiers = append(identifiers, ident)
		defaultParameters = append(defaultParameters, assignedExpression.Value)
	case *ast.Identifier:
		ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		identifiers = append(identifiers, ident)
		defaultParameters = append(defaultParameters, nil)
	default:
		if val == nil {
			p.error(fmt.Sprintf("expected %s or identifier got <nil> instead", token.IDENT.UserFriendlyName()), p.curToken)
		} else {
			p.error(fmt.Sprintf("expected %s or identifier got %q instead", token.IDENT.UserFriendlyName(), val.String()), p.curToken)
		}
		return nil, nil
	}

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()

		if p.curTokenIs(token.RPAREN) {
			break
		}

		val := p.parseExpression(LOWEST)
		switch val.(type) {
		case *ast.AssignmentExpression:
			assignedExpression := val.(*ast.AssignmentExpression)
			ident := assignedExpression.Left.(*ast.Identifier)
			identifiers = append(identifiers, ident)
			defaultParameters = append(defaultParameters, assignedExpression.Value)
		case *ast.Identifier:
			ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
			identifiers = append(identifiers, ident)
			defaultParameters = append(defaultParameters, nil)
		default:
			if val == nil {
				p.error(fmt.Sprintf("expected %s or identifier got <nil> instead", token.IDENT.UserFriendlyName()), p.curToken)
			} else {
				p.error(fmt.Sprintf("expected %s or identifier got %s instead", token.IDENT.UserFriendlyName(), val.String()), p.curToken)
			}
			return nil, nil
		}
	}

	if p.curTokenIs(token.RPAREN) {
		if p.peekTokenIs(token.RPAREN) {
			p.nextToken()
		}
	} else if !p.expectPeekIs(token.RPAREN) {
		return nil, nil
	}

	return identifiers, defaultParameters
}

// parseLambdaLiteral will parse a lambda expression and return the ast node
func (p *Parser) parseLambdaLiteral() ast.Expression {
	lit := &ast.FunctionLiteral{Token: p.curToken}

	lit.Parameters = p.parseLambdaParameters()

	// If the next token is lbrace, parse the block statement as a body and return
	if p.peekTokenIs(token.LBRACE) {
		p.nextToken()
		lit.Body = p.parseBlockStatement()
		return lit
	}
	if !p.curTokenIs(token.RARROW) {
		p.error(fmt.Sprintf("expected %s got %s instead", token.RARROW.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
		return nil
	}
	p.nextToken()
	// Otherwise only parse the next statement
	lit.Body = &ast.BlockStatement{Statements: []ast.Statement{}}
	stmt := p.parseStatement()
	lit.Body.Statements = append(lit.Body.Statements, stmt)
	return lit
}

func (p *Parser) parseLambdaLiteralWithEmptyArgs() ast.Expression {
	if !p.expectPeekIs(token.RARROW) {
		return nil
	}
	lit := &ast.FunctionLiteral{Token: p.curToken, Parameters: []*ast.Identifier{}}
	// If the next token is lbrace, parse the block statement as a body and return
	if p.peekTokenIs(token.LBRACE) {
		p.nextToken()
		lit.Body = p.parseBlockStatement()
		return lit
	}
	p.nextToken()
	// Otherwise only parse the next statement
	lit.Body = &ast.BlockStatement{Statements: []ast.Statement{}}
	stmt := p.parseStatement()
	lit.Body.Statements = append(lit.Body.Statements, stmt)
	return lit
}

// parseLambdaParameters will parse the parameters of a lambda expression and return the identitiers
func (p *Parser) parseLambdaParameters() []*ast.Identifier {
	identifiers := []*ast.Identifier{}

	if p.peekTokenIs(token.PIPE) {
		p.nextToken()
		return identifiers
	}

	p.nextToken()

	ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	identifiers = append(identifiers, ident)

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()

		if p.curTokenIs(token.PIPE) {
			break
		}

		ident := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		identifiers = append(identifiers, ident)
	}

	if p.curTokenIs(token.PIPE) {
		p.nextToken()
	} else if !p.expectPeekIs(token.PIPE) || !p.expectPeekIs(token.RARROW) {
		return nil
	}

	return identifiers
}

// parseCallExpression will parse the call expression and return the ast node
func (p *Parser) parseCallExpression(function ast.Expression) ast.Expression {
	exp := &ast.CallExpression{Token: p.curToken, Function: function}
	exp.Arguments, exp.DefaultArguments, _ = p.parseExpressionList(token.RPAREN)
	return exp
}

func (p *Parser) parseExecStringLiteral() ast.Expression {
	return &ast.ExecStringLiteral{
		Token: p.curToken,
		Value: p.curToken.Literal,
	}
}

// parseRawStringLiteral is just like parse string however it doesnt allow
// for any string interpolation or escape sequences
func (p *Parser) parseRawStringLiteral() ast.Expression {
	return &ast.StringLiteral{
		Token: p.curToken,
		Value: p.curToken.Literal,
	}
}

// parseStringLiteral will parse the string and return its ast node
func (p *Parser) parseStringLiteral() ast.Expression {
	exp := &ast.StringLiteral{
		Token: p.curToken,
		Value: p.curToken.Literal,
	}
	if strings.Contains(exp.Value, "#{") {
		exp.InterpolationValues, exp.OriginalInterpolationString = p.parseStringInterpolationValues(exp.Value)
	}
	return exp
}

// parseRegexLiteral will parse the regex literal and return its ast node
func (p *Parser) parseRegexLiteral() ast.Expression {
	return &ast.RegexLiteral{
		Token: p.curToken,
		Value: p.curToken.Literal,
		Flags: p.curToken.Flags,
	}
}

func (p *Parser) parseByteStringLiteral() ast.Expression {
	return &ast.ByteStringLiteral{
		Token: p.curToken,
		Value: p.curToken.Literal,
	}
}

// parseListLiteral parses a list literal and returns the ast node
func (p *Parser) parseListLiteral() ast.Expression {
	elems, _, isComprehension := p.parseExpressionList(token.RBRACKET)
	if isComprehension && len(elems) == 1 {
		// A comprehension is an expression in its own right. Returning it
		// directly keeps `[[x for x in y]]` (a list holding the result) distinct
		// from `[x for x in y]` (the comprehension itself).
		return elems[0]
	}
	return &ast.ListLiteral{
		Token:    p.curToken,
		Elements: elems,
	}
}

// parseSetLiteral tries to parse and return a Set Literal ast node
func (p *Parser) parseSetLiteral(firstTok token.Token, firstExp ast.Expression) ast.Expression {
	exp := &ast.SetLiteral{Token: firstTok}
	exp.Elements = []ast.Expression{firstExp}
	if !p.peekTokenIs(token.COMMA) && !p.peekTokenIs(token.RBRACE) {
		p.error(fmt.Sprintf("expected %s or %s got %s instead", token.COMMA.UserFriendlyName(), token.RBRACE.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
		return nil
	}
	if p.peekTokenIs(token.COMMA) {
		// Skip curToken and comma token to get to expression to evaluate
		// If its an RBRACE we want to evaluate the single element here so no
		// need to skip ahead
		p.nextToken()
		p.nextToken()
		if p.curTokenIs(token.RBRACE) {
			return exp
		}
	} else if p.peekTokenIs(token.RBRACE) {
		// This is the case where first expression is valid and next element is not there
		// so 1 element sets
		p.nextToken()
		return exp
	}

	for {
		// get into the next exp
		value := p.parseExpression(LOWEST)

		exp.Elements = append(exp.Elements, value)

		if !p.peekTokenIs(token.RBRACE) && !p.expectPeekIs(token.COMMA) {
			return nil
		}
		p.nextToken()
		if p.peekTokenIs(token.RBRACE) && p.curTokenIs(token.RBRACE) {
			// This seems very edge casey but we want to break if the end of a set is an object that ends with a }
			break
		}
		if p.curTokenIs(token.RBRACE) {
			break
		}
	}
	return exp
}

// parseMapOrSetLiteral parses a map and returns an ast expression node
func (p *Parser) parseMapOrSetLiteral() ast.Expression {
	firstTok := p.curToken
	exp := &ast.MapLiteral{Token: firstTok}
	exp.Pairs = make(map[ast.Expression]ast.Expression)
	exp.PairsIndex = make(map[int]ast.Expression)

	i := 0
	for !p.peekTokenIs(token.RBRACE) {
		// get into the map
		p.nextToken()
		key := p.parseExpression(LOWEST)

		if p.peekTokenIs(token.COMMA) || p.peekTokenIs(token.RBRACE) {
			return p.parseSetLiteral(firstTok, key)
		}
		if p.peekTokenIs(token.FOR) {
			return p.parseSetComprehension(firstTok, key)
		}
		if !p.expectPeekIs(token.COLON) {
			return nil
		}
		// get into the next exp
		p.nextToken()
		value := p.parseExpression(LOWEST)
		if p.peekTokenIs(token.FOR) {
			return p.parseMapComprehension(firstTok, key, value)
		}

		exp.Pairs[key] = value
		exp.PairsIndex[i] = key
		i++

		if !p.peekTokenIs(token.RBRACE) && !p.expectPeekIs(token.COMMA) {
			return nil
		}
	}

	if !p.expectPeekIs(token.RBRACE) {
		return nil
	}

	return exp
}

func (p *Parser) parseStructLiteral() ast.Expression {
	firstTok := p.curToken
	exp := &ast.StructLiteral{Token: firstTok}
	exp.Fields = []string{}
	exp.Values = []ast.Expression{}

	keys := make(map[string]struct{})
	for !p.peekTokenIs(token.RBRACE) {
		// get into the map
		p.nextToken()
		key := p.parseIdentifier().(*ast.Identifier)
		if !p.expectIdentIsUnique(key, keys) {
			return nil
		}

		if !p.expectPeekIs(token.COLON) {
			return nil
		}
		// get into the next exp
		p.nextToken()
		value := p.parseExpression(LOWEST)

		exp.Fields = append(exp.Fields, key.Value)
		exp.Values = append(exp.Values, value)

		if !p.peekTokenIs(token.RBRACE) && !p.expectPeekIs(token.COMMA) {
			return nil
		}
	}

	if !p.expectPeekIs(token.RBRACE) {
		return nil
	}

	return exp
}

// parseIndexExpression parses the index expression and returns an ast expression node
func (p *Parser) parseIndexExpression(left ast.Expression) ast.Expression {
	indxExp := &ast.IndexExpression{Token: p.curToken, Left: left}
	// skip over the [
	p.nextToken()
	indxExp.Index = p.parseExpression(LOWEST)

	if !p.expectPeekIs(token.RBRACKET) {
		return nil
	}

	return indxExp
}

// parseMemberAccessExpression parses a dot token to use as an index expression
func (p *Parser) parseMemberAccessExpression(left ast.Expression) ast.Expression {
	dotTok := p.curToken
	// first item needs to be a identifier
	if p.peekTokenIs(token.IDENT) {
		p.nextToken()
		// create a string literal to use as a lookup for member access
		indx := &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
		// Token doesnt matter for this one but we need the rest
		indxExp := &ast.IndexExpression{Token: dotTok, Left: left, Index: indx}
		return indxExp
	} else if p.peekTokenIs(token.INT) {
		p.nextToken()
		i, err := strconv.Atoi(p.curToken.Literal)
		if err != nil {
			return nil
		}
		indx := &ast.IntegerLiteral{Token: p.curToken, Value: int64(i)}
		indxExp := &ast.IndexExpression{Token: dotTok, Left: left, Index: indx}
		return indxExp
	} else {
		p.error(fmt.Sprintf("expected %s got %s instead", token.INT.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
		return nil
	}
}

// parseForStatement parses a for expression and returns the for expressions ast node
func (p *Parser) parseForStatement() ast.Statement {
	exp := &ast.ForStatement{
		Token:   p.curToken,
		UsesVar: false,
	}
	// current token is for, expect next to be lparen
	if p.curTokenIs(token.FOR) {
		p.nextToken()
	}
	shouldExpectRPAREN := p.curTokenIs(token.LPAREN)

	if p.peekTokenIs(token.VAR) || (!shouldExpectRPAREN && p.curTokenIs(token.VAR)) {
		exp.UsesVar = true
		if shouldExpectRPAREN {
			p.nextToken()
		}
		exp.Initializer = p.parseVarStatement()
		if !p.curTokenIs(token.SEMICOLON) {
			p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		}
		p.nextToken()
		exp.Condition = p.parseExpression(LOWEST)
		if !p.expectPeekIs(token.SEMICOLON) {
			return nil
		}
		if !p.curTokenIs(token.SEMICOLON) {
			p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		}
		p.nextToken()
		exp.PostExp = p.parseExpression(LOWEST)
		if shouldExpectRPAREN {
			p.nextToken()
		}
	} else {
		exp.Condition = p.parseExpression(LOWEST)
	}

	if shouldExpectRPAREN && !p.curTokenIs(token.RPAREN) {
		p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
		return nil
	}
	if !p.expectPeekIs(token.LBRACE) {
		return nil
	}
	exp.Consequence = p.parseBlockStatement()
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return exp
}

// parseAssignmentExpression will return a parsed assignment as an Expression ast node
func (p *Parser) parseAssignmentExpression(exp ast.Expression) ast.Expression {
	switch node := exp.(type) {
	case *ast.Identifier, *ast.IndexExpression:
	default:
		p.error(fmt.Sprintf("expected identifier or index expression on left got %T instead", node), p.curToken)
		return nil
	}

	ae := &ast.AssignmentExpression{Token: p.curToken, Left: exp}

	p.nextToken()

	ae.Value = p.parseExpression(LOWEST)

	return ae
}

var defaultMatchCondition = []ast.Expression{
	&ast.Identifier{
		Token: token.Token{
			Type:           token.IDENT,
			Literal:        "_",
			Filepath:       "", // Filled in when used
			LineNumber:     0,  // Filled in when used
			PositionInLine: 0,  // Filled in when used
		},
		Value: "_",
	},
}

var defaultMatchConsequence = &ast.BlockStatement{
	Token: token.Token{
		Type:           token.LBRACE,
		Literal:        "{",
		Filepath:       "", // Filled in when used
		LineNumber:     0,  // Filled in when used
		PositionInLine: 0,  // Filled in when used
	},
	Statements: []ast.Statement{
		&ast.ExpressionStatement{
			Token: token.Token{
				Type:           token.NULL_KW,
				Literal:        "null",
				Filepath:       "", // Filled in when used
				LineNumber:     0,  // Filled in when used
				PositionInLine: 0,  // Filled in when used
			},
			Expression: AST_NULL,
		},
	},
	HelpStrTokens: []string{},
}

func (p *Parser) parseMatchExpression() ast.Expression {
	me := &ast.MatchExpression{Token: p.curToken,
		Conditions:   [][]ast.Expression{},
		Consequences: []*ast.BlockStatement{},
	}
	if !p.peekTokenIs(token.LBRACE) {
		// Skip over the `match` statement to the value to bind
		p.nextToken()
		me.OptionalValue = p.parseExpression(LOWEST)
	}
	if !p.expectPeekIs(token.LBRACE) {
		return nil
	}
	p.nextToken()
	foundDefaultMatchCondition := false
	for {
		var exprConds []ast.Expression
		for {
			expr := p.parseExpression(LOWEST)
			if ident, ok := expr.(*ast.Identifier); ok {
				if ident.Value == defaultMatchCondition[0].(*ast.Identifier).Value {
					foundDefaultMatchCondition = true
				}
			}
			exprConds = append(exprConds, expr)
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
				p.nextToken()
				continue
			}
			if !p.expectPeekIs(token.RARROW) {
				return nil
			} else {
				break
			}
		}
		me.Conditions = append(me.Conditions, exprConds)
		p.nextToken()
		me.Consequences = append(me.Consequences, p.parseBlockStatement())
		if p.curTokenIs(token.RBRACE) && p.peekTokenIs(token.COMMA) {
			p.nextToken() // skip comma
		} else if p.curTokenIs(token.RBRACE) && p.peekTokenIs(token.RBRACE) {
			p.nextToken() // skip outer RBRACE (no trailing comma)
			break
		} else {
			p.error(fmt.Sprintf("expected %s or %s got %s instead", token.COMMA.UserFriendlyName(), token.RBRACE.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
			return nil
		}
		p.nextToken()
		if p.curTokenIs(token.RBRACE) {
			break
		}
	}
	// Pre-populate default case so compiler can correctly handle scenarios where no match legs match and provide null anyways rather than crashing
	if !foundDefaultMatchCondition {
		defaultMatchCondition[0].(*ast.Identifier).Token.Filepath = p.curToken.Filepath
		defaultMatchCondition[0].(*ast.Identifier).Token.LineNumber = p.curToken.LineNumber
		defaultMatchCondition[0].(*ast.Identifier).Token.PositionInLine = p.curToken.PositionInLine
		me.Conditions = append(me.Conditions, defaultMatchCondition)
		defaultMatchConsequence.Token.Filepath = p.curToken.Filepath
		defaultMatchConsequence.Token.LineNumber = p.curToken.LineNumber
		defaultMatchConsequence.Token.PositionInLine = p.curToken.PositionInLine
		defaultMatchConsequence.Statements[0].(*ast.ExpressionStatement).Token.Filepath = p.curToken.Filepath
		defaultMatchConsequence.Statements[0].(*ast.ExpressionStatement).Token.LineNumber = p.curToken.LineNumber
		defaultMatchConsequence.Statements[0].(*ast.ExpressionStatement).Token.PositionInLine = p.curToken.PositionInLine
		me.Consequences = append(me.Consequences, defaultMatchConsequence)
	}
	return me
}

func (p *Parser) parseTryCatchBlock() *ast.TryCatchStatement {
	t := p.curToken
	p.nextToken()
	tryBlock := p.parseBlockStatement()
	var catchIdent *ast.Identifier
	var catchBlock *ast.BlockStatement
	var finallyBlock *ast.BlockStatement
	if !p.peekTokenIs(token.CATCH) && !p.peekTokenIs(token.FINALLY) {
		p.error(fmt.Sprintf("expected %s or %s got %s instead", token.CATCH.UserFriendlyName(), token.FINALLY.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
		return nil
	}
	if p.peekTokenIs(token.CATCH) {
		p.nextToken()
		if !p.expectPeekIs(token.LPAREN) {
			return nil
		}
		if !p.expectPeekIs(token.IDENT) {
			return nil
		}
		catchIdent = p.parseIdentifier().(*ast.Identifier)
		if !p.expectPeekIs(token.RPAREN) {
			return nil
		}
		p.nextToken()
		catchBlock = p.parseBlockStatement()
	} else {
		// Cant use 'expectPeekIs' because it consumes the token (which is done below)
		if !p.peekTokenIs(token.FINALLY) {
			return nil
		}
	}
	if p.peekTokenIs(token.FINALLY) {
		p.nextToken() // Skip }
		p.nextToken() // Skip finally
		finallyBlock = p.parseBlockStatement()
	}
	return &ast.TryCatchStatement{
		Token:           t,
		TryBlock:        tryBlock,
		CatchIdentifier: catchIdent,
		CatchBlock:      catchBlock,
		FinallyBlock:    finallyBlock,
	}
}

// Helper functions

// parseExpressionList takes an end token and returns the slice
// of expressions that make up the list. The final bool reports that the list was
// actually a comprehension parsed at this level, which lets the caller return the
// comprehension node directly instead of wrapping it in a list literal.
func (p *Parser) parseExpressionList(end token.Type) ([]ast.Expression, map[string]ast.Expression, bool) {
	list := []ast.Expression{}
	var defaultArgs map[string]ast.Expression

	if p.peekTokenIs(end) {
		p.nextToken()
		return list, defaultArgs, false
	}

	p.nextToken()
	val := p.parseExpression(LOWEST)
	assignmentExpression, ok := val.(*ast.AssignmentExpression)
	if ok {
		if defaultArgs == nil {
			defaultArgs = make(map[string]ast.Expression)
		}
		identString := assignmentExpression.Left.String()
		defaultArgs[identString] = assignmentExpression.Value
	} else {
		if p.peekTokenIs(token.FOR) {
			return p.parseListComprehension(val), nil, true
		}
		list = append(list, val)
	}

	skipEndPeek := false
	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()
		if (p.curTokenIs(token.RBRACKET) && end == token.RBRACKET) || (p.curTokenIs(token.RPAREN) && end == token.RPAREN) {
			skipEndPeek = true
			break
		}
		val := p.parseExpression(LOWEST)
		assignmentExpression, ok := val.(*ast.AssignmentExpression)
		if ok {
			if defaultArgs == nil {
				defaultArgs = make(map[string]ast.Expression)
			}
			identString := assignmentExpression.Left.String()
			defaultArgs[identString] = assignmentExpression.Value
		} else {
			list = append(list, val)
		}
	}

	if !skipEndPeek && !p.expectPeekIs(end) {
		return nil, nil, false
	} else if skipEndPeek && !p.curTokenIs(end) {
		p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
		return nil, nil, false
	}

	return list, defaultArgs, false
}

type comprehensionClause struct {
	condStr        string
	ifCond         ast.Expression
	condition      ast.Expression
	initializer    *ast.VarStatement
	postExpression ast.Expression
}

func astCompClauses(clauses []comprehensionClause) []ast.CompClause {
	result := make([]ast.CompClause, len(clauses))
	for i, c := range clauses {
		result[i] = ast.CompClause{
			Condition:      c.condition,
			Initializer:    c.initializer,
			PostExpression: c.postExpression,
			IfCondition:    c.ifCond,
		}
	}
	return result
}

// comprehensionSource rebuilds the for/if part of a comprehension as source. An
// outer comprehension builds its body from String() calls, so a nested
// comprehension has to render as an expression such as `[x for (x in y)]`
// rather than as its desugared statement program.
func comprehensionSource(leading string, clauses []comprehensionClause, trailing string) string {
	var sb strings.Builder
	sb.WriteString(leading)
	for _, c := range clauses {
		sb.WriteString(" for ")
		sb.WriteString(c.condStr)
		if c.ifCond != nil {
			sb.WriteString(" if ")
			sb.WriteString(c.ifCond.String())
		}
	}
	sb.WriteString(trailing)
	return sb.String()
}

func (p *Parser) parseComprehensionCondition() (string, ast.Expression) {
	expCond := p.parseExpression(LOWEST)
	if expCond == nil {
		return "", nil
	}
	return expCond.String(), expCond
}

func (p *Parser) parseListComprehension(valueToBind ast.Expression) []ast.Expression {
	p.nextToken()
	clauses := []comprehensionClause{}
	for {
		shouldExpectRPAREN := false
		if p.peekTokenIs(token.LPAREN) {
			p.nextToken()
			shouldExpectRPAREN = true
		}
		if p.curTokenIs(token.FOR) {
			p.nextToken()
		}
		skipLparen := p.curTokenIs(token.LPAREN) && p.peekTokenIs(token.VAR)
		parseNewFor := p.curTokenIs(token.VAR) || skipLparen
		condStr := ""
		var condition ast.Expression
		var initializer *ast.VarStatement
		var postExpression ast.Expression
		if parseNewFor {
			if skipLparen {
				p.nextToken()
			}
			varStmt := p.parseVarStatement()
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			cond := p.parseExpression(LOWEST)
			if !p.expectPeekIs(token.SEMICOLON) {
				return nil
			}
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			postExp := p.parseExpression(LOWEST)
			condStr = fmt.Sprintf("(%s; %s; %s)", varStmt, cond, postExp)
			condition = cond
			initializer = varStmt
			postExpression = postExp
			if skipLparen {
				p.nextToken()
			}
		} else {
			condStr, condition = p.parseComprehensionCondition()
			if condition == nil {
				return nil
			}
		}
		if shouldExpectRPAREN && !p.curTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		} else if !shouldExpectRPAREN && p.peekTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s here got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		}
		if p.peekTokenIs(token.RPAREN) {
			p.nextToken()
		}
		var ifCond ast.Expression
		if p.peekTokenIs(token.IF) {
			p.nextToken()
			p.nextToken()
			ifCond = p.parseExpression(LOWEST)
		}
		clauses = append(clauses, comprehensionClause{
			condStr:        condStr,
			ifCond:         ifCond,
			condition:      condition,
			initializer:    initializer,
			postExpression: postExpression,
		})
		if p.peekTokenIs(token.FOR) {
			p.nextToken()
			continue
		}
		break
	}
	if valueToBind == nil {
		return nil
	}
	source := comprehensionSource("["+valueToBind.String(), clauses, "]")
	if !p.expectPeekIs(token.RBRACKET) {
		return nil
	}
	return []ast.Expression{&ast.ListCompLiteral{
		NonEvaluatedProgram: source,
		Source:              source,
		Clauses:             astCompClauses(clauses),
		Body:                valueToBind,
	}}
}

func (p *Parser) parseMapComprehension(tok token.Token, key, value ast.Expression) ast.Expression {
	p.nextToken()
	clauses := []comprehensionClause{}
	for {
		shouldExpectRPAREN := false
		if p.peekTokenIs(token.LPAREN) {
			p.nextToken()
			shouldExpectRPAREN = true
		}
		if p.curTokenIs(token.FOR) {
			p.nextToken()
		}
		skipLparen := p.curTokenIs(token.LPAREN) && p.peekTokenIs(token.VAR)
		parseNewFor := p.curTokenIs(token.VAR) || skipLparen
		condStr := ""
		var condition ast.Expression
		var initializer *ast.VarStatement
		var postExpression ast.Expression
		if parseNewFor {
			if skipLparen {
				p.nextToken()
			}
			varStmt := p.parseVarStatement()
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			cond := p.parseExpression(LOWEST)
			if !p.expectPeekIs(token.SEMICOLON) {
				return nil
			}
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			postExp := p.parseExpression(LOWEST)
			condStr = fmt.Sprintf("(%s; %s; %s)", varStmt, cond, postExp)
			condition = cond
			initializer = varStmt
			postExpression = postExp
			if skipLparen {
				p.nextToken()
			}
		} else {
			condStr, condition = p.parseComprehensionCondition()
			if condition == nil {
				return nil
			}
		}
		if shouldExpectRPAREN && !p.curTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		} else if !shouldExpectRPAREN && p.peekTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s here got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		}
		if p.peekTokenIs(token.RPAREN) {
			p.nextToken()
		}
		var ifCond ast.Expression
		if p.peekTokenIs(token.IF) {
			p.nextToken()
			p.nextToken()
			ifCond = p.parseExpression(LOWEST)
		}
		clauses = append(clauses, comprehensionClause{
			condStr:        condStr,
			ifCond:         ifCond,
			condition:      condition,
			initializer:    initializer,
			postExpression: postExpression,
		})
		if p.peekTokenIs(token.FOR) {
			p.nextToken()
			continue
		}
		break
	}
	if key == nil || value == nil {
		return nil
	}
	source := comprehensionSource("{"+key.String()+": "+value.String(), clauses, "}")
	if !p.expectPeekIs(token.RBRACE) {
		return nil
	}
	return &ast.MapCompLiteral{
		Token:               tok,
		NonEvaluatedProgram: source,
		Source:              source,
		Clauses:             astCompClauses(clauses),
		Key:                 key,
		Value:               value,
	}
}

func (p *Parser) parseSetComprehension(tok token.Token, value ast.Expression) ast.Expression {
	p.nextToken()
	clauses := []comprehensionClause{}
	for {
		shouldExpectRPAREN := false
		if p.peekTokenIs(token.LPAREN) {
			p.nextToken()
			shouldExpectRPAREN = true
		}
		if p.curTokenIs(token.FOR) {
			p.nextToken()
		}
		skipLparen := p.curTokenIs(token.LPAREN) && p.peekTokenIs(token.VAR)
		parseNewFor := p.curTokenIs(token.VAR) || skipLparen
		condStr := ""
		var condition ast.Expression
		var initializer *ast.VarStatement
		var postExpression ast.Expression
		if parseNewFor {
			if skipLparen {
				p.nextToken()
			}
			varStmt := p.parseVarStatement()
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			cond := p.parseExpression(LOWEST)
			if !p.expectPeekIs(token.SEMICOLON) {
				return nil
			}
			if !p.curTokenIs(token.SEMICOLON) {
				p.error(fmt.Sprintf("expected %s here got %s instead", token.SEMICOLON.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
				return nil
			}
			p.nextToken()
			postExp := p.parseExpression(LOWEST)
			condStr = fmt.Sprintf("(%s; %s; %s)", varStmt, cond, postExp)
			condition = cond
			initializer = varStmt
			postExpression = postExp
			if skipLparen {
				p.nextToken()
			}
		} else {
			condStr, condition = p.parseComprehensionCondition()
			if condition == nil {
				return nil
			}
		}
		if shouldExpectRPAREN && !p.curTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		} else if !shouldExpectRPAREN && p.peekTokenIs(token.RPAREN) {
			p.error(fmt.Sprintf("expected %s here got %s instead", token.RPAREN.UserFriendlyName(), p.curToken.Type.UserFriendlyName()), p.curToken)
			return nil
		}
		if p.peekTokenIs(token.RPAREN) {
			p.nextToken()
		}
		var ifCond ast.Expression
		if p.peekTokenIs(token.IF) {
			p.nextToken()
			p.nextToken()
			ifCond = p.parseExpression(LOWEST)
		}
		clauses = append(clauses, comprehensionClause{
			condStr:        condStr,
			ifCond:         ifCond,
			condition:      condition,
			initializer:    initializer,
			postExpression: postExpression,
		})
		if p.peekTokenIs(token.FOR) {
			p.nextToken()
			continue
		}
		break
	}
	if value == nil {
		return nil
	}
	source := comprehensionSource("{"+value.String(), clauses, "}")
	if !p.expectPeekIs(token.RBRACE) {
		return nil
	}
	return &ast.SetCompLiteral{
		Token:               tok,
		NonEvaluatedProgram: source,
		Source:              source,
		Clauses:             astCompClauses(clauses),
		Value:               value,
	}
}

func (p *Parser) tokenizeInterpolation(src string) []token.Token {
	l := lexer.New(src, "<internal:StringInterpolation>")
	tokens := make([]token.Token, 0, 4)
	for {
		tok := l.NextToken()
		if tok.Type == token.ILLEGAL {
			p.error(fmt.Sprintf("%s token encountered. got=%q", tok.Type, tok.Literal), tok)
		}
		tokens = append(tokens, tok)
		if tok.Type == token.EOF {
			break
		}
	}
	return tokens
}

// parseStringInterpolationValues helps with parsing string interpolation values
func (p *Parser) parseStringInterpolationValues(value string) ([]ast.Expression, []string) {
	interps := []ast.Expression{}
	origStrings := []string{}
	searchFrom := 0
	for {
		rel := strings.Index(value[searchFrom:], "#{")
		if rel == -1 {
			break
		}
		start := searchFrom + rel
		exprStart := start + 2
		closeRel := strings.IndexByte(value[exprStart:], '}')
		if closeRel == -1 {
			p.error("unterminated string interpolation, expected }", p.curToken)
			break
		}
		exprEnd := exprStart + closeRel
		tokens := p.tokenizeInterpolation(value[exprStart:exprEnd])
		origStrings = append(origStrings, value[start:exprEnd+1])
		parseString := newParserFromTokens(tokens)
		parsedExp := parseString.parseExpression(LOWEST)
		if parsedExp == nil {
			interps = append(interps, &ast.StringLiteral{Value: ""})
		} else {
			interps = append(interps, parsedExp)
		}
		searchFrom = exprEnd + 1
	}
	return interps, origStrings
}

// curTokenIs will check if the given token type matches the
// parsers current token's type
func (p *Parser) curTokenIs(t token.Type) bool {
	return p.curToken.Type == t
}

// peekTokenIs will check if the given token type matches the
// parsers current token's type
func (p *Parser) peekTokenIs(t token.Type) bool {
	return p.peekToken.Type == t
}

// expectPeekIs will check if the given token type matches the
// next token and if so will advance the tokens and return true
func (p *Parser) expectPeekIs(t token.Type) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	}
	// create a peek error using the unified error method
	p.error(fmt.Sprintf("expected %s got %s instead", t.UserFriendlyName(), p.peekToken.Type.UserFriendlyName()), p.peekToken)
	return false
}

func (p *Parser) expectIdentIsUnique(key *ast.Identifier, keys map[string]struct{}) bool {
	if _, ok := keys[key.Value]; ok {
		p.error(fmt.Sprintf("struct literal keys must be unique, current identifier %s", key.Value), key.Token)
		return false
	} else {
		keys[key.Value] = struct{}{}
	}
	return true
}

func (p *Parser) peekTokenIsAssignmentToken() bool {
	return p.peekTokenIs(token.ASSIGN) ||
		p.peekTokenIs(token.PLUSEQ) ||
		p.peekTokenIs(token.MINUSEQ) ||
		p.peekTokenIs(token.DIVEQ) ||
		p.peekTokenIs(token.FDIVEQ) ||
		p.peekTokenIs(token.MULEQ) ||
		p.peekTokenIs(token.POWEQ) ||
		p.peekTokenIs(token.ANDEQ) ||
		p.peekTokenIs(token.OREQ) ||
		p.peekTokenIs(token.ANDANDEQ) ||
		p.peekTokenIs(token.OROREQ) ||
		p.peekTokenIs(token.LSHIFTEQ) ||
		p.peekTokenIs(token.RSHIFTEQ) ||
		p.peekTokenIs(token.PERCENTEQ) ||
		p.peekTokenIs(token.XOREQ)
}

// Not using so commenting out
// // registerPostfix associates a token with a postfix parsing function
// func (p *Parser) registerPostfix(tokenType token.Type, fun postfixParseFun) {
// 	p.postfixParseFuns[tokenType] = fun
// }

// peekPrecedence is a helper function to return the precedence if it exists
// on the peek token
func (p *Parser) peekPrecedence() int {
	if p, ok := precedences[p.peekToken.Type]; ok {
		return p
	}
	return LOWEST
}

// curPrecedence is a helper function to return the precedence if it exists
// on the current token
func (p *Parser) curPrecedence() int {
	if p, ok := precedences[p.curToken.Type]; ok {
		return p
	}
	return LOWEST
}
func stripNumericUnderscores(s string) string {
	if strings.IndexByte(s, '_') < 0 {
		return s
	}
	return strings.ReplaceAll(s, "_", "")
}

func canonicalDecimal(s string) (neg bool, digits string, exp int64, ok bool) {
	if s == "" {
		return false, "", 0, false
	}
	i := 0
	switch s[0] {
	case '+':
		i++
	case '-':
		neg = true
		i++
	}
	intStart := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intPart := s[intStart:i]
	fracPart := ""
	if i < len(s) && s[i] == '.' {
		i++
		fracStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		fracPart = s[fracStart:i]
	}
	if len(intPart) == 0 && len(fracPart) == 0 {
		return false, "", 0, false
	}
	var expPart int64
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		expSign := int64(1)
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			if s[i] == '-' {
				expSign = -1
			}
			i++
		}
		expStart := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if expStart == i {
			return false, "", 0, false
		}
		parsed, err := strconv.ParseInt(s[expStart:i], 10, 64)
		if err != nil {
			return false, "", 0, false
		}
		expPart = expSign * parsed
	}
	if i != len(s) {
		return false, "", 0, false
	}
	buf := make([]byte, 0, len(intPart)+len(fracPart))
	buf = append(buf, intPart...)
	buf = append(buf, fracPart...)
	start := 0
	for start < len(buf) && buf[start] == '0' {
		start++
	}
	if start == len(buf) {
		return neg, "0", 0, true
	}
	buf = buf[start:]
	trailing := 0
	end := len(buf)
	for end > 0 && buf[end-1] == '0' {
		end--
		trailing++
	}
	buf = buf[:end]
	exp = int64(trailing-len(fracPart)) + expPart
	return neg, string(buf), exp, true
}

func digitInBase(c byte, base int) bool {
	switch base {
	case 2:
		return c == '0' || c == '1'
	case 8:
		return c >= '0' && c <= '7'
	case 10:
		return c >= '0' && c <= '9'
	case 16:
		return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	}
	return false
}

func validUnderscoredDigits(s string, base int) bool {
	if s == "" {
		return false
	}
	prevDigit := false
	hasDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' {
			if !prevDigit || i+1 >= len(s) || !digitInBase(s[i+1], base) {
				return false
			}
			prevDigit = false
			continue
		}
		if !digitInBase(c, base) {
			return false
		}
		hasDigit = true
		prevDigit = true
	}
	return hasDigit && prevDigit
}

func ParseNumberLiteral(src string) (ast.Expression, bool) {
	if len(src) == 0 {
		return nil, false
	}
	if len(src) >= 2 && src[0] == '0' {
		switch src[1] {
		case 'x':
			if len(src) < 3 || !validUnderscoredDigits(src[2:], 16) {
				return nil, false
			}
			value, err := strconv.ParseUint(stripNumericUnderscores(src[2:]), 16, 64)
			if err != nil {
				return nil, false
			}
			return &ast.HexLiteral{Value: value}, true
		case 'o':
			if len(src) < 3 || !validUnderscoredDigits(src[2:], 8) {
				return nil, false
			}
			value, err := strconv.ParseUint(stripNumericUnderscores(src[2:]), 8, 64)
			if err != nil {
				return nil, false
			}
			return &ast.OctalLiteral{Value: value}, true
		case 'b':
			if len(src) < 3 || !validUnderscoredDigits(src[2:], 2) {
				return nil, false
			}
			value, err := strconv.ParseUint(stripNumericUnderscores(src[2:]), 2, 64)
			if err != nil {
				return nil, false
			}
			return &ast.BinaryLiteral{Value: value}, true
		case 'u':
			if len(src) < 3 || !validUnderscoredDigits(src[2:], 10) {
				return nil, false
			}
			value, err := strconv.ParseUint(stripNumericUnderscores(src[2:]), 10, 64)
			if err != nil {
				return nil, false
			}
			return &ast.UIntegerLiteral{Value: value}, true
		}
	}
	if src[0] < '0' || src[0] > '9' {
		return nil, false
	}
	i := 0
	for i < len(src) && ((src[i] >= '0' && src[i] <= '9') || src[i] == '_') {
		i++
	}
	intPart := src[:i]
	if !validUnderscoredDigits(intPart, 10) {
		return nil, false
	}
	hasDot := false
	if i < len(src) && src[i] == '.' {
		hasDot = true
		i++
		fracStart := i
		for i < len(src) && ((src[i] >= '0' && src[i] <= '9') || src[i] == '_') {
			i++
		}
		fracPart := src[fracStart:i]
		if fracPart != "" && !validUnderscoredDigits(fracPart, 10) {
			return nil, false
		}
	}
	hasExp := false
	if i < len(src) && (src[i] == 'e' || src[i] == 'E') {
		hasExp = true
		i++
		if i < len(src) && (src[i] == '+' || src[i] == '-') {
			i++
		}
		expStart := i
		for i < len(src) && ((src[i] >= '0' && src[i] <= '9') || src[i] == '_') {
			i++
		}
		if !validUnderscoredDigits(src[expStart:i], 10) {
			return nil, false
		}
	}
	isBig := false
	if i < len(src) && src[i] == 'n' {
		isBig = true
		i++
	}
	if i != len(src) {
		return nil, false
	}
	clean := stripNumericUnderscores(src)
	if isBig {
		clean = clean[:len(clean)-1]
	}
	if hasDot || hasExp {
		if isBig {
			value, err := decimal.NewFromString(clean)
			if err != nil {
				return nil, false
			}
			return &ast.BigFloatLiteral{Value: value}, true
		}
		exactF, ok, maybeDecimal := ExactFloat64(clean)
		if ok {
			return &ast.FloatLiteral{Value: exactF}, true
		}
		if maybeDecimal != nil {
			return &ast.BigFloatLiteral{Value: *maybeDecimal}, true
		}
		return nil, false
	}
	if isBig {
		value, ok := new(big.Int).SetString(clean, 10)
		if !ok {
			return nil, false
		}
		return &ast.BigIntegerLiteral{Value: value}, true
	}
	if value, err := strconv.ParseInt(clean, 0, 64); err == nil {
		return &ast.IntegerLiteral{Value: value}, true
	}
	if value, ok := new(big.Int).SetString(clean, 10); ok {
		return &ast.BigIntegerLiteral{Value: value}, true
	}
	return nil, false
}
