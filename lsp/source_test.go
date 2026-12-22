package lsp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocSourceLineIndexAndPositions(t *testing.T) {
	src := newDocSource("test.b", "val x = 1\nfun y() {\n  return 2\n}\n")

	if got := src.lineCount(); got != 5 {
		t.Fatalf("expected 5 lines, got %d", got)
	}
	if got := src.lineText(1); got != "fun y() {" {
		t.Fatalf("unexpected line 1: %q", got)
	}
	// "val x = 1\n" is ten runes long, so line 2 begins right after it.
	if got := src.startOfLine(2); got != 20 {
		t.Fatalf("expected line 2 to start at rune 20, got %d", got)
	}
	if got := src.lineText(99); got != "" {
		t.Fatalf("out of range line should be empty, got %q", got)
	}

	pos := src.positionOf(22)
	if pos.Line != 2 || pos.Character != 2 {
		t.Fatalf("unexpected position for rune 22: %+v", pos)
	}
	if got := src.offsetOf(pos); got != 22 {
		t.Fatalf("expected offsetOf to round trip back to 22, got %d", got)
	}

	// Positions past the end of the buffer clamp instead of panicking.
	last := src.positionOf(len(src.runes) + 50)
	if last.Line != 4 {
		t.Fatalf("expected clamping to the last line, got %+v", last)
	}
	if got := src.offsetOf(position{Line: 99, Character: 99}); got != len(src.runes) {
		t.Fatalf("expected offsetOf to clamp to the buffer length, got %d", got)
	}
}

func TestDocSourceCountsColumnsInUtf16CodeUnits(t *testing.T) {
	text := "val emoji = \"a😀b\"\nprintln(emoji)\n"
	src := newDocSource("unicode.b", text)

	// 'a', one astral emoji (two code units) and 'b'.
	if got := utf16Len([]rune("a😀b")); got != 4 {
		t.Fatalf("expected 4 UTF-16 code units, got %d", got)
	}

	line := []rune(src.lineText(0))
	// 17 runes where the emoji is one rune occupying two code units. If a client
	// asks for any column up to that width it must map inside the line.
	full := utf16Len(line)
	if full != 18 {
		t.Fatalf("expected 18 columns on line 0, got %d", full)
	}
	if full == 0 {
		t.Fatal("line is unexpectedly empty")
	}

	// Columns must map to non-decreasing rune offsets and never overshoot.
	previous := -1
	for col := 0; col <= full; col++ {
		offset := src.offsetOf(position{Line: 0, Character: col})
		if offset < previous {
			t.Fatalf("offset went backwards at column %d: %d after %d", col, offset, previous)
		}
		previous = offset
		back := src.positionOf(offset)
		if back.Line != 0 || back.Character > col {
			t.Fatalf("column %d round tripped to %+v", col, back)
		}
	}

	// The full width round trips exactly.
	if got := src.offsetOf(position{Line: 0, Character: full}); got != src.startOfLine(1)-1 {
		t.Fatalf("expected the last column of line 0 to be rune %d, got %d", src.startOfLine(1)-1, got)
	}
}

func TestTokenizeSkipsCommentsAndStrings(t *testing.T) {
	text := `val a = 1 # not ## a comment
###
block comment with "quotes" and fun(x)
###
## docstring line
val b = "a#{interp}y"
val c = 'sq'
val d = """raw
stuff"""
` + "val e = `exec me #{x}`\n" + "val f = r/a\\/b/\n"

	src := newDocSource("t.b", text)
	tokens := tokenize(src.runes)

	for _, tok := range tokens {
		if tok.kind == kIdent && (tok.text == "quotes" || tok.text == "interp" || tok.text == "stuff") {
			t.Errorf("text inside strings and comments must never become an identifier, got %q", tok.text)
		}
		if tok.kind == kWord && tok.text == "fun" {
			t.Errorf("the fun inside the block comment was tokenized as a keyword")
		}
	}

	var comments []string
	var literals []string
	for _, tok := range tokens {
		switch tok.kind {
		case kComment:
			comments = append(comments, tok.text)
		case kString:
			literals = append(literals, tok.text)
		}
	}

	// The `###` block comment is swallowed whole, so only the line comment and
	// the docstring survive as tokens.
	if len(comments) != 2 {
		t.Fatalf("expected 2 comment tokens, got %d: %#v", len(comments), comments)
	}
	if comments[0] != "# not ## a comment" {
		t.Fatalf("unexpected first comment: %q", comments[0])
	}
	if comments[1] != "## docstring line" {
		t.Fatalf("unexpected second comment: %q", comments[1])
	}

	wantLiterals := []string{"1", "\"a#{interp}y\"", "'sq'", "\"\"\"raw\nstuff\"\"\"", "`exec me #{x}`", "r/a\\/b/"}
	if len(literals) != len(wantLiterals) {
		t.Fatalf("expected %d literals, got %d: %#v", len(wantLiterals), len(literals), literals)
	}
	for i, want := range wantLiterals {
		if literals[i] != want {
			t.Fatalf("literal %d: expected %q, got %q", i, want, literals[i])
		}
	}

	// Everything after the last string still tokenizes.
	foundPrintln := false
	for _, tok := range tokens {
		if tok.kind == kIdent && tok.text == "f" {
			foundPrintln = true
		}
	}
	if !foundPrintln {
		t.Error("expected identifiers after the regex literal to still be tokenized")
	}
	if !strings.Contains(text, "r/a\\/b/") {
		t.Error("test input lost the regex literal")
	}
}

