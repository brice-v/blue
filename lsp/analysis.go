package lsp

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"blue/lexer"
	"blue/parser"
)

// dotCallFollows reports whether an opening parenthesis follows an offset, which is what turns `value.name` into a call of the plain function or builtin name with the value as first argument. blue compiles such calls exactly that way, so the docs to show are the ones of that name alone.
func dotCallFollows(src *docSource, offset int) bool {
	i := offset
	for i < len(src.runes) {
		r := src.runes[i]
		if r == ' ' || r == '\t' || r == '\n' {
			i++
			continue
		}
		return r == '('
	}
	return false
}

// maxWorkspaceFiles caps how many files a workspace wide search walks so a huge
// directory cannot stall the editor.
const maxWorkspaceFiles = 400

// maxWorkspaceSymbols caps how many symbols a workspace symbol answer returns.
const maxWorkspaceSymbols = 250

// analyze runs blue's own lex plus parse over a buffer and turns the parser
// errors into diagnostics. It is guarded because partially typed input must
// never take the server down.
func analyze(src *docSource) []diagnostic {
	return analyzeTokens(src, nil)
}

func analyzeTokens(src *docSource, tokens []scanToken) (diags []diagnostic) {
	defer func() {
		if rec := recover(); rec != nil {
			diags = []diagnostic{{
				Range:    rangeStruct{Start: position{}, End: position{}},
				Severity: sevError,
				Source:   "blue",
				Message:  fmt.Sprintf("internal error while analyzing %s: %v", src.name, rec),
			}}
		}
	}()

	if tokens == nil {
		tokens = tokenize(src.runes)
	}

	l := lexer.New(src.text, src.name)
	p := parser.New(l)
	_ = p.ParseProgram()

	seen := map[string]bool{}
	for _, detail := range p.ErrorDetails() {
		message := strings.TrimSpace(detail.Message)
		if message == "" {
			continue
		}

		line := max(detail.Line, 0)
		col := max(detail.Column, 0)

		key := fmt.Sprintf("%s|%d|%d", message, line, col)
		if seen[key] {
			continue
		}
		seen[key] = true

		lineRunes := src.lineRunes(line)
		lineLen := utf16Len(lineRunes)
		literal := detail.TokenLiteral

		// PositionInLine cannot be used as a column on its own: the lexer records
		// it one past the first character for identifiers, keywords and literals,
		// while punctuation lands exactly. Matching the literal against our own scan
		// gives an exact span in both cases, which is what the highlight needs.
		start, end := col, col+1
		if literal != "" {
			base := src.startOfLine(line)
			if span, found := spanOfLiteral(tokens, base, col, literal); found {
				start, end = span[0], span[1]
			}
		}
		if end > lineLen {
			end = lineLen
		}
		if end < start+1 {
			end = start + 1
		}

		var full strings.Builder
		full.WriteString(message)
		for _, hint := range detail.Hints {
			hint = strings.TrimSpace(hint)
			if hint != "" {
				full.WriteString("\n" + hint)
			}
		}

		diags = append(diags, diagnostic{
			Range: rangeStruct{
				Start: position{Line: line, Character: start},
				End:   position{Line: line, Character: end},
			},
			Severity: sevError,
			Code:     "parse",
			Source:   "blue",
			Message:  full.String(),
		})
	}

	return diags
}

// spanOfLiteral finds the span of an offending token on one line of a buffer.
//
// The parser reports the column of the token it stumbled on together with that
// token's literal text. Depending on how the token was produced the recorded
// column is either exact or sits one before or after the character itself, so
// this looks for a scanned token matching the literal right around the reported
// column instead of trusting the number blindly. `base` is the rune offset where
// the line begins and col is relative to it.
func spanOfLiteral(tokens []scanToken, base, col int, literal string) ([2]int, bool) {
	target := base + col

	// Prefer, in order: the token that actually contains the reported column, then
	// the next one after it, then the closest one before it. Reported columns can
	// land inside a token or one place before it, and identical literals right
	// next to each other must never steal the match from the intended one.
	var containing, next, prev *scanToken
	for i := indexAtOrAfter(tokens, base); i < len(tokens); i++ {
		tok := tokens[i]
		if tok.start > target+1 {
			break
		}
		if tok.text != literal {
			continue
		}
		switch {
		case tok.start <= target && target < tok.end:
			if containing == nil {
				containing = &tokens[i]
			}
		case tok.start > target:
			if next == nil {
				next = &tokens[i]
			}
		default:
			prev = &tokens[i]
		}
	}

	switch {
	case containing != nil:
		return [2]int{containing.start - base, containing.end - base}, true
	case next != nil && int(next.start-target) <= 1:
		return [2]int{next.start - base, next.end - base}, true
	case prev != nil:
		return [2]int{prev.start - base, prev.end - base}, true
	}
	return [2]int{}, false
}

