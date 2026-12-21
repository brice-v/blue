package compiler

import (
	"blue/ast"
	"blue/object"
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type SymbolScope string

const (
	GlobalScope  SymbolScope = "GLOBAL"
	LocalScope   SymbolScope = "LOCAL"
	FreeScope    SymbolScope = "FREE"
	BuiltinScope SymbolScope = "BUILTIN"

	SpecialFunctionScope SymbolScope = "SPECIAL"
)

type Symbol struct {
	Name      string
	Scope     SymbolScope
	Index     int
	Immutable bool

	// Only used for builtins at the moment
	BuiltinModuleIndex int

	// For Functions (to allow consistent calling with default args)
	Parameters           []*ast.Identifier
	ParameterExpressions []ast.Expression

	HelpStr string
}

func (s Symbol) Equal(other Symbol) bool {
	return s.Name == other.Name && s.Scope == other.Scope && s.Index == other.Index && s.Immutable == other.Immutable && s.BuiltinModuleIndex == other.BuiltinModuleIndex
}

func (s Symbol) lazyBuiltinHelpObject() object.Object {
	if s.Scope != BuiltinScope {
		return nil
	}
	if s.BuiltinModuleIndex == object.BuiltinobjsModuleIndex {
		if s.Index < 0 || s.Index >= len(object.BuiltinobjsList) {
			return nil
		}
		builtin := object.BuiltinobjsList[s.Index].Builtin
		if builtin == nil {
			return nil
		}
		return builtin
	}
	if s.BuiltinModuleIndex < 0 || s.BuiltinModuleIndex >= len(object.AllBuiltins) {
		return nil
	}
	builtins := object.AllBuiltins[s.BuiltinModuleIndex].Builtins
	if s.Index < 0 || s.Index >= len(builtins) {
		return nil
	}
	builtin := builtins[s.Index]
	if builtin == nil {
		return nil
	}
	return builtin
}

func (s Symbol) GetHelp() string {
	if s.HelpStr != "" {
		return s.HelpStr
	}
	if builtin := s.lazyBuiltinHelpObject(); builtin != nil {
		return builtin.Help()
	}
	return ""
}

func (s Symbol) hasHelp() bool {
	return s.HelpStr != "" || s.lazyBuiltinHelpObject() != nil
}

type blockFrame struct {
	store       map[string]Symbol
	predeclared map[string]int
	added       []string
}

type SymbolTable struct {
	store                     map[string]Symbol
	specialStore              map[SpecialScopeKey]Symbol
	specialStoreParamIndexMap map[string][]int
	numDefinitions            int
	specialDefinitions        int
	FreeSymbols               []Symbol
	frames                    []blockFrame
	moduleKeys                map[string]map[string]struct{}

	// predeclared holds the reserved slot for every name that was declared
	// ahead of the statement that actually defines it (see Predeclare). An
	// entry only exists between the reservation and the moment its declaration
	// gets compiled, at which point it is consumed and deleted.
	predeclared map[string]int

	BlockNestLevel int

	Outer *SymbolTable
}

func (st *SymbolTable) NumLocals() int {
	return st.numDefinitions + st.specialDefinitions
}

type SpecialScopeKey struct {
	ScopeIndex int
	ParamIndex int
	Name       string
}

func NewSymbolTable() *SymbolTable {
	s := make(map[string]Symbol)
	ss := make(map[SpecialScopeKey]Symbol)
	ssim := make(map[string][]int)
	predeclared := make(map[string]int)
	free := []Symbol{}
	return &SymbolTable{store: s, specialStore: ss, specialStoreParamIndexMap: ssim, predeclared: predeclared, FreeSymbols: free, BlockNestLevel: -1}
}

func (s *SymbolTable) ensureFrame(level int) *blockFrame {
	for len(s.frames) <= level {
		s.frames = append(s.frames, blockFrame{})
	}
	frame := &s.frames[level]
	if frame.store == nil {
		frame.store = make(map[string]Symbol)
	}
	if frame.predeclared == nil {
		frame.predeclared = make(map[string]int)
	}
	return frame
}

func (s *SymbolTable) enterBlock() {
	s.BlockNestLevel++
	s.ensureFrame(s.BlockNestLevel)
}

func (s *SymbolTable) exitBlock() {
	level := s.BlockNestLevel
	if level >= 0 && level < len(s.frames) {
		frame := &s.frames[level]
		for _, name := range frame.added {
			delete(frame.store, name)
			delete(frame.predeclared, name)
		}
		*frame = blockFrame{}
		if level == len(s.frames)-1 {
			s.frames = s.frames[:level]
		}
	}
	s.BlockNestLevel--
}

func (s *SymbolTable) trackModuleKey(name string) {
	if !strings.ContainsRune(name, '.') {
		return
	}
	if s.moduleKeys == nil {
		s.moduleKeys = make(map[string]map[string]struct{})
	}
	for i := 0; i < len(name); i++ {
		if name[i] != '.' {
			continue
		}
		prefix := name[:i]
		set := s.moduleKeys[prefix]
		if set == nil {
			set = make(map[string]struct{})
			s.moduleKeys[prefix] = set
		}
		set[name] = struct{}{}
	}
}

func (s *SymbolTable) untrackModuleKey(name string) {
	if len(s.moduleKeys) == 0 || !strings.ContainsRune(name, '.') {
		return
	}
	for i := 0; i < len(name); i++ {
		if name[i] != '.' {
			continue
		}
		prefix := name[:i]
		set := s.moduleKeys[prefix]
		if set == nil {
			continue
		}
		delete(set, name)
		if len(set) == 0 {
			delete(s.moduleKeys, prefix)
		}
	}
}

func NewEnclosedSymbolTable(outer *SymbolTable) *SymbolTable {
	s := NewSymbolTable()
	s.Outer = outer
	return s
}

func (s *SymbolTable) Define(name string, isImmutable bool) Symbol {
	return s.defineActual(name, isImmutable, nil, nil, "")
}

func (s *SymbolTable) DefineFun(name string, isImmutable bool, parameters []*ast.Identifier, parameterExpressions []ast.Expression, helpStr string) Symbol {
	return s.defineActual(name, isImmutable, parameters, parameterExpressions, helpStr)
}

// Predeclare reserves the slot for a name that is declared further down the
// same statement list, which is what makes it possible to use a function or
// variable before it is defined. The reservation is consumed by the define call
// belonging to the declaration itself so that the slot stays stable. The symbol
// occupying the key afterwards is returned (the predeclaration gets skipped
// entirely when the name is already defined).
func (s *SymbolTable) Predeclare(name string, immutable bool) Symbol {
	if name == "" {
		return emptySym
	}
	if s.BlockNestLevel != -1 {
		frame := s.ensureFrame(s.BlockNestLevel)
		if existing, exists := frame.store[name]; exists {
			return existing
		}
		symbol := Symbol{Name: name, Index: s.numDefinitions, Immutable: immutable}
		if s.Outer == nil {
			symbol.Scope = GlobalScope
		} else {
			symbol.Scope = LocalScope
		}
		frame.store[name] = symbol
		frame.predeclared[name] = symbol.Index
		frame.added = append(frame.added, name)
		s.numDefinitions++
		return symbol
	}
	if existing, exists := s.store[name]; exists {
		return existing
	}
	symbol := Symbol{Name: name, Index: s.numDefinitions, Immutable: immutable}
	if s.Outer == nil {
		symbol.Scope = GlobalScope
	} else {
		symbol.Scope = LocalScope
	}
	s.store[name] = symbol
	s.trackModuleKey(name)
	if s.predeclared == nil {
		s.predeclared = make(map[string]int)
	}
	s.predeclared[name] = symbol.Index
	s.numDefinitions++
	return symbol
}

func (s *SymbolTable) defineActual(name string, isImmutable bool, parameters []*ast.Identifier, parameterExpressions []ast.Expression, helpStr string) Symbol {
	if helpStr != "" {
		helpStr = s.getHelpInPublicFunctionHelpStore(name, helpStr)
	}
	if s.BlockNestLevel != -1 {
		frame := s.ensureFrame(s.BlockNestLevel)
		if reservedIndex, wasPredeclared := frame.predeclared[name]; wasPredeclared {
			delete(frame.predeclared, name)
			symbol := Symbol{Name: name, Index: reservedIndex, Immutable: isImmutable, Parameters: parameters, ParameterExpressions: parameterExpressions, HelpStr: helpStr}
			if s.Outer == nil {
				symbol.Scope = GlobalScope
			} else {
				symbol.Scope = LocalScope
			}
			frame.store[name] = symbol
			return symbol
		}
		symbol := Symbol{Name: name, Index: s.numDefinitions, Immutable: isImmutable, Parameters: parameters, ParameterExpressions: parameterExpressions, HelpStr: helpStr}
		if s.Outer == nil {
			symbol.Scope = GlobalScope
		} else {
			symbol.Scope = LocalScope
		}
		frame.store[name] = symbol
		frame.added = append(frame.added, name)
		s.numDefinitions++
		return symbol
	}
	if reservedIndex, wasPredeclared := s.predeclared[name]; wasPredeclared {
		delete(s.predeclared, name)
		symbol := Symbol{Name: name, Index: reservedIndex, Immutable: isImmutable, Parameters: parameters, ParameterExpressions: parameterExpressions, HelpStr: helpStr}
		if s.Outer == nil {
			symbol.Scope = GlobalScope
		} else {
			symbol.Scope = LocalScope
		}
		s.store[name] = symbol
		s.trackModuleKey(name)
		return symbol
	}
	symbol := Symbol{Name: name, Index: s.numDefinitions, Immutable: isImmutable, Parameters: parameters, ParameterExpressions: parameterExpressions, HelpStr: helpStr}
	if s.Outer == nil {
		symbol.Scope = GlobalScope
	} else {
		symbol.Scope = LocalScope
	}
	s.store[name] = symbol
	s.trackModuleKey(name)
	s.numDefinitions++
	return symbol
}

func (s *SymbolTable) defineSpecial(name string, scopeIndex, paramIndex, listIndex int) Symbol {
	// Using BuiltinModuleIndex for the parameter index
	symbol := Symbol{Name: name, Index: listIndex, BuiltinModuleIndex: paramIndex, Immutable: true, Scope: SpecialFunctionScope}
	s.specialStore[SpecialScopeKey{Name: name, ScopeIndex: scopeIndex, ParamIndex: paramIndex}] = symbol
	s.specialStoreParamIndexMap[name] = append(s.specialStoreParamIndexMap[name], paramIndex)
	s.specialDefinitions++
	return symbol
}

func (s *SymbolTable) DefineBuiltin(index int, name string, builtinModuleIndex int, helpStr string) Symbol {
	symbol := Symbol{Name: name, Index: index, Scope: BuiltinScope, BuiltinModuleIndex: builtinModuleIndex, HelpStr: helpStr}
	s.store[name] = symbol
	s.trackModuleKey(name)
	return symbol
}

func (s *SymbolTable) Remove(name string) {
	delete(s.store, name)
	s.untrackModuleKey(name)
}

// LookupDirect finds name in this table only, without walking out to enclosing
// tables. Import handling uses it to snapshot an entry before a wildcard import
// compiles a module into the current scope.
func (s *SymbolTable) LookupDirect(name string) (Symbol, bool) {
	symbol, ok := s.store[name]
	return symbol, ok
}

// SetDirect stores symbol under name in this table only, without touching any
// counters. It is the counterpart to LookupDirect, letting a wildcard import
// restore an entry it temporarily shadowed while compiling a module.
func (s *SymbolTable) SetDirect(name string, symbol Symbol) {
	s.store[name] = symbol
	s.trackModuleKey(name)
}

func (s *SymbolTable) ResolveSpecial(name string, scopeIndex int) (Symbol, bool, bool) {
	indexMap, ok := s.specialStoreParamIndexMap[name]
	if ok {
		if len(indexMap) > 1 {
			return emptySym, true, true
		}
		for _, index := range indexMap {
			if symbol, ok := s.specialStore[SpecialScopeKey{Name: name, ScopeIndex: scopeIndex, ParamIndex: index}]; ok {
				return symbol, ok, false
			}
		}
	}
	return emptySym, false, false
}

// Resolve finds the symbol for name, starting in the current scope and walking
// outwards until one is found.
func (s *SymbolTable) Resolve(name string) (Symbol, bool) {
	return s.resolve(name, false)
}

// resolve looks name up in this table and then in the tables enclosing it.
// fromNestedScope tells the table whether the lookup started inside a scope
// nested in it.
//
// A reserved key means the declaration for that name has not been compiled yet.
// Code that runs straight through must not use such a name since it has no value
// yet, so the lookup stops there. Lookups from a nested scope are allowed past
// them, which is what lets `fun main()` up top call functions and read variables
// defined underneath it: those compile to global slot reads, so they see whatever
// value the name holds by the time they run. Only global slots qualify since a
// local binding gets captured by value when its closure is created and would
// then stay stuck at null forever.
func (s *SymbolTable) resolve(name string, fromNestedScope bool) (Symbol, bool) {
	for i := s.BlockNestLevel; i >= 0; i-- {
		if i >= len(s.frames) {
			continue
		}
		frame := &s.frames[i]
		if frame.predeclared != nil {
			if _, reserved := frame.predeclared[name]; reserved {
				obj := frame.store[name]
				if !fromNestedScope || obj.Scope != GlobalScope {
					return emptySym, false
				}
				return obj, true
			}
		}
		if obj, ok := frame.store[name]; ok {
			return obj, ok
		}
	}
	obj, ok := s.store[name]
	if _, reserved := s.predeclared[name]; reserved {
		if !fromNestedScope || obj.Scope != GlobalScope {
			return emptySym, false
		}
		return obj, true
	}
	if ok || s.Outer == nil {
		return obj, ok
	}
	outerSym, outerOk := s.Outer.resolve(name, true)
	if !outerOk {
		return emptySym, false
	}
	if outerSym.Scope == GlobalScope || outerSym.Scope == BuiltinScope {
		return outerSym, true
	}
	free := s.defineFree(outerSym)
	return free, true
}

// LookupInCurrentBlockLevel finds an existing definition of name at the current
// block nest level. Forward declarations are skipped since they are not
// definitions yet: the statement that declares the name binds the reserved slot.
func (s *SymbolTable) LookupInCurrentBlockLevel(name string) (Symbol, bool) {
	if s.BlockNestLevel != -1 {
		if s.BlockNestLevel >= len(s.frames) {
			return emptySym, false
		}
		frame := &s.frames[s.BlockNestLevel]
		if _, reserved := frame.predeclared[name]; reserved {
			return emptySym, false
		}
		sym, ok := frame.store[name]
		return sym, ok
	}
	if _, reserved := s.predeclared[name]; reserved {
		return emptySym, false
	}
	sym, ok := s.store[name]
	return sym, ok
}

func (s *SymbolTable) defineFree(original Symbol) Symbol {
	s.FreeSymbols = append(s.FreeSymbols, original)
	symbol := Symbol{Name: original.Name, Index: len(s.FreeSymbols) - 1}
	symbol.Scope = FreeScope
	s.store[original.Name] = symbol
	s.trackModuleKey(original.Name)
	return symbol
}

func (s *SymbolTable) String() string {
	var sb strings.Builder
	for k, v := range s.store {
		fmt.Fprintf(&sb, "%s %#+v\n", k, v)
	}
	outer := s.Outer
	if outer != nil {
		for outer != nil {
			for k, v := range outer.store {
				fmt.Fprintf(&sb, "%s %#+v\n", k, v)
			}
			outer = outer.Outer
		}
	}
	return sb.String()
}

func (s *SymbolTable) UpdateName(ogName, newName string) error {
	orig, exists := s.store[ogName]
	if !exists {
		return fmt.Errorf("cant find name %s in symbol table", ogName)
	}
	_, newExistsAlready := s.store[newName]
	if newExistsAlready {
		return fmt.Errorf("name %s already exists in symbol table", newName)
	}
	delete(s.store, ogName)
	s.untrackModuleKey(ogName)
	s.store[newName] = orig
	s.trackModuleKey(newName)
	return nil
}

// Help String related

func (s *SymbolTable) getLengthOfLargestStringAndOrderedKeys(modName string) (int, []string) {
	lengthOfLargestString := 0
	keys := []string{}
	prefix := modName + "."
	if s.moduleKeys != nil {
		for key := range s.moduleKeys[modName] {
			value, ok := s.store[key]
			if !ok || !value.hasHelp() {
				continue
			}
			key = strings.TrimPrefix(key, prefix)
			keys = append(keys, key)
			l := utf8.RuneCountInString(key)
			if l > lengthOfLargestString {
				lengthOfLargestString = l
			}
		}
	} else {
		for key, value := range s.store {
			if !strings.HasPrefix(key, prefix) {
				continue
			}
			key = strings.TrimPrefix(key, prefix)
			if value.hasHelp() {
				keys = append(keys, key)
				l := utf8.RuneCountInString(key)
				if l > lengthOfLargestString {
					lengthOfLargestString = l
				}
			}
		}
	}
	lengthOfLargestString++
	slices.Sort(keys)
	return lengthOfLargestString, keys
}

func (s *SymbolTable) GetOrderedPublicFunctionHelpString(modName string) string {
	var out bytes.Buffer
	lengthOfLargestString, orderedKeys := s.getLengthOfLargestStringAndOrderedKeys(modName)
	prefix := modName + "."
	for _, k := range orderedKeys {
		keyToUse := k
		if modName != "" {
			keyToUse = prefix + k
		}
		value := s.store[keyToUse]
		v := value.GetHelp()
		vSplit, _, _ := strings.Cut(v, "\ntype(")
		// remove the trailing \n
		vSplit = vSplit[:len(vSplit)-1]
		vSplitFurther := strings.Split(vSplit, "\n")
		for i, partStr := range vSplitFurther {
			if i == 0 {
				initialPadLen := lengthOfLargestString - utf8.RuneCountInString(k)
				initialPad := strings.Repeat(" ", initialPadLen)
				fmt.Fprintf(&out, "\n%s%s| %s", k, initialPad, partStr)
				continue
			}
			pad := strings.Repeat(" ", lengthOfLargestString) + "| "
			nl := "\n"
			if i == len(vSplitFurther)-1 {
				nl = ""
			}
			prefixNl := ""
			if i == 1 {
				prefixNl = "\n"
			} else {
				prefixNl = ""
			}
			fmt.Fprintf(&out, "%s%s %s%s", prefixNl, pad, partStr, nl)
		}
		pad2 := strings.Repeat("-", lengthOfLargestString) + "|" + strings.Repeat("-", 100)
		fmt.Fprintf(&out, "\n%s", pad2)
	}
	return out.String()
}

func (s *SymbolTable) getFunctionHelpString(origHelp, prefix string) string {
	parts := strings.Split(origHelp, "\n")
	thingsToGet := strings.Split(strings.Split(parts[0], prefix)[1], ",")
	var out bytes.Buffer
	l := len(thingsToGet)
	for j, v := range thingsToGet {
		if v == "this" {
			indexForTypeFun := 0
			for i, e := range parts {
				if strings.HasPrefix(e, "type(") {
					indexForTypeFun = i - 1
					break
				}
			}
			newHelp := strings.Join(parts[1:indexForTypeFun][:], "\n")
			out.WriteString(newHelp)
		} else {
			vToUse := v
			if strings.HasPrefix(v, "__") {
				vToUse = vToUse[1:]
			}
			if val, ok := s.store[vToUse]; ok {
				out.WriteString(val.GetHelp())
			}
		}
		if l > 1 && j != j-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func (s *SymbolTable) getHelpInPublicFunctionHelpStore(name, ogHelp string) string {
	var help string
	if !strings.HasPrefix(name, "_") {
		if !strings.HasPrefix(ogHelp, "core:ignore") {
			if strings.HasPrefix(ogHelp, "core:") {
				help = s.getFunctionHelpString(ogHelp, "core:")
			} else if strings.HasPrefix(ogHelp, "std:") {
				help = s.getFunctionHelpString(ogHelp, "std:")
			} else {
				help = ogHelp
			}
		}
	}
	return help
}

// End of HelpStr related
