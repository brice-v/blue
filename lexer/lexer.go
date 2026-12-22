package lexer

import (
	"blue/consts"
	"blue/lib"
	"blue/token"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// Lexer is the struct that contains members for
// lexing needs
type Lexer struct {
	input        string
	position     int  // current pos. in input (points to current char)
	readPosition int  // current reading pos. in input (after current char)
	ch           rune // current char under examination
	chSize       int
	prevCh       rune // previous char read

	// For error printing
	lineNo    int
	posInLine int
	fname     string

	prevTokType token.Type
}

// New returns a pointer to the lexer struct
func New(input string, fname string) *Lexer {
	l := &Lexer{input: input, fname: fname, prevTokType: token.ILLEGAL}
	l.readChar()
	return l
}

const (
	maxCachedSourceEntries = 64
	maxCachedSourceBytes   = 8 << 20
)

type cachedSource struct {
	text      string
	lineStart []int
	size      int64
	modTime   int64
	disk      bool
}

var sourceCache = struct {
	sync.Mutex
	entries map[string]cachedSource
	order   []string
}{entries: map[string]cachedSource{}}

func lineStartIndexes(text string) []int {
	starts := make([]int, 1, 1+strings.Count(text, "\n"))
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func cacheSource(fpath string, entry cachedSource) {
	if entry.disk && len(entry.text) > maxCachedSourceBytes {
		return
	}
	sourceCache.Lock()
	defer sourceCache.Unlock()
	if _, exists := sourceCache.entries[fpath]; !exists {
		if len(sourceCache.entries) >= maxCachedSourceEntries {
			oldest := sourceCache.order[0]
			sourceCache.order = sourceCache.order[1:]
			delete(sourceCache.entries, oldest)
		}
		sourceCache.order = append(sourceCache.order, fpath)
	}
	sourceCache.entries[fpath] = entry
}

func cachedEmbeddedSource(fpath string, load func() string) (string, []int, bool) {
	sourceCache.Lock()
	entry, ok := sourceCache.entries[fpath]
	sourceCache.Unlock()
	if ok {
		return entry.text, entry.lineStart, true
	}
	text := load()
	entry = cachedSource{text: text, lineStart: lineStartIndexes(text)}
	cacheSource(fpath, entry)
	return entry.text, entry.lineStart, true
}

func cachedDiskSource(fpath string) (string, []int, bool) {
	info, err := os.Stat(fpath)
	if err != nil {
		return "", nil, false
	}
	modTime := info.ModTime().UnixNano()
	size := info.Size()
	sourceCache.Lock()
	entry, ok := sourceCache.entries[fpath]
	sourceCache.Unlock()
	if ok && entry.disk && entry.size == size && entry.modTime == modTime {
		return entry.text, entry.lineStart, true
	}
	fdata, err := os.ReadFile(fpath)
	if err != nil {
		return "", nil, false
	}
	text := string(fdata)
	entry = cachedSource{
		text:      text,
		lineStart: lineStartIndexes(text),
		size:      size,
		modTime:   modTime,
		disk:      true,
	}
	cacheSource(fpath, entry)
	return entry.text, entry.lineStart, true
}

func sourceForToken(tok token.Token) (string, []int, bool) {
	fpath := tok.Filepath
	if fpath == consts.CORE_FILE_PATH {
		return cachedEmbeddedSource(fpath, func() string { return lib.CoreFile })
	}
	if after, ok := strings.CutPrefix(fpath, "<std/"); ok {
		file := after
		if idx := strings.IndexByte(file, '>'); idx != -1 {
			file = file[:idx]
		}
		return cachedEmbeddedSource(fpath, func() string { return lib.ReadStdFileToString(file) })
	}
	if strings.HasPrefix(fpath, "<") {
		return "", nil, false
	}
	return cachedDiskSource(fpath)
}

func errorLineParts(tok token.Token) (string, string, bool) {
	text, starts, ok := sourceForToken(tok)
	if !ok || tok.LineNumber < 0 || tok.LineNumber >= len(starts) {
		return "", "", false
	}
	lineStart := starts[tok.LineNumber]
	lineEnd := len(text)
	if tok.LineNumber+1 < len(starts) {
		lineEnd = starts[tok.LineNumber+1] - 1
	}
	line := text[lineStart:lineEnd]
	fileErrorLine := fmt.Sprintf("%s:%d:%d ", tok.Filepath, tok.LineNumber+1, tok.PositionInLine+1)
	var header strings.Builder
	header.WriteString(fileErrorLine)
	header.WriteString(line)
	var sb strings.Builder
	for range fileErrorLine {
		sb.WriteByte(' ')
	}
	for i := range line {
		if i == tok.PositionInLine {
			sb.WriteByte('^')
		} else {
			sb.WriteByte(' ')
		}
	}
	return header.String(), sb.String(), true
}

func GetErrorLineMessageForJson(tok token.Token) (string, string) {
	header, sbs, ok := errorLineParts(tok)
	if !ok {
		return fmt.Sprint(tok.DisplayForErrorLine()), ""
	}
	return header, sbs
}

func GetErrorLineMessage(tok token.Token) string {
	header, sbs, ok := errorLineParts(tok)
	if !ok {
		return fmt.Sprint(tok.DisplayForErrorLine())
	}
	return header + "\n" + sbs
}

// readChar gives us the next character and advances out position
// in the input string
func (l *Lexer) readChar() {
	if l.ch == '\n' {
		l.lineNo++
		l.posInLine = 0
	} else {
		l.posInLine++
	}
	l.prevCh = l.ch
	l.position = l.readPosition
	if l.readPosition >= len(l.input) {
		l.ch = 0
		l.chSize = 0
	} else {
		l.ch, l.chSize = utf8.DecodeRuneInString(l.input[l.readPosition:])
	}
	l.readPosition += l.chSize
}

// peekChar will return the rune that is in the readPosition without consuming any input
func (l *Lexer) peekChar() rune {
	if l.readPosition >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.readPosition:])
	return r
}