// publishDiagnostics sends the diagnostics of one buffer to the client. It
// runs on a timer goroutine and may race a didChange reindexing the same
// buffer, so the docSource pointer must be copied under s.mu (a docSource
// is never mutated after it is built).
func (s *session) publishDiagnostics(uri string) {
	s.mu.Lock()
	var src *docSource
	var tokens []scanToken
	if doc := s.docs[uri]; doc != nil {
		src = doc.src
		if doc.index != nil {
			tokens = doc.index.tokens
		}
	}
	s.mu.Unlock()

	if src == nil {
		return
	}

	out := analyzeTokens(src, tokens)
	if out == nil {
		out = []diagnostic{}
	}
	s.sendNotification("textDocument/publishDiagnostics", struct {
		URI         string       `json:"uri"`
		Diagnostics []diagnostic `json:"diagnostics"`
	}{URI: uri, Diagnostics: out})
}

// editContext is everything the cursor features need to know about a position in
// an open buffer.
type editContext struct {
	doc       *document
	index     *fileIndex
	src       *docSource
	offset    int // rune offset of the cursor
	word      string
	tok       scanToken
	prefix    string // identifier characters typed immediately before the cursor
	module    string // module name when the cursor follows `module.`
	receivers []string
}

func (s *session) contextAt(uri string, pos position) (editContext, bool) {
	doc := s.documentFor(uri)
	if doc == nil || doc.src == nil || doc.index == nil {
		return editContext{}, false
	}

	c := editContext{doc: doc, index: doc.index, src: doc.src, offset: doc.src.offsetOf(pos)}
	if tok, ok := wordAt(c.index.tokens, c.offset); ok {
		c.word, c.tok = tok.text, tok
	} else {
		// The scanner swallows comments and exec strings whole, so an identifier
		// living inside one never shows up as its own token. Expand over the runes
		// around the cursor instead so names mentioned in comments still resolve.
		c.word = wordAroundRune(c.src.runes, c.offset)
	}

	lineStart := c.src.startOfLine(pos.Line)
	start := c.offset
	for start > lineStart && isIdentRune(c.src.runes[start-1]) {
		start--
	}
	c.prefix = string(c.src.runes[start:c.offset])

	// Look for `<name>.` right before what is being typed.
	j := start
	for j > lineStart && (c.src.runes[j-1] == ' ' || c.src.runes[j-1] == '\t') {
		j--
	}
	if j > lineStart && c.src.runes[j-1] == '.' {
		end := j - 1
		k := end
		for k > lineStart && isIdentRune(c.src.runes[k-1]) {
			k--
		}
		c.module = string(c.src.runes[k:end])
		c.receivers = append(c.receivers, c.module)

		for k > lineStart {
			p := k
			for p > lineStart && (c.src.runes[p-1] == ' ' || c.src.runes[p-1] == '\t') {
				p--
			}
			if p <= lineStart || c.src.runes[p-1] != '.' {
				break
			}
			prevEnd := p - 1
			prevStart := prevEnd
			for prevStart > lineStart && isIdentRune(c.src.runes[prevStart-1]) {
				prevStart--
			}
			if prevStart == prevEnd {
				break
			}
			c.receivers = append(c.receivers, string(c.src.runes[prevStart:prevEnd]))
			k = prevStart
		}
	}

	return c, true
}

// insideStringOrComment reports whether an offset sits inside something that
// is not code so completion stays out of the way. The holes of string
// interpolation are the exception: `#{...}` inside a plain quoted string is a
// blue expression the parser re-lexes on its own, so typing there is typing
// code and completion has to keep working.
func (ix *fileIndex) insideStringOrComment(offset int) bool {
	i := indexAtOrAfter(ix.tokens, offset)
	for j := range i {
		t := ix.tokens[j]
		if (t.kind == kString || t.kind == kComment) && t.start <= offset && offset < t.end {
			if t.kind == kString && insideInterpHole(ix.src.runes, t, offset) {
				return false
			}
			return true
		}
	}
	return false
}

// insideInterpHole reports whether offset sits in the expression part of a
// `#{...}` hole of a plain quoted string. The hole ends at the first `}`
// (the parser's rule), and an unclosed hole counts up to the end of the
// literal because that is what the user is typing inside. Raw `"""`, exec,
// byte strings and regexes are never interpolated.
func insideInterpHole(runes []rune, tok scanToken, offset int) bool {
	if len(tok.text) >= 3 && strings.HasPrefix(tok.text, `"""`) {
		return false
	}
	if tok.text == "" || (tok.text[0] != '"' && tok.text[0] != '\'') {
		return false
	}
	for i := tok.start; i+1 < tok.end; {
		if runes[i] != '#' || runes[i+1] != '{' {
			i++
			continue
		}
		holeStart := i + 2
		end := holeStart
		for end < tok.end && runes[end] != '}' {
			end++
		}
		if holeStart <= offset && offset < end {
			return true
		}
		if end >= tok.end {
			return false
		}
		i = end + 1
	}
	return false
}

// resolveModuleEntry finds the source of a module that a buffer can reach. std
// modules come from blue's embedded library, local modules are read relative to
// the buffer and open buffers win over what is on disk.
func (s *session) resolveModuleEntry(c editContext, name string) (*moduleEntry, bool) {
	if isStdModule(name) {
		entry := s.modules.std(name)
		return entry, entry != nil
	}

	entry, ok := c.index.importedModule(name)
	if !ok {
		// Referencing something that was never imported is an error in blue, so
		// there is nothing sensible to resolve here.
		return nil, false
	}
	return s.moduleEntryFor(c, entry.path)
}