// A byte string is one string token starting at the b. Splitting the b off as an
// identifier would put it outside the string region, which makes the prefix look
// like a name to hover, completion and go to definition, and makes the quotes
// start a second string.
func TestTokenizeByteStrings(t *testing.T) {
	literals := []string{`b"double"`, `b'single'`, `b""`, `b''`, `b"esc\"aped"`, `b"tail\n"`}

	var text strings.Builder
	for _, lit := range literals {
		text.WriteString("val v = " + lit + "\n")
	}
	// A plain string and a regex keep their own behaviour.
	text.WriteString("val plain = 'not a byte string'\n")
	text.WriteString("val re = r/a\\/b/\n")

	src := newDocSource("t.b", text.String())
	tokens := tokenize(src.runes)

	// Every byte string has to be covered by exactly one token, and that token has
	// to be a string spanning the whole literal, the b included.
	for _, lit := range literals {
		start := strings.Index(src.text, lit)
		if start < 0 {
			t.Fatalf("literal %q missing from the test source", lit)
		}

		covering := tokensCovering(tokens, start)
		if len(covering) != 1 {
			t.Fatalf("literal %q is covered by %d tokens, want 1: %#v", lit, len(covering), covering)
		}
		if covering[0].kind != kString {
			t.Errorf("literal %q is kind %d, want a string", lit, covering[0].kind)
		}
		if covering[0].text != lit {
			t.Errorf("token text = %q, want the whole literal %q", covering[0].text, lit)
		}
	}

	// No identifier may be scanned out of a byte string prefix.
	for _, tok := range tokens {
		if tok.kind == kIdent && tok.text == "b" {
			t.Errorf("a b was scanned as an identifier at offset %d", tok.start)
		}
	}

	// The whole literal, b included, counts as string contents.
	index := buildIndex(src)
	index.resolveExtents()
	first := strings.Index(src.text, `b"double"`)
	for at := first + 1; at < first+len(`b"double"`); at++ {
		if !index.insideStringOrComment(at) {
			t.Errorf("offset %d is inside a byte string and should be reported", at)
		}
	}
	// The name the byte string is bound to is still code.
	if index.insideStringOrComment(0) {
		t.Error("the name v is code and must not be reported as inside a string")
	}
}

// Only a b directly followed by a quote opens a byte string, which is what the
// real lexer does. Names that merely contain a b have to keep scanning as
// identifiers, otherwise a variable would stop resolving next to a string.
func TestTokenizeBareBIsStillIdentifier(t *testing.T) {
	src := newDocSource("t.b", "val b = 1\nval b1 = 'x'\nval bb = 'y'\nval b_ = 'z'\nval e = b\"w\"\n")
	tokens := tokenize(src.runes)

	idents := map[string]bool{}
	for _, tok := range tokens {
		if tok.kind == kIdent {
			idents[tok.text] = true
		}
	}
	for _, name := range []string{"b", "b1", "bb", "b_", "e"} {
		if !idents[name] {
			t.Errorf("%q should still be scanned as an identifier, got %v", name, idents)
		}
	}
	// The trailing byte string is the one place a b must not be an identifier.
	if start := strings.Index(src.text, `b"w"`); len(tokensCovering(tokens, start)) != 1 {
		t.Errorf(`b"w" should be covered by exactly one token`)
	} else if tok := tokensCovering(tokens, start)[0]; tok.kind != kString || tok.text != `b"w"` {
		t.Errorf(`b"w" should be one string token, got kind %d text %q`, tok.kind, tok.text)
	}
}

// tokensCovering returns the tokens that cover a rune offset.
func tokensCovering(tokens []scanToken, idx int) []scanToken {
	var out []scanToken
	for _, tok := range tokens {
		if tok.start <= idx && idx < tok.end {
			out = append(out, tok)
		}
	}
	return out
}