// peekSecondChar will return the rune right after the readPosition+1 without consuming any input
func (l *Lexer) peekSecondChar() rune {
	if l.readPosition >= len(l.input) {
		return 0
	}
	_, size := utf8.DecodeRuneInString(l.input[l.readPosition:])
	next := l.readPosition + size
	if next >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[next:])
	return r
}

// readHexNumber will read the hex number as a helper
func (l *Lexer) readHexNumber(ogPos int) (token.Type, string) {
	// consume the 0 and x and continue to the number
	l.readChar()
	l.readChar()
	for isHexChar(l.ch) || (l.ch == '_' && isHexChar(l.peekChar())) {
		l.readChar()
	}
	return token.HEX, l.input[ogPos:l.position]
}

// readOctalNumber will read the hex number as a helper
func (l *Lexer) readOctalNumber(ogPos int) (token.Type, string) {
	// consume the 0 and the o and continue to the number
	l.readChar()
	l.readChar()
	for isOctalChar(l.ch) || (l.ch == '_' && isOctalChar(l.peekChar())) {
		l.readChar()
	}
	return token.OCTAL, l.input[ogPos:l.position]
}

func (l *Lexer) readBinaryNumber(ogPos int) (token.Type, string) {
	// consume the 0 and the b and continue to the number
	l.readChar()
	l.readChar()
	for isBinaryChar(l.ch) || (l.ch == '_' && isBinaryChar(l.peekChar())) {
		l.readChar()
	}
	return token.BINARY, l.input[ogPos:l.position]
}