// moduleEntryFor resolves the module an import entry names. Going through the
// entry's path rather than a name means a dotted import such as `foo.bar` can be
// resolved from any of its segments.
func (s *session) moduleEntryFor(c editContext, path string) (*moduleEntry, bool) {
	if isStdModule(path) {
		entry := s.modules.std(path)
		return entry, entry != nil
	}
	entry := s.modules.get(c.doc.src.dir(), path, func(p string) *docSource {
		return s.openSourceAt(p)
	})
	return entry, entry != nil
}

// openSourceAt returns the live text of an already open buffer for a path.
func (s *session) openSourceAt(path string) *docSource {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, doc := range s.docs {
		if doc.name == "" || doc.src == nil {
			continue
		}
		if samePath(doc.name, path) {
			return doc.src
		}
	}
	return nil
}

func samePath(a string, b string) bool {
	if a == b {
		return true
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return aa == bb
}

// hover explains whatever word the cursor is sitting on.
func (s *session) hover(p textDocumentHoverParams) any {
	c, ok := s.contextAt(p.TextDocument.URI, p.Position)
	if !ok {
		return nil
	}

	if member := c.index.mapMemberAt(c.offset); member != nil {
		value := mapMemberMarkdown(member)
		if value == "" {
			return nil
		}
		return &hoverResult{
			Contents: markupContent{Kind: hoverMarkdown, Value: value},
			Range:    &rangeStruct{Start: c.src.positionOf(member.keyStart), End: c.src.positionOf(member.keyEnd)},
		}
	}

	word := c.word
	if word == "" {
		word = c.prefix
	}
	if word == "" || isKeyword(word) {
		return nil
	}

	wordRange := &rangeStruct{Start: c.src.positionOf(c.tok.start), End: c.src.positionOf(c.tok.end)}

	// A name brought in by `from mod import {name}` resolves back to that
	// module member, both in the import statement and where the name is used.
	if res := s.importedMemberHover(c, word, wordRange); res != nil {
		return res
	}

	// The module name itself, in its import statement or where code reaches for
	// it, is explained by the docs the module writes about itself. This comes
	// before the `module.member` branch below because a dotted import such as
	// `import foo.bar` leaves the cursor sitting on `foo.bar` with `foo` looking
	// like a module receiver, when the name is really the module.
	if res := s.moduleHover(c, word); res != nil {
		return res
	}

	// `module.member` references explain the member inside the module.
	if c.module != "" {
		if member := s.resolveMapMemberChain(c, word); member != nil {
			value := mapMemberMarkdown(member)
			if value == "" {
				return nil
			}
			return &hoverResult{Contents: markupContent{Kind: hoverMarkdown, Value: value}, Range: wordRange}
		}

		entry, found := s.resolveModuleEntry(c, c.module)
		if found && entry != nil {
			value := moduleMemberMarkdown(entry, c.module, word)
			if value == "" {
				return nil
			}
			return &hoverResult{Contents: markupContent{Kind: hoverMarkdown, Value: value}, Range: wordRange}
		}
		// A dot call on a plain value resolves its name in scope the way a bare call does, so only when a call follows do those names explain it. A bare `map.key` index has no docs to show here.
		end := c.tok.end
		if end == 0 {
			end = c.offset
		}
		if dotCallFollows(c.src, end) {
			return s.dotCallHover(c, word)
		}
		return nil
	}

	// Builtins such as `println` or `type_of`.
	if b, found := builtinHelp(word); found && c.index.definitionFor(word, c.offset) == nil {
		return &hoverResult{
			Contents: markupContent{Kind: hoverMarkdown, Value: "```blue\n" + strings.TrimSpace(b.HelpText()) + "\n```"},
			Range:    wordRange,
		}
	}

	// Core functions such as `read` are written in blue itself, so a bare call
	// to one has no Go builtin behind the plain name: the embedded core source
	// explains it instead.
	if c.index.definitionFor(word, c.offset) == nil {
		if core := s.modules.core(); core != nil {
			if decl := core.ix.definitionFor(word, 0); decl != nil {
				return &hoverResult{
					Contents: markupContent{Kind: hoverMarkdown, Value: declarationMarkdown(core.src.runes, decl)},
					Range:    wordRange,
				}
			}
		}
	}

	// Names declared in this buffer.
	decl := c.index.definitionFor(word, c.offset)
	if decl == nil {
		return nil
	}
	return &hoverResult{
		Contents: markupContent{Kind: hoverMarkdown, Value: declarationMarkdown(c.src.runes, decl)},
		Range:    wordRange,
	}
}

func (s *session) importedMemberHover(c editContext, word string, wordRange *rangeStruct) any {
	if entry, name, ok := c.index.importedNameAt(c.offset); ok {
		return s.moduleMemberHover(c, entry, name, wordRange)
	}
	if c.index.definitionFor(word, c.offset) != nil {
		return nil
	}
	entry, ok := c.index.importedName(word)
	if !ok {
		return nil
	}
	return s.moduleMemberHover(c, entry, word, wordRange)
}

func (s *session) moduleMemberHover(c editContext, entry importEntry, name string, wordRange *rangeStruct) any {
	module, ok := s.moduleEntryFor(c, entry.path)
	if !ok || module == nil {
		return nil
	}
	value := moduleMemberMarkdown(module, entry.path, name)
	if value == "" {
		return nil
	}
	return &hoverResult{
		Contents: markupContent{Kind: hoverMarkdown, Value: value},
		Range:    wordRange,
	}
}

// moduleHover explains a module by the docs it writes about itself at the top of
// its source, which is all a hover on the module name has to show. Nothing is
// invented for a module that documents itself nowhere, and a name this buffer
// binds keeps explaining itself through its own declaration instead.
func (s *session) moduleHover(c editContext, word string) any {
	module, name, ok := s.hoveredModule(c, word)
	if !ok {
		return nil
	}
	docs := module.docs()
	if docs == "" {
		return nil
	}
	return &hoverResult{
		Contents: markupContent{Kind: hoverMarkdown, Value: moduleMarkdown(name, docs)},
		Range:    &rangeStruct{Start: c.src.positionOf(c.tok.start), End: c.src.positionOf(c.tok.end)},
	}
}

// hoveredModule works out which module a hovered name refers to and the name to
// show for it. An import statement settles the question on its own, including
// when the cursor sits on one segment of a dotted path or on an alias, so the
// names inside `from x import {a, b}` are left for the member hover to answer.
func (s *session) hoveredModule(c editContext, word string) (*moduleEntry, string, bool) {
	if entry, found := importEntryAt(c.index, c.offset); found && entry.coversModuleName(c.offset) {
		module, ok := s.moduleEntryFor(c, entry.path)
		return module, entry.path, ok
	}

	if c.index.definitionFor(word, c.offset) != nil {
		// This buffer binds the name itself, so the declaration explains it.
		return nil, "", false
	}
	if isStdModule(word) {
		module := s.modules.std(word)
		return module, word, module != nil
	}
	if entry, found := c.index.importedModule(word); found {
		if module, ok := s.moduleEntryFor(c, entry.path); ok {
			return module, entry.path, true
		}
	}
	return nil, "", false
}

// moduleMarkdown renders the module level docs of a module.
func moduleMarkdown(name string, docs string) string {
	return "**module** `" + name + "`\n\n" + docs
}

// dotCallHover explains `value.name` when blue cannot tell that value is a module. It looks up name as a plain function or builtin first, which is what such a call compiles to: the receiver simply becomes the first argument.
func (s *session) dotCallHover(c editContext, word string) any {
	wordRange := &rangeStruct{Start: c.src.positionOf(c.tok.start), End: c.src.positionOf(c.tok.end)}

	// A local declaration of that name wins over a builtin, exactly like the bare-name hover below does.
	decl := c.index.definitionFor(word, c.offset)
	if decl != nil {
		return &hoverResult{
			Contents: markupContent{Kind: hoverMarkdown, Value: declarationMarkdown(c.src.runes, decl)},
			Range:    wordRange,
		}
	}
	if b, found := looseBuiltinHelp(word); found && strings.TrimSpace(b.HelpText()) != "" {
		return &hoverResult{
			Contents: markupContent{Kind: hoverMarkdown, Value: "```blue\n" + strings.TrimSpace(b.HelpText()) + "\n```"},
			Range:    wordRange,
		}
	}
	return nil
}

// declarationMarkdown renders a declaration of the current buffer for hover.
// Its docstring reads first, then the signature, the way a builtin's help does.
func declarationMarkdown(runes []rune, d *declaration) string {
	var b strings.Builder
	if d.doc != "" {
		b.WriteString(d.doc)
		b.WriteString("\n\n")
	}
	b.WriteString("```blue\n")
	b.WriteString(declarationSignature(runes, d))
	b.WriteString("\n```")
	return b.String()
}

// declarationSignature renders a declaration back into readable source text.
func declarationSignature(runes []rune, d *declaration) string {
	end := d.end
	if end < 0 || end > len(runes) {
		end = len(runes)
	}
	text := strings.TrimSpace(string(runes[d.start:end]))
	text = strings.TrimRight(text, "{ \t\n")

	switch d.kind {
	case declFunction:
		// Show just the header, the way a builtin's help shows only its
		// signature, instead of the whole body.
		return "fun " + d.name + d.detail
	case declVariable:
		return text
	case declConstant:
		return text
	case declParam:
		return "param " + d.name
	case declLoopVar:
		if text == "" {
			return "for ... {"
		}
		return text + " ... {"
	default:
		return text
	}
}

func mapMemberMarkdown(member *mapMember) string {
	if member == nil {
		return ""
	}
	if member.ref != "" {
		if member.ix != nil {
			if decl := member.ix.definitionFor(member.ref, member.keyStart); decl != nil {
				if decl.kind == declFunction {
					value := declarationMarkdown(member.src.runes, decl)
					if member.doc != "" && decl.doc == "" {
						return member.doc + "\n\n" + value
					}
					return value
				}
				if lit := declarationFunctionLiteral(member.ix, decl); lit != nil {
					return mapMemberMarkdown(lit)
				}
			}
			if target := aliasedBuiltin(member.src.runes, member.ix, member.ref); target != "" {
				if b, ok := builtinHelp(target); ok && strings.TrimSpace(b.HelpText()) != "" {
					return "```blue\n" + strings.TrimSpace(b.HelpText()) + "\n```"
				}
			}
		}
		if b, found := builtinHelp(member.ref); found && strings.TrimSpace(b.HelpText()) != "" {
			return "```blue\n" + strings.TrimSpace(b.HelpText()) + "\n```"
		}
		if b, found := looseBuiltinHelp(member.ref); found && strings.TrimSpace(b.HelpText()) != "" {
			return "```blue\n" + strings.TrimSpace(b.HelpText()) + "\n```"
		}
	}
	var b strings.Builder
	if member.doc != "" {
		b.WriteString(member.doc)
		b.WriteString("\n\n")
	}
	if member.kind == declFunction {
		b.WriteString("```blue\nfun ")
		b.WriteString(member.name)
		b.WriteString(member.detail)
		b.WriteString("\n```")
	}
	return b.String()
}

func (s *session) resolveMapMemberChain(c editContext, word string) *mapMember {
	if len(c.receivers) == 0 {
		return nil
	}

	names := make([]string, len(c.receivers))
	for i, name := range c.receivers {
		names[len(c.receivers)-1-i] = name
	}

	if decl := c.index.definitionFor(names[0], c.offset); decl != nil {
		return descendMapMembers(s.mapMembersOfDecl(c, decl), names[1:], word)
	}

	if len(names) == 1 {
		return nil
	}
	entry, found := s.resolveModuleEntry(c, names[0])
	if !found || entry == nil {
		return nil
	}
	decl := entry.ix.definitionFor(names[1], 0)
	if decl == nil {
		return nil
	}
	return descendMapMembers(decl.members, names[2:], word)
}

func descendMapMembers(members []*mapMember, names []string, word string) *mapMember {
	for _, name := range names {
		member := findMapMember(members, name)
		if member == nil {
			return nil
		}
		members = member.members
	}
	return findMapMember(members, word)
}

func (s *session) mapMembersOfDecl(c editContext, decl *declaration) []*mapMember {
	if decl == nil {
		return nil
	}
	if len(decl.members) > 0 {
		return decl.members
	}
	if len(decl.initCall) == 0 {
		return nil
	}
	return s.callResultMembers(c, decl.initCall, decl.start)
}

func (s *session) callResultMembers(c editContext, path []string, offset int) []*mapMember {
	if len(path) == 0 {
		return nil
	}
	if len(path) == 1 {
		decl := c.index.definitionFor(path[0], offset)
		if decl != nil && decl.kind == declFunction {
			return decl.resultMembers
		}
		return nil
	}

	if decl := c.index.definitionFor(path[0], offset); decl != nil {
		member := descendMapMembers(s.mapMembersOfDecl(c, decl), path[1:len(path)-1], path[len(path)-1])
		if member != nil {
			return member.resultMembers
		}
		return nil
	}
	entry, found := s.resolveModuleEntry(c, path[0])
	if !found || entry == nil {
		return nil
	}
	if len(path) == 2 {
		decl := entry.ix.definitionFor(path[1], 0)
		if decl != nil && decl.kind == declFunction {
			return decl.resultMembers
		}
		return nil
	}
	decl := entry.ix.definitionFor(path[1], 0)
	if decl == nil {
		return nil
	}
	member := descendMapMembers(decl.members, path[2:len(path)-1], path[len(path)-1])
	if member != nil {
		return member.resultMembers
	}
	return nil
}

// moduleMemberMarkdown explains `<module>.<member>` from the module's source.
// Members that are nothing but a wrapper around a go builtin also show that
// builtin's help text, which carries the signature and examples.
func moduleMemberMarkdown(entry *moduleEntry, moduleName string, member string) string {
	index := entry.ix
	var b strings.Builder
	fmt.Fprintf(&b, "**module** `%s`\n\n", moduleName)

	wrote := false
	decl := index.definitionFor(member, 0)
	if decl != nil {
		// The docs read first, then the signature code sample, the way a
		// builtin's help text puts its explanation above the Signature line.
		if decl.doc != "" {
			b.WriteString(decl.doc)
			b.WriteString("\n\n")
		}
		b.WriteString("```blue\n")
		b.WriteString(declarationSignature(entry.src.runes, decl))
		b.WriteString("\n```")
		// A wrapper such as `color.style` also shows the builtin behind it,
		// which is where the real signature and examples live.
		for _, builtin := range wrappedBuiltins(index, decl) {
			writeHelpBlock(&b, builtin.HelpText())
		}
		wrote = true
	}

	if target := aliasedBuiltin(entry.src.runes, index, member); target != "" {
		if builtin, ok := builtinHelp(target); ok {
			writeHelpBlock(&b, builtin.HelpText())
			wrote = true
		}
	}
	if !wrote {
		return ""
	}
	return b.String()
}

// writeHelpBlock appends a builtin's help text as a fenced blue block, which is
// how hover shows builtins themselves.
func writeHelpBlock(b *strings.Builder, help string) {
	help = strings.TrimSpace(help)
	if help == "" {
		return
	}
	b.WriteString("\n\n```blue\n")
	b.WriteString(help)
	b.WriteString("\n```")
}

// aliasedBuiltin finds the builtin a module level name simply wraps, such as the
// `_acos` behind `val acos = _acos;`.
func aliasedBuiltin(runes []rune, index *fileIndex, name string) string {
	for _, d := range index.decls {
		if d.name != name {
			continue
		}
		end := d.end
		if end < 0 || end > len(runes) {
			end = len(runes)
		}
		fields := strings.Fields(string(runes[d.nameEnd:end]))
		if len(fields) == 0 || fields[0] != "=" {
			continue
		}
		if len(fields) < 2 {
			continue
		}
		candidate := strings.TrimRight(fields[1], ";")
		if isBuiltinName(candidate) {
			return candidate
		}
	}
	return ""
}

// definition jumps to where a name is bound.
func (s *session) definition(p textDocumentPositionParams) any {
	c, ok := s.contextAt(p.TextDocument.URI, p.Position)
	if !ok {
		return nil
	}

	word := c.word
	if word == "" {
		word = c.prefix
	}

	// Import statements jump to the module file.
	if entry, found := importEntryAt(c.index, c.offset); found {
		if isStdModule(entry.path) {
			return nil
		}
		path := moduleFilePath(c.doc.src.dir(), entry.path)
		if !fileExists(path) {
			return nil
		}
		return []location{{URI: pathToURI(path), Range: rangeStruct{Start: position{}, End: position{}}}}
	}

	if word == "" || isKeyword(word) {
		return nil
	}

	// `module.member` jumps into the module's file when it has one. When the
	// receiver is not a resolvable module, such as a dot call on a plain value,
	// the name resolves in this buffer instead so the fallthrough below handles it.
	if c.module != "" {
		entry, found := s.resolveModuleEntry(c, c.module)
		if found && entry != nil && entry.path != "" {
			decl := entry.ix.definitionFor(word, 0)
			if decl == nil {
				return nil
			}
			return []location{{
				URI:   pathToURI(entry.path),
				Range: rangeStruct{Start: entry.src.positionOf(decl.nameStart), End: entry.src.positionOf(decl.nameEnd)},
			}}
		}
	}

	if decl := c.index.definitionFor(word, c.offset); decl != nil {
		return []location{{
			URI:   p.TextDocument.URI,
			Range: rangeStruct{Start: c.src.positionOf(decl.nameStart), End: c.src.positionOf(decl.nameEnd)},
		}}
	}

	// Nothing local, so look through the other open buffers and the workspace.
	return s.findGlobalDefinition(word, p.TextDocument.URI)
}

// importEntryAt returns the import statement covering a rune offset.
func importEntryAt(index *fileIndex, off int) (importEntry, bool) {
	for _, entry := range index.imports {
		if entry.start <= off && off <= entry.end {
			return entry, true
		}
	}
	return importEntry{}, false
}

// workspaceCache memoizes parses of closed files under the workspace root
// so go-to-definition and workspace symbol requests do not re-read and
// re-parse up to maxWorkspaceFiles buffers on every miss (the moduleCache
// only holds imports). Entries are dropped whenever their file goes
// through a didOpen/didChange/didSave/didClose, so a reopened buffer is
// parsed fresh instead of answered from a stale snapshot.
type workspaceCache struct {
	mu          sync.Mutex
	entries     map[string]*moduleEntry
	cachedFiles []string
	fileKey     string
	filesOK     bool
}

func newWorkspaceCache() *workspaceCache {
	return &workspaceCache{entries: map[string]*moduleEntry{}}
}

// files returns the cached list of .b files under root, walking the tree only
// when the list has been invalidated.
func (wc *workspaceCache) files(root string, limit int) []string {
	key := fmt.Sprintf("%s\x00%d", root, limit)
	wc.mu.Lock()
	if wc.filesOK && wc.fileKey == key {
		out := wc.cachedFiles
		wc.mu.Unlock()
		return out
	}
	wc.mu.Unlock()
	found := blueFilesIn(root, limit)
	wc.mu.Lock()
	wc.cachedFiles = found
	wc.fileKey = key
	wc.filesOK = true
	wc.mu.Unlock()
	return found
}

func (wc *workspaceCache) invalidateFiles() {
	wc.mu.Lock()
	wc.filesOK = false
	wc.cachedFiles = nil
	wc.mu.Unlock()
}

// entryFor returns the parsed form of a closed file, reading and indexing it
// the first time it is asked for. Callers must first check that the file is
// not an open buffer, the way the workspace walks do; open buffers are served
// from s.docs instead and never reach this cache.
func (wc *workspaceCache) entryFor(path string) *moduleEntry {
	key := workspaceCacheKey(path)
	wc.mu.Lock()
	if entry, ok := wc.entries[key]; ok {
		wc.mu.Unlock()
		return entry
	}
	wc.mu.Unlock()

	data, err := readCapped(path)
	if err != nil {
		return nil
	}
	entry := &moduleEntry{path: path, src: newDocSource(path, string(data))}
	entry.ix = buildIndex(entry.src)
	entry.ix.resolveExtents()

	wc.mu.Lock()
	wc.entries[key] = entry
	wc.mu.Unlock()
	return entry
}

// drop forgets the parse of one file so the next lookup reads disk again.
// A path with no cached entry is not an error.
func (wc *workspaceCache) drop(path string) {
	wc.mu.Lock()
	if path != "" {
		delete(wc.entries, workspaceCacheKey(path))
	}
	wc.filesOK = false
	wc.cachedFiles = nil
	wc.mu.Unlock()
}

// workspaceCacheKey normalizes a path so the file a didOpen names and the
// same file found by walking the workspace share one key.
func workspaceCacheKey(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return abs
}

// findGlobalDefinition searches other open buffers and then blue files in the
// workspace root for a declaration of a name.
func (s *session) findGlobalDefinition(name string, skipURI string) []location {
	if name == "" {
		return nil
	}

	s.mu.Lock()
	others := make([]*document, 0, len(s.docs))
	for uri, doc := range s.docs {
		if uri == skipURI || doc.index == nil {
			continue
		}
		others = append(others, doc)
	}
	root := s.root
	s.mu.Unlock()

	for _, doc := range others {
		decl := doc.index.definitionFor(name, 0)
		if decl == nil {
			continue
		}
		return []location{{
			URI:   doc.uri,
			Range: rangeStruct{Start: doc.src.positionOf(decl.nameStart), End: doc.src.positionOf(decl.nameEnd)},
		}}
	}

	if root == "" {
		return nil
	}
	for _, path := range s.ws.files(root, maxWorkspaceFiles) {
		if s.openSourceAt(path) != nil {
			continue
		}
		entry := s.ws.entryFor(path)
		if entry == nil {
			continue
		}
		decl := entry.ix.definitionFor(name, 0)
		if decl == nil {
			continue
		}
		return []location{{
			URI:   pathToURI(path),
			Range: rangeStruct{Start: entry.src.positionOf(decl.nameStart), End: entry.src.positionOf(decl.nameEnd)},
		}}
	}
	return nil
}

// blueFilesIn collects .b files under a root directory, skipping the usual noise.
func blueFilesIn(root string, limit int) []string {
	found := []string{}
	errStopWalk := fmt.Errorf("walk stopped")

	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".b") {
			found = append(found, path)
			if limit > 0 && len(found) >= limit {
				return errStopWalk
			}
		}
		return nil
	})

	return found
}

