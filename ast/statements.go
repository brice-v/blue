package ast

import (
	"blue/token"
	"strings"
)

type VarValStatement interface {
	VVToken() token.Token
	VVKeyValueNames() map[Expression]*Identifier
	VVNames() []*Identifier
	VVValue() Expression
	VVIsMapDestructor() bool
	VVIsListDestructor() bool

	IsValStatement() bool
}

// VarStatement is the node for var statements
type VarStatement struct {
	Token            token.Token // Token == token.VAR
	KeyValueNames    map[Expression]*Identifier
	Names            []*Identifier // Names are the identifiers that Value is being binded to (or that we are desctructuring)
	Value            Expression    // Value is the expression node that is being assinged to
	IsMapDestructor  bool
	IsListDestructor bool

	AssignmentToken token.Token // AssignmentToken is the token used for assignment (destructuring only supports =)
}

// statementNode makes var a statement
func (vars *VarStatement) statementNode() {}

// TokenLiteral returns VAR
func (vars *VarStatement) TokenLiteral() string    { return vars.Token.Literal }
func (vars *VarStatement) TokenToken() token.Token { return vars.Token }

// String returns the VarStatement node as a string
func (vars *VarStatement) String() string {
	return renderNode(vars)
}

// Implementation for VarValsStatement
func (vars *VarStatement) VVToken() token.Token {
	return vars.Token
}

func (vars *VarStatement) VVKeyValueNames() map[Expression]*Identifier {
	return vars.KeyValueNames
}

func (vars *VarStatement) VVNames() []*Identifier {
	return vars.Names
}

func (vars *VarStatement) VVValue() Expression {
	return vars.Value
}

func (vars *VarStatement) VVIsMapDestructor() bool {
	return vars.IsMapDestructor
}

func (vars *VarStatement) VVIsListDestructor() bool {
	return vars.IsListDestructor
}

func (vars *VarStatement) IsValStatement() bool {
	return false
}

// ValStatement is the node for val statements
type ValStatement struct {
	Token         token.Token // Token == token.VAL
	KeyValueNames map[Expression]*Identifier
	Names         []*Identifier // Names are the identifiers that Value is being binded to (or that we are desctructuring)
	Value         Expression    // Value is the expression node that is being assinged to

	IsMapDestructor  bool
	IsListDestructor bool
}

// statementNode makes val a statement
func (vals *ValStatement) statementNode() {}

// TokenLiteral returns VAL
func (vals *ValStatement) TokenLiteral() string    { return vals.Token.Literal }
func (vals *ValStatement) TokenToken() token.Token { return vals.Token }

// String returns the ValStatement node as a string
func (vals *ValStatement) String() string {
	return renderNode(vals)
}

// Implementation for VarValsStatement
func (vals *ValStatement) VVToken() token.Token {
	return vals.Token
}
func (vals *ValStatement) VVKeyValueNames() map[Expression]*Identifier {
	return vals.KeyValueNames
}
func (vals *ValStatement) VVNames() []*Identifier {
	return vals.Names
}
func (vals *ValStatement) VVValue() Expression {
	return vals.Value
}
func (vals *ValStatement) VVIsMapDestructor() bool {
	return vals.IsMapDestructor
}
func (vals *ValStatement) VVIsListDestructor() bool {
	return vals.IsListDestructor
}
func (vals *ValStatement) IsValStatement() bool {
	return true
}

// FunctionStatement is the function definition that is used at the source leve
// this is what allows fun hello() to assign the identifier `hello` to the function
// literal
type FunctionStatement struct {
	Token                token.Token     // Token == token.FUNCTION
	Name                 *Identifier     // Name is the identifier to assign the function literal to
	Body                 *BlockStatement // Body is a block statement containing the work to be done
	Parameters           []*Identifier
	ParameterExpressions []Expression // ParameterExpressions defines the expression to perform for identifier if
	// if it is not nil the value will be used as the default parameter
}

// statementNode satisfies the statement interface
func (fs *FunctionStatement) statementNode() {}

// TokenLiteral is the function statements token literal ie. `fun`
func (fs *FunctionStatement) TokenLiteral() string    { return fs.Token.Literal }
func (fs *FunctionStatement) TokenToken() token.Token { return fs.Token }

// String returns a stringified version of the function statement ast node
func (fs *FunctionStatement) String() string {
	return renderNode(fs)
}

// ReturnStatement is the node for return statements
type ReturnStatement struct {
	Token       token.Token // Token == token.RETURN
	ReturnValue Expression  // ReturnValue is an expression node that returns a value
}

func (rs *ReturnStatement) statementNode() {}

// TokenLiteral returns RETURN
func (rs *ReturnStatement) TokenLiteral() string    { return rs.Token.Literal }
func (rs *ReturnStatement) TokenToken() token.Token { return rs.Token }

// String returns the ReturnStatement node as a string
func (rs *ReturnStatement) String() string {
	return renderNode(rs)
}