// readNumber will keep consuming valid digits of the input according to `isDigit`
// and return the string
func (l *Lexer) readNumber() (token.Type, string) {
	position := l.position
	if l.ch == '0' {
		if l.peekChar() == 'x' && isHexChar(l.peekSecondChar()) {
			return l.readHexNumber(position)
		} else if l.peekChar() == 'o' && isOctalChar(l.peekSecondChar()) {
			return l.readOctalNumber(position)
		} else if l.peekChar() == 'b' && isBinaryChar(l.peekSecondChar()) {
			return l.readBinaryNumber(position)
		} else if l.peekChar() == 'u' && isDigit(l.peekSecondChar()) {
			// Skip over 0 and u
			l.readChar()
			l.readChar()
			_, uis := l.readNumber()
			return token.UINT, uis
		}
	}
	dotFlag := false
	eFlag := false
	for isDigit(l.ch) || (l.ch == '_' && isDigit(l.peekChar())) {
		if l.peekChar() == '.' && !dotFlag && l.peekSecondChar() != '.' {
			dotFlag = true
			l.readChar()
			l.readChar()
		}
		if (l.peekChar() == 'e' || l.peekChar() == 'E') && (l.peekSecondChar() == '+' || l.peekSecondChar() == '-' || isDigit(l.peekSecondChar())) {
			eFlag = true
			// skip e
			l.readChar()
			if l.peekChar() == '+' || l.peekChar() == '-' {
				// skip + or -
				l.readChar()
			}
		}
		l.readChar()
	}
	isBigVal := l.ch == 'n' && (isWs(l.peekChar()) || !isLetter(l.peekChar()))
	var tok token.Type
	if dotFlag || eFlag {
		if isBigVal {
			l.readChar()
			tok = token.BIGFLOAT
		} else {
			tok = token.FLOAT
		}
	} else {
		if isBigVal {
			l.readChar()
			tok = token.BIGINT
		} else {
			tok = token.INT
		}
	}
	return tok, l.input[position:l.position]
}