// references lists everywhere a name is used inside its buffer.
func (s *session) references(p referenceParams) any {
	c, ok := s.contextAt(p.TextDocument.URI, p.Position)
	if !ok || c.word == "" {
		return nil
	}

	// The client says whether the declaration itself belongs in the answer.
	include := true
	if p.Context != nil {
		include = p.Context.IncludeDeclaration
	}

	onDecl := map[int]bool{}
	if !include {
		for _, d := range c.index.decls {
			if d.name == c.word {
				onDecl[d.nameStart] = true
			}
		}
	}

	out := []location{}
	tracker := newPositionTracker(c.src)
	for _, tok := range c.index.tokens {
		if tok.kind != kIdent || tok.text != c.word {
			continue
		}
		if onDecl[tok.start] {
			continue
		}
		out = append(out, location{
			URI:   p.TextDocument.URI,
			Range: rangeStruct{Start: tracker.at(tok.start), End: tracker.at(tok.end)},
		})
	}
	return out
}

// documentSymbol builds the outline of a buffer, nesting declarations inside the
// functions that contain them.
// symNode keeps a stable address for every symbol while the tree is assembled.
// The protocol struct stores children by value, so appending into one while later
// declarations are still arriving would silently lose them. Nodes hold pointers
// and are flattened back into values once everything is in place.
type symNode struct {
	sym  *documentSymbol
	end  int
	kids []*symNode
}

