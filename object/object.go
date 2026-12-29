package object

import (
	"blue/code"
	"blue/consts"
	"bytes"
	"fmt"
	"hash/fnv"
	"hash/maphash"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

const (
	// INTEGER_OBJ is the integer object type string
	INTEGER_OBJ Type = "INTEGER"
	// BIG_INTEGER_OBJ is the big integer object type string
	BIG_INTEGER_OBJ Type = "BIG_INTEGER"
	// BOOLEAN_OBJ is the boolean object type string
	BOOLEAN_OBJ Type = "BOOLEAN"
	// NULL_OBJ is the null object type string
	NULL_OBJ Type = "NULL"
	// UINTEGER_OBJ is the uint object type string
	UINTEGER_OBJ Type = "UINTEGER"
	// FLOAT_OBJ is the float object type string
	FLOAT_OBJ Type = "FLOAT"
	// BIG_FLOAT_OBJ is the big float object type string
	BIG_FLOAT_OBJ Type = "BIG_FLOAT"
	// RETURN_VALUE_OBJ is the return object type string
	RETURN_VALUE_OBJ Type = "RETURN_VALUE"
	// ERROR_OBJ is the error object type string
	ERROR_OBJ Type = "ERROR"
	// FUNCTION_OBJ is the function object type string
	FUNCTION_OBJ Type = "FUNCTION"
	// STRING_OBJ is the string object type string
	STRING_OBJ Type = "STRING"
	// BYTES_OBJ is the bytes object type string
	BYTES_OBJ Type = "BYTES"
	// GO_OBJ is the go object type string
	GO_OBJ Type = "GO_OBJ"
	// REGEX_OBJ is the Regex object type string
	REGEX_OBJ Type = "REGEX"
	// BUILTIN_OBJ is the builtin function object type string
	BUILTIN_OBJ Type = "BUILTIN"
	// LIST_OBJ is the list object type string
	LIST_OBJ Type = "LIST"
	// MAP_OBJ is the map object type string
	MAP_OBJ Type = "MAP"
	// SET_OBJ is the set object type
	SET_OBJ Type = "SET"
	// LIST_COMP_OBJ is the list comprehension literal type string
	LIST_COMP_OBJ Type = "LIST_COMP_OBJ"
	// MAP_COMP_OBJ is the map comprehension literal type string
	MAP_COMP_OBJ Type = "MAP_COMP_OBJ"
	// SET_COMP_OBJ is the set comprehension literal type string
	SET_COMP_OBJ Type = "SET_COMP_OBJ"
	// MODULE_OBJ is the object type for an imported module
	MODULE_OBJ Type = "MODULE_OBJ"
	// PROCESS_OBJ is the process type for a process
	PROCESS_OBJ Type = "PROCESS"
	// BLUE_STRUCT_OBJ is the struct object type
	BLUE_STRUCT_OBJ Type = "BLUE_STRUCT"

	// BREAK_OBJ is the break statement type
	BREAK_OBJ Type = "BREAK_OBJ"
	// CONTINUE_OBJ is the continue statement type
	CONTINUE_OBJ Type = "CONTINUE_OBJ"

	// FOR VM

	// COMPILED_FUNCTION_OBJ is the compiled function object for the VM
	COMPILED_FUNCTION_OBJ Type = "COMPILED_FUNCTION_OBJ"
	// CLOSURE is the closure function object for the VM
	CLOSURE Type = "CLOSURE"
	// EXEC_STRING is the string object type string
	EXEC_STRING_OBJ Type = "EXEC_STRING"
	// IGNORE_OBJ is the IGNORE object type string
	IGNORE_OBJ Type = "IGNORE"
	// DEFAULT_ARGS_OBJ is the default args object for use in vm functions
	DEFAULT_ARGS_OBJ Type = "DEFAULT_ARGS_OBJ"
)

// Type is the object type represented as a string
type Type string

// Object is the interface a value in the language must
// satisfy to be used
type Object interface {
	Type() Type      // Type is a function that returns the objects type
	Inspect() string // Inspect is used for debugging an object
	Help() string    // Help is used to get the help string for an object
	Encode() ([]byte, error)
	IType() iType
	Clone() Object
}

// Integer is the integer object type
type Integer struct {
	Value int64 // Value is the internal rep. of an integer, it is stored as an int64
}

// Integers are immutable values in blue, so common small values can share
// read-only Integer objects instead of allocating one per operation result
// (arithmetic results, len(), range elements, ...). The vm's binary-op fast
// path shares this cache too.
const (
	smallIntLow  = -65536
	smallIntHigh = 65536
)

var smallIntegers []*Integer

func init() {
	smallIntegers = make([]*Integer, smallIntHigh-smallIntLow)
	for i := range smallIntegers {
		smallIntegers[i] = &Integer{Value: int64(i + smallIntLow)}
	}
}

// NewInteger returns an Integer holding v, reusing the shared read-only
// object for values in [-2048, 2048).
func NewInteger(v int64) *Integer {
	if v >= smallIntLow && v < smallIntHigh {
		return smallIntegers[v-smallIntLow]
	}
	return &Integer{Value: v}
}

var (
	// EmptyString is the shared read-only "" Stringo object.
	EmptyString = &Stringo{Value: ""}
	// asciiStrings caches one shared read-only object per single-byte
	// ASCII string (" ", "\n", "a", "0", ...) so results like s[i],
	// char ranges and short concat/split results can avoid allocating.
	asciiStrings [utf8.RuneSelf]*Stringo
)

func init() {
	for i := range asciiStrings {
		asciiStrings[i] = &Stringo{Value: string(rune(i))}
	}
}

// NewString returns a Stringo holding s, reusing the shared read-only
// objects for "" and single-byte ASCII strings.
func NewString(s string) *Stringo {
	switch len(s) {
	case 0:
		return EmptyString
	case 1:
		if b := s[0]; b < utf8.RuneSelf {
			return asciiStrings[b]
		}
	}
	return &Stringo{Value: s}
}

var (
	// TRUE is the true object which should be the same everywhere
	TRUE = &Boolean{Value: true}
	// FALSE is the false object which should be the same everywhere
	FALSE = &Boolean{Value: false}
	// NULL is the null object which should be the same everywhere
	NULL = &Null{}
	// VM_IGNORE is the object with is used to ignore things in match expressions
	VM_IGNORE = &Ignore{}

	// BREAK is the break object to be used the same everywhere
	BREAK = &BreakStatement{}
	// CONTINUE is the continue object to be used the same everywhere
	CONTINUE = &ContinueStatement{}

	// USE_PARAM_STR_OBJ is used for constant folding as its used by vm to setup functions with default params
	USE_PARAM_STR_OBJ = &Stringo{Value: USE_PARAM_STR}
)

const USE_PARAM_STR = "___USE_PARAM___"

// These are used for VM/Compiler constant folding
var OBJECT_CONSTANTS = NewObjectConstants()

func NewObjectConstants() []Object {
	return []Object{TRUE, FALSE, NULL, VM_IGNORE, BREAK, CONTINUE, USE_PARAM_STR_OBJ}
}

// Maybe replace with switch or map if this is really a problem
func IsConstantObject(obj Object) int {
	for i, o := range OBJECT_CONSTANTS {
		if o == obj {
			return i
		}
	}
	return -1
}

// Inspect returns the string value of the integer object
func (i *Integer) Inspect() string { return strconv.FormatInt(i.Value, 10) }

// Type returns the object type of integer
func (i *Integer) Type() Type { return INTEGER_OBJ }

func (i *Integer) Help() string {
	desc := fmt.Sprintf("is the object that represents numerical values %d to %d", math.MinInt64, math.MaxInt64)
	return createHelpStringForObject("Integer", desc, i)
}

// BigInteger is the big integer type
type BigInteger struct {
	Value *big.Int
}

// Inspect returns the string value of big integer
func (bi *BigInteger) Inspect() string { return bi.Value.String() }

// Type returns the object type of big integer
func (bi *BigInteger) Type() Type { return BIG_INTEGER_OBJ }

func (bi *BigInteger) Help() string {
	return createHelpStringForObject("BigInteger", "is the object that represents numerical values outside of the Integer range", bi)
}

// Boolean is the boolean object type
type Boolean struct {
	Value bool // Value is the internal rep. of a boolean, it is stored as a bool
}

// Inspect returns the string value of the boolean object
func (b *Boolean) Inspect() string {
	if b.Value {
		return "true"
	}
	return "false"
}

// Type returns the object type of boolean
func (b *Boolean) Type() Type { return BOOLEAN_OBJ }

func (b *Boolean) Help() string {
	return createHelpStringForObject("Boolean", "is the object that represents true or false", b)
}

// Null is the null object struct
type Null struct{}

// Type is the object type of null
func (n *Null) Type() Type { return NULL_OBJ }

// Inspect returns the string value of null
func (n *Null) Inspect() string { return "null" }

func (n *Null) Help() string {
	return createHelpStringForObject("Null", "is the null object", n)
}

// Ignore is the Ignore object struct -> which is specifically used for matching
type Ignore struct{}

// Type is the object type of null
func (n *Ignore) Type() Type { return IGNORE_OBJ }

// Inspect returns the string value of ignore
func (n *Ignore) Inspect() string { return "##IGNORE##" }

func (n *Ignore) Help() string {
	return "SHOULD NOT BE CALLED"
}

// DefaultArgs is the DefaultArgs object struct -> which is specifically used for matching
type DefaultArgs struct {
	Value map[string]Object
}

// Type is the object type of null
func (n *DefaultArgs) Type() Type { return DEFAULT_ARGS_OBJ }

// Inspect returns the string value of DefaultArgs
func (n *DefaultArgs) Inspect() string {
	return newInspector().inspect(n)
}

func (n *DefaultArgs) Help() string {
	return "SHOULD NOT BE CALLED"
}

// UInteger is the hex, octal, bin object struct
type UInteger struct {
	Value uint64
}

// Type returns the UINTEGER_OBJ type
func (ui *UInteger) Type() Type { return UINTEGER_OBJ }

// Inspect returns the string value of the uint
func (ui *UInteger) Inspect() string { return strconv.FormatUint(ui.Value, 10) }

func (ui *UInteger) Help() string {
	desc := "is the object that represents numerical values 0 to 18446744073709551615"
	return createHelpStringForObject("UInteger", desc, ui)
}

// Float is the float object struct
type Float struct {
	Value float64
}

// Type returns the FLOAT_OBJ type
func (f *Float) Type() Type { return FLOAT_OBJ }

// Inspect returns the string value of the float
func (f *Float) Inspect() string {
	s := strconv.FormatFloat(f.Value, 'g', -1, 64)
	// Ensure whole number floats stay visually distinct from integers,
	// Inf and NaN never get a decimal place added
	if !strings.ContainsAny(s, ".eE") && !math.IsInf(f.Value, 0) && !math.IsNaN(f.Value) {
		s += ".0"
	}
	return s
}

func (f *Float) Help() string {
	desc := fmt.Sprintf("is the object that represents numerical values %f to %f", math.SmallestNonzeroFloat64, math.MaxFloat64)
	return createHelpStringForObject("Float", desc, f)
}

// BigFloat is the big float object struct
type BigFloat struct {
	Value decimal.Decimal
}

// Inspect returns the big float object as a string
func (bf BigFloat) Inspect() string { return bf.Value.String() }

// Type returns the big float object type
func (bf BigFloat) Type() Type { return BIG_FLOAT_OBJ }

func (bf BigFloat) Help() string {
	return createHelpStringForObject("BigFloat", "is the object that represents numerical values outside of the Float range", bf)
}

// ReturnValue is the struct type for the return value object
type ReturnValue struct {
	Value Object
}

// Type returns the return value object type
func (rv *ReturnValue) Type() Type { return RETURN_VALUE_OBJ }

// Inspect returns the string version of the object to return
func (rv *ReturnValue) Inspect() string { return rv.Value.Inspect() }

func (rv *ReturnValue) Help() string {
	return createHelpStringForObject("ReturnValue", "is the object that represents a return value from a function or block", rv)
}

// Error is the error object struct.  It conatins a message as a string
type Error struct {
	Message string
}

// Type returns the error object type
func (e *Error) Type() Type { return ERROR_OBJ }

// Inspect returns a string representation of the error
func (e *Error) Inspect() string { return consts.EVAL_ERROR_PREFIX + e.Message }

func (e *Error) Help() string {
	return createHelpStringForObject("Error", "is the object that represents an error raised during runtime execution", e)
}

// Just used for encoding/decoding functions
type StringFunction struct {
	Value string
}

func (f *StringFunction) Type() Type { return FUNCTION_OBJ }

func (f *StringFunction) Inspect() string {
	return f.Value
}

func (f *StringFunction) Help() string {
	return ""
}

// Function is the function object struct
type Function struct {
	Parameters []string // Parameters holds the parameter names
	Body       string   // Body holds the display form of the function body

	Env *Environment // Env stores the function's environment

	DefaultParameters []Object // DefaultParameters holds the expression of the default parameter, if it exists otherwise nil

	HelpStr string
}

// Type returns the function objects type
func (f *Function) Type() Type { return FUNCTION_OBJ }

// Inspect returns the string representation of the function
func (f *Function) Inspect() string {
	var out bytes.Buffer

	params := []string{}
	for i, p := range f.Parameters {
		dp := f.DefaultParameters[i]
		if dp != nil {
			params = append(params, fmt.Sprintf("%s=%s", p, dp.Inspect()))
		} else {
			params = append(params, p)
		}
	}

	out.WriteString("fun(")
	out.WriteString(strings.Join(params, ", "))
	out.WriteString(") {\n")
	out.WriteString(f.Body)
	out.WriteString("\n}")

	return out.String()
}

func (f *Function) Help() string {
	return f.HelpStr
}

type Process struct {
	Ch chan Object
	Id uint64

	NodeName string
}

func (p *Process) Inspect() string {
	return fmt.Sprintf("#{name: %q, id: %d}", p.NodeName, p.Id)
}

func (p *Process) Type() Type {
	return PROCESS_OBJ
}

func (p *Process) Help() string {
	return createHelpStringForObject("Process", "is the object that represents a goroutine process with an associated channel", p)
}

func GetProcessKeyIndex(name string) uint8 {
	switch name {
	case "id":
		return 1
	case "name":
		return 2
	case "send":
		return 3
	case "recv":
		return 4
	default:
		return 0
	}
}

func GetProcessKeyName(index uint8) string {
	switch index {
	case 1:
		return "id"
	case 2:
		return "name"
	case 3:
		return "send"
	case 4:
		return "recv"
	default:
		return ""
	}
}

// Stringo is the string oject struct which contains a string value
// it is named stringo to avoid name clashes
type Stringo struct {
	Value string
}

// Type returns the string object type
func (s *Stringo) Type() Type { return STRING_OBJ }

// Inspect returns the string value
func (s *Stringo) Inspect() string { return s.Value }

func (s *Stringo) Help() string {
	return createHelpStringForObject("String", "is the utf-8 bytes representation of a string object", s)
}

// Bytes is the bytes object struct which contains a []byte value
type Bytes struct {
	Value []byte
}

// Type returns the bytes object type string
func (b *Bytes) Type() Type { return BYTES_OBJ }

// Inspect returns the byte slice as it is (in format %#v)
func (b *Bytes) Inspect() string { return fmt.Sprintf("%#v", b.Value) }

func (b *Bytes) Help() string {
	return createHelpStringForObject("Bytes", "is the object that represents a slice of arbitrary bytes", b)
}

// GoObj is the go object struct which contains a generic value
type GoObj[T any] struct {
	Value T
	Id    uint64
}

// Type return the go object type string
func (g *GoObj[T]) Type() Type {
	return GO_OBJ
}

// Inspect returns the string representation of the GoObj with
func (g *GoObj[T]) Inspect() string {
	return fmt.Sprintf("GoObj{Type: (%T), ID: %x}", g.Value, g.Id)
}

func (g *GoObj[T]) Help() string {
	return createHelpStringForObject("GoObj", "is the object that represents an arbitrary go object", g)
}

// Note: This is disabled for now due to the complexity of handling all Go Object Types supported by blue
// func (g *GoObj[T]) Decoder(data []byte) (any, error) {
// 	var goObj GoObj[T]
// 	err := gob.NewDecoder(bytes.NewReader(data)).Decode(&goObj)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return goObj, nil
// }

// Just used for encoding/decoding go objects
type GoObjectGob struct {
	T     string
	Value []byte
}

func (g *GoObjectGob) Type() Type { return FUNCTION_OBJ }

func (g *GoObjectGob) Inspect() string {
	return fmt.Sprintf("GoObjectGob{Type: %s, Value: %v}", g.T, g.Value)
}

func (g *GoObjectGob) Help() string {
	return ""
}

// Regex is the string oject struct which contains a string value
type Regex struct {
	Value   *regexp.Regexp
	Pattern string
	Flags   string
}

// Type returns the string object type
func (r *Regex) Type() Type { return REGEX_OBJ }

// Inspect returns the string value
func (r *Regex) Inspect() string {
	pattern := r.Pattern
	if pattern == "" && r.Flags == "" && r.Value != nil && r.Value.String() != "" {
		pattern = r.Value.String()
	}
	return "/" + pattern + "/" + r.Flags
}

func (r *Regex) Help() string {
	return createHelpStringForObject("Regex", "is the object that represents the Regex", r)
}

func normalizeRegexFlags(flags string) (string, string, error) {
	var stored strings.Builder
	var inline strings.Builder
	seen := map[rune]struct{}{}
	for _, flag := range flags {
		if _, ok := seen[flag]; ok {
			continue
		}
		seen[flag] = struct{}{}
		switch flag {
		case 'i', 'm', 's', 'U':
			stored.WriteRune(flag)
			inline.WriteRune(flag)
		case 'g':
			stored.WriteRune(flag)
		default:
			return "", "", fmt.Errorf("invalid regex flag %q", flag)
		}
	}
	return stored.String(), inline.String(), nil
}

func CompileRegex(pattern, flags string) (*regexp.Regexp, string, error) {
	normalizedFlags, inlineFlags, err := normalizeRegexFlags(flags)
	if err != nil {
		return nil, "", err
	}
	compiledPattern := pattern
	if inlineFlags != "" {
		compiledPattern = "(?" + inlineFlags + ")" + pattern
	}
	re, err := regexp.Compile(compiledPattern)
	if err != nil {
		return nil, "", err
	}
	return re, normalizedFlags, nil
}

// BuiltinFunction is the type that will allow us to support
// adding functions from the host language (ie. go)
type BuiltinFunction func(args ...Object) Object

// Builtin is the Builtin function object struct
type Builtin struct {
	Name    string
	Module  string
	Fun     BuiltinFunction
	HelpStr string
	help    helpStrArgs

	Mutates bool // Mutates signifies whether this function can mutate its arguments

	// OverrideDunder names the dunder a map may define to take over this
	// builtin. When set and the first argument is such a map, the vm calls the
	// map's `__get`/`__len` function instead, so `for in` can be customized.
	OverrideDunder DunderType
}

// Type returns the BUILTIN_OBJ type string
func (b *Builtin) Type() Type { return BUILTIN_OBJ }

// Inspect returns "builtin function"
func (b *Builtin) Inspect() string { return fmt.Sprintf("builtin_%s", b.Name) }

func (b *Builtin) HelpText() string {
	if b.HelpStr != "" {
		return b.HelpStr
	}
	if b.help.isZero() {
		return ""
	}
	if cached, ok := builtinHelpCache.Load(b); ok {
		return cached.(string)
	}
	text := b.help.String()
	actual, _ := builtinHelpCache.LoadOrStore(b, text)
	return actual.(string)
}

func (b *Builtin) HasHelp() bool {
	return b.HelpStr != "" || !b.help.isZero()
}

func (b *Builtin) CopyHelpFrom(other *Builtin) {
	b.HelpStr = other.HelpStr
	b.help = other.help
}

func (b *Builtin) Help() string {
	return fmt.Sprintf("%s\n    type = '%s'\n    inspect = '%s'", b.HelpText(), b.Type(), b.Inspect())
}

// BuiltinObj allows us to define a map object to be used for any builtins
// that work better as a sort of module
type BuiltinObj struct {
	Name    string
	Module  string
	Obj     Object
	HelpStr string
}

func (bo *BuiltinObj) Type() Type { return BUILTIN_OBJ }

func (bo *BuiltinObj) Inspect() string { return "builtin object" }

func (bo *BuiltinObj) Help() string {
	return fmt.Sprintf("%s\n    type = '%s'\n    inspect = '%s'", bo.HelpStr, bo.Type(), bo.Inspect())
}

// List is the list object type struct
type List struct {
	Elements []Object
}

// Type returns the list object type
func (l *List) Type() Type { return LIST_OBJ }

// Inspect returns the stringified version of the list
func (l *List) Inspect() string {
	return newInspector().inspect(l)
}

func (l *List) Help() string {
	return createHelpStringForObject("List", "is the object that represents an arbitrary list of objects", l)
}

// ListCompLiteral is the list comprehension object struct
type ListCompLiteral struct {
	Elements []Object
}

// Type returns the list comprehension object type string
func (lcl *ListCompLiteral) Type() Type { return LIST_COMP_OBJ }

// Inspect returns a string representation of the lcl object
func (lcl *ListCompLiteral) Inspect() string {
	return newInspector().inspect(lcl)
}

func (lcl *ListCompLiteral) Help() string {
	return createHelpStringForObject("ListCompLiteral", "is the object that represents a List Comprehension", lcl)
}

// MapPair is a pair of key objects to value objects
type MapPair struct {
	Key   Object
	Value Object
}

// Map is the map object type struct
type Map struct {
	Pairs        OrderedMap2[HashKey, MapPair] // Pairs is the map of HashKey to other MapPair objects
	IsEnvBuiltin bool
	IsHTTPAction bool
}

// Type returns the map object type
func (m *Map) Type() Type { return MAP_OBJ }

// Inspect returns the stringified version of the map
func (m *Map) Inspect() string {
	return newInspector().inspect(m)
}

func (m *Map) Help() string {
	return createHelpStringForObject("Map", "is the object that represents a key value pair where keys and values are arbitrary objects", m)
}

func (m *Map) ContainsStringoKey(key *Stringo) bool {
	return m.Contains(key)
}

func (m *Map) Get(key Object) (MapPair, bool) {
	if m.Pairs.Small() {
		for i := range m.Pairs.vals {
			pair := m.Pairs.vals[i]
			if mapKeyEqual(pair.Key, key) {
				return pair, true
			}
		}
		return MapPair{}, false
	}
	hk := objectHashKey(key)
	return m.Pairs.Get(hk)
}

func (m *Map) GetStrKey(key string) (MapPair, bool) {
	if m.Pairs.Small() {
		for i := range m.Pairs.vals {
			pair := m.Pairs.vals[i]
			if s, ok := pair.Key.(*Stringo); ok && s.Value == key {
				return pair, true
			}
		}
		return MapPair{}, false
	}
	hk := HashKey{Type: STRING_OBJ, Value: stringHash(key)}
	return m.Pairs.Get(hk)
}

func (m *Map) Set(key, value Object) {
	if m.Pairs.Small() {
		for i := range m.Pairs.vals {
			if mapKeyEqual(m.Pairs.vals[i].Key, key) {
				m.Pairs.vals[i].Value = value
				return
			}
		}
		m.Pairs.appendSmall(objectHashKey(key), MapPair{Key: key, Value: value})
		return
	}
	m.Pairs.Set(objectHashKey(key), MapPair{Key: key, Value: value})
}

func (m *Map) SetStrKey(key string, value Object) {
	if m.Pairs.Small() {
		for i := range m.Pairs.vals {
			if s, ok := m.Pairs.vals[i].Key.(*Stringo); ok && s.Value == key {
				m.Pairs.vals[i].Value = value
				return
			}
		}
		keyObj := &Stringo{Value: key}
		hk := HashKey{Type: STRING_OBJ, Value: stringHash(key)}
		m.Pairs.appendSmall(hk, MapPair{Key: keyObj, Value: value})
		return
	}
	hk := HashKey{Type: STRING_OBJ, Value: stringHash(key)}
	if existing, ok := m.Pairs.Get(hk); ok {
		existing.Value = value
		m.Pairs.Set(hk, existing)
		return
	}
	m.Pairs.Set(hk, MapPair{Key: &Stringo{Value: key}, Value: value})
}

func (m *Map) Delete(key Object) {
	if m.Pairs.Small() {
		for i := range m.Pairs.vals {
			if mapKeyEqual(m.Pairs.vals[i].Key, key) {
				m.Pairs.removeAt(i)
				return
			}
		}
		return
	}
	m.Pairs.Delete(objectHashKey(key))
}

func (m *Map) Contains(key Object) bool {
	_, ok := m.Get(key)
	return ok
}

// MapCompLiteral is the map comprehension object struct
type MapCompLiteral struct {
	Pairs OrderedMap2[HashKey, MapPair] // Pairs is the map of HashKey to other MapPair objects
}

// Type returns the map comprehension object type string
func (mcl *MapCompLiteral) Type() Type { return MAP_COMP_OBJ }

// Inspect returns a string representation of the mcl object
func (mcl *MapCompLiteral) Inspect() string {
	return newInspector().inspect(mcl)
}

func (mcl *MapCompLiteral) Help() string {
	return createHelpStringForObject("MapCompLiteral", "is the object that represents a Map Comprehension", mcl)
}

// SetPair is the set object and bool to represent its precense in the set
type SetPair struct {
	Value   Object
	Present struct{}
}

type SetPairGo struct {
	Value   any
	Present struct{}
}

// Set is the set object type struct
type Set struct {
	Elements *OrderedMap2[uint64, SetPair]
}

func NewSetElements() *OrderedMap2[uint64, SetPair] {
	return NewOrderedMap[uint64, SetPair]()
}

func NewSetElementsWithSize(size int) *OrderedMap2[uint64, SetPair] {
	return NewOrderedMapWithSize[uint64, SetPair](size)
}

// Type returns the Set object type
func (s *Set) Type() Type { return SET_OBJ }

// Inspect returns the stringified version of the set
func (s *Set) Inspect() string {
	return newInspector().inspect(s)
}

func (s *Set) Help() string {
	return createHelpStringForObject("Set", "is the object that represents a set of arbitrary objects", s)
}

// SetCompLiteral is the set comprehension object struct
type SetCompLiteral struct {
	Elements map[uint64]SetPair
}

// Type returns the list comprehension object type string
func (scl *SetCompLiteral) Type() Type { return SET_COMP_OBJ }

// Inspect returns a string representation of the scl object
func (scl *SetCompLiteral) Inspect() string {
	return newInspector().inspect(scl)
}

func (scl *SetCompLiteral) Help() string {
	return createHelpStringForObject("SetCompLiteral", "is the object that represents a Set Comprehension", scl)
}

// Module is the type that represents imported values
type Module struct {
	Name string
	Env  *Environment

	HelpStr string
}

// Type returns the module object type
func (m *Module) Type() Type { return MODULE_OBJ }

// Inspect only returns the modules name for now
func (m *Module) Inspect() string {
	return fmt.Sprintf("Module '%s'", m.Name)
}

func (m *Module) Help() string {
	return m.HelpStr
}

// For loop stuff
type BreakStatement struct{}

func (bks *BreakStatement) Type() Type {
	return BREAK_OBJ
}

func (bks *BreakStatement) Inspect() string {
	return "break;"
}

func (bks *BreakStatement) Help() string {
	return createHelpStringForObject("Break", "is the object that stops the execution of a loop right where it is and breaks out of the enclosing scope", bks)
}

type ContinueStatement struct{}

func (cs *ContinueStatement) Type() Type {
	return CONTINUE_OBJ
}

func (cs *ContinueStatement) Inspect() string {
	return "continue;"
}

func (cs *ContinueStatement) Help() string {
	return createHelpStringForObject("Continue", "is the object that stops the current execution and moves to the next iteration in the loop's scope", cs)
}

type smallBlueStruct1 struct {
	BlueStruct
	elems [1]Object
}

type smallBlueStruct2 struct {
	BlueStruct
	elems [2]Object
}

type smallBlueStruct3 struct {
	BlueStruct
	elems [3]Object
}

type smallBlueStruct4 struct {
	BlueStruct
	elems [4]Object
}

type smallBlueStruct5 struct {
	BlueStruct
	elems [5]Object
}

type smallBlueStruct6 struct {
	BlueStruct
	elems [6]Object
}

type smallBlueStruct7 struct {
	BlueStruct
	elems [7]Object
}

type smallBlueStruct8 struct {
	BlueStruct
	elems [8]Object
}

type smallBlueStruct9 struct {
	BlueStruct
	elems [9]Object
}

type smallBlueStruct10 struct {
	BlueStruct
	elems [10]Object
}

type smallBlueStruct11 struct {
	BlueStruct
	elems [11]Object
}

type smallBlueStruct12 struct {
	BlueStruct
	elems [12]Object
}

type blueStructSchema struct {
	index map[string]int
}

type blueStructFieldsKey struct {
	first *string
	n     int
}

type blueStructSchemaEntry struct {
	schema *blueStructSchema
	fields []string
}

const blueStructSchemaCacheMax = 1024

var blueStructSchemaCache = struct {
	mu     sync.Mutex
	byPtr  sync.Map
	byHash map[uint64][]blueStructSchemaEntry
	count  int
}{
	byHash: make(map[uint64][]blueStructSchemaEntry),
}

var emptyBlueStructSchema = &blueStructSchema{index: map[string]int{}}

func hashFieldNames(names []string) uint64 {
	h := fnv.New64a()
	for _, name := range names {
		_, _ = h.Write([]byte(name))
		_, _ = h.Write([]byte{0xff})
	}
	return h.Sum64()
}

func blueStructSchemaForFields(names []string) *blueStructSchema {
	if len(names) == 0 {
		return emptyBlueStructSchema
	}
	key := blueStructFieldsKey{first: &names[0], n: len(names)}
	if schema, ok := blueStructSchemaCache.byPtr.Load(key); ok {
		return schema.(*blueStructSchema)
	}
	hash := hashFieldNames(names)
	blueStructSchemaCache.mu.Lock()
	defer blueStructSchemaCache.mu.Unlock()
	if schema, ok := blueStructSchemaCache.byPtr.Load(key); ok {
		return schema.(*blueStructSchema)
	}
	for _, entry := range blueStructSchemaCache.byHash[hash] {
		if slices.Equal(entry.fields, names) {
			if blueStructSchemaCache.count < blueStructSchemaCacheMax {
				blueStructSchemaCache.byPtr.Store(key, entry.schema)
				blueStructSchemaCache.count++
			}
			return entry.schema
		}
	}
	index := make(map[string]int, len(names))
	for i, name := range names {
		if _, exists := index[name]; !exists {
			index[name] = i
		}
	}
	schema := &blueStructSchema{index: index}
	if blueStructSchemaCache.count >= blueStructSchemaCacheMax {
		blueStructSchemaCache.byPtr.Range(func(k, _ any) bool {
			blueStructSchemaCache.byPtr.Delete(k)
			return true
		})
		blueStructSchemaCache.byHash = make(map[uint64][]blueStructSchemaEntry)
		blueStructSchemaCache.count = 0
	}
	blueStructSchemaCache.byPtr.Store(key, schema)
	blueStructSchemaCache.count++
	blueStructSchemaCache.byHash[hash] = append(blueStructSchemaCache.byHash[hash], blueStructSchemaEntry{schema: schema, fields: names})
	return schema
}

// BlueStruct is the struct object type struct
type BlueStruct struct {
	Fields     []string
	Values     []Object
	fieldIndex atomic.Pointer[blueStructSchema]
}

// Type returns the blue struct object type
func (bs *BlueStruct) Type() Type { return BLUE_STRUCT_OBJ }

// Inspect returns the stringified version of the blue struct
func (bs *BlueStruct) Inspect() string {
	return newInspector().inspect(bs)
}

func (bs *BlueStruct) Help() string {
	return createHelpStringForObject("BlueStruct", "is the object that represents a struct where keys are identifier strings and values are arbitary objects and the size or types cannot change", bs)
}

func (bs *BlueStruct) Get(name string) (Object, int) {
	schema := bs.fieldIndex.Load()
	if schema == nil {
		schema = blueStructSchemaForFields(bs.Fields)
		bs.fieldIndex.Store(schema)
	}
	index, ok := schema.index[name]
	if !ok || index >= len(bs.Values) {
		return nil, -1
	}
	return bs.Values[index], index
}

func (bs *BlueStruct) ReorderFields(order []int) {
	fields := make([]string, len(order))
	values := make([]Object, len(order))
	for i, idx := range order {
		fields[i] = bs.Fields[idx]
		values[i] = bs.Values[idx]
	}
	bs.Fields = fields
	bs.Values = values
	bs.fieldIndex.Store(blueStructSchemaForFields(fields))
}

func (bs *BlueStruct) Set(index int, val Object) error {
	existingValue := bs.Values[index]
	if existingValue != nil && existingValue.Type() != val.Type() {
		return fmt.Errorf("failed to set on struct literal: existing value type = %s, new value type = %s", existingValue.Type(), val.Type())
	}
	bs.Values[index] = val
	return nil
}

// SetWithFieldName should just be used for testing
func (bs *BlueStruct) SetWithFieldName(name string, val Object) error {
	_, index := bs.Get(name)
	if index >= 0 {
		existingValue := bs.Values[index]
		if existingValue != nil && existingValue.Type() != val.Type() {
			return fmt.Errorf("failed to set on struct literal: existing value type = %s, new value type = %s", existingValue.Type(), val.Type())
		}
		bs.Values[index] = val
		return nil
	}
	return fmt.Errorf("failed to set on struct literal: %s=%s", name, val.Inspect())
}

func NewBlueStruct(names []string, values []Object) (Object, error) {
	if len(names) != len(values) {
		return nil, fmt.Errorf("failed to create struct: names and values do not have equal lengths")
	}
	schema := blueStructSchemaForFields(names)
	switch len(values) {
	case 0:
		bs := &BlueStruct{Fields: names, Values: []Object{}}
		bs.fieldIndex.Store(schema)
		return bs, nil
	case 1:
		sb := &smallBlueStruct1{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 2:
		sb := &smallBlueStruct2{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 3:
		sb := &smallBlueStruct3{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 4:
		sb := &smallBlueStruct4{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 5:
		sb := &smallBlueStruct5{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 6:
		sb := &smallBlueStruct6{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 7:
		sb := &smallBlueStruct7{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 8:
		sb := &smallBlueStruct8{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 9:
		sb := &smallBlueStruct9{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 10:
		sb := &smallBlueStruct10{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 11:
		sb := &smallBlueStruct11{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	case 12:
		sb := &smallBlueStruct12{BlueStruct: BlueStruct{Fields: names}}
		sb.fieldIndex.Store(schema)
		copy(sb.elems[:], values)
		sb.Values = sb.elems[:]
		return &sb.BlueStruct, nil
	default:
		bs := &BlueStruct{Fields: names, Values: slices.Clone(values)}
		bs.fieldIndex.Store(schema)
		return bs, nil
	}
}

// CompiledFunction is the compiled function object struct
type CompiledFunction struct {
	Instructions  code.Instructions
	NumLocals     int
	NumParameters int

	Parameters          []string
	ParameterHasDefault []bool
	NumDefaultParams    int

	DisplayString string

	SpecialFunctionParameters map[NameIndexKey]map[NameIndexKey]Object

	locker sync.Mutex

	HelpStr string
}

func (cf *CompiledFunction) ClearSpecialFunctionParameters() {
	if cf.SpecialFunctionParameters == nil {
		return
	}
	cf.locker.Lock()
	defer cf.locker.Unlock()
	for k, v := range cf.SpecialFunctionParameters {
		for kk := range v {
			cf.SpecialFunctionParameters[k][kk] = nil
		}
	}
}

// WithSpecialFunctionParameters runs fn with the full special parameter map
// while holding cf.locker. A CompiledFunction can be shared across
// concurrent VM runs, so all external readers and writers of this map must
// go through this accessor.
func (cf *CompiledFunction) WithSpecialFunctionParameters(fn func(m map[NameIndexKey]map[NameIndexKey]Object)) {
	cf.locker.Lock()
	defer cf.locker.Unlock()
	fn(cf.SpecialFunctionParameters)
}

type NameIndexKey struct {
	Name  string
	Index int
}

// Type returns the function objects type
func (cf *CompiledFunction) Type() Type { return COMPILED_FUNCTION_OBJ }

// Inspect returns the string representation of the function
func (cf *CompiledFunction) Inspect() string {
	return cf.DisplayString
}

func (cf *CompiledFunction) Help() string {
	return cf.HelpStr
}

// Closure is the compiled function object struct
type Closure struct {
	Fun  *CompiledFunction
	Free []Object
}

// Type returns the function objects type
func (cf *Closure) Type() Type { return CLOSURE }

// Inspect returns the string representation of the function
func (cf *Closure) Inspect() string {
	return cf.Fun.DisplayString
}

func (cf *Closure) Help() string {
	return cf.Fun.HelpStr
}

type ExecString struct {
	Value string
}

// Type returns the string object type
func (s *ExecString) Type() Type { return EXEC_STRING_OBJ }

// Inspect returns the string value
func (s *ExecString) Inspect() string { return s.Value }

func (s *ExecString) Help() string {
	return ""
}

// ------------------------------- HashKey Stuff --------------------------------

// HashKey is the hash key for any of the object types we want to use in maps
type HashKey struct {
	Type  Type   // Type is the objects type
	Value uint64 // Value is the value of the "hash" key
}

var _seed = maphash.MakeSeed()

func newHashWriter() maphash.Hash {
	var h maphash.Hash
	h.SetSeed(_seed)
	return h
}

const hashCycleMarker uint64 = 0x9e3779b97f4a7c15

const hashCycleStackSize = 8

type Hasher struct {
	stack    [hashCycleStackSize]Object
	depth    int
	overflow []Object
}

func (c *Hasher) push(obj Object) bool {
	limit := min(c.depth, len(c.stack))
	for i := range limit {
		if c.stack[i] == obj {
			return false
		}
	}
	if slices.Contains(c.overflow, obj) {
		return false
	}
	if c.depth < len(c.stack) {
		c.stack[c.depth] = obj
	} else {
		c.overflow = append(c.overflow, obj)
	}
	c.depth++
	return true
}

func (c *Hasher) pop() {
	c.depth--
	if c.depth < len(c.stack) {
		c.stack[c.depth] = nil
	} else {
		c.overflow = c.overflow[:len(c.overflow)-1]
	}
}

// hashList implements hashing for list objects
func (c *Hasher) hashList(elements []Object) uint64 {
	hasher := newHashWriter()
	for _, obj := range elements {
		maphash.WriteComparable(&hasher, c.hash(obj))
	}
	return hasher.Sum64()
}

// hashSet implements hashing for set objects
func (s *Set) hashSet() uint64 {
	hasher := newHashWriter()
	for _, k := range s.Elements.Keys {
		maphash.WriteComparable(&hasher, k)
	}
	return hasher.Sum64()
}

// hashMap hashes the entire map to be used for checking equality
func (c *Hasher) hashMap(m *Map) uint64 {
	hasher := newHashWriter()
	for _, k := range m.Pairs.Keys {
		v, _ := m.Pairs.Get(k)
		// Just using xor as a way to get a unique uint64 with the value hash
		hashedKeyObj := k.Value ^ c.hash(v.Value)
		maphash.WriteComparable(&hasher, hashedKeyObj)
	}
	return hasher.Sum64()
}

func (c *Hasher) hashDefaultArgs(da *DefaultArgs) uint64 {
	hasher := newHashWriter()
	for k, v := range da.Value {
		hasher.WriteString(k)
		maphash.WriteComparable(&hasher, c.hash(v))
	}
	return hasher.Sum64()
}

// hashStruct hashes the entire struct to be used for checking equality
func (c *Hasher) hashStruct(bs *BlueStruct) uint64 {
	hasher := newHashWriter()
	for i, k := range bs.Fields {
		hasher.WriteString(k)
		maphash.WriteComparable(&hasher, c.hash(bs.Values[i]))
	}
	return hasher.Sum64()
}

// HashObject is a generic function to hash any of the hashable object types
// It is very likely I wont keep it like this because it will probably break things
// but for now this naive implementation should do
// TODO: Update to be generic
func stringHash(s string) uint64 {
	return maphash.String(_seed, s) ^ (uint64(i_STRING_OBJ) * 0x9E3779B1)
}

func mix64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func hashInteger(v int64) uint64 {
	return mix64(uint64(v)) ^ (uint64(i_INTEGER_OBJ) * 0x9E3779B1)
}

func hashUInteger(v uint64) uint64 {
	return mix64(v) ^ (uint64(i_UINTEGER_OBJ) * 0x9E3779B1)
}

func hashFloat(v float64) uint64 {
	if math.IsNaN(v) {
		return maphash.Comparable(_seed, v)
	}
	if v == 0 {
		v = 0
	}
	return mix64(math.Float64bits(v)) ^ (uint64(i_FLOAT_OBJ) * 0x9E3779B1)
}

func HashObject(obj Object) uint64 {
	switch o := obj.(type) {
	case *Stringo:
		return stringHash(o.Value)
	case *Integer:
		return hashInteger(o.Value)
	case *UInteger:
		return hashUInteger(o.Value)
	case *Float:
		return hashFloat(o.Value)
	case *Boolean:
		if o.Value {
			return 1
		}
		return 0
	case *Null:
		return 2
	}
	var hasher Hasher
	return hasher.hash(obj)
}

func objectHashKey(obj Object) HashKey {
	switch o := obj.(type) {
	case *Stringo:
		return HashKey{Type: STRING_OBJ, Value: stringHash(o.Value)}
	case *Integer:
		return HashKey{Type: INTEGER_OBJ, Value: hashInteger(o.Value)}
	case *UInteger:
		return HashKey{Type: UINTEGER_OBJ, Value: hashUInteger(o.Value)}
	case *Float:
		return HashKey{Type: FLOAT_OBJ, Value: hashFloat(o.Value)}
	default:
		return HashKey{Type: obj.Type(), Value: HashObject(obj)}
	}
}

func printHashPanicMessage(obj Object) {
	println("blue bug")
	panic(fmt.Sprintf("This is the object trying to be hashed = %v\n\nUnsupported hashable object: %T", obj, obj))
}

func (c *Hasher) hash(obj Object) uint64 {
	switch o := obj.(type) {
	case *Stringo:
		return stringHash(o.Value)
	case *Integer:
		return hashInteger(o.Value)
	case *UInteger:
		return hashUInteger(o.Value)
	case *Float:
		return hashFloat(o.Value)
	case *Boolean:
		if o.Value {
			return 1
		}
		return 0
	case *Null:
		return 2
	}
	if obj == nil || !isHashableType(obj.Type()) {
		printHashPanicMessage(obj)
	}
	if !c.push(obj) {
		return hashCycleMarker
	}
	defer c.pop()

	hasher := newHashWriter()
	hasher.WriteByte(byte(obj.IType()))
	switch obj.Type() {
	case EXEC_STRING_OBJ:
		hasher.WriteString(obj.(*ExecString).Value)
	case FUNCTION_OBJ:
		// Note: This is a naive way of determining if two functions are identical
		hasher.WriteString(obj.Inspect())
	case CLOSURE:
		hasher.WriteString(obj.(*Closure).Fun.DisplayString)
	case ERROR_OBJ:
		hasher.WriteString(obj.(*Error).Message)
	case LIST_OBJ:
		maphash.WriteComparable(&hasher, c.hashList(obj.(*List).Elements))
	case SET_OBJ:
		maphash.WriteComparable(&hasher, obj.(*Set).hashSet())
	case IGNORE_OBJ:
		hasher.WriteString("##IGNORE##")
	case MAP_OBJ:
		maphash.WriteComparable(&hasher, c.hashMap(obj.(*Map)))
	case DEFAULT_ARGS_OBJ:
		maphash.WriteComparable(&hasher, c.hashDefaultArgs(obj.(*DefaultArgs)))
	case BLUE_STRUCT_OBJ:
		maphash.WriteComparable(&hasher, c.hashStruct(obj.(*BlueStruct)))
	case BYTES_OBJ:
		hasher.Write(obj.(*Bytes).Value)
	case BIG_FLOAT_OBJ:
		hasher.WriteString(obj.Inspect())
	case BIG_INTEGER_OBJ:
		hasher.WriteString(obj.(*BigInteger).Value.String())
	case GO_OBJ:
		hasher.WriteString(obj.Inspect())
	case REGEX_OBJ:
		hasher.WriteString(obj.(*Regex).Inspect())
	case PROCESS_OBJ:
		hasher.WriteString(obj.Inspect())
	case COMPILED_FUNCTION_OBJ:
		hasher.Write(obj.(*CompiledFunction).Instructions)
	case BUILTIN_OBJ:
		if module, name, ok := builtinIdentity(obj); ok {
			hasher.WriteString(module)
			hasher.WriteByte(0)
			hasher.WriteString(name)
		} else {
			_, err := fmt.Fprintf(&hasher, "%p", obj)
			if err != nil {
				println(err)
				printHashPanicMessage(obj)
			}
		}
	case MODULE_OBJ:
		hasher.WriteString(obj.(*Module).Name)
	case TENSOR_OBJ:
		maphash.WriteComparable(&hasher, obj.(*Tensor).hashTensor())
	default:
		printHashPanicMessage(obj)
	}
	return hasher.Sum64()
}

func isHashableType(t Type) bool {
	switch t {
	case INTEGER_OBJ, BIG_INTEGER_OBJ, BOOLEAN_OBJ, NULL_OBJ, UINTEGER_OBJ, FLOAT_OBJ, BIG_FLOAT_OBJ,
		ERROR_OBJ, FUNCTION_OBJ, STRING_OBJ, BYTES_OBJ, GO_OBJ, REGEX_OBJ, LIST_OBJ, MAP_OBJ, SET_OBJ,
		MODULE_OBJ, PROCESS_OBJ, BLUE_STRUCT_OBJ, COMPILED_FUNCTION_OBJ, CLOSURE, EXEC_STRING_OBJ,
		IGNORE_OBJ, DEFAULT_ARGS_OBJ, TENSOR_OBJ, BUILTIN_OBJ:
		return true
	default:
		return false
	}
}

func IsHashable(obj Object) bool {
	if obj == nil {
		return false
	}
	return isHashableType(obj.Type())
}