func TestTokenizeNumbersKeepRangesSeparate(t *testing.T) {
	src := newDocSource("t.b", "x = 0x1F\ny = 1..5\nz = 2..<10\nw = 1.5e3\n")
	tokens := tokenize(src.runes)

	got := []string{}
	for _, tok := range tokens {
		if tok.kind == kString || (tok.kind == kPunct && (tok.text == "." || tok.text == "<")) {
			got = append(got, tok.text)
		}
	}

	want := []string{"0x1F", "1", ".", ".", "5", "2", ".", ".", "<", "10", "1.5e3"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d: expected %q, got %q (all: %v)", i, want[i], got[i], got)
		}
	}
}

func TestWordAtFindsIdentifierAndNeighbour(t *testing.T) {
	src := newDocSource("t.b", "val hello = world\n")
	tokens := tokenize(src.runes)

	// In the middle of `world`.
	if tok, ok := wordAt(tokens, 14); !ok || tok.text != "world" {
		t.Fatalf("expected `world`, got %q ok=%v", tok.text, ok)
	}
	// Directly after `hello` still resolves that word.
	if tok, ok := wordAt(tokens, 10); !ok || tok.text != "hello" {
		t.Fatalf("expected `hello` right after the word, got %q ok=%v", tok.text, ok)
	}
	// Past the end of the token list there is nothing.
	if _, ok := wordAt(tokens, 23); ok {
		t.Fatal("expected no word at the end of the buffer")
	}
}

func TestInsideStringOrComment(t *testing.T) {
	src := newDocSource("t.b", "val s = \"hello there\"\n# comment here\nval x = 1\n")
	index := buildIndex(src)
	index.resolveExtents()

	// Inside the string literal on line 0.
	if !index.insideStringOrComment(14) {
		t.Error("expected offset 14 (inside the string) to be reported")
	}
	// Inside the comment on line 1.
	if !index.insideStringOrComment(30) {
		t.Error("expected offset 30 (inside the comment) to be reported")
	}
	// Real code after the comment ended.
	if index.insideStringOrComment(40) {
		t.Error("code after the comment should not be reported as inside a comment")
	}
}

// `#{...}` holes are blue expressions, so completion has to treat them as code
// while the rest of the string stays string text. Raw strings, exec strings,
// byte strings and regexes never interpolate, so holes-shaped text inside
// them must stay plain string.
func TestInsideStringOrCommentInterpHolesAreCode(t *testing.T) {
	text := strings.Join([]string{
		`val user = "blue"`,
		`println("hi #{user}, #{1 + 2} done")`,
		`val raw = """raw #{user} stays text"""`,
		"val ex = `exec #{user} stays text`",
		`val byt = b"bytes #{user} stay text"`,
	}, "\n")
	src := newDocSource("t.b", text)
	index := buildIndex(src)
	index.resolveExtents()

	at := func(needle string, nth int) int {
		pos := -1
		for k := 0; k <= nth; k++ {
			pos = strings.Index(text[pos+1:], needle) + pos + 1
		}
		return pos
	}

	// The `user` inside the hole on line 1 is code.
	if index.insideStringOrComment(at("user", 1) + 1) {
		t.Error("a name inside #{...} is blue code and must not be reported as string text")
	}
	// The arithmetic inside the second hole is code too.
	if index.insideStringOrComment(at("1 + 2", 0) + 1) {
		t.Error("an expression inside #{...} is blue code and must not be reported as string text")
	}
	// Plain string text around the holes is not.
	if !index.insideStringOrComment(at("hi ", 0) + 1) {
		t.Error("plain string text must still be reported as inside a string")
	}
	if !index.insideStringOrComment(at("done", 0) + 1) {
		t.Error("text after the last hole must still be reported as inside a string")
	}
	// Hole-shaped text in strings blue never interpolates stays string.
	if !index.insideStringOrComment(strings.Index(text, "raw #{user}") + 6) {
		t.Error("raw strings are never interpolated, their #{...} is text")
	}
	if !index.insideStringOrComment(strings.Index(text, "exec #{user}") + 6) {
		t.Error("exec strings are never interpolated, their #{...} is text")
	}
	if !index.insideStringOrComment(strings.Index(text, "bytes #{user}") + 7) {
		t.Error("byte strings are never interpolated, their #{...} is text")
	}
	// The declaration itself is code.

	// Out-of-order calls still agree with the cached conversion.

	if index.insideStringOrComment(0) {
		t.Error("the val declaration is code and must not be reported")
	}
}
func TestReadCapped(t *testing.T) {
	dir := t.TempDir()
	small := []byte("fun main() { print(1) }\n")
	smallPath := filepath.Join(dir, "small.b")
	if err := os.WriteFile(smallPath, small, 0o644); err != nil {
		t.Fatalf("write small file: %v", err)
	}

	large := make([]byte, maxReadFileBytes+4096)
	for i := range large {
		large[i] = byte(i % 251)
	}
	largePath := filepath.Join(dir, "large.b")
	if err := os.WriteFile(largePath, large, 0o644); err != nil {
		t.Fatalf("write large file: %v", err)
	}

	tests := []struct {
		name string
		path string
		want []byte
	}{
		{name: "small", path: smallPath, want: small},
		{name: "large truncated to cap", path: largePath, want: large[:maxReadFileBytes]},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readCapped(tc.path)
			if err != nil {
				t.Fatalf("readCapped(%s): %v", tc.path, err)
			}
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("readCapped(%s) returned %d bytes, want %d", tc.path, len(got), len(tc.want))
			}
		})
	}
}