// flatten turns assembled nodes into protocol symbols, depth first.
func flatten(nodes []*symNode) []documentSymbol {
	out := []documentSymbol{}
	for _, n := range nodes {
		sym := *n.sym
		sym.Children = flatten(n.kids)
		out = append(out, sym)
	}
	return out
}

func (s *session) documentSymbol(p textDocumentIdentifier) any {
	doc := s.documentFor(p.URI)
	if doc == nil || doc.index == nil {
		return nil
	}

	index := doc.index
	src := doc.src
	limit := len(src.runes)
	root := &symNode{sym: &documentSymbol{Name: src.name, Kind: symKindFile}}
	stack := []*symNode{}

	// add drops any scopes that have already closed and attaches the symbol to
	// whatever scope is open at that point.
	add := func(sym *documentSymbol, start int, end int, pushScope bool) {
		if end < 0 || end > limit {
			end = limit
		}
		for len(stack) > 0 && stack[len(stack)-1].end <= start {
			stack = stack[:len(stack)-1]
		}

		parent := root
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}

		// The node put on the stack must be the very same one that was attached to
		// the parent, otherwise children land on an orphan and never reach the
		// client. Sharing one pointer keeps `detail` as written on source too.
		node := &symNode{sym: sym, end: end}
		parent.kids = append(parent.kids, node)
		if pushScope {
			stack = append(stack, node)
		}
	}

	for _, entry := range index.imports {
		label := "import " + entry.path
		if entry.alias != "" && entry.alias != lastSegment(entry.path) {
			label += " as " + entry.alias
		}
		if len(entry.names) > 0 {
			label += " import {" + strings.Join(entry.names, ", ") + "}"
		}
		end := entry.end
		if end < 0 || end > limit {
			end = limit
		}
		add(&documentSymbol{
			Name:           label,
			Kind:           symKindModule,
			Range:          rangeStruct{Start: src.positionOf(entry.start), End: src.positionOf(end)},
			SelectionRange: rangeStruct{Start: src.positionOf(entry.start), End: src.positionOf(entry.start)},
		}, entry.start, end, false)
	}

	for _, d := range index.decls {
		if d.kind == declParam || d.kind == declLoopVar || d.kind == declCatchVar {
			continue
		}
		sym := &documentSymbol{
			Name:           d.name,
			Kind:           d.kind.symbolKind(),
			Range:          rangeStruct{Start: src.positionOf(d.start), End: src.positionOf(d.end)},
			SelectionRange: rangeStruct{Start: src.positionOf(d.nameStart), End: src.positionOf(d.nameEnd)},
		}
		if d.kind == declFunction && d.detail != "" {
			sym.Detail = d.detail
		}
		add(sym, d.start, d.end, d.kind == declFunction)
	}

	return flatten(root.kids)
}