// TryCatchStatement is the try-catch block
type TryCatchStatement struct {
	Token           token.Token     // Token == token.TRY
	TryBlock        *BlockStatement // TryBlock is a block statement containing the work to be done that may error out
	CatchIdentifier *Identifier     // CatchIdentifier is the ident to assign the error too if it occurs in the TryBlock
	CatchBlock      *BlockStatement // CatchBlock is a block statement containing the work to be done in event of an error in the TryBlock
	FinallyBlock    *BlockStatement // FinallyBlock is a block statement containing the work to be done at the end of the try-catch
}

// statementNode satisfies the statement interface
func (tcs *TryCatchStatement) statementNode() {}

// TokenLiteral is the try-catch statements token literal ie. `try`
func (tcs *TryCatchStatement) TokenLiteral() string    { return tcs.Token.Literal }
func (tcs *TryCatchStatement) TokenToken() token.Token { return tcs.Token }

// String returns a stringified version of the try-catch statement ast node
func (tcs *TryCatchStatement) String() string {
	return renderNode(tcs)
}

// ExpressionStatement is the node for expression statements
type ExpressionStatement struct {
	Token      token.Token // Token is the first token of the expression
	Expression Expression  // Expression is the expression node that evaluates to something
}

// statementNode satisfys the statement interface and allows it to be added to the program
func (es *ExpressionStatement) statementNode() {}

// TokenLiteral returns the first token of the expression
func (es *ExpressionStatement) TokenLiteral() string    { return es.Token.Literal }
func (es *ExpressionStatement) TokenToken() token.Token { return es.Token }

// String will return the string version of the expression statement
func (es *ExpressionStatement) String() string {
	return renderNode(es)
}

// BlockStatement is the ast node for block statements
type BlockStatement struct {
	Token         token.Token // Token == {
	Statements    []Statement // Statements is the list of statements in the block
	HelpStrTokens []string
}

// statementNode satisifes the statement interface
func (bs *BlockStatement) statementNode() {}

// TokenLiteral returns the { token
func (bs *BlockStatement) TokenLiteral() string    { return bs.Token.Literal }
func (bs *BlockStatement) TokenToken() token.Token { return bs.Token }

// String returns the string representation of the block statement
func (bs *BlockStatement) String() string {
	return renderNode(bs)
}

// ExpressionString returns the BlockStatement string without any newlines to be used by other AST Nodes
func (bs *BlockStatement) ExpressionString() string {
	var b strings.Builder
	writeExpressionBlock(&b, bs)
	return b.String()
}

// ImportStatement is the representation of the map literal ast node
type ImportStatement struct {
	Token          token.Token   // Token == import
	Path           *Identifier   // Path is the import's path which refers to a file
	IdentsToImport []*Identifier // IdentsToImport refers to all the idents that should be imported to the current module
	Alias          *Identifier   // Alias is what an import statement should be aliased to in the current module
	ImportAll      bool          // ImportAll is a boolean to determine if a * was used in a from import statement
}

// statementNode satisfies the statement interface
func (is *ImportStatement) statementNode() {}

// TokenLiteral returns the import token as a string
func (is *ImportStatement) TokenLiteral() string    { return is.Token.Literal }
func (is *ImportStatement) TokenToken() token.Token { return is.Token }

// String returns the string representation of the map literal ast node
func (is *ImportStatement) String() string {
	return renderNode(is)
}

type BreakStatement struct {
	Token token.Token // Token == break
}

// statementNode satisfies the statement interface
func (bks *BreakStatement) statementNode() {}

// TokenLiteral returns the break token as a string
func (bks *BreakStatement) TokenLiteral() string    { return bks.Token.Literal }
func (bks *BreakStatement) TokenToken() token.Token { return bks.Token }

// String returns the string representation of the break literal ast node
func (bks *BreakStatement) String() string {
	return renderNode(bks)
}

type ContinueStatement struct {
	Token token.Token // Token == continue
}

// statementNode satisfies the statement interface
func (cs *ContinueStatement) statementNode() {}

// TokenLiteral returns the continue token as a string
func (cs *ContinueStatement) TokenLiteral() string    { return cs.Token.Literal }
func (cs *ContinueStatement) TokenToken() token.Token { return cs.Token }

// String returns the string representation of the continue literal ast node
func (cs *ContinueStatement) String() string {
	return renderNode(cs)
}

// ForStatement is the for loop ast node
type ForStatement struct {
	Token       token.Token     // token == for
	Condition   Expression      // Condition is the condition to test whether the loop should continue
	Consequence *BlockStatement // Consequence contains a block of statements that happen if the condition is true
	// for (var i = 0; i < 10; i += 1)
	UsesVar     bool          // UsesVar if the for expression condition starts with 'var'
	Initializer *VarStatement // initializer to be used for the for expression (var x = 0)
	PostExp     Expression    // PostExp expression to run after the loop

	IterableSetters []Expression
}

// statementNode satisfies the statement interface
func (fe *ForStatement) statementNode() {}

// TokenLiteral returns the for token
func (fe *ForStatement) TokenLiteral() string    { return fe.Token.Literal }
func (fe *ForStatement) TokenToken() token.Token { return fe.Token }

// String returns the string representation of the for expression ast node
func (fe *ForStatement) String() string {
	return renderNode(fe)
}