// readIdentifier will keep consuming valid letters out of the input according
// to `isIdentifierChar` and return the string
func (l *Lexer) readIdentifier() string {
	position := l.position
	// Note: We can only do this because we check if the first char is a 'letter'
	// That includes underscores which is why 1 of the lexer tests changes to accomodate that
	for isIdentifierChar(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

// readImportPath reads the following import chars and returns the accumulated string
func (l *Lexer) readImportPath() string {
	position := l.position
	for isImportChar(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

// readMultiLineComment will continue to consume input until the end multiline token is reached
func (l *Lexer) readMultiLineComment() {
	for l.ch != 0 {
		if l.ch == 0 {
			break // break on EOF
		}
		if l.ch == '#' && l.peekChar() == '#' && l.peekSecondChar() == '#' {
			l.readChar()
			l.readChar()
			l.readChar()
			// fmt.Println(l.ch)
			break
		}
		l.readChar()
	}
}

// readSingleLineComment will continue to consume input until the EOL is reached
func (l *Lexer) readSingleLineComment() {
	for l.ch != 0 {
		if l.ch == 0 {
			break
		}
		if l.ch == '#' {
			l.readChar()
			for l.ch != '\n' {
				l.readChar()
				if l.ch == 0 {
					break
				}
			}
			break
		}
		l.readChar()
	}
}

// readDocStringComment will read the comment string until a newline
func (l *Lexer) readDocStringComment() string {
	b := strings.Builder{}
	for {
		l.readChar()
		if l.ch == 0 || l.ch == '\n' || l.ch == '\r' {
			break
		}
		b.WriteRune(l.ch)
	}
	return b.String()
}

func (l *Lexer) readExecString() string {
	b := strings.Builder{}
	for {
		l.readChar()
		if l.ch == '`' || l.ch == 0 {
			l.readChar()
			break
		}
		b.WriteRune(l.ch)
	}
	return b.String()
}

func (l *Lexer) readRawString() string {
	b := &strings.Builder{}
	// Skip the first 2 " chars
	l.readChar()
	l.readChar()
	for {
		l.readChar()
		if (l.ch == '"' && l.peekChar() == '"' && l.peekSecondChar() == '"') || l.ch == 0 {
			l.readChar()
			l.readChar()
			break
		}
		b.WriteRune(l.ch)
	}
	return b.String()
}

// readString will consume tokens until the string is fully read
func (l *Lexer) readString() (string, error) {
	b := &strings.Builder{}

	strStart := l.ch
	for {
		l.readChar()

		// Support some basic escapes like \"
		if l.ch == '\\' {
			switch l.peekChar() {
			case strStart:
				b.WriteRune(strStart)
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '\\':
				b.WriteByte('\\')
			case 'x':
				// Skip over the the '\\', 'x' and the next two bytes (hex)
				l.readChar()
				l.readChar()
				l.readChar()
				src := string([]rune{l.prevCh, l.ch})
				dst, err := hex.DecodeString(src)
				if err != nil {
					return "", err
				}
				b.Write(dst)
				continue
			case 'u':
				r, err := l.readUnicodeEscape()
				if err != nil {
					return "", err
				}
				b.WriteRune(r)
				continue
			}

			// Skip over the '\\' and the matched single escape char
			l.readChar()
			continue
		} else {
			if l.ch == strStart || l.ch == 0 {
				break
			}
		}

		b.WriteRune(l.ch)
	}

	if l.ch != '"' && l.ch != '\'' {
		return "", fmt.Errorf("string is not ended")
	}

	return b.String(), nil
}

func (l *Lexer) readUnicodeEscape() (rune, error) {
	l.readChar()
	r, err := l.readHexRunes(4)
	if err != nil {
		return 0, err
	}
	if r < 0xD800 || r > 0xDBFF {
		return r, nil
	}
	if l.peekChar() != '\\' || l.peekSecondChar() != 'u' {
		return utf8.RuneError, nil
	}
	l.readChar()
	l.readChar()
	r2, err := l.readHexRunes(4)
	if err != nil {
		return 0, err
	}
	return utf16.DecodeRune(r, r2), nil
}

func (l *Lexer) readHexRunes(n int) (rune, error) {
	rs := make([]rune, 0, n)
	for range n {
		l.readChar()
		if !isHexChar(l.ch) {
			return 0, fmt.Errorf("invalid unicode escape: expected %d hex digits", n)
		}
		rs = append(rs, l.ch)
	}
	value, err := strconv.ParseInt(string(rs), 16, 32)
	if err != nil {
		return 0, err
	}
	return rune(value), nil
}

// readRegexLiteral will consume tokens until the regex literal is fully read
func (l *Lexer) readRegexLiteral() (string, string, error) {
	b := &strings.Builder{}

	for {
		l.readChar()

		if l.ch == '\\' && l.peekChar() == '/' {
			b.WriteByte('/')
			l.readChar()
			l.readChar()
		}
		if l.ch == '/' || l.ch == 0 {
			break
		}

		b.WriteRune(l.ch)
	}

	if l.ch != '/' {
		return "", "", fmt.Errorf("regex is not ended")
	}
	l.readChar()

	var flags strings.Builder
	for isLetter(l.ch) {
		flags.WriteRune(l.ch)
		l.readChar()
	}

	return b.String(), flags.String(), nil
}

func isWs(ch rune) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

// skipWhitespace will continue to advance if the current byte is considered
// a whitespace character such as ' ', '\t', '\n', '\r'
func (l *Lexer) skipWhitespace() {
	for isWs(l.ch) {
		l.readChar()
	}
}

// NextToken matches against a byte and if it succeeds it will
// read the next char and return a token struct
func (l *Lexer) NextToken() token.Token {
	var tok token.Token

	l.skipWhitespace()

	switch l.ch {
	case '=':
		if l.peekChar() == '=' {
			// Note: cant use newToken here because it is not 1 byte long
			tok = l.makeTwoCharToken(token.EQ)
		} else if l.peekChar() == '>' {
			tok = l.makeTwoCharToken(token.RARROW)
		} else {
			tok = l.newToken(token.ASSIGN, l.ch)
		}
	case ';':
		tok = l.newToken(token.SEMICOLON, l.ch)
	case '(':
		tok = l.newToken(token.LPAREN, l.ch)
	case ')':
		tok = l.newToken(token.RPAREN, l.ch)
	case '{':
		tok = l.newToken(token.LBRACE, l.ch)
	case '}':
		tok = l.newToken(token.RBRACE, l.ch)
	case '[':
		tok = l.newToken(token.LBRACKET, l.ch)
	case ']':
		tok = l.newToken(token.RBRACKET, l.ch)
	case ',':
		tok = l.newToken(token.COMMA, l.ch)
	case '+':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.PLUSEQ)
		} else {
			tok = l.newToken(token.PLUS, l.ch)
		}
	case '!':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.NEQ)
		} else {
			tok = l.newToken(token.NOT, l.ch)
		}
	case '-':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.MINUSEQ)
		} else {
			tok = l.newToken(token.MINUS, l.ch)
		}
	case '/':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.DIVEQ)
		} else if l.peekChar() == '/' && l.peekSecondChar() != '=' {
			tok = l.makeTwoCharToken(token.FDIV)
		} else if l.peekChar() == '/' && l.peekSecondChar() == '=' {
			tok = l.makeThreeCharToken(token.FDIVEQ)
		} else {
			tok = l.newToken(token.FSLASH, l.ch)
		}
	case '*':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.MULEQ)
		} else if l.peekChar() == '*' && l.peekSecondChar() != '=' {
			tok = l.makeTwoCharToken(token.POW)
		} else if l.peekChar() == '*' && l.peekSecondChar() == '=' {
			tok = l.makeThreeCharToken(token.POWEQ)
		} else {
			tok = l.newToken(token.STAR, l.ch)
		}
	case '<':
		if l.peekChar() == '<' {
			if l.peekSecondChar() == '=' {
				tok = l.makeThreeCharToken(token.LSHIFTEQ)
			} else {
				tok = l.makeTwoCharToken(token.LSHIFT)
			}
		} else if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.LTEQ)
		} else {
			tok = l.newToken(token.LT, l.ch)
		}
	case '>':
		if l.peekChar() == '>' {
			if l.peekSecondChar() == '=' {
				tok = l.makeThreeCharToken(token.RSHIFTEQ)
			} else {
				tok = l.makeTwoCharToken(token.RSHIFT)
			}
		} else if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.GTEQ)
		} else {
			tok = l.newToken(token.GT, l.ch)
		}
	case '|':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.OREQ)
		} else if l.peekChar() == '|' && l.peekSecondChar() != '=' {
			tok = l.makeTwoCharToken(token.OR)
		} else if l.peekChar() == '|' && l.peekSecondChar() == '=' {
			tok = l.makeThreeCharToken(token.OROREQ)
		} else {
			tok = l.newToken(token.PIPE, l.ch)
		}
	case '&':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.ANDEQ)
		} else if l.peekChar() == '&' && l.peekSecondChar() != '=' {
			tok = l.makeTwoCharToken(token.AND)
		} else if l.peekChar() == '&' && l.peekSecondChar() == '=' {
			tok = l.makeThreeCharToken(token.ANDANDEQ)
		} else {
			tok = l.newToken(token.AMPERSAND, l.ch)
		}
	case '^':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.XOREQ)
		} else {
			tok = l.newToken(token.HAT, l.ch)
		}
	case '#':
		if l.peekChar() == '{' {
			tok = l.makeTwoCharToken(token.STRINGINTERP)
		} else if l.peekChar() == '#' && l.peekSecondChar() == '#' {
			tok = l.makeThreeCharToken(token.MULTLINE_COMMENT)
			l.readMultiLineComment()
		} else if l.peekChar() == '#' {
			tok = l.makeTwoCharToken(token.DOCSTRING_COMMENT)
			tok.Literal = l.readDocStringComment()
		} else {
			tok = l.newToken(token.HASH, l.ch)
			l.readSingleLineComment()
		}
	case '%':
		if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.PERCENTEQ)
		} else {
			tok = l.newToken(token.PERCENT, l.ch)
		}
	case '.':
		if l.peekChar() == '.' {
			if l.peekSecondChar() == '.' {
				tok = l.makeThreeCharToken(token.ELLIPSE)
			} else if l.peekSecondChar() == '<' {
				tok = l.makeThreeCharToken(token.NONINCRANGE)
			} else {
				tok = l.makeTwoCharToken(token.RANGE)
			}
		} else {
			tok = l.newToken(token.DOT, l.ch)
		}
	case '~':
		tok = l.newToken(token.TILDE, l.ch)
	case '@':
		if l.peekChar() == '{' {
			tok = l.makeTwoCharToken(token.ATLBRACE)
		} else if l.peekChar() == '=' {
			tok = l.makeTwoCharToken(token.ATSIGNEQ)
		} else {
			tok = l.newToken(token.ATSIGN, l.ch)
		}
	case '`':
		tok.Filepath = l.fname
		tok.LineNumber = l.lineNo
		tok.PositionInLine = l.posInLine
		tok.Type = token.BACKTICK
		tok.Literal = l.readExecString()
		return tok
	case ':':
		tok = l.newToken(token.COLON, l.ch)
	case 0:
		tok.Filepath = l.fname
		tok.LineNumber = l.lineNo
		tok.PositionInLine = l.posInLine
		tok.Literal = ""
		tok.Type = token.EOF
	case '"':
		if l.peekChar() == '"' && l.peekSecondChar() == '"' {
			tok.Filepath = l.fname
			tok.LineNumber = l.lineNo
			tok.PositionInLine = l.posInLine
			str := l.readRawString()
			tok.Type = token.RAW_STRING
			tok.Literal = str
		} else {
			str, err := l.readString()
			if err != nil {
				tok = l.newToken(token.ILLEGAL, l.prevCh)
			} else {
				tok.Filepath = l.fname
				tok.LineNumber = l.lineNo
				tok.PositionInLine = l.posInLine
				tok.Type = token.STRING_DOUBLE_QUOTE
				tok.Literal = str
			}
		}
	case '\'':
		str, err := l.readString()
		if err != nil {
			tok = l.newToken(token.ILLEGAL, l.prevCh)
		} else {
			tok.Filepath = l.fname
			tok.Type = token.STRING_SINGLE_QUOTE
			tok.Literal = str
			tok.LineNumber = l.lineNo
			tok.PositionInLine = l.posInLine
		}
	default:
		if l.ch == 'r' && l.peekChar() == '/' {
			tok = l.makeTwoCharToken(token.REGEX)
			str, flags, err := l.readRegexLiteral()
			if err != nil {
				tok = l.newToken(token.ILLEGAL, l.prevCh)
				tok.Filepath = l.fname
				tok.LineNumber = l.lineNo
				tok.PositionInLine = l.posInLine
			}
			tok.Literal = str
			tok.Flags = flags
			return tok
		} else if l.ch == 'b' && (l.peekChar() == '\'' || l.peekChar() == '"') {
			if l.peekChar() == '\'' {
				tok = l.makeTwoCharToken(token.BYTE_STRING_SINGLE_QUOTE)
			} else {
				tok = l.makeTwoCharToken(token.BYTE_STRING_DOUBLE_QUOTE)
			}
			str, err := l.readString()
			l.readChar() // consume ending char (readString doesnt do that)
			if err != nil {
				tok = l.newToken(token.ILLEGAL, l.prevCh)
				tok.Filepath = l.fname
				tok.LineNumber = l.lineNo
				tok.PositionInLine = l.posInLine
			}
			tok.Literal = str
			return tok
		}
		if l.prevTokType == token.IMPORT || l.prevTokType == token.FROM {
			if l.prevTokType == token.FROM {
				l.prevTokType = token.IMPORT_PATH
			} else {
				l.prevTokType = token.ILLEGAL
			}
			tok.Filepath = l.fname
			tok.LineNumber = l.lineNo
			tok.PositionInLine = l.posInLine
			tok.Literal = l.readImportPath()
			tok.Type = token.IMPORT_PATH
			return tok
		} else if isLetter(l.ch) {
			tok.Filepath = l.fname
			tok.LineNumber = l.lineNo
			tok.PositionInLine = l.posInLine
			tok.Literal = l.readIdentifier()
			tok.Type = token.LookupIdent(tok.Literal)
			// This is only used to determine that we need to read an import path
			if tok.Type == token.IMPORT && l.prevTokType != token.IMPORT_PATH {
				l.prevTokType = token.IMPORT
			} else if tok.Type == token.FROM {
				l.prevTokType = token.FROM
			} else {
				l.prevTokType = token.ILLEGAL
			}
			return tok
		} else if isDigit(l.ch) {
			tok.Filepath = l.fname
			tok.LineNumber = l.lineNo
			tok.PositionInLine = l.posInLine
			tok.Type, tok.Literal = l.readNumber()
			return tok
		}
		tok = l.newToken(token.ILLEGAL, l.ch)
	}

	l.readChar()
	return tok
}