// documentHighlight marks every occurrence of the identifier under the cursor.
func (s *session) documentHighlight(p documentHighlightParams) any {
	c, ok := s.contextAt(p.TextDocument.URI, p.Position)
	if !ok || c.word == "" {
		return nil
	}

	declaredHere := map[int]string{}
	for _, d := range c.index.decls {
		if d.name == c.word {
			declaredHere[d.nameStart] = d.name
		}
	}

	toks := c.index.tokens
	out := []documentHighlight{}
	tracker := newPositionTracker(c.src)
	for i, tok := range toks {
		if tok.kind != kIdent || tok.text != c.word {
			continue
		}
		kind := int(highlightRead)
		if _, isDecl := declaredHere[tok.start]; isDecl {
			kind = int(highlightWrite)
		} else if isAssignOp(operatorAfter(toks, i)) {
			kind = int(highlightWrite)
		}
		out = append(out, documentHighlight{
			Range: rangeStruct{Start: tracker.at(tok.start), End: tracker.at(tok.end)},
			Kind:  kind,
		})
	}
	return out
}

// operatorAfter joins the punctuation tokens that make up the operator applied
// right after token i. tokenize emits operators one rune at a time, so `+=` and
// `==` only exist once those runes are put back together.
func operatorAfter(tokens []scanToken, i int) string {
	var run strings.Builder
	for j := i + 1; j < len(tokens); j++ {
		t := tokens[j]
		if t.kind != kPunct || !isOperatorRune([]rune(t.text)[0]) {
			break
		}
		run.WriteString(t.text)
	}
	return run.String()
}