func TestReadCappedMissingFile(t *testing.T) {
	if _, err := readCapped(filepath.Join(t.TempDir(), "missing.b")); err == nil {
		t.Fatal("readCapped on missing file returned nil error")
	}
}

func TestReadCappedReadError(t *testing.T) {
	if _, err := readCapped(t.TempDir()); err == nil {
		t.Fatal("readCapped on directory returned nil error")
	}
}
func TestPositionTrackerMatchesPositionOf(t *testing.T) {
	text := "val a = \"a😀b\"\n\nfun x() {\n\tval y = 'z😀'\n\treturn y\n}\n"
	src := newDocSource("tracker.b", text)
	tracker := newPositionTracker(src)
	for offset := 0; offset <= len(src.runes); offset++ {
		got := tracker.at(offset)
		want := src.positionOf(offset)
		if got != want {
			t.Fatalf("offset %d: tracker = %+v, want %+v", offset, got, want)
		}
	}

	if got := tracker.at(3); got != src.positionOf(3) {
		t.Fatalf("backwards lookup = %+v, want %+v", got, src.positionOf(3))
	}
}

func TestWorkspaceFileListCachedAndInvalidated(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("val x = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.b")
	write("b.b")

	wc := newWorkspaceCache()
	if got := len(wc.files(dir, 0)); got != 2 {
		t.Fatalf("initial workspace files = %d, want 2", got)
	}
	write("c.b")
	if got := len(wc.files(dir, 0)); got != 2 {
		t.Fatalf("cached workspace files changed after new file: %d, want 2", got)
	}
	wc.invalidateFiles()
	if got := len(wc.files(dir, 0)); got != 3 {
		t.Fatalf("workspace files after invalidation = %d, want 3", got)
	}
	write("d.b")
	wc.drop("")
	if got := len(wc.files(dir, 0)); got != 4 {
		t.Fatalf("workspace files after drop = %d, want 4", got)
	}
}

func TestModuleCacheInvalidatesOnePath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.b", "b.b"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("val x = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mc := newModuleCache()
	open := func(string) *docSource { return nil }
	a := mc.get(dir, "a", open)
	b := mc.get(dir, "b", open)
	if a == nil || b == nil {
		t.Fatal("module cache did not resolve both files")
	}
	if len(mc.entries) != 2 {
		t.Fatalf("module cache entries = %d, want 2", len(mc.entries))
	}
	mc.invalidatePath(filepath.Join(dir, "a.b"))
	if len(mc.entries) != 1 {
		t.Fatalf("module cache entries after invalidating one path = %d, want 1", len(mc.entries))
	}
	if again := mc.get(dir, "a", open); again == nil {
		t.Fatal("invalidated module did not reload")
	}
	if same := mc.get(dir, "b", open); same != b {
		t.Fatal("unrelated cached module was rebuilt")
	}
}

func TestDocstringForPreservesOrder(t *testing.T) {
	var lines []string
	for i := range 20 {
		lines = append(lines, "## line "+strings.Repeat("x", i)+" "+string(rune('a'+i%26)))
	}
	text := strings.Join(lines, "\n") + "\nfun f() {}\n"
	index := buildTestIndex(t, text)
	decl := declNamed(index, "f")
	if decl == nil {
		t.Fatal("no declaration for f")
	}
	for i, line := range lines {
		wantLine := strings.TrimPrefix(line, "## ")
		if !strings.Contains(decl.doc, wantLine) {
			t.Fatalf("docstring missing line %d %q: %q", i, wantLine, decl.doc)
		}
	}
	if strings.Index(decl.doc, "line ") > strings.Index(decl.doc, strings.TrimPrefix(lines[19], "## ")) {
		t.Fatalf("docstring lines are not in source order: %q", decl.doc)
	}
}

func TestTokenizeRegexWithFlags(t *testing.T) {
	src := newDocSource("t.b", "val r = r/abc/igm\n")
	tokens := tokenize(src.runes)
	found := false
	for _, tok := range tokens {
		if tok.kind == kString && tok.text == "r/abc/igm" {
			found = true
		}
		if tok.kind == kIdent && (tok.text == "igm" || tok.text == "i") {
			t.Fatalf("regex flags leaked as identifier: %q", tok.text)
		}
	}
	if !found {
		t.Fatal("regex literal with flags was not tokenized as one string token")
	}
}