// isAssignOp reports whether an operator binds a value to the name before it.
// Comparisons such as `==` and `<=` are not assignments even though they end in
// '=', and `=>` is an arrow, not an assignment either.
func isAssignOp(op string) bool {
	switch op {
	case "=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=", "&&=", "||=", "@=":
		return true
	}
	return false
}

func isOperatorRune(r rune) bool {
	switch r {
	case '=', '+', '-', '*', '/', '%', '&', '|', '^', '<', '>':
		return true
	}
	return false
}

// workspaceSymbol answers a symbol search across open buffers and the workspace.
func (s *session) workspaceSymbol(p workspaceSymbolParams) any {
	query := strings.ToLower(strings.TrimSpace(p.Query))
	matches := []symbolInformation{}
	seen := map[string]bool{}

	add := func(name string, kind int, uri string, start position, end position) {
		if query != "" && !strings.Contains(strings.ToLower(name), query) {
			return
		}
		key := uri + ":" + name
		if seen[key] {
			return
		}
		seen[key] = true
		matches = append(matches, symbolInformation{
			Name:     name,
			Kind:     kind,
			Location: location{URI: uri, Range: rangeStruct{Start: start, End: end}},
		})
	}

	s.mu.Lock()
	docs := make([]*document, 0, len(s.docs))
	for _, doc := range s.docs {
		if doc.index != nil {
			docs = append(docs, doc)
		}
	}
	root := s.root
	s.mu.Unlock()

	for _, doc := range docs {
		for _, d := range doc.index.decls {
			add(d.name, d.kind.symbolKind(), doc.uri, doc.src.positionOf(d.nameStart), doc.src.positionOf(d.nameEnd))
		}
	}

	if root != "" {
		for _, path := range s.ws.files(root, maxWorkspaceFiles) {
			if s.openSourceAt(path) != nil {
				continue
			}
			entry := s.ws.entryFor(path)
			if entry == nil {
				continue
			}
			for _, d := range entry.ix.decls {
				add(d.name, d.kind.symbolKind(), pathToURI(path), entry.src.positionOf(d.nameStart), entry.src.positionOf(d.nameEnd))
			}
			if len(matches) >= maxWorkspaceSymbols {
				break
			}
		}
	}

	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Name < matches[j].Name })
	return matches
}
