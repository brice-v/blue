package object

import (
	"blue/consts"
	"blue/util"
	"bufio"
	"bytes"
	"fmt"
	"github.com/gobuffalo/plush"
	"github.com/google/uuid"
	"github.com/huandu/xstrings"
	"github.com/shopspring/decimal"
	"hash/fnv"
	"io"
	"log"
	"math"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type BuiltinType string

func compactListIfNeeded(elements []Object) []Object {
	if cap(elements) > 64 && len(elements)*4 < cap(elements) {
		return slices.Clone(elements)
	}
	return elements
}

// stdinScanner is a shared scanner over os.Stdin so that consecutive `input`
// calls do not lose data that was buffered ahead by a previous call.
var (
	stdinScanner *bufio.Scanner
	stdinOnce    sync.Once
)

func getStdinScanner() *bufio.Scanner {
	stdinOnce.Do(func() {
		stdinScanner = bufio.NewScanner(os.Stdin)
	})
	return stdinScanner
}

const (
	BuiltinBaseType   BuiltinType = "BUILTIN"
	BuiltinHttpType   BuiltinType = "HTTP"
	BuiltinTimeType   BuiltinType = "TIME"
	BuiltinSearchType BuiltinType = "SEARCH"
	BuiltinDbType     BuiltinType = "DB"
	BuiltinMathType   BuiltinType = "MATH"
	BuiltinConfigType BuiltinType = "CONFIG"
	BuiltinCryptoType BuiltinType = "CRYPTO"
	BuiltinNetType    BuiltinType = "NET"
	BuiltinColorType  BuiltinType = "COLOR"
	BuiltinCsvType    BuiltinType = "CSV"
	BuiltinPsutilType BuiltinType = "PSUTIL"
	BuiltinWasmType   BuiltinType = "WASM"
	BuiltinUiType     BuiltinType = "UI"
	BuiltinGgType     BuiltinType = "GG"
	BuiltinMlType     BuiltinType = "ML"
	BuiltinNumType    BuiltinType = "NUM"
	BuiltinPlotType   BuiltinType = "PLOT"
)

type BuiltinMapType struct {
	*ConcurrentMap[string, *Builtin]
}

func NewBuiltinObjMap(input map[string]*Builtin) BuiltinMapType {
	return BuiltinMapType{&ConcurrentMap[string, *Builtin]{
		Kv: input,
	}}
}

type BuiltinMapTypeInternal map[string]*Builtin

var Builtins = []*Builtin{
	{
		Name:           "_get_",
		OverrideDunder: DunderGet,
		Fun: func(args ...Object) Object {
			if len(args) < 2 || len(args) > 3 {
				return newInvalidArgCountError("_get_", len(args), 2, "or 3")
			}
			arg0Type := args[0].Type()
			if arg0Type != STRING_OBJ && arg0Type != LIST_OBJ && arg0Type != SET_OBJ && arg0Type != MAP_OBJ {
				return newPositionalTypeError("_get_", 1, "STR or MAP or LIST or SET", arg0Type)
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("_get_", 2, INTEGER_OBJ, args[1].Type())
			}
			iterableIndex := args[1].(*Integer).Value
			withIndex := false
			if len(args) == 3 {
				if args[2].Type() != BOOLEAN_OBJ {
					return newPositionalTypeError("_get_", 3, BOOLEAN_OBJ, args[2].Type())
				}
				withIndex = args[2].(*Boolean).Value
			}
			switch arg0Type {
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				sub, ok := RuneAtIndex(s, iterableIndex)
				if !ok {
					return newError("`_get_` index %d out of bounds", iterableIndex)
				}
				indexed := InternString(sub)
				if withIndex {
					return &List{Elements: []Object{args[1], indexed}}
				} else {
					return indexed
				}
			case LIST_OBJ:
				l := args[0].(*List).Elements
				if iterableIndex >= int64(len(l)) || iterableIndex < 0 {
					return newError("`_get_` index %d out of bounds, len=%d", iterableIndex, len(l))
				}
				indexed := l[iterableIndex]
				if withIndex {
					return &List{Elements: []Object{args[1], indexed}}
				} else {
					return indexed
				}
			case SET_OBJ:
				s := args[0].(*Set).Elements
				if iterableIndex >= int64(s.Len()) || iterableIndex < 0 {
					return newError("`_get_` index %d out of bounds, len=%d", iterableIndex, s.Len())
				}
				var indexed SetPair
				if s.Small() {
					indexed = s.vals[iterableIndex]
				} else {
					indexedKey := s.Keys[iterableIndex]
					indexed, _ = s.Get(indexedKey)
				}
				if withIndex {
					return &List{Elements: []Object{args[1], indexed.Value}}
				} else {
					return indexed.Value
				}
			case MAP_OBJ:
				m := args[0].(*Map).Pairs
				if iterableIndex >= int64(m.Len()) || iterableIndex < 0 {
					return newError("`_get_` index %d out of bounds, len=%d", iterableIndex, m.Len())
				}
				var indexed MapPair
				if m.Small() {
					indexed = m.vals[iterableIndex]
				} else {
					indexedKey := m.Keys[iterableIndex]
					indexed, _ = m.Get(indexedKey)
				}
				if withIndex {
					return &List{Elements: []Object{indexed.Key, indexed.Value}}
				} else {
					return indexed.Value
				}
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`_get_` returns the item at the index specified for the given iterable",
			signature:   "_get_(arg: list|str|map|set, index: int, with_index: bool=false) -> any",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "_get([1,2,3], 2) => 3",
		},
	},
	{
		Name: "println",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`println` returns NULL and prints each of args on a new line",
			signature:   "println(args... : any...) -> null",
			errors:      "None",
			example:     "println(1,2,3) => null\n    STDOUT: 1\\n2\\n3\\n",
		},
	},
	{
		Name: "print",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`print` returns NULL and prints each of args",
			signature:   "print(args... : any...) -> null",
			errors:      "None",
			example:     "print(1,2,3) => null\n    STDOUT: 123",
		},
	},
	{
		Name: "help",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("help", len(args), 1, "")
			}
			return &Stringo{Value: args[0].Help()}
		},
		help: helpStrArgs{
			explanation: "`help` returns the help STRING for a given OBJECT",
			signature:   "help(arg: any) -> str",
			errors:      "None",
			example:     "help(print) => `prints help string for print builtin function`",
		},
	},
	{
		Name: "new",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("new", len(args), 1, "")
			}
			if !IsCollectionType(args[0].Type()) {
				return newPositionalTypeError("new", 1, "MAP or LIST or SET", args[0].Type())
			}
			return args[0].Clone()
		},
		help: helpStrArgs{
			explanation: "`new` returns a cloned MAP object from the given arg",
			signature:   "new(arg: map|list|set) -> map|list|set",
			errors:      "InvalidArgCount,PositionalType",
			example:     "new({'x': 1}) => {'x': 1}",
		},
	},
	{
		Name: "keys",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("keys", len(args), 1, "")
			}
			if args[0].Type() != MAP_OBJ {
				return newPositionalTypeError("keys", 1, MAP_OBJ, args[0].Type())
			}
			m := args[0].(*Map)
			elements := make([]Object, m.Pairs.Len())
			if m.Pairs.Small() {
				for i := range m.Pairs.vals {
					elements[i] = m.Pairs.vals[i].Key
				}
			} else {
				for i, k := range m.Pairs.Keys {
					mp, _ := m.Pairs.Get(k)
					elements[i] = mp.Key
				}
			}
			return &List{Elements: elements}
		},
		help: helpStrArgs{
			explanation: "`keys` returns a LIST of key objects from given arg",
			signature:   "keys(arg: map) -> list[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "keys({'a': 1, 'B': 2}) => ['a', 'B']",
		},
	},
	{
		Name: "values",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("values", len(args), 1, "")
			}
			if args[0].Type() != MAP_OBJ {
				return newPositionalTypeError("values", 1, MAP_OBJ, args[0].Type())
			}
			m := args[0].(*Map)
			elements := make([]Object, m.Pairs.Len())
			if m.Pairs.Small() {
				for i := range m.Pairs.vals {
					elements[i] = m.Pairs.vals[i].Value
				}
			} else {
				for i, k := range m.Pairs.Keys {
					mp, _ := m.Pairs.Get(k)
					elements[i] = mp.Value
				}
			}
			return &List{Elements: elements}
		},
		help: helpStrArgs{
			explanation: "`values` returns a LIST of value OBJECTs from given arg",
			signature:   "value(arg: map) -> list[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "keys({'a': 1, 'B': 2}) => [1, 2]",
		},
	},
	{
		Name: "del",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("del", len(args), 2, "")
			}
			if !IsCollectionType(args[0].Type()) {
				return newPositionalTypeError("del", 1, "MAP or LIST or SET", args[0].Type())
			}
			if args[0].Type() == MAP_OBJ {
				args[0].(*Map).Delete(args[1])
			} else if args[0].Type() == LIST_OBJ {
				if args[1].Type() != INTEGER_OBJ {
					return newPositionalTypeError("del", 2, INTEGER_OBJ, args[1].Type())
				}
				l := args[0].(*List)
				index := args[1].(*Integer).Value
				if index < 0 || index >= int64(len(l.Elements)) {
					return newError("`del` index %d out of bounds", index)
				}
				copy(l.Elements[index:], l.Elements[index+1:])
				last := len(l.Elements) - 1
				l.Elements[last] = nil
				l.Elements = l.Elements[:last]
				l.Elements = compactListIfNeeded(l.Elements)
			} else {
				hk := HashKey{
					Type:  args[1].Type(),
					Value: HashObject(args[1]),
				}
				s := args[0].(*Set)
				s.Elements.Delete(hk.Value)
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`del` deletes a key from a MAP or index from a LIST",
			signature:   "del(m: map|list, key: any|int) -> null",
			errors:      "InvalidArgCount,PositionalType",
			example:     "del({'a': 1, 'B': 2}, 'a') => null - side effect: {'B': 2}",
		},
	},
	{
		Name:           "len",
		OverrideDunder: DunderLen,
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("len", len(args), 1, "")
			}

			switch arg := args[0].(type) {
			case *Stringo:
				return NewInteger(int64(utf8.RuneCountInString(arg.Value)))
			case *List:
				return NewInteger(int64(len(arg.Elements)))
			case *Map:
				return NewInteger(int64(arg.Pairs.Len()))
			case *Set:
				return NewInteger(int64(arg.Elements.Len()))
			case *Bytes:
				return NewInteger(int64(len(arg.Value)))
			case *Tensor:
				n, terr := arg.T.Len()
				if terr != nil {
					return newError("`len` error: %s", terr.Error())
				}
				return NewInteger(int64(n))
			default:
				return newPositionalTypeError("len", 1, "STRING, LIST, MAP, SET, BYTES, or TENSOR", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`len` returns the INTEGER length of the given STRING, LIST, MAP, SET, BYTES, or TENSOR",
			signature:   "len(arg: str|list|map|set|bytes|tensor) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "len([1,2,3]) => 3",
		},
	},
	{
		Name: "append",
		Fun: func(args ...Object) Object {
			if len(args) < 2 {
				return newInvalidArgCountError("append", len(args), 2, " or more")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("append", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			length := len(l.Elements)
			args = args[1:]
			argsLength := len(args)
			newElements := make([]Object, length+argsLength)
			copy(newElements, l.Elements)
			copy(newElements[length:length+argsLength], args)
			return &List{Elements: newElements}
		},
		help: helpStrArgs{
			explanation: "`append` returns the LIST of elements with given arg OBJECT at the end",
			signature:   "append(arg0: list, args...: any) -> list[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "append([1,2,3], 1) => [1,2,3,4]",
		},
	},
	{
		Name: "prepend",
		Fun: func(args ...Object) Object {
			if len(args) < 2 {
				return newInvalidArgCountError("prepend", len(args), 2, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("prepend", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			length := len(l.Elements)
			args = args[1:]
			argsLength := len(args)
			newElements := make([]Object, length+argsLength)
			copy(newElements, args)
			copy(newElements[argsLength:argsLength+length], l.Elements)
			return &List{Elements: newElements}
		},
		help: helpStrArgs{
			explanation: "`prepend` returns the LIST of elements with given arg OBJECT at the front",
			signature:   "prepend(arg0: list, args...: any) -> list[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "prepend([1,2,3], 4) => [4,1,2,3]",
		},
	},
	{
		Name: "push",
		Fun: func(args ...Object) Object {
			if len(args) < 2 {
				return newInvalidArgCountError("push", len(args), 2, " or more")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("push", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			args = args[1:]
			l.Elements = append(l.Elements, args...)
			return NewInteger(int64(len(l.Elements)))
		},
		help: helpStrArgs{
			explanation: "`push` puts the given args at the end of the LIST and mutates it. The value returned is the length after pushing",
			signature:   "push(arg0: list[any], args...: any) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "push([1,2,3], 1) => 4",
		},
		Mutates: true,
	},
	{
		Name: "pop",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("pop", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("pop", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			if len(l.Elements) == 0 {
				return NULL
			}
			last := len(l.Elements) - 1
			elem := l.Elements[last]
			l.Elements[last] = nil
			l.Elements = l.Elements[:last]
			l.Elements = compactListIfNeeded(l.Elements)
			return elem
		},
		help: helpStrArgs{
			explanation: "`pop` returns the last element of the LIST and mutates it",
			signature:   "pop(arg0: list[any]) -> any",
			errors:      "InvalidArgCount,PositionalType",
			example:     "pop([1,2,3]) => 3",
		},
		Mutates: true,
	},
	{
		Name: "unshift",
		Fun: func(args ...Object) Object {
			if len(args) < 2 {
				return newInvalidArgCountError("unshift", len(args), 2, " or more")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("unshift", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			length := len(l.Elements)
			args = args[1:]
			argsLength := len(args)
			elems := make([]Object, argsLength+length)
			copy(elems, args)
			copy(elems[argsLength:argsLength+length], l.Elements)
			l.Elements = elems
			return NewInteger(int64(len(l.Elements)))
		},
		help: helpStrArgs{
			explanation: "`unshift` prepends the LIST with the given arguments and mutates it. The new length is returned",
			signature:   "unshift(arg0: list[any], args...: any) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "unshift([1,2,3], 1) => 4",
		},
		Mutates: true,
	},
	{
		Name: "shift",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("shift", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("shift", 1, LIST_OBJ, args[0].Type())
			}
			l := args[0].(*List)
			if len(l.Elements) == 0 {
				return NULL
			}
			elem := l.Elements[0]
			copy(l.Elements, l.Elements[1:])
			last := len(l.Elements) - 1
			l.Elements[last] = nil
			l.Elements = l.Elements[:last]
			l.Elements = compactListIfNeeded(l.Elements)
			return elem
		},
		help: helpStrArgs{
			explanation: "`shift` returns the first element of the LIST and mutates it",
			signature:   "shift(arg0: list[any]) -> any",
			errors:      "InvalidArgCount,PositionalType",
			example:     "shift([1,2,3]) => 1",
		},
		Mutates: true,
	},
	{
		Name: "concat",
		Fun: func(args ...Object) Object {
			if len(args) < 2 {
				return newInvalidArgCountError("concat", len(args), 2, " or more")
			}
			allElems := []Object{}
			for i, e := range args {
				if e.Type() != LIST_OBJ {
					return newPositionalTypeError("concat", i+1, LIST_OBJ, e.Type())
				}
				l := e.(*List)
				allElems = append(allElems, l.Elements...)
			}
			return &List{Elements: allElems}
		},
		help: helpStrArgs{
			explanation: "`concat` merges 2 or more LISTs together and returns the result",
			signature:   "concat(arg0: list[any], args...: list[any]) -> list[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "concat([1,2,3], [1]) => [1,2,3,1]",
		},
	},
	{
		Name: "reverse",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("reverse", len(args), 1, "")
			}
			switch args[0].Type() {
			case LIST_OBJ:
				l := args[0].Clone().(*List)
				slices.Reverse(l.Elements)
				return l
			case STRING_OBJ:
				s := args[0].(*Stringo)
				return &Stringo{Value: xstrings.Reverse(s.Value)}
			case SET_OBJ:
				s := args[0].Clone().(*Set)
				s.Elements.Reverse()
				return s
			case MAP_OBJ:
				m := args[0].Clone().(*Map)
				m.Pairs.Reverse()
				return m
			case BLUE_STRUCT_OBJ:
				s := args[0].Clone().(*BlueStruct)
				s.Fields = slices.Clone(s.Fields)
				slices.Reverse(s.Fields)
				slices.Reverse(s.Values)
				s.fieldIndex.Store(blueStructSchemaForFields(s.Fields))
				return s
			default:
				return newPositionalTypeError("reverse", 1, LIST_OBJ+", STRING, SET, MAP, or STRUCT", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`reverse` returns a cloned reversed version of a string, list, set, map, or struct",
			signature:   "reverse(arg: list[any]|str|set[any]|map[any:any]|struct) -> list[any]|str|set[any]|map[any:any]|struct",
			errors:      "InvalidArgCount,PositionalType",
			example:     "reverse([1,2,3]) => [3,2,1]",
		},
	},
	{
		Name: "input",
		Fun: func(args ...Object) Object {
			argLen := len(args)
			var prompt string
			switch argLen {
			case 1:
				// read input with prompt
				if args[0].Type() != STRING_OBJ {
					return newPositionalTypeError("input", 1, STRING_OBJ, args[0].Type())
				}
				prompt = args[0].(*Stringo).Value
			case 0:
				// read input with no prompt
			default:
				return newInvalidArgCountError("input", argLen, 0, "or 1")
			}
			fmt.Print(prompt)
			if ok := getStdinScanner().Scan(); ok {
				return &Stringo{Value: getStdinScanner().Text()}
			}
			if err := getStdinScanner().Err(); err != nil {
				return newError("`input` error reading standard input: %s", err.Error())
			}
			// stdin is exhausted so return NULL
			return NULL
		},
		help: helpStrArgs{
			explanation: "`input` returns STRING input from STDIN and takes an optional prompt, returns NULL when stdin is exhausted",
			signature:   "input(prompt='') -> str|null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "input('enter a value') => STDOUT: enter a value STDIN: 1 => 1",
		},
	},
	// Default headers seem to be host, user-agent, accept-encoding (not case sensitive for these check pictures)	// deno also used accept: */* (not sure what that is)
	{
		Name: "_fetch",
		Fun: func(args ...Object) Object {
			if len(args) != 5 {
				return newInvalidArgCountError("fetch", len(args), 5, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("fetch", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("fetch", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != MAP_OBJ {
				return newPositionalTypeError("fetch", 3, MAP_OBJ, args[2].Type())
			}
			if args[3].Type() != NULL_OBJ && args[3].Type() != STRING_OBJ {
				return newPositionalTypeError("fetch", 4, "NULL or STRING", args[3].Type())
			}
			if args[4].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("fetch", 5, BOOLEAN_OBJ, args[4].Type())
			}
			resource := args[0].(*Stringo).Value
			method := args[1].(*Stringo).Value
			headersMap := args[2].(*Map).Pairs
			isFullResp := args[4].(*Boolean).Value
			var body io.Reader
			if args[3].Type() == NULL_OBJ {
				body = nil
			} else {
				body = strings.NewReader(args[3].(*Stringo).Value)
			}
			request, err := http.NewRequest(method, resource, body)
			if err != nil {
				return newError("`fetch` error: %s", err.Error())
			}
			// Add User Agent always and then it can be overwritten
			request.Header.Add("user-agent", "blue/v"+consts.VERSION)
			for _, k := range headersMap.Keys {
				mp, _ := headersMap.Get(k)
				if key, ok := mp.Key.(*Stringo); ok {
					if val, ok := mp.Value.(*Stringo); ok {
						request.Header.Add(key.Value, val.Value)
					}
				}
			}
			resp, err := http.DefaultClient.Do(request)
			if err != nil {
				return newError("`fetch` error: %s", err.Error())
			}
			if isFullResp {
				return getBlueObjectFromResp(resp)
			}
			defer func() {
				err := resp.Body.Close()
				if err != nil {
					log.Printf("Failed to close response body, error: %s", err.Error())
				}
			}()
			var bodyBuf strings.Builder
			if _, err := io.Copy(&bodyBuf, resp.Body); err != nil {
				return newError("`fetch` error: %s", err.Error())
			}
			return &Stringo{Value: bodyBuf.String()}
		},
		help: helpStrArgs{
			explanation: "`fetch` returns the body or full response of a network request",
			signature:   "fetch(resource: str, method: str('POST'|'PUT'|'PATCH'|'GET'|'HEAD'|'DELETE')='GET', headers: map[str]str, body: null|str|bytes, full_resp: bool)",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "fetch('https://danluu.com',full_resp=false) => <html>...</html>",
		},
	},
	{
		Name: "_read",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("read", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("read", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("read", 2, BOOLEAN_OBJ, args[1].Type())
			}
			fnameo := args[0].(*Stringo)
			fnameNorm := filepath.FromSlash(fnameo.Value)
			toBytes := args[1].(*Boolean).Value
			if toBytes {
				var bs []byte
				if IsEmbed {
					s := fnameo.Value
					if strings.HasPrefix(s, "./") {
						s = strings.TrimLeft(s, "./")
					}
					fileData, err := Files.ReadFile(consts.EMBED_FILES_PREFIX + s)
					if err != nil {
						fileData, err = os.ReadFile(fnameNorm)
						if err != nil {
							return newError("`read` error reading file `%s`: %s", fnameo.Value, err.Error())
						}
					}
					bs = fileData
				} else {
					fileData, err := os.ReadFile(fnameNorm)
					if err != nil {
						return newError("`read` error reading file `%s`: %s", fnameo.Value, err.Error())
					}
					bs = fileData
				}
				return &Bytes{Value: bs}
			}
			var f io.ReadCloser
			if IsEmbed {
				s := fnameo.Value
				if strings.HasPrefix(s, "./") {
					s = strings.TrimLeft(s, "./")
				}
				opened, err := Files.Open(consts.EMBED_FILES_PREFIX + s)
				if err == nil {
					f = opened
				}
			}
			if f == nil {
				opened, err := os.Open(fnameNorm)
				if err != nil {
					return newError("`read` error reading file `%s`: %s", fnameo.Value, err.Error())
				}
				f = opened
			}
			defer func() {
				if err := f.Close(); err != nil {
					log.Printf("Failed to close file, error: %s", err.Error())
				}
			}()
			var sb strings.Builder
			if _, err := io.Copy(&sb, f); err != nil {
				return newError("`read` error reading file `%s`: %s", fnameo.Value, err.Error())
			}
			return &Stringo{Value: sb.String()}
		},
		help: helpStrArgs{
			explanation: "`_read` returns a STRING if given a FILE and false, or BYTES if given a file and true",
			signature:   "_read(arg: str, to_bytes=false) -> (to_bytes) ? bytes : str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "_read('/test.txt') => example file data",
		},
	},
	{
		Name: "_write",
		Fun: func(args ...Object) Object {
			argLen := len(args)
			if argLen != 2 {
				return newInvalidArgCountError("write", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("write", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ && args[1].Type() != BYTES_OBJ {
				return newPositionalTypeError("write", 2, "STRING or BYTES", args[1].Type())
			}
			fname := filepath.FromSlash(args[0].(*Stringo).Value)
			var contents []byte
			if args[1].Type() == STRING_OBJ {
				contents = []byte(args[1].(*Stringo).Value)
			} else {
				contents = args[1].(*Bytes).Value
			}
			err := os.WriteFile(fname, contents, 0644)
			if err != nil {
				return newError("error writing file `%s`: %s", fname, err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`_write` writes a STRING or BYTES to a given FILE",
			signature:   "_write(filename: str, contents: str|bytes) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "_write('/test.txt', 'example file data') => null",
		},
	},
	{
		Name: "set",
		// This is needed so we can return a set from a list of objects
		Fun: func(args ...Object) Object {
			if len(args) != 0 && len(args) != 1 {
				return newInvalidArgCountError("set", len(args), 0, "or 1")
			}
			setMap := NewSetElements()
			resultSet := &Set{Elements: setMap}
			if len(args) == 0 {
				return resultSet
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("set", 1, LIST_OBJ, args[0].Type())
			}
			elements := args[0].(*List).Elements
			for _, e := range elements {
				if !IsHashable(e) {
					return newError("`set` error: unusable as a set element: %s", e.Type())
				}
				hashKey := HashObject(e)
				resultSet.Elements.Set(hashKey, SetPair{Value: e, Present: struct{}{}})
			}
			return resultSet
		},
		help: helpStrArgs{
			explanation: "`set` returns the SET version of a LIST, or an empty set with no args",
			signature:   "set(arg: list[any]|none) -> set[any]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set([1,2,2,3]) => {1,2,3}",
		},
	},
	// This function is lossy
	{
		Name: "int",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("int", len(args), 1, "")
			}
			switch args[0].Type() {
			case FLOAT_OBJ:
				return NewInteger(int64(args[0].(*Float).Value))
			case UINTEGER_OBJ:
				return NewInteger(int64(args[0].(*UInteger).Value))
			case BIG_INTEGER_OBJ:
				return NewInteger(args[0].(*BigInteger).Value.Int64())
			case BIG_FLOAT_OBJ:
				return NewInteger(args[0].(*BigFloat).Value.IntPart())
			case INTEGER_OBJ:
				return args[0]
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				i, err := strconv.ParseInt(s, 10, 64)
				if err != nil {
					return newError("`int` error: %s", err.Error())
				}
				return NewInteger(i)
			default:
				return newError("`int` error: unsupported type '%s'", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`int` returns the INTEGER version of a number or STRING, it will error out on unsupported types or a parse error",
			signature:   "int(arg: float|uint|bint|bfloat|str|int) -> int",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "int('123') => 123",
		},
	},
	// This function is lossy
	{
		Name: "float",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("float", len(args), 1, "")
			}
			switch args[0].Type() {
			case INTEGER_OBJ:
				return &Float{Value: float64(args[0].(*Integer).Value)}
			case UINTEGER_OBJ:
				return &Float{Value: float64(args[0].(*UInteger).Value)}
			case BIG_INTEGER_OBJ:
				return &Float{Value: float64(args[0].(*BigInteger).Value.Int64())}
			case BIG_FLOAT_OBJ:
				return &Float{Value: args[0].(*BigFloat).Value.InexactFloat64()}
			case FLOAT_OBJ:
				return args[0]
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				f, err := strconv.ParseFloat(s, 64)
				if err != nil {
					return newError("`float` error: %s", err.Error())
				}
				return &Float{Value: f}
			default:
				return newError("`float` error: unsupported type '%s'", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`float` returns the FLOAT version of the number or string, with potential loss, and it will error out on unsupported types or a parse error",
			signature:   "float(arg: int|uint|bint|bfloat|str|float) -> float",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "float('123') => 123.0",
		},
	},
	// This function is lossy
	{
		Name: "bigint",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("bigint", len(args), 1, "")
			}
			switch args[0].Type() {
			case INTEGER_OBJ:
				return &BigInteger{Value: new(big.Int).SetInt64(args[0].(*Integer).Value)}
			case FLOAT_OBJ:
				return &BigInteger{Value: new(big.Int).SetInt64(int64(args[0].(*Float).Value))}
			case UINTEGER_OBJ:
				return &BigInteger{Value: new(big.Int).SetUint64(args[0].(*UInteger).Value)}
			case BIG_FLOAT_OBJ:
				return &BigInteger{Value: args[0].(*BigFloat).Value.BigInt()}
			case BIG_INTEGER_OBJ:
				return args[0]
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				b, ok := new(big.Int).SetString(s, 10)
				if !ok || b == nil {
					return newError("`bigint` error: %s is not a valid bigint", s)
				}
				return &BigInteger{Value: b}
			default:
				return newError("`bigint` error: unsupported type '%s'", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`bigint` returns the BIG INTEGER version of a number or STRING, it will error out on unsupported types or a parse error",
			signature:   "bigint(arg: int|float|uint|bfloat|str|bint) -> bint",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "bigint('123') => 123n",
		},
	},
	// This function is lossy
	{
		Name: "bigfloat",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("bigfloat", len(args), 1, "")
			}
			switch args[0].Type() {
			case INTEGER_OBJ:
				return &BigFloat{Value: decimal.NewFromInt(args[0].(*Integer).Value)}
			case FLOAT_OBJ:
				f := args[0].(*Float).Value
				if math.IsNaN(f) {
					return newError("`bigfloat` error: cannot represent NaN")
				}
				if math.IsInf(f, 0) {
					return newError("`bigfloat` error: cannot represent %s", args[0].Inspect())
				}
				return &BigFloat{Value: decimal.NewFromFloat(f)}
			case UINTEGER_OBJ:
				return &BigFloat{Value: decimal.NewFromBigInt(new(big.Int).SetUint64(args[0].(*UInteger).Value), 0)}
			case BIG_INTEGER_OBJ:
				return &BigFloat{Value: decimal.NewFromBigInt(args[0].(*BigInteger).Value, 0)}
			case BIG_FLOAT_OBJ:
				return args[0]
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				bf, err := decimal.NewFromString(s)
				if err != nil {
					return newError("`bigfloat` error: %s", err.Error())
				}
				return &BigFloat{Value: bf}
			default:
				return newError("`bigfloat` error: unsupported type '%s'", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`bigfloat` returns the BIG FLOAT version of a number or STRING, it will error out on unsupported types or a parse error",
			signature:   "bigfloat(arg: int|float|uint|bint|str|bfloat) -> bfloat",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "bigfloat('123') => 123.0n",
		},
	},
	// This function is lossy
	{
		Name: "uint",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("uint", len(args), 1, "")
			}
			switch args[0].Type() {
			case INTEGER_OBJ:
				return &UInteger{Value: uint64(args[0].(*Integer).Value)}
			case FLOAT_OBJ:
				return &UInteger{Value: uint64(args[0].(*Float).Value)}
			case BIG_INTEGER_OBJ:
				return &UInteger{Value: args[0].(*BigInteger).Value.Uint64()}
			case BIG_FLOAT_OBJ:
				return &UInteger{Value: args[0].(*BigFloat).Value.BigInt().Uint64()}
			case UINTEGER_OBJ:
				return args[0]
			case STRING_OBJ:
				s := args[0].(*Stringo).Value
				u, err := strconv.ParseUint(s, 10, 64)
				if err != nil {
					return newError("`uint` error: %s", err.Error())
				}
				return &UInteger{Value: u}
			default:
				return newError("`uint` error: unsupported type '%s'", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`uint` returns the UINTEGER version of a number or STRING, it will error out on unsupported types or a parse error",
			signature:   "uint(arg: int|float|bint|bfloat|str|uint) -> uint",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "uint('123') => 0u123",
		},
	},
	{
		Name: "eval_template",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("eval_template", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("eval_template", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != MAP_OBJ {
				return newPositionalTypeError("eval_template", 2, MAP_OBJ, args[1].Type())
			}
			m := args[1].(*Map)
			ctx := plush.NewContext()
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Key.Type() != STRING_OBJ {
					return newError("`eval_template` error: found key in MAP that was not STRING. got=%s", mp.Key.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return newError("`eval_template` error: %s", err.Error())
				}
				ctx.Set(mp.Key.(*Stringo).Value, val)
			}
			inputStr := args[0].(*Stringo).Value
			s, err := plush.Render(inputStr, ctx)
			if err != nil {
				return newError("`eval_template` error: %s", err.Error())
			}
			return &Stringo{Value: s}
		},
		help: helpStrArgs{
			explanation: "`eval_template` returns the STRING version of a template parsed with plush (https://github.com/gobuffalo/plush)",
			signature:   "eval_template(tmplStr: str, tmplMap: map) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "eval_template('<%= arg %>', {'arg': 123}) => '123'",
		},
	},
	{
		Name: "error",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("error", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("error", 1, STRING_OBJ, args[0].Type())
			}
			msg, ok := args[0].(*Stringo)
			if !ok {
				return newError("`error` argument 1 was not STRING. got=%T", args[0])
			}
			return &Error{Message: msg.Value}
		},
		help: helpStrArgs{
			explanation: "`error` returns an EvaluatorError for the given STRING",
			signature:   "error(arg: str) -> EvaluatorError: #{arg}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "error('fail') => ERROR| EvaluatorError: fail",
		},
	},
	{
		Name: "assert",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("assert", len(args), 1, "or 2")
			}
			if args[0].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("assert", 1, BOOLEAN_OBJ, args[0].Type())
			}
			b, ok := args[0].(*Boolean)
			if !ok {
				return newError("`assert` argument 1 was not BOOLEAN. got=%T", args[0])
			}
			if len(args) == 1 {
				if b.Value {
					return TRUE
				} else {
					return newError("`assert` failed")
				}
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("assert", 2, STRING_OBJ, args[1].Type())
			}
			msg, ok := args[1].(*Stringo)
			if !ok {
				return newError("`assert` second argument was not STRING. got=%T", args[1])
			}
			if b.Value {
				return TRUE
			}
			return newError("`assert` failed: %s", msg.Value)
		},
		help: helpStrArgs{
			explanation: "`assert` returns an EvaluatorError if the given Condition is false, and it will print the optional STRING provided as an error message",
			signature:   "assert(cond: bool, message='') -> true|EvaluatorError",
			errors:      "InvalidArgCount,PositionalType,AssertError,CustomAssertError",
			example:     "assert(true) => true\nassert(false, 'Message') => ERROR| EvaluatorError: `assert` failed: Message",
		},
	},
	{
		Name:           "type",
		OverrideDunder: DunderTType,
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("type", len(args), 1, "")
			}
			return &Stringo{Value: string(args[0].Type())}
		},
		help: helpStrArgs{
			explanation: "`type` returns the STRING type representation of the given arg",
			signature:   "type(arg: any) -> str",
			errors:      "InvalidArgCount",
			example:     "type('Hello') => 'STRING'",
		},
	},
	{
		Name: "exec",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("exec", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("exec", 1, STRING_OBJ, args[0].Type())
			}
			return ExecStringCommand(args[0].(*Stringo).Value)
		},
		help: helpStrArgs{
			explanation: "`exec` returns a STRING from the executed command",
			signature:   "exec(command: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "exec('echo hello') => hello\\n",
		},
	},
	{
		Name: "is_alive",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_alive", len(args), 1, "")
			}
			if args[0].Type() != PROCESS_OBJ {
				return newPositionalTypeError("is_alive", 1, PROCESS_OBJ, args[0].Type())
			}
			p := args[0].(*Process)
			_, isAlive := ProcessMap.Load(Pk(p.NodeName, p.Id))
			if isAlive {
				return TRUE
			}
			return FALSE
		},
		help: helpStrArgs{
			explanation: "`is_alive` returns a BOOLEAN if the given UINTEGER pid is alive",
			signature:   "is_alive(pid: uint) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_alive(0x0) => true",
		},
	},
	{
		Name: "exit",
		Fun: func(args ...Object) Object {
			if len(args) == 0 {
				os.Exit(0)
				// Unreachable
				return NULL
			} else if len(args) == 1 {
				if args[0].Type() != INTEGER_OBJ {
					return newError("argument passed to `exit` must be INTEGER. got=%s", args[0].Type())
				}
				os.Exit(int(args[0].(*Integer).Value))
				// Unreachable
				return NULL
			} else {
				return newInvalidArgCountError("exit", len(args), 0, "or 1")
			}
		},
		help: helpStrArgs{
			explanation: "`exit` returns nothing as it will exit the program's execution",
			signature:   "exit(exit_code: int) -> None",
			errors:      "InvalidArgCount",
			example:     "exit(0) => PROGRAM EXECUTION HALTS",
		},
	},
	{
		Name: "cwd",
		Fun: func(args ...Object) Object {
			if len(args) > 0 {
				return newInvalidArgCountError("cwd", len(args), 0, "")
			}
			dir, err := os.Getwd()
			if err != nil {
				return newError("`cwd` error: %s", err.Error())
			}
			return &Stringo{Value: filepath.ToSlash(dir)}
		},
		help: helpStrArgs{
			explanation: "`cwd` returns the STRING path of the current working directory",
			signature:   "cwd() -> str",
			errors:      "InvalidArgCount,CustomError",
			example:     "cwd() => '/home/user/...'",
		},
	},
	{
		Name: "cd",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("cd", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("cd", 1, STRING_OBJ, args[0].Type())
			}
			path := args[0].(*Stringo).Value
			if strings.HasPrefix(path, "~") {
				home, err := os.UserHomeDir()
				if err != nil {
					return newError("`cd` error: %s", err.Error())
				}
				path = strings.ReplaceAll(path, "~", home)
			}
			p, err := filepath.Abs(path)
			if err != nil {
				return newError("`cd` error: %s", err.Error())
			}
			err = os.Chdir(p)
			if err != nil {
				return newError("`cd` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`cd` returns NULL and changes the current working directory to the given path",
			signature:   "cd(path: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "cd('/home/user') => null",
		},
	},
	{
		Name: "_to_bytes",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_bytes", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_bytes", 1, STRING_OBJ, args[0].Type())
			}
			return &Bytes{
				Value: []byte(args[0].(*Stringo).Value),
			}
		},
		help: helpStrArgs{
			explanation: "`to_bytes` returns the BYTE representation of the given STRING",
			signature:   "to_bytes(arg: str) -> bytes",
			errors:      "InvalidArgCount,TypeNotSupported",
			example:     "to_bytes('hello') => []byte{0x68, 0x65, 0x6c, 0x6c, 0x6f}",
		},
	},
	{
		Name: "str",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`str` returns the STRING representation of the given BYTES or the inspected object",
			signature:   "str(arg: any) -> str",
			errors:      "InvalidArgCount",
			example:     "str([]byte{0x68, 0x65, 0x6c, 0x6c, 0x6f}) => 'hello'",
		},
	},
	{
		Name: "is_file",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_file", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("is_file", 1, STRING_OBJ, args[0].Type())
			}
			fpath := filepath.FromSlash(args[0].(*Stringo).Value)
			info, err := os.Stat(fpath)
			if err != nil || info == nil {
				return FALSE
			}
			if info.IsDir() {
				return FALSE
			}
			return TRUE
		},
		help: helpStrArgs{
			explanation: "`is_file` returns TRUE if the given STRING path is a file",
			signature:   "is_file(path: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_file('/test') => false",
		},
	},
	{
		Name: "is_dir",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_dir", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("is_dir", 1, STRING_OBJ, args[0].Type())
			}
			fpath := filepath.FromSlash(args[0].(*Stringo).Value)
			info, err := os.Stat(fpath)
			if err != nil {
				return FALSE
			}
			if info.IsDir() {
				return TRUE
			}
			return FALSE
		},
		help: helpStrArgs{
			explanation: "`is_dir` returns TRUE if the given STRING path is a directory",
			signature:   "is_dir(path: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_dir('/test') => false",
		},
	},
	{
		Name: "find_exe",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("find_exe", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("find_exe", 1, STRING_OBJ, args[0].Type())
			}
			exePath := args[0].(*Stringo).Value
			fname, err := exec.LookPath(exePath)
			if err == nil {
				fname, err = filepath.Abs(fname)
				if err == nil {
					fname = filepath.ToSlash(fname)
				}
			}
			if err != nil {
				return newError("`find_exe` error: %s", err.Error())
			}
			return &Stringo{Value: fname}
		},
		help: helpStrArgs{
			explanation: "`find_exe` returns the STRING path of the given STRING executable name",
			signature:   "find_exe(exe_name: str) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "find_exe('blue') => /home/user/.blue/bin/blue",
		},
	},
	// TODO: Do we want to do that thing where we shell expand home dir? or other things like that?
	{
		Name: "rm",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("rm", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("rm", 1, STRING_OBJ, args[0].Type())
			}
			s := filepath.FromSlash(args[0].(*Stringo).Value)
			finfo, err := os.Stat(s)
			if err != nil {
				return newError("`rm` error: %s", err.Error())
			}
			if finfo.IsDir() {
				err = os.RemoveAll(s)
				if err != nil {
					return newError("`rm` error: %s", err.Error())
				}
				return NULL
			}
			err = os.Remove(s)
			if err != nil {
				return newError("`rm` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`rm` removes the given STRING file or directory path",
			signature:   "rm(path: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "rm('/test') => null",
		},
	},
	// TODO: Do we want to do that thing where we shell expand home dir? or other things like that?
	{
		Name: "ls",
		Fun: func(args ...Object) Object {
			if len(args) > 1 {
				return newInvalidArgCountError("ls", len(args), 0, "or 1")
			}
			var cwd string
			if len(args) == 0 {
				// use cwd to ls
				dir, err := os.Getwd()
				if err != nil {
					return newError("`ls` error: %s", err.Error())
				}
				cwd = dir
			} else {
				// use argument passed in
				if args[0].Type() != STRING_OBJ {
					return newPositionalTypeError("ls", 1, STRING_OBJ, args[0].Type())
				}
				cwd = filepath.FromSlash(args[0].(*Stringo).Value)
			}
			fileOrDirs, err := os.ReadDir(cwd)
			if err != nil {
				return newError("`ls` error: %s", err.Error())
			}
			result := &List{Elements: make([]Object, len(fileOrDirs))}
			for i := range fileOrDirs {
				result.Elements[i] = &Stringo{Value: fileOrDirs[i].Name()}
			}
			return result
		},
		help: helpStrArgs{
			explanation: "`ls` returns a LIST of STRINGs of all the files and directories in the given path",
			signature:   "ls(path: str) -> list[str]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "ls('/test') => []",
		},
	},
	{
		Name: "mkdir",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("mkdir", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("mkdir", 1, STRING_OBJ, args[0].Type())
			}
			p := filepath.FromSlash(args[0].(*Stringo).Value)
			if err := os.Mkdir(p, 0755); err != nil {
				return newError("`mkdir` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`mkdir` creates a single directory (fails if parent missing)",
			signature:   "mkdir(path: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "mkdir('/tmp/a') => null",
		},
	},
	{
		Name: "mkdir_all",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("mkdir_all", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("mkdir_all", 1, STRING_OBJ, args[0].Type())
			}
			p := filepath.FromSlash(args[0].(*Stringo).Value)
			if err := os.MkdirAll(p, 0755); err != nil {
				return newError("`mkdir_all` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`mkdir_all` creates directory and all missing parents (like mkdir -p)",
			signature:   "mkdir_all(path: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "mkdir_all('/tmp/a/b/c') => null",
		},
	},
	{
		Name: "cp",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("cp", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("cp", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("cp", 2, STRING_OBJ, args[1].Type())
			}
			src := filepath.FromSlash(args[0].(*Stringo).Value)
			dst := filepath.FromSlash(args[1].(*Stringo).Value)
			in, err := os.Open(src)
			if err != nil {
				return newError("`cp` error opening src `%s`: %s", src, err.Error())
			}
			defer func() {
				if err := in.Close(); err != nil {
					log.Printf("Failed to close file %s, error: %s", src, err.Error())
				}
			}()
			out, err := os.Create(dst)
			if err != nil {
				return newError("`cp` error creating dst `%s`: %s", dst, err.Error())
			}
			defer func() {
				if err := out.Close(); err != nil {
					log.Printf("Failed to close file %s, error: %s", dst, err.Error())
				}
			}()
			if _, err := io.Copy(out, in); err != nil {
				return newError("`cp` error copying: %s", err.Error())
			}
			if fi, err := os.Stat(src); err == nil {
				_ = os.Chmod(dst, fi.Mode())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`cp` copies a file from src to dst (preserves mode)",
			signature:   "cp(src: str, dst: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "cp('a.txt', 'b.txt') => null",
		},
	},
	{
		Name: "mv",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("mv", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("mv", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("mv", 2, STRING_OBJ, args[1].Type())
			}
			src := filepath.FromSlash(args[0].(*Stringo).Value)
			dst := filepath.FromSlash(args[1].(*Stringo).Value)
			if err := os.Rename(src, dst); err != nil {
				return newError("`mv` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`mv` moves/renames a file or directory",
			signature:   "mv(src: str, dst: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "mv('a.txt', 'b.txt') => null",
		},
	},
	{
		Name: "rename",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("rename", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("rename", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("rename", 2, STRING_OBJ, args[1].Type())
			}
			src := filepath.FromSlash(args[0].(*Stringo).Value)
			dst := filepath.FromSlash(args[1].(*Stringo).Value)
			if err := os.Rename(src, dst); err != nil {
				return newError("`rename` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`rename` alias for mv (moves/renames)",
			signature:   "rename(src: str, dst: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "rename('a.txt', 'b.txt') => null",
		},
	},
	{
		Name: "exists",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("exists", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("exists", 1, STRING_OBJ, args[0].Type())
			}
			p := filepath.FromSlash(args[0].(*Stringo).Value)
			_, err := os.Stat(p)
			if err == nil {
				return TRUE
			}
			if os.IsNotExist(err) {
				return FALSE
			}
			return FALSE
		},
		help: helpStrArgs{
			explanation: "`exists` returns true if path exists (file or dir)",
			signature:   "exists(path: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "exists('/tmp') => true",
		},
	},
	{
		Name: "stat",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("stat", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("stat", 1, STRING_OBJ, args[0].Type())
			}
			p := filepath.FromSlash(args[0].(*Stringo).Value)
			fi, err := os.Stat(p)
			if err != nil {
				return newError("`stat` error: %s", err.Error())
			}
			m := NewMapWithSize(7)
			m.SetStrKey("name", &Stringo{Value: fi.Name()})
			m.SetStrKey("size", NewInteger(fi.Size()))
			m.SetStrKey("mode", &Stringo{Value: fi.Mode().String()})
			m.SetStrKey("mode_int", NewInteger(int64(fi.Mode().Perm())))
			m.SetStrKey("is_dir", nativeToBooleanObject(fi.IsDir()))
			m.SetStrKey("mtime", NewInteger(fi.ModTime().UnixMilli()))
			m.SetStrKey("mtime_str", &Stringo{Value: fi.ModTime().Format(time.RFC3339)})
			return m
		},
		help: helpStrArgs{
			explanation: "`stat` returns map with name,size,mode,is_dir,mtime for path",
			signature:   "stat(path: str) -> map{name:str,size:int,mode:str,mode_int:int,is_dir:bool,mtime:int,mtime_str:str}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "stat('/tmp/a.txt') => {name:'a.txt', size: 12, ...}",
		},
	},
	{
		Name: "glob",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("glob", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("glob", 1, STRING_OBJ, args[0].Type())
			}
			pat := filepath.FromSlash(args[0].(*Stringo).Value)
			matches, err := filepath.Glob(pat)
			if err != nil {
				return newError("`glob` error: %s", err.Error())
			}
			if matches == nil {
				matches = []string{}
			}
			elems := make([]Object, len(matches))
			for i, s := range matches {
				elems[i] = &Stringo{Value: filepath.ToSlash(s)}
			}
			return &List{Elements: elems}
		},
		help: helpStrArgs{
			explanation: "`glob` returns list of paths matching shell pattern",
			signature:   "glob(pattern: str) -> list[str]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "glob('/tmp/*.txt') => ['/tmp/a.txt']",
		},
	},
	{
		Name: "walk",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("walk", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("walk", 1, STRING_OBJ, args[0].Type())
			}
			root := filepath.FromSlash(args[0].(*Stringo).Value)
			var out []Object
			err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				out = append(out, &Stringo{Value: filepath.ToSlash(path)})
				return nil
			})
			if err != nil {
				return newError("`walk` error: %s", err.Error())
			}
			return &List{Elements: out}
		},
		help: helpStrArgs{
			explanation: "`walk` recursively lists all files/dirs under root (including root)",
			signature:   "walk(root: str) -> list[str]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "walk('/tmp/a') => ['/tmp/a', '/tmp/a/b']",
		},
	},
	{
		Name: "temp_file",
		Fun: func(args ...Object) Object {
			if len(args) > 2 {
				return newInvalidArgCountError("temp_file", len(args), 0, "or 2")
			}
			dir := ""
			pattern := "blue_tmp_*"
			if len(args) >= 1 {
				if args[0].Type() != STRING_OBJ {
					return newPositionalTypeError("temp_file", 1, STRING_OBJ, args[0].Type())
				}
				dir = filepath.FromSlash(args[0].(*Stringo).Value)
			}
			if len(args) == 2 {
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("temp_file", 2, STRING_OBJ, args[1].Type())
				}
				pattern = args[1].(*Stringo).Value
			}
			f, err := os.CreateTemp(dir, pattern)
			if err != nil {
				return newError("`temp_file` error: %s", err.Error())
			}
			name := f.Name()
			_ = f.Close()
			return &Stringo{Value: filepath.ToSlash(name)}
		},
		help: helpStrArgs{
			explanation: "`temp_file` creates a temporary file and returns its path",
			signature:   "temp_file(dir: str='', pattern: str='blue_tmp_*') -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "temp_file() => '/tmp/blue_tmp_123'",
		},
	},
	{
		Name: "temp_dir",
		Fun: func(args ...Object) Object {
			if len(args) > 2 {
				return newInvalidArgCountError("temp_dir", len(args), 0, "or 2")
			}
			dir := ""
			pattern := "blue_tmpdir_*"
			if len(args) >= 1 {
				if args[0].Type() != STRING_OBJ {
					return newPositionalTypeError("temp_dir", 1, STRING_OBJ, args[0].Type())
				}
				dir = filepath.FromSlash(args[0].(*Stringo).Value)
			}
			if len(args) == 2 {
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("temp_dir", 2, STRING_OBJ, args[1].Type())
				}
				pattern = args[1].(*Stringo).Value
			}
			name, err := os.MkdirTemp(dir, pattern)
			if err != nil {
				return newError("`temp_dir` error: %s", err.Error())
			}
			return &Stringo{Value: filepath.ToSlash(name)}
		},
		help: helpStrArgs{
			explanation: "`temp_dir` creates a temporary directory and returns its path",
			signature:   "temp_dir(dir: str='', pattern: str='blue_tmpdir_*') -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "temp_dir() => '/tmp/blue_tmpdir_123'",
		},
	},
	{
		Name: "getenv",
		Fun: func(args ...Object) Object {
			if len(args) < 1 || len(args) > 2 {
				return newInvalidArgCountError("getenv", len(args), 1, "or 2")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("getenv", 1, STRING_OBJ, args[0].Type())
			}
			key := args[0].(*Stringo).Value
			val, ok := os.LookupEnv(key)
			if ok {
				return &Stringo{Value: val}
			}
			if len(args) == 2 {
				return args[1]
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`getenv` returns env var value or default/null if missing",
			signature:   "getenv(key: str, default: any=null) -> str|any",
			errors:      "InvalidArgCount,PositionalType",
			example:     "getenv('HOME') => '/home/user'",
		},
	},
	{
		Name: "setenv",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("setenv", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("setenv", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("setenv", 2, STRING_OBJ, args[1].Type())
			}
			key := args[0].(*Stringo).Value
			val := args[1].(*Stringo).Value
			if err := os.Setenv(key, val); err != nil {
				return newError("`setenv` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`setenv` sets an env var",
			signature:   "setenv(key: str, value: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "setenv('FOO', 'bar') => null",
		},
	},
	{
		Name: "unsetenv",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("unsetenv", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("unsetenv", 1, STRING_OBJ, args[0].Type())
			}
			key := args[0].(*Stringo).Value
			if err := os.Unsetenv(key); err != nil {
				return newError("`unsetenv` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`unsetenv` removes an env var",
			signature:   "unsetenv(key: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "unsetenv('FOO') => null",
		},
	},
	{
		Name: "environ",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("environ", len(args), 0, "")
			}
			env := os.Environ()
			m := NewMapWithSize(len(env))
			for _, e := range env {
				parts := strings.SplitN(e, "=", 2)
				k := parts[0]
				v := ""
				if len(parts) == 2 {
					v = parts[1]
				}
				m.SetStrKey(k, &Stringo{Value: v})
			}
			return m
		},
		help: helpStrArgs{
			explanation: "`environ` returns map of all env vars",
			signature:   "environ() -> map[str]str",
			errors:      "InvalidArgCount",
			example:     "environ() => {HOME: '/home/user', ...}",
		},
	},
	{
		Name: "_path_join",
		Fun: func(args ...Object) Object {
			if len(args) == 0 {
				return newInvalidArgCountError("path_join", len(args), 1, "or more")
			}
			parts := make([]string, len(args))
			for i, a := range args {
				if a.Type() != STRING_OBJ {
					return newPositionalTypeError("path_join", i+1, STRING_OBJ, a.Type())
				}
				parts[i] = a.(*Stringo).Value
			}
			return &Stringo{Value: filepath.ToSlash(filepath.Join(parts...))}
		},
		help: helpStrArgs{
			explanation: "`path_join` joins path elements with OS separator and cleans",
			signature:   "path_join(parts...: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_join('/tmp', 'a', 'b') => '/tmp/a/b'",
		},
	},
	{
		Name: "_path_clean",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("path_clean", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_clean", 1, STRING_OBJ, args[0].Type())
			}
			return &Stringo{Value: filepath.ToSlash(filepath.Clean(args[0].(*Stringo).Value))}
		},
		help: helpStrArgs{
			explanation: "`path_clean` cleans path (removes ./, ../ and double slashes)",
			signature:   "path_clean(path: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_clean('a//b/../c') => 'a/c'",
		},
	},
	{
		Name: "_path_dir",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("path_dir", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_dir", 1, STRING_OBJ, args[0].Type())
			}
			return &Stringo{Value: filepath.ToSlash(filepath.Dir(args[0].(*Stringo).Value))}
		},
		help: helpStrArgs{
			explanation: "`path_dir` returns directory part of path",
			signature:   "path_dir(path: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_dir('/tmp/a/b.txt') => '/tmp/a'",
		},
	},
	{
		Name: "_path_base",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("path_base", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_base", 1, STRING_OBJ, args[0].Type())
			}
			return &Stringo{Value: filepath.Base(args[0].(*Stringo).Value)}
		},
		help: helpStrArgs{
			explanation: "`path_base` returns last element of path",
			signature:   "path_base(path: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_base('/tmp/a/b.txt') => 'b.txt'",
		},
	},
	{
		Name: "_path_ext",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("path_ext", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_ext", 1, STRING_OBJ, args[0].Type())
			}
			return &Stringo{Value: filepath.Ext(args[0].(*Stringo).Value)}
		},
		help: helpStrArgs{
			explanation: "`path_ext` returns file extension including dot",
			signature:   "path_ext(path: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_ext('a.txt') => '.txt'",
		},
	},
	{
		Name: "_path_is_abs",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("path_is_abs", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_is_abs", 1, STRING_OBJ, args[0].Type())
			}
			p := filepath.FromSlash(args[0].(*Stringo).Value)
			return nativeToBooleanObject(filepath.IsAbs(p))
		},
		help: helpStrArgs{
			explanation: "`path_is_abs` returns true if path is absolute",
			signature:   "path_is_abs(path: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "path_is_abs('/tmp') => true",
		},
	},
	{
		Name: "_path_rel",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("path_rel", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("path_rel", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("path_rel", 2, STRING_OBJ, args[1].Type())
			}
			rel, err := filepath.Rel(filepath.FromSlash(args[0].(*Stringo).Value), filepath.FromSlash(args[1].(*Stringo).Value))
			if err != nil {
				return newError("`path_rel` error: %s", err.Error())
			}
			return &Stringo{Value: filepath.ToSlash(rel)}
		},
		help: helpStrArgs{
			explanation: "`path_rel` returns target relative to base",
			signature:   "path_rel(base: str, target: str) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "path_rel('/tmp/a', '/tmp/a/b/c') => 'b/c'",
		},
	},
	{
		Name: "to_json_pretty",
		Fun: func(args ...Object) Object {
			if len(args) < 1 || len(args) > 2 {
				return newInvalidArgCountError("to_json_pretty", len(args), 1, "or 2")
			}
			indent := "  "
			if len(args) == 2 {
				if args[1].Type() != STRING_OBJ && args[1].Type() != INTEGER_OBJ {
					return newPositionalTypeError("to_json_pretty", 2, "STRING or INTEGER", args[1].Type())
				}
				if args[1].Type() == STRING_OBJ {
					indent = args[1].(*Stringo).Value
				} else {
					n := min(max(args[1].(*Integer).Value, 0), 16)
					indent = strings.Repeat(" ", int(n))
				}
			}
			return BlueObjToJsonPrettyObject(args[0], indent)
		},
		help: helpStrArgs{
			explanation: "`to_json_pretty` returns indented JSON string",
			signature:   "to_json_pretty(obj: any, indent: str|int='  ') -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "to_json_pretty({a: 1}, 2) => '{\\n  \"a\": 1\\n}'",
		},
	},
	{
		Name: "repeat",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("repeat", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("repeat", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("repeat", 2, INTEGER_OBJ, args[1].Type())
			}
			s := args[0].(*Stringo).Value
			n := args[1].(*Integer).Value
			if n < 0 {
				return newError("`repeat` error: count must be >=0. got=%d", n)
			}
			if n > consts.MAX_LIST_ELEMS {
				return newError("`repeat` error: count too large (%d)", n)
			}
			return &Stringo{Value: strings.Repeat(s, int(n))}
		},
		help: helpStrArgs{
			explanation: "`repeat` returns string repeated n times",
			signature:   "repeat(str: str, n: int) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "repeat('ab', 3) => 'ababab'",
		},
	},
	{
		Name: "trim_prefix",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("trim_prefix", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("trim_prefix", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("trim_prefix", 2, STRING_OBJ, args[1].Type())
			}
			s := args[0].(*Stringo).Value
			prefix := args[1].(*Stringo).Value
			return &Stringo{Value: cloneTrimmed(s, strings.TrimPrefix(s, prefix))}
		},
		help: helpStrArgs{
			explanation: "`trim_prefix` removes prefix if present",
			signature:   "trim_prefix(str: str, prefix: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "trim_prefix('foobar', 'foo') => 'bar'",
		},
	},
	{
		Name: "trim_suffix",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("trim_suffix", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("trim_suffix", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("trim_suffix", 2, STRING_OBJ, args[1].Type())
			}
			s := args[0].(*Stringo).Value
			suffix := args[1].(*Stringo).Value
			return &Stringo{Value: cloneTrimmed(s, strings.TrimSuffix(s, suffix))}
		},
		help: helpStrArgs{
			explanation: "`trim_suffix` removes suffix if present",
			signature:   "trim_suffix(str: str, suffix: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "trim_suffix('foobar', 'bar') => 'foo'",
		},
	},
	{
		Name: "get",
		Fun: func(args ...Object) Object {
			if len(args) < 2 || len(args) > 3 {
				return newInvalidArgCountError("get", len(args), 2, "or 3")
			}
			if args[0].Type() != MAP_OBJ && args[0].Type() != LIST_OBJ && args[0].Type() != STRING_OBJ && args[0].Type() != SET_OBJ {
				return newPositionalTypeError("get", 1, "MAP or LIST or STRING or SET", args[0].Type())
			}
			var defVal Object = NULL
			if len(args) == 3 {
				defVal = args[2]
			}
			switch args[0].Type() {
			case MAP_OBJ:
				m := args[0].(*Map)
				if pair, ok := m.Get(args[1]); ok {
					return pair.Value
				}
				return defVal
			case LIST_OBJ:
				if args[1].Type() != INTEGER_OBJ {
					return newPositionalTypeError("get", 2, INTEGER_OBJ, args[1].Type())
				}
				idx := args[1].(*Integer).Value
				l := args[0].(*List).Elements
				if idx < 0 {
					idx = int64(len(l)) + idx
				}
				if idx < 0 || idx >= int64(len(l)) {
					if len(args) == 3 {
						return defVal
					}
					return newError("`get` index %d out of bounds (len=%d)", idx, len(l))
				}
				return l[idx]
			case STRING_OBJ:
				if args[1].Type() != INTEGER_OBJ {
					return newPositionalTypeError("get", 2, INTEGER_OBJ, args[1].Type())
				}
				idx := args[1].(*Integer).Value
				s := args[0].(*Stringo).Value
				if idx >= 0 {
					sub, ok := RuneAtIndex(s, idx)
					if ok {
						return NewString(sub)
					}
					if len(args) == 3 {
						return defVal
					}
					return newError("`get` string index %d out of bounds (len=%d)", idx, int64(utf8.RuneCountInString(s)))
				}
				runeLen := int64(utf8.RuneCountInString(s))
				idx = runeLen + idx
				if idx < 0 || idx >= runeLen {
					if len(args) == 3 {
						return defVal
					}
					return newError("`get` string index %d out of bounds (len=%d)", idx, runeLen)
				}
				sub, ok := RuneAtIndex(s, idx)
				if !ok {
					if len(args) == 3 {
						return defVal
					}
					return newError("`get` string index %d out of bounds (len=%d)", idx, runeLen)
				}
				return NewString(sub)
			case SET_OBJ:
				s := args[0].(*Set)
				hk := HashObject(args[1])
				if pair, ok := s.Elements.Get(hk); ok {
					return pair.Value
				}
				return defVal
			}
			return defVal
		},
		help: helpStrArgs{
			explanation: "`get` returns value for key/index with optional default (supports negative index for list/string)",
			signature:   "get(obj: map|list|str|set, key: any, default: any=null) -> any",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "get({a: 1}, 'a', 0) => 1\n    get({a: 1}, 'b', 0) => 0\n    get([1,2,3], -1) => 3",
		},
	},
	{
		Name: "has",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("has", len(args), 2, "")
			}
			switch args[0].Type() {
			case MAP_OBJ:
				return nativeToBooleanObject(args[0].(*Map).Contains(args[1]))
			case LIST_OBJ:
				l := args[0].(*List).Elements
				target := args[1]
				for _, e := range l {
					if FastEqual(e, target) {
						return TRUE
					}
				}
				return FALSE
			case SET_OBJ:
				s := args[0].(*Set)
				_, ok := s.Elements.Get(HashObject(args[1]))
				return nativeToBooleanObject(ok)
			case STRING_OBJ:
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("has", 2, STRING_OBJ, args[1].Type())
				}
				return nativeToBooleanObject(strings.Contains(args[0].(*Stringo).Value, args[1].(*Stringo).Value))
			default:
				return newPositionalTypeError("has", 1, "MAP or LIST or SET or STRING", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`has` returns true if collection contains key/value/substring",
			signature:   "has(obj: map|list|set|str, key: any) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "has({a: 1}, 'a') => true\n    has([1,2], 2) => true\n    has('hello', 'ell') => true",
		},
	},
	{
		Name: "flat",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("flat", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("flat", 1, LIST_OBJ, args[0].Type())
			}
			elems := args[0].(*List).Elements
			var out []Object
			for _, e := range elems {
				if e.Type() == LIST_OBJ {
					out = append(out, e.(*List).Elements...)
				} else {
					out = append(out, e)
				}
			}
			return &List{Elements: out}
		},
		help: helpStrArgs{
			explanation: "`flat` flattens one level of nested lists",
			signature:   "flat(list: list) -> list",
			errors:      "InvalidArgCount,PositionalType",
			example:     "flat([1, [2,3], 4]) => [1,2,3,4]",
		},
	},
	{
		Name: "uniq",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("uniq", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("uniq", 1, LIST_OBJ, args[0].Type())
			}
			elems := args[0].(*List).Elements
			seen := make(map[uint64]bool)
			var out []Object
			for _, e := range elems {
				h := HashObject(e)
				if !seen[h] {
					seen[h] = true
					out = append(out, e)
				}
			}
			return &List{Elements: out}
		},
		help: helpStrArgs{
			explanation: "`uniq` returns list with duplicates removed (first occurrence kept)",
			signature:   "uniq(list: list) -> list",
			errors:      "InvalidArgCount,PositionalType",
			example:     "uniq([1,2,2,3,1]) => [1,2,3]",
		},
	},
	{
		Name: "chunk",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("chunk", len(args), 2, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("chunk", 1, LIST_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("chunk", 2, INTEGER_OBJ, args[1].Type())
			}
			elems := args[0].(*List).Elements
			size := args[1].(*Integer).Value
			if size <= 0 {
				return newError("`chunk` error: size must be >0. got=%d", size)
			}
			var chunks []Object
			for i := int64(0); i < int64(len(elems)); i += size {
				end := min(i+size, int64(len(elems)))
				chunkElems := make([]Object, end-i)
				copy(chunkElems, elems[i:end])
				chunks = append(chunks, &List{Elements: chunkElems})
			}
			return &List{Elements: chunks}
		},
		help: helpStrArgs{
			explanation: "`chunk` splits list into chunks of given size",
			signature:   "chunk(list: list, size: int) -> list[list]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "chunk([1,2,3,4,5], 2) => [[1,2],[3,4],[5]]",
		},
	},
	{
		Name: "_time_add",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("time_add", len(args), 2, "")
			}
			var ts, delta int64
			if args[0].Type() == INTEGER_OBJ {
				ts = args[0].(*Integer).Value
			} else {
				return newPositionalTypeError("time_add", 1, INTEGER_OBJ, args[0].Type())
			}
			if args[1].Type() == INTEGER_OBJ {
				delta = args[1].(*Integer).Value
			} else {
				return newPositionalTypeError("time_add", 2, INTEGER_OBJ, args[1].Type())
			}
			return NewInteger(ts + delta)
		},
		help: helpStrArgs{
			explanation: "`time_add` adds milliseconds to timestamp (use with time.Unit)",
			signature:   "time_add(ts: int, deltaMs: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "time_add(now(), 5 * time.Unit.DAY) => futureTs",
		},
	},
	{
		Name: "_time_format",
		Fun: func(args ...Object) Object {
			if len(args) < 1 || len(args) > 3 {
				return newInvalidArgCountError("time_format", len(args), 1, "or 3")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("time_format", 1, INTEGER_OBJ, args[0].Type())
			}
			ts := args[0].(*Integer).Value
			layout := time.RFC3339
			tz := ""
			if len(args) >= 2 {
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("time_format", 2, STRING_OBJ, args[1].Type())
				}
				layout = args[1].(*Stringo).Value
				// allow friendly aliases
				switch layout {
				case "date":
					layout = "2006-01-02"
				case "datetime":
					layout = "2006-01-02 15:04:05"
				case "iso":
					layout = time.RFC3339
				case "rfc3339":
					layout = time.RFC3339
				}
			}
			if len(args) == 3 {
				if args[2].Type() != STRING_OBJ {
					return newPositionalTypeError("time_format", 3, STRING_OBJ, args[2].Type())
				}
				tz = args[2].(*Stringo).Value
			}
			t := time.UnixMilli(ts)
			if tz == "" {
				t = t.UTC()
			} else if tz != "Local" {
				if loc, ok := loadTimeLocationCached(tz); ok {
					t = t.In(loc)
				}
			}
			return &Stringo{Value: t.Format(layout)}
		},
		help: helpStrArgs{
			explanation: "`time_format` formats timestamp with Go layout (aliases: date, datetime, iso)",
			signature:   "time_format(ts: int, layout: str='rfc3339', tz: str='') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "time_format(now(), 'date') => '2026-09-05'",
		},
	},
	{
		Name: "is_valid_json",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_valid_json", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("is_valid_json", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return nativeToBooleanObject(IsValidJSONString(s))
		},
		help: helpStrArgs{
			explanation: "`is_valid_json` returns a BOOLEAN if the given STRING is valid json",
			signature:   "is_valid_json(json: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_valid_json('{}') => true",
		},
	},
	{
		Name: "from_json",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("from_json", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("from_json", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			// Dedicated converter (object/json.go): no lexer/parser
			// needed, so from_json works in minimal VM-only builds too.
			return FromJsonString(s)
		},
		help: helpStrArgs{
			explanation: "`from_json` checks if the json is valid and returns an object",
			signature:   "from_json(json: str) -> any",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "from_json('{}') => {}",
		},
	},
	{
		Name: "wait",
		Fun: func(args ...Object) Object {
			// This function will avoid returning errors
			// but that means random inputs will technically be allowed
			processesToWaitFor := []*Process{}
			for _, arg := range args {
				if processes, ok := getListOfProcesses(arg); ok {
					processesToWaitFor = append(processesToWaitFor, processes...)
					continue
				}
				if arg.Type() == PROCESS_OBJ {
					v := arg.(*Process)
					processesToWaitFor = append(processesToWaitFor, v)
				}
			}
			for {
				allDone := false
				for _, p := range processesToWaitFor {
					_, ok := ProcessMap.Load(Pk(p.NodeName, p.Id))
					allDone = allDone || ok
				}
				// They should all be false for us to exit
				if !allDone {
					return NULL
				}
				// 10us sleep between round of checks?
				time.Sleep(10 * time.Microsecond)
			}
		},
		help: helpStrArgs{
			explanation: "`wait` will wait for the given PIDs to finish execution",
			signature:   "wait(pids: list[{t: 'pid', v: _}]|uint...) -> null",
			errors:      "None",
			example:     "wait({t: 'pid', v: 1}) => null",
		},
	},
	{
		Name: "_publish",
		Fun: func(args ...Object) Object {
			// publish('TOPIC', MSG) -> non-blocking send
			if len(args) != 2 {
				return newInvalidArgCountError("publish", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("publish", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			PubSubBroker.Publish(topic, args[1])
			return NULL
		},
		help: helpStrArgs{
			explanation: "`publish` will publish an OBJECT on a topic STRING to all subscribers of the topic",
			signature:   "publish(topic: str, value: any) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "publish('blue', 123) => null",
		},
	},
	{
		Name: "_broadcast",
		Fun: func(args ...Object) Object {
			// broadcast(MSG) -> non-blocking send
			// broadcast(MSG, ['some', 'specifc', 'channels']) -> non-blocking send
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("broadcast", len(args), 1, "or 2")
			}
			if len(args) == 2 && args[1].Type() != LIST_OBJ {
				return newPositionalTypeError("broadcast", 2, LIST_OBJ, args[1].Type())
			}
			if len(args) == 1 {
				PubSubBroker.BroadcastToAllTopics(args[0])
				return NULL
			}
			l := args[1].(*List).Elements
			topics := make([]string, len(l))
			for i, e := range l {
				if e.Type() != STRING_OBJ {
					return newError("`broadcast` error: all elements in list should be STRING. found=%s", e.Type())
				}
				topics[i] = e.(*Stringo).Value
			}
			PubSubBroker.Broadcast(args[0], topics)
			return NULL
		},
		help: helpStrArgs{
			explanation: "`broadcast` will broadcast an OBJECT to all subscribers of the pubsub broker",
			signature:   "broadcast(value: any) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "broadcast(123) => null",
		},
	},
	// Functions for subscribers in pubsub
	{
		Name: "add_topic",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("add_topic", len(args), 2, "")
			}
			if args[0].Type() != MAP_OBJ {
				return newPositionalTypeError("add_topic", 1, MAP_OBJ, args[0].Type())
			}
			t, sub, ok := GetBasicObjectForGoObj[*Subscriber](args[0])
			if t != "sub" {
				return newError("`add_topic` error: argument 1 should be in the format {t: 'sub', v: uint}")
			}
			if !ok {
				return newError("`add_topic` error: argument 1 should be in the format {t: 'sub', v: GO_OBJ[*Subscriber]}. got=%s", args[0].Inspect())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("add_topic", 2, STRING_OBJ, args[1].Type())
			}
			topic := args[1].(*Stringo).Value
			sub.AddTopic(topic)
			return NULL
		},
		help: helpStrArgs{
			explanation: "`add_topic` will add a topic STRING to a subscriber object",
			signature:   "add_topic(sub: {t: 'sub', v: _}, topic: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "add_topic({t: 'sub', v: 1}, 'blue') => null",
		},
	},
	// TODO: add_topics, remove_topics?
	{
		Name: "remove_topic",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("remove_topic", len(args), 2, "")
			}
			if args[0].Type() != MAP_OBJ {
				return newPositionalTypeError("remove_topic", 1, MAP_OBJ, args[0].Type())
			}
			t, sub, ok := GetBasicObjectForGoObj[*Subscriber](args[0])
			if t != "sub" {
				return newError("`remove_topic` error: argument 1 should be in the format {t: 'sub', v: GO_OBJ[*Subscriber]}")
			}
			if !ok {
				return newError("`remove_topic` error: argument 1 should be in the format {t: 'sub', v: GO_OBJ[*Subscriber]}. got=%s", args[0].Inspect())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("remove_topic", 2, STRING_OBJ, args[1].Type())
			}
			topic := args[1].(*Stringo).Value
			sub.RemoveTopic(topic)
			return NULL
		},
		help: helpStrArgs{
			explanation: "`remove_topic` will remove a topic STRING from a subscriber object",
			signature:   "remove_topic(sub: {t: 'sub', v: _}, topic: str) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "remove_topic({t: 'sub', v: _}, 'blue') => null",
		},
	},
	{
		Name: "_subscribe",
		Fun: func(args ...Object) Object {
			// subscribe('TOPIC') -> {t: 'sub', v: _} -> _.recv()
			if len(args) != 1 {
				return newInvalidArgCountError("subscribe", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("subscribe", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			subId := SubscriberCount.Add(1)
			sub := PubSubBroker.AddSubscriber(subId)
			PubSubBroker.Subscribe(sub, topic)
			return CreateBasicMapObjectForGoObj("sub", NewGoObj(sub))
		},
		help: helpStrArgs{
			explanation: "`subscribe` will add a subscriber to the pubsub broker for a topic",
			signature:   "subscribe(sub: str) -> {t: 'sub', v: _}",
			errors:      "InvalidArgCount,PositionalType",
			example:     "subscribe('TOPIC') => {t: 'sub', v: _} -> _.recv()",
		},
	},
	{
		Name: "unsubscribe",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("unsubscribe", len(args), 1, "")
			}
			if args[0].Type() != MAP_OBJ {
				return newPositionalTypeError("unsubscribe", 1, MAP_OBJ, args[0].Type())
			}
			t, sub, ok := GetBasicObjectForGoObj[*Subscriber](args[0])
			if t != "sub" {
				return newError("`unsubscribe` error: argument 1 should be in the format {t: 'sub', v: GO_OBJ[*Subscriber]}")
			}
			if !ok {
				return newError("`unsubscribe` error: argument 1 should be in the format {t: 'sub', v: GO_OBJ[*Subscriber]}. got=%s", args[0].Inspect())
			}
			// Remove should also destruct the subscriber
			PubSubBroker.RemoveSubscriber(sub)
			return NULL
		},
		help: helpStrArgs{
			explanation: "`unsubscribe` will remove a subscriber object from the pubsub broker",
			signature:   "unsubscribe(sub: {t: 'sub', v: _}) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "unsubscribe({t: 'sub', v: _}) => null",
		},
	},
	{
		Name: "_pubsub_sub_listen",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("pubsub_sub_listen", len(args), 1, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("pubsub_sub_listen", 1, GO_OBJ, args[0].Type())
			}
			sub, ok := args[0].(*GoObj[*Subscriber])
			if !ok {
				return newPositionalTypeErrorForGoObj("pubsub_sub_listen", 1, "*Subscriber", args[0])
			}
			return sub.Value.PollMessage()
		},
		help: helpStrArgs{
			explanation: "`pubsub_sub_listen` is used when receiving on a subscribed topic for the kv",
			signature:   "pubsub_sub_listen(arg: {t: 'sub', v: _}) -> any",
			errors:      "InvalidArgCount,PositionalType",
			example:     "pubsub_sub_listen({t: 'sub', v: _}) => any",
		},
	},
	{
		Name: "_get_subscriber_count",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 0 {
				return newInvalidArgCountError("get_subscriber_count", len(args), 0, "or 1")
			}
			if len(args) == 0 {
				// Get total count of subscribers
				return NewInteger(int64(PubSubBroker.GetTotalSubscribers()))
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("get_subscriber_count", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			return NewInteger(int64(PubSubBroker.GetNumSubscribersForTopic(topic)))
		},
		help: helpStrArgs{
			explanation: "`get_subscriber_count` returns the number of subscribers for a topic, if there is no topic passed in the total subscribers are returned",
			signature:   "get_subscriber_count(arg: str|none) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "get_subscriber_count('TOPIC') => 1",
		},
	},
	{
		Name: "_kv_put",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("kv_put", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("kv_put", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			hashedKey := HashObject(args[1])
			hk := HashKey{Type: args[1].Type(), Value: hashedKey}
			for {
				entry, _ := KVMap.LoadOrStore(topic, &kvTopic{m: &Map{Pairs: NewPairsMap()}})
				entry.mu.Lock()
				cur, ok := KVMap.Load(topic)
				if !ok || cur != entry {
					entry.mu.Unlock()
					continue
				}
				entry.m.Pairs.Set(hk, MapPair{
					Key:   args[1],
					Value: args[2],
				})
				entry.mu.Unlock()
				return NULL
			}
		},
		help: helpStrArgs{
			explanation: "`kv_put` puts a value into the kv for a specific topic and key",
			signature:   "kv_put(topic: str, key: any, val: any) -> null",
			errors:      "InvalidArgCount,PositionalType",
			example:     "kv_put('TOPIC', 1, 3) => null",
		},
	},
	{
		Name: "_kv_get",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("kv_get", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("kv_get", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			entry, ok := KVMap.Load(topic)
			if !ok {
				return NULL
			}
			entry.mu.RLock()
			cur, ok := KVMap.Load(topic)
			if !ok || cur != entry {
				entry.mu.RUnlock()
				return NULL
			}
			hashedKey := HashObject(args[1])
			hk := HashKey{Type: args[1].Type(), Value: hashedKey}
			val, ok := entry.m.Pairs.Get(hk)
			entry.mu.RUnlock()
			if !ok {
				// Return NULL if the key doesnt exist on the map at the topic
				return NULL
			}
			return val.Value
		},
		help: helpStrArgs{
			explanation: "`kv_get` gets a value from the kv for a specific topic and key",
			signature:   "kv_get(topic: str, key: any) -> any",
			errors:      "InvalidArgCount,PositionalType",
			example:     "kv_get('TOPIC', 1) => 3",
		}},
	{
		Name: "_kv_delete",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("kv_delete", len(args), 1, "or 2")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("kv_delete", 1, STRING_OBJ, args[0].Type())
			}
			topic := args[0].(*Stringo).Value
			if len(args) == 1 {
				entry, ok := KVMap.Load(topic)
				if !ok {
					return NULL
				}
				entry.mu.Lock()
				cur, ok := KVMap.Load(topic)
				if ok && cur == entry {
					KVMap.Delete(topic)
				}
				entry.mu.Unlock()
				return NULL
			} else {
				entry, ok := KVMap.Load(topic)
				if !ok {
					return NULL
				}
				entry.mu.Lock()
				cur, ok := KVMap.Load(topic)
				if !ok || cur != entry {
					entry.mu.Unlock()
					return NULL
				}
				hashedKey := HashObject(args[1])
				hk := HashKey{Type: args[1].Type(), Value: hashedKey}
				entry.m.Pairs.Delete(hk)
				entry.mu.Unlock()
				return NULL
			}
		},
		help: helpStrArgs{
			explanation: "`kv_delete` deletes a value from the kv for a specific topic and key, if there is no key the topic is removed",
			signature:   "kv_delete(topic: str, key: any|none) -> null",
			errors:      "InvalidArgCount,PositionalType",
			example:     "kv_delete('TOPIC', 1) => null",
		}},
	{
		Name: "_new_uuid",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("new_uuid", len(args), 0, "")
			}
			return &Stringo{Value: uuid.NewString()}
		},
		help: helpStrArgs{
			explanation: "`new_uuid` returns a new random UUID STRING",
			signature:   "new_uuid() -> str",
			errors:      "InvalidArgCount",
			example:     "new_uuid() => 'a38dc5fa-7f18-4e1c-8a70-f8d343109708'",
		},
	},
	// This is straight out of golang's example for runtime/metrics https://pkg.go.dev/runtime/metrics
	{
		Name: "_go_metrics",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("go_metrics", len(args), 0, "")
			}
			var out bytes.Buffer
			// Get descriptions for all supported metrics.
			descs := metrics.All()

			// Create a sample for each metric.
			samples := make([]metrics.Sample, len(descs))
			for i := range samples {
				samples[i].Name = descs[i].Name
			}

			// Sample the metrics. Re-use the samples slice if you can!
			metrics.Read(samples)

			// Iterate over all results.
			for _, sample := range samples {
				// Pull out the name and value.
				name, value := sample.Name, sample.Value

				// Handle each sample.
				switch value.Kind() {
				case metrics.KindUint64:
					fmt.Fprintf(&out, "%s: %d\n", name, value.Uint64())
				case metrics.KindFloat64:
					fmt.Fprintf(&out, "%s: %f\n", name, value.Float64())
				case metrics.KindFloat64Histogram:
					// The histogram may be quite large, so let's just pull out
					// a crude estimate for the median for the sake of this example.
					fmt.Fprintf(&out, "%s: %f\n", name, medianBucket(value.Float64Histogram()))
				case metrics.KindBad:
					// This should never happen because all metrics are supported
					// by construction, but report it instead of taking the
					// process down if the runtime ever disagrees.
					fmt.Fprintf(&out, "%s: bad metric Kind\n", name)
				default:
					// This may happen as new metrics get added.
					//
					// The safest thing to do here is to simply log it somewhere
					// as something to look into, but ignore it for now.
					// In the worst case, you might temporarily miss out on a new metric.
					fmt.Fprintf(&out, "%s: unexpected metric Kind: %v\n", name, value.Kind())
				}
			}
			return &Stringo{Value: out.String()}
		},
		help: helpStrArgs{
			explanation: "`go_metrics` returns the STRING version of the golang runtime metrics",
			signature:   "go_metrics() -> str",
			errors:      "InvalidArgCount",
			example:     "go_metrics() => str",
		},
	},
	{
		Name: "get_os",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("get_os", len(args), 0, "")
			}
			return &Stringo{Value: runtime.GOOS}
		},
		help: helpStrArgs{
			explanation: "`get_os` returns the STRING GOOS of the runtime",
			signature:   "get_os() -> str",
			errors:      "InvalidArgCount",
			example:     "get_os() => windows",
		},
	},
	{
		Name: "get_arch",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("get_arch", len(args), 0, "")
			}
			return &Stringo{Value: runtime.GOARCH}
		},
		help: helpStrArgs{
			explanation: "`get_arch` returns the STRING GOARCH of the runtime",
			signature:   "get_arch() -> str",
			errors:      "InvalidArgCount",
			example:     "get_arch() => amd64",
		},
	},
	{
		Name: "_gc",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("gc", len(args), 0, "")
			}
			runtime.GC()
			return NULL
		},
		help: helpStrArgs{
			explanation: "`gc` calls the golang garbage collector",
			signature:   "gc() -> null",
			errors:      "InvalidArgCount",
			example:     "gc() => null",
		},
	},
	{
		Name: "_version",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("version", len(args), 0, "")
			}
			return &Stringo{Value: fmt.Sprintf("%s-%s", runtime.Version(), consts.VERSION)}
		},
		help: helpStrArgs{
			explanation: "`version` returns the golang version and blue version hyphenated",
			signature:   "version() -> str",
			errors:      "InvalidArgCount",
			example:     "version() => go1.21.5-0.1.16-684f398-windows/amd64",
		},
	},
	{
		Name: "_num_cpu",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("num_cpu", len(args), 0, "")
			}
			return NewInteger(int64(runtime.NumCPU()))
		},
		help: helpStrArgs{
			explanation: "`num_cpu` returns the number of cpus available to the blue process",
			signature:   "num_cpu() -> int",
			errors:      "InvalidArgCount",
			example:     "num_cpu() => 12",
		},
	},
	{
		Name: "_num_process",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("num_process", len(args), 0, "")
			}
			return NewInteger(int64(runtime.NumGoroutine()))
		},
		help: helpStrArgs{
			explanation: "`num_process` returns the number of processes used by the runtime",
			signature:   "num_process() -> int",
			errors:      "InvalidArgCount",
			example:     "num_process() => 6",
		},
	},
	{
		Name: "_num_max_cpu",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("num_max_cpu", len(args), 0, "")
			}
			return NewInteger(int64(runtime.GOMAXPROCS(-1)))
		},
		help: helpStrArgs{
			explanation: "`num_max_cpu` returns the max number of cpus available to the runtime",
			signature:   "num_max_cpu() -> int",
			errors:      "InvalidArgCount",
			example:     "num_max_cpu() => 12",
		},
	},
	{
		Name: "_num_os_thread",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("num_os_thread", len(args), 0, "")
			}
			return NewInteger(int64(pprof.Lookup("threadcreate").Count()))
		},
		help: helpStrArgs{
			explanation: "`num_os_thread` returns the number of os threads being used by the runtime",
			signature:   "num_os_thread() -> int",
			errors:      "InvalidArgCount",
			example:     "num_os_thread() => 15",
		},
	},
	{
		Name: "_set_max_cpu",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("set_max_cpu", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("set_max_cpu", 1, INTEGER_OBJ, args[0].Type())
			}
			i := int(args[0].(*Integer).Value)
			return NewInteger(int64(runtime.GOMAXPROCS(i)))
		},
		help: helpStrArgs{
			explanation: "`set_max_cpu` sets the max number of cpus for the runtime and returns the previous setting. if arg < 1 => defaults to current number of cpus",
			signature:   "set_max_cpu(arg: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set_max_cpu(3) => 6",
		},
	},
	{
		Name: "_set_gc_percent",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("set_gc_percent", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("set_gc_percent", 1, INTEGER_OBJ, args[0].Type())
			}
			i := int(args[0].(*Integer).Value)
			return NewInteger(int64(debug.SetGCPercent(i)))
		},
		help: helpStrArgs{
			explanation: "`set_gc_percent` sets the gc target percentage and returns the previous setting. a lower setting essentially limits the memory, 100 is default, and negative numbers turn gc off",
			signature:   "set_gc_percent(arg: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set_gc_percent(30) => 100",
		},
	},
	{
		Name: "_get_mem_stats",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("get_mem_stats", len(args), 0, "")
			}
			formatBytes := func(val uint64) string {
				units := []string{" bytes", "KB", "MB", "GB", "TB", "PB"}
				var i int
				var target uint64
				for i = range units {
					target = 1 << uint(10*(i+1))
					if val < target {
						break
					}
				}
				if i > 0 {
					return fmt.Sprintf("%0.2f%s (%d bytes)", float64(val)/(float64(target)/1024), units[i], val)
				}
				return fmt.Sprintf("%d bytes", val)
			}
			var s runtime.MemStats
			runtime.ReadMemStats(&s)
			m := NewMapWithSize(30)
			m.SetStrKey("alloc", &Stringo{Value: formatBytes(s.Alloc)})
			m.SetStrKey("total-alloc", &Stringo{Value: formatBytes(s.TotalAlloc)})
			m.SetStrKey("sys", &Stringo{Value: formatBytes(s.Sys)})
			m.SetStrKey("lookups", &UInteger{Value: s.Lookups})
			m.SetStrKey("mallocs", &UInteger{Value: s.Mallocs})
			m.SetStrKey("frees", &UInteger{Value: s.Frees})
			m.SetStrKey("heap-alloc", &Stringo{Value: formatBytes(s.HeapAlloc)})
			m.SetStrKey("heap-sys", &Stringo{Value: formatBytes(s.HeapSys)})
			m.SetStrKey("heap-idle", &Stringo{Value: formatBytes(s.HeapIdle)})
			m.SetStrKey("heap-in-use", &Stringo{Value: formatBytes(s.HeapInuse)})
			m.SetStrKey("heap-released", &Stringo{Value: formatBytes(s.HeapReleased)})
			m.SetStrKey("heap-objects", &UInteger{Value: s.HeapObjects})
			m.SetStrKey("stack-in-use", &Stringo{Value: formatBytes(s.StackInuse)})
			m.SetStrKey("stack-sys", &Stringo{Value: formatBytes(s.StackSys)})
			m.SetStrKey("stack-mspan-inuse", &Stringo{Value: formatBytes(s.MSpanInuse)})
			m.SetStrKey("stack-mspan-sys", &Stringo{Value: formatBytes(s.MSpanSys)})
			m.SetStrKey("stack-mcache-inuse", &Stringo{Value: formatBytes(s.MCacheInuse)})
			m.SetStrKey("stack-mcache-sys", &Stringo{Value: formatBytes(s.MCacheSys)})
			m.SetStrKey("other-sys", &Stringo{Value: formatBytes(s.OtherSys)})
			m.SetStrKey("gc-sys", &Stringo{Value: formatBytes(s.GCSys)})
			m.SetStrKey("next-gc: when heap-alloc >=", &Stringo{Value: formatBytes(s.NextGC)})
			lastGC := "-"
			if s.LastGC != 0 {
				lastGC = fmt.Sprint(time.Unix(0, int64(s.LastGC)))
			}
			m.SetStrKey("last-gc", &Stringo{Value: lastGC})
			m.SetStrKey("gc-pause-total", &Stringo{Value: time.Duration(s.PauseTotalNs).String()})
			m.SetStrKey("gc-pause", &UInteger{Value: s.PauseNs[(s.NumGC+255)%256]})
			m.SetStrKey("gc-pause-end", &UInteger{Value: s.PauseEnd[(s.NumGC+255)%256]})
			m.SetStrKey("num-gc", &UInteger{Value: uint64(s.NumGC)})
			m.SetStrKey("num-forced-gc", &UInteger{Value: uint64(s.NumForcedGC)})
			m.SetStrKey("gc-cpu-fraction", &Float{Value: s.GCCPUFraction})
			m.SetStrKey("enable-gc", nativeToBooleanObject(s.EnableGC))
			m.SetStrKey("debug-gc", nativeToBooleanObject(s.DebugGC))
			return m
		},
		help: helpStrArgs{
			explanation: "`get_mem_stats` returns the runtime memory stats",
			signature:   "get_mem_stats() -> map[str]any",
			errors:      "InvalidArgCount",
			example:     "get_mem_stats() => object (all mem stats)",
		},
	},
	{
		Name: "_get_stack_trace",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("get_stack_trace", len(args), 0, "")
			}
			return &Stringo{Value: string(debug.Stack())}
		},
		help: helpStrArgs{
			explanation: "`get_stack_trace` returns the runtime current stack trace",
			signature:   "get_stack_trace() -> str",
			errors:      "InvalidArgCount",
			example:     "get_stack_trace() => str",
		},
	},
	{
		Name: "_free_os_mem",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("free_os_mem", len(args), 0, "")
			}
			debug.FreeOSMemory()
			return NULL
		},
		help: helpStrArgs{
			explanation: "`free_os_mem` runs gc and returns memory to the os (this happens in background task regardless)",
			signature:   "free_os_mem() -> null",
			errors:      "InvalidArgCount",
			example:     "free_os_mem() => null",
		},
	},
	{
		Name: "_print_stack_trace",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("print_stack_trace", len(args), 0, "")
			}
			debug.PrintStack()
			return NULL
		},
		help: helpStrArgs{
			explanation: "`print_stack_trace` prints the current stack trace to stderr",
			signature:   "print_stack_trace() -> null",
			errors:      "InvalidArgCount",
			example:     "print_stack_trace() => null",
		},
	},
	{
		Name: "_set_max_stack",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("set_max_stack", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("set_max_stack", 1, INTEGER_OBJ, args[0].Type())
			}
			i := int(args[0].(*Integer).Value)
			return NewInteger(int64(debug.SetMaxStack(i)))
		},
		help: helpStrArgs{
			explanation: "`set_max_stack` sets the max amount of memory that can be used by blue process, only limiting future stack sizes and returning previous setting",
			signature:   "set_max_stack(arg: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set_max_stack(12*1024*1024) => 1073741824",
		},
	},
	{
		Name: "_set_max_threads",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("set_max_threads", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("set_max_threads", 1, INTEGER_OBJ, args[0].Type())
			}
			i := int(args[0].(*Integer).Value)
			return NewInteger(int64(debug.SetMaxThreads(i)))
		},
		help: helpStrArgs{
			explanation: "`set_max_threads` sets the max number of os threads the program can use and returns the previous setting",
			signature:   "set_max_threads(arg: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set_max_threads(20) => 1000",
		},
	},
	{
		Name: "_set_mem_limit",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("set_mem_limit", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("set_mem_limit", 1, INTEGER_OBJ, args[0].Type())
			}
			i := args[0].(*Integer).Value
			return NewInteger(debug.SetMemoryLimit(i))
		},
		help: helpStrArgs{
			explanation: "`set_mem_limit` sets the soft max memory limit of the program, returning the previous setting, a negative limit retuns the current setting",
			signature:   "set_mem_limit(arg: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "set_mem_limit(12*1024*1024*1024*1024) => 2**64-1",
		},
	},
	{
		Name: "re",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("re", len(args), 1, "or 2")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("re", 1, STRING_OBJ, args[0].Type())
			}
			flags := ""
			if len(args) == 2 {
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("re", 2, STRING_OBJ, args[1].Type())
				}
				flags = args[1].(*Stringo).Value
			}
			s := args[0].(*Stringo).Value
			re, normalizedFlags, err := compileRegexCachedFlags(s, flags)
			if err != nil {
				return newError("`re` error: %s", err.Error())
			}
			return &Regex{Value: re, Pattern: s, Flags: normalizedFlags}
		},
		help: helpStrArgs{
			explanation: "`re` returns a regex object for the given pattern string and optional flags (i: case-insensitive, g: global, m: multi-line, s: dot matches newline, U: ungreedy)",
			signature:   "re(pattern: str, flags: str='') -> regex",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "re('abc', 'i') => r/abc/i",
		},
	},
	{
		Name: "to_list",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_list", len(args), 1, "")
			}
			switch args[0].Type() {
			case SET_OBJ:
				s := args[0].(*Set).Elements
				newElems := []Object{}
				for _, k := range s.Keys {
					if obj, ok := s.Get(k); ok {
						newElems = append(newElems, obj.Value)
					}
				}
				return &List{Elements: newElems}
			case TENSOR_OBJ:
				return args[0].(*Tensor).ToList()
			default:
				return newPositionalTypeError("to_list", 1, "set[any] or tensor", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`to_list` returns a list from the given set, or the nested values of a tensor",
			signature:   "to_list(arg: set[any]|tensor) -> list[any]|float|int|bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_list({1,2,3}) => [1,2,3]",
		},
	},
	{
		Name: "_abs_path",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("abs_path", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("abs_path", 1, STRING_OBJ, args[0].Type())
			}
			// TODO: Fix so this works with embedded files?
			fpath := filepath.FromSlash(args[0].(*Stringo).Value)
			path, err := filepath.Abs(fpath)
			if err != nil {
				return newError("`abs_path` error: %s", err.Error())
			}
			return &Stringo{Value: filepath.ToSlash(path)}
		},
		help: helpStrArgs{
			explanation: "`abs_path` returns the absolute path of the given filepath",
			signature:   "abs_path(arg: str) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "abs_path('some_file.txt') => '/the/path/to/some_file.txt'",
		},
	},
	{
		Name: "fmt",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("fmt", len(args), 2, "")
			}
			val, err := anyBlueObjectToGoObject(args[0])
			if err != nil {
				// Escape to just using value as string
				val = args[0].Inspect()
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("fmt", 2, STRING_OBJ, args[1].Type())
			}
			fmtString := args[1].(*Stringo).Value
			return &Stringo{Value: fmt.Sprintf(fmtString, val)}
		},
		help: helpStrArgs{
			explanation: "`fmt` returns the formatted version of the given INTEGER",
			signature:   "fmt(arg: int, fmtStr: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "fmt(3, '%04b') => '0011'",
		},
	},
	{
		Name: "save",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("save", len(args), 1, "")
			}
			bs, err := args[0].Encode()
			if err != nil {
				return newError("`save` error: %s", err.Error())
			}
			return &Bytes{Value: bs}
		},
		help: helpStrArgs{
			explanation: "`save` returns the bytes of the encoded object",
			signature:   "save(arg: any) -> bytes",
			errors:      "InvalidArgCount,CustomError",
			example:     "save(1234) => '82001904d2'",
		},
	},
	{
		Name: "__hash",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("__hash", len(args), 1, "")
			}
			return &UInteger{Value: HashObject(args[0])}
		},
		HelpStr: "__hash returns the internal hash of an object",
	},
	{
		Name: "startswith",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("startswith", len(args), 2, "")
			}
			arg0, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("startswith", 1, STRING_OBJ, args[0].Type())
			}
			arg1, ok := args[1].(*Stringo)
			if !ok {
				return newPositionalTypeError("startswith", 2, STRING_OBJ, args[1].Type())
			}
			return nativeToBooleanObject(strings.HasPrefix(arg0.Value, arg1.Value))
		},
		help: helpStrArgs{
			explanation: "`startswith` returns a BOOLEAN if the given STRING starts with the prefix STRING",
			signature:   "startswith(arg: str, prefix: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "startswith('Hello', 'Hell') => true",
		},
	},
	{
		Name: "endswith",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("endswith", len(args), 2, "")
			}
			arg0, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("endswith", 1, STRING_OBJ, args[0].Type())
			}
			arg1, ok := args[1].(*Stringo)
			if !ok {
				return newPositionalTypeError("endswith", 2, STRING_OBJ, args[1].Type())
			}
			return nativeToBooleanObject(strings.HasSuffix(arg0.Value, arg1.Value))
		},
		help: helpStrArgs{
			explanation: "`endswith` returns a BOOLEAN if the given STRING ends with the suffix STRING",
			signature:   "endswith(arg: str, suffix: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "endswith('Hello', 'o') => true",
		},
	},
	{
		Name: "_split",
		Fun: func(args ...Object) Object {
			err := checkArgCount("split", 3, args)
			if err != nil {
				return err
			}
			err = checkArgType("split", 1, STRING_OBJ, args)
			if err != nil {
				return err
			}
			if args[1].Type() != STRING_OBJ && args[1].Type() != REGEX_OBJ {
				return newPositionalTypeError("split", 2, "STRING or REGEX", args[1].Type())
			}
			err = checkArgType("split", 3, INTEGER_OBJ, args)
			if err != nil {
				return err
			}
			s := args[0].(*Stringo).Value
			n := int(args[2].(*Integer).Value)
			if n != -1 && n != 0 {
				// Make it work more like python
				// for n=2, split 2 times, not _at most_ 2 times
				n++
			}
			var strList []string
			if args[1].Type() == STRING_OBJ {
				sep := args[1].(*Stringo).Value
				strList = strings.SplitN(s, sep, n)
			} else {
				sep := args[1].(*Regex).Value
				strList = sep.Split(s, n)
			}
			return &List{Elements: createStringList(strList)}
		},
		help: helpStrArgs{
			explanation: "`split` returns a LIST of STRINGs based on a STRING separator, n is the number of times to split (-1 all)",
			signature:   "split(arg: str, sep: str|regex=' ', n: int=-1) -> list[str]",
			errors:      "InvalidArgCount,PositionalType",
			example:     "split('Hello', '') => ['H','e','l','l','o']",
		},
	},
	{
		Name: "_replace",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("replace", len(args), 3, "")
			}
			arg0, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("replace", 1, STRING_OBJ, args[0].Type())
			}
			arg1, ok := args[1].(*Stringo)
			if !ok {
				return newPositionalTypeError("replace", 2, STRING_OBJ, args[1].Type())
			}
			arg2, ok := args[2].(*Stringo)
			if !ok {
				return newPositionalTypeError("replace", 3, STRING_OBJ, args[2].Type())
			}
			replacedString := strings.ReplaceAll(arg0.Value, arg1.Value, arg2.Value)
			return &Stringo{Value: replacedString}
		},
		help: helpStrArgs{
			explanation: "`replace` will return a STRING with all occurrences of the given replacer STRING replaced by the next given STRING",
			signature:   "replace(arg: str, replacer: str, replaced: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "replace('Hello', 'l', 'X') => 'HeXXo'",
		},
	},
	{
		Name: "_replace_regex",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("replace_regex", len(args), 3, "")
			}
			arg0, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("replace_regex", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ && args[1].Type() != REGEX_OBJ {
				return newPositionalTypeError("replace_regex", 2, STRING_OBJ+" or REGEX", args[1].Type())
			}
			var re *regexp.Regexp
			if args[1].Type() == STRING_OBJ {
				re1, err := compileRegexCached(args[1].(*Stringo).Value)
				if err != nil {
					return newError("`replace_regex` error: %s", err.Error())
				}
				re = re1
			} else {
				re = args[1].(*Regex).Value
			}
			arg2, ok := args[2].(*Stringo)
			if !ok {
				return newPositionalTypeError("replace_regex", 3, STRING_OBJ, args[2].Type())
			}
			return &Stringo{Value: re.ReplaceAllString(arg0.Value, arg2.Value)}
		},
		help: helpStrArgs{
			explanation: "`replace_regex` will return a STRING with all occurrences of the given replacer REGEX STRING replaced by the next given STRING",
			signature:   "replace_regex(arg: str, replacer: str, replaced: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "replace_regex('Hello', 'l', 'X') => 'HeXXo'",
		},
	},
	{
		Name: "strip",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("strip", len(args), 1, "or 2")
			}
			if len(args) == 1 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("strip", 1, STRING_OBJ, args[0].Type())
				}
				str := strings.TrimSpace(arg0.Value)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			if len(args) == 2 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("strip", 1, STRING_OBJ, args[0].Type())
				}
				arg1, ok := args[1].(*Stringo)
				if !ok {
					return newPositionalTypeError("strip", 2, STRING_OBJ, args[1].Type())
				}
				str := strings.Trim(arg0.Value, arg1.Value)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`strip` will return a STRING with the given cutset STRING removed",
			signature:   "strip(arg: str, cutset: str='') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "strip(' Hello ') => 'Hello'",
		},
	},
	{
		Name: "lstrip",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("lstrip", len(args), 1, "or 2")
			}
			if len(args) == 1 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("lstrip", 1, STRING_OBJ, args[0].Type())
				}
				str := strings.TrimLeftFunc(arg0.Value, unicode.IsSpace)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			if len(args) == 2 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("lstrip", 1, STRING_OBJ, args[0].Type())
				}
				arg1, ok := args[1].(*Stringo)
				if !ok {
					return newPositionalTypeError("lstrip", 2, STRING_OBJ, args[1].Type())
				}
				str := strings.TrimLeft(arg0.Value, arg1.Value)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`lstrip` returns a STRING with the given character stripped from the left side",
			signature:   "lstrip(s: str, chr: str=' ') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "lstrip(' Hello') => 'Hello'",
		},
	},
	{
		Name: "rstrip",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("rstrip", len(args), 1, "or 2")
			}
			if len(args) == 1 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("rstrip", 1, STRING_OBJ, args[0].Type())
				}
				str := strings.TrimRightFunc(arg0.Value, unicode.IsSpace)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			if len(args) == 2 {
				arg0, ok := args[0].(*Stringo)
				if !ok {
					return newPositionalTypeError("rstrip", 1, STRING_OBJ, args[0].Type())
				}
				arg1, ok := args[1].(*Stringo)
				if !ok {
					return newPositionalTypeError("rstrip", 2, STRING_OBJ, args[1].Type())
				}
				str := strings.TrimRight(arg0.Value, arg1.Value)
				return &Stringo{Value: cloneTrimmed(arg0.Value, str)}
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`rstrip` returns a STRING with the given character stripped from the right side",
			signature:   "rstrip(s: str, chr: str=' ') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "rstrip('Hello ') => 'Hello'",
		},
	},
	{
		Name: "to_json",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_json", len(args), 1, "")
			}
			if isError(args[0]) {
				return args[0]
			}
			return blueObjToJsonObject(args[0])
		},
		help: helpStrArgs{
			explanation: "`to_json` will return the JSON STRING of the given MAP",
			signature:   "to_json(arg: map[str:any]) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "to_json({'x': 123}) => '{\"x\":123}'",
		},
	},
	{
		Name: "to_upper",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_upper", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_upper", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return &Stringo{Value: strings.ToUpper(s)}
		},
		help: helpStrArgs{
			explanation: "`to_upper` returns the uppercase version of the given STRING",
			signature:   "to_upper(arg: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_upper('Hello') => 'HELLO'",
		},
	},
	{
		Name: "to_lower",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_lower", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_lower", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return &Stringo{Value: strings.ToLower(s)}
		},
		help: helpStrArgs{
			explanation: "`to_lower` returns the lowercase version of the given STRING",
			signature:   "to_lower(arg: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_lower('Hello') => 'hello'",
		},
	},
	{
		Name: "join",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("join", len(args), 2, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("join", 1, LIST_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("join", 2, STRING_OBJ, args[1].Type())
			}
			joiner := args[1].(*Stringo).Value
			elements := args[0].(*List).Elements
			total := 0
			for _, e := range elements {
				if e.Type() != STRING_OBJ {
					return newError("found a type that was not a STRING in `join`. found=%s", e.Type())
				}
				total += len(e.(*Stringo).Value)
			}
			if len(elements) > 1 {
				total += len(joiner) * (len(elements) - 1)
			}
			var b strings.Builder
			b.Grow(total)
			for i, e := range elements {
				if i > 0 {
					b.WriteString(joiner)
				}
				b.WriteString(e.(*Stringo).Value)
			}
			return &Stringo{Value: b.String()}
		},
		help: helpStrArgs{
			explanation: "`join` returns a STRING joined by the given joiner STRING for a list of STRINGs",
			signature:   "join(arg: list[str], joiner: str) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "join(['H','e','l','l','o'], ' ') => 'H e l l o'",
		},
	},
	{
		Name: "_substr",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("substr", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("substr", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("substr", 2, INTEGER_OBJ, args[1].Type())
			}
			if args[2].Type() != INTEGER_OBJ {
				return newPositionalTypeError("substr", 3, INTEGER_OBJ, args[2].Type())
			}
			s := args[0].(*Stringo).Value
			start := args[1].(*Integer).Value
			end := args[2].(*Integer).Value
			if end == -1 {
				end = int64(len(s))
			}
			return &Stringo{Value: strings.Clone(s[start:end])}
		},
		help: helpStrArgs{
			explanation: "`substr` returns the STRING from start INTEGER to end INTEGER",
			signature:   "substr(arg: str, start: int=0, end: int=-1) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "substr('Hello', 1, 3) => 'el'",
		},
	},
	{
		Name: "index_of",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("index_of", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("index_of", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("index_of", 2, STRING_OBJ, args[1].Type())
			}
			s := args[0].(*Stringo).Value
			subs := args[1].(*Stringo).Value
			return NewInteger(int64(strings.Index(s, subs)))
		},
		help: helpStrArgs{
			explanation: "`index_of` returns the INTEGER index of the given STRING substring",
			signature:   "index_of(arg: str, substr: str) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "index_of('Hello', 'ell') => 1",
		},
	},
	{
		Name: "_center",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("center", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("center", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("center", 2, INTEGER_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("center", 3, STRING_OBJ, args[2].Type())
			}
			s := args[0].(*Stringo).Value
			length := int(args[1].(*Integer).Value)
			pad := args[2].(*Stringo).Value
			return &Stringo{Value: xstrings.Center(s, length, pad)}
		},
		help: helpStrArgs{
			explanation: "`center` returns a STRING centered given the length and pad character",
			signature:   "center(s: str, length: int, pad: str=' ') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "center('Hello', 11) => '   Hello   '",
		},
	},
	{
		Name: "_ljust",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("ljust", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("ljust", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("ljust", 2, INTEGER_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("ljust", 3, STRING_OBJ, args[2].Type())
			}
			s := args[0].(*Stringo).Value
			length := int(args[1].(*Integer).Value)
			pad := args[2].(*Stringo).Value
			return &Stringo{Value: xstrings.LeftJustify(s, length, pad)}
		},
		help: helpStrArgs{
			explanation: "`ljust` returns a STRING left justified given the length and pad character",
			signature:   "ljust(s: str, length: int, pad: str=' ') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "ljust('Hello', 10) => 'Hello     '",
		},
	},
	{
		Name: "_rjust",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("rjust", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("rjust", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("rjust", 2, INTEGER_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("rjust", 3, STRING_OBJ, args[2].Type())
			}
			s := args[0].(*Stringo).Value
			length := int(args[1].(*Integer).Value)
			pad := args[2].(*Stringo).Value
			return &Stringo{Value: xstrings.RightJustify(s, length, pad)}
		},
		help: helpStrArgs{
			explanation: "`rjust` returns a STRING right justified given the length and pad character",
			signature:   "rjust(s: str, length: int, pad: str=' ') -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "rjust('Hello', 10) => '     Hello'",
		},
	},
	{
		Name: "to_title",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_title", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_title", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			titleS := util.ToTitleCase(s)
			return &Stringo{Value: titleS}
		},
		help: helpStrArgs{
			explanation: "`to_title` returns a STRING title cased",
			signature:   "to_title(s: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_title('hello world') => 'Hello World'",
		},
	},
	{
		Name: "to_kebab",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_kebab", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_kebab", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return &Stringo{Value: xstrings.ToKebabCase(s)}
		},
		help: helpStrArgs{
			explanation: "`to_kebab` returns a STRING kebab cased",
			signature:   "to_kebab(s: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_kebab('hello world') => 'hello-world'",
		},
	},
	{
		Name: "to_camel",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_camel", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_camel", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return &Stringo{Value: xstrings.ToCamelCase(s)}
		},
		help: helpStrArgs{
			explanation: "`to_camel` returns a STRING camel cased",
			signature:   "to_camel(s: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_camel('hello world') => 'HelloWorld'",
		},
	},
	{
		Name: "to_snake",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("to_snake", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("to_snake", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			return &Stringo{Value: xstrings.ToSnakeCase(s)}
		},
		help: helpStrArgs{
			explanation: "`to_snake` returns a STRING snake cased",
			signature:   "to_snake(s: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_snake('hello world') => 'hello_world'",
		},
	},
	{
		Name: "matches",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("matches", len(args), 2, "")
			}
			if args[0].Type() != STRING_OBJ && args[0].Type() != REGEX_OBJ {
				return newPositionalTypeError("matches", 1, STRING_OBJ+" or REGEX", args[0].Type())
			}
			if args[0].Type() == REGEX_OBJ {
				if args[1].Type() != STRING_OBJ {
					return newPositionalTypeError("matches", 2, STRING_OBJ, args[1].Type())
				}
				re := args[0].(*Regex).Value
				str := args[1].(*Stringo).Value
				return nativeToBooleanObject(re.MatchString(str))
			}
			arg0, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("matches", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() == STRING_OBJ {
				arg1, ok := args[1].(*Stringo)
				if !ok {
					return newPositionalTypeError("matches", 2, STRING_OBJ, args[1].Type())
				}
				re, err := compileRegexCached(arg1.Value)
				if err != nil {
					return newError("`matches` error: %s", err.Error())
				}
				return nativeToBooleanObject(re.MatchString(arg0.Value))
			}
			if args[1].Type() != REGEX_OBJ {
				return newPositionalTypeError("matches", 2, REGEX_OBJ, args[1].Type())
			}
			re := args[1].(*Regex).Value
			return nativeToBooleanObject(re.MatchString(arg0.Value))
		},
		help: helpStrArgs{
			explanation: "`matches` returns true if the regex matches the string (on the left or right)",
			signature:   "matches(arg0: str|regex, arg1: str|regex) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "matches('hello', re('hello')) => true  ||  matches(/hello/, 'hello') => true",
		},
	},
	{
		Name: "_to_fixed",
		Fun: func(args ...Object) Object {
			err := checkArgCount("to_fixed", 2, args)
			if err != nil {
				return err
			}
			err = checkArgType("to_fixed", 1, FLOAT_OBJ, args)
			if err != nil {
				return err
			}
			err = checkArgType("to_fixed", 2, INTEGER_OBJ, args)
			if err != nil {
				return err
			}
			n := args[0].(*Float).Value
			dp := int(args[1].(*Integer).Value)
			return &Stringo{Value: strconv.FormatFloat(n, 'f', dp, 64)}
		},
		help: helpStrArgs{
			explanation: "`to_fixed` returns a float converted to string with fixed number of decimal places. n is converted to float",
			signature:   "to_fixed(n: float, dp: int=0) -> str",
			errors:      "InvalidArgCount",
			example:     "to_fixed(1.234) => '1.23'",
		},
	},
	{
		Name: "contains",
		Fun: func(args ...Object) Object {
			err := checkArgCount("contains", 2, args)
			if err != nil {
				return err
			}
			err = checkArgType("contains", 1, STRING_OBJ, args)
			if err != nil {
				return err
			}
			err = checkArgType("contains", 2, STRING_OBJ, args)
			if err != nil {
				return err
			}
			return nativeToBooleanObject(strings.Contains(args[0].(*Stringo).Value, args[1].(*Stringo).Value))
		},
		help: helpStrArgs{
			explanation: "`contains` returns a true if haystack contains needle",
			signature:   "contains(haystack: str, needle: str) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "contains('hello world', 'hello') => true",
		},
	},
	{Name: "to_num", Fun: nil, help: helpStrArgs{
		explanation: "`to_num` returns the NUM value of the given STRING (int, uint, float, bigint, bigfloat)",
		signature:   "to_num(arg: str) -> num",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "to_num('1') => 1",
	}},
	{Name: "_sort", Fun: nil, help: helpStrArgs{
		explanation: "`sort` returns a sorted copy of a list, map, set, struct, or string, sorting lists, sets, and strings by value, maps by key, and structs by field name unless key functions are provided; booleans and nulls are also sortable, with null sorting last",
		signature:   "sort(arg: list[any]|map[any:any]|set[any]|struct|str, reverse: bool=false, key: null|fun(e: any)=>int|float|str|bool|null=null) -> list[any]|map[any:any]|set[any]|struct|str (sorted)",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "sort(['c','b','a']) => ['a','b','c']",
	}},
	{Name: "_sorted", Fun: nil, help: helpStrArgs{
		explanation: "`sorted` sorts the given list, map, set, struct, or string in place, sorting lists, sets, and strings by value, maps by key, and structs by field name unless key functions are provided; booleans and nulls are also sortable, with null sorting last",
		signature:   "sorted(arg: list[any]|map[any:any]|set[any]|struct|str, reverse: bool=false, key: null|fun(e: any)=>int|float|str|bool|null=null) -> null",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "sorted(['c','b','a']) => null => side effect ['a','b','c']",
	}},
	{Name: "all", Fun: nil, help: helpStrArgs{
		explanation: "`all` returns the true if all the elements in the list return true for the given function",
		signature:   "all(arg: list[any], f: fun(e: any)=>bool) -> bool",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "all([1,2,3], |e| => e > 0) => true",
	}},
	{Name: "any", Fun: nil, help: helpStrArgs{
		explanation: "`any` returns the true if any of the elements in the list return true for the given function",
		signature:   "any(arg: list[any], f: fun(e: any)=>bool) -> bool",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "any([1,2,3], |e| => e > 0) => true",
	}},
	{Name: "map", Fun: nil, help: helpStrArgs{
		explanation: "`map` returns the a new list with the given function mapped to each element",
		signature:   "map(arg: list[any], f: fun(e: any)=>any) -> list[any]",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "map([1,2,3], |e| => e + 1) => [2,3,4]",
	}},
	{Name: "filter", Fun: nil, help: helpStrArgs{
		explanation: "`filter` returns the a new list with the elements that return true on the given function",
		signature:   "filter(arg: list[any], f: fun(e: any)=>bool|any) -> list[any]",
		errors:      "InvalidArgCount,PositionalType,CustomError",
		example:     "filter([1,2,3], |e| => e > 1) => [2,3]",
	}},
	{Name: "load", Fun: nil, help: helpStrArgs{
		explanation: "`load` returns the object decoded from bytes",
		signature:   "load(arg: bytes) -> any",
		errors:      "InvalidArgCount,PositionalTypeError,CustomError",
		example:     "load('82001904d2'.to_bytes(is_hex=true)) => 1234",
	}},
	{
		Name: "zip",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("zip", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("zip", 1, LIST_OBJ, args[0].Type())
			}
			minL := -1
			lol := args[0].(*List).Elements
			for i, e := range lol {
				if e.Type() != LIST_OBJ {
					return newError("`zip` error: element at index=%d is not LIST. got=%s", i, e.Type())
				}
				curL := len(e.(*List).Elements)
				if minL == -1 {
					minL = curL
					continue
				}
				if curL < minL {
					minL = curL
				}
			}
			if minL == -1 {
				return newError("`zip` error: minimum list length not found")
			}
			lolLen := len(lol)
			containerList := &List{Elements: make([]Object, minL)}
			for i := range minL {
				if containerList.Elements[i] == nil {
					containerList.Elements[i] = &List{Elements: make([]Object, lolLen)}
				}
				for j := range lolLen {
					elem := lol[j].(*List).Elements[i]
					containerList.Elements[i].(*List).Elements[j] = elem
				}
			}
			return containerList
		},
		help: helpStrArgs{
			explanation: "`zip` returns a list of lists (tuples) for the given list of lists paired up by their index",
			signature:   "zip(lol: list[list[any]]) -> list[list[any]]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "zip([[1,2],[3,4]]) => [[1,3],[2,4]]",
		},
	},
	{
		Name: "raw_type",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("raw_type", len(args), 1, "")
			}
			return &Stringo{Value: fmt.Sprintf("%T", args[0])}
		},
		help: helpStrArgs{
			explanation: "`raw_type` returns the raw go type of the object passed in",
			signature:   "raw_type(obj: any) -> str",
			errors:      "InvalidArgCount",
			example:     "raw_type(1) => '*object.Integer'",
		},
	},
	{
		Name: "is_callable",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_callable", len(args), 1, "")
			}
			return nativeToBooleanObject(args[0].Type() == FUNCTION_OBJ || args[0].Type() == CLOSURE || args[0].Type() == BUILTIN_OBJ)
		},
		help: helpStrArgs{
			explanation: "`is_callable` returns true if the object passed in is callable",
			signature:   "is_callable(obj: any) -> bool",
			errors:      "InvalidArgCount",
			example:     "is_callable(1) => false",
		},
	},
	{
		Name: "_send",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("send", len(args), 2, "")
			}
			return sendObject(args[0], args[1])
		},
		help: sendHelp,
	},
	{
		Name: "_recv",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("recv", len(args), 1, "")
			}
			p, ok := args[0].(*Process)
			if !ok {
				return newPositionalTypeError("recv", 1, PROCESS_OBJ, args[0].Type())
			}
			val := <-p.Ch
			if val == nil {
				return newError("`recv` error: process channel was closed")
			}
			return val
		},
		help: recvHelp,
	},
	{
		Name: "reversed",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("reversed", len(args), 1, "")
			}
			switch args[0].Type() {
			case STRING_OBJ:
				s := args[0].(*Stringo)
				return NewString(xstrings.Reverse(s.Value))
			case LIST_OBJ:
				l := args[0].(*List)
				slices.Reverse(l.Elements)
				return l
			case MAP_OBJ:
				m := args[0].(*Map)
				m.Pairs.Reverse()
				return m
			case SET_OBJ:
				s := args[0].(*Set)
				s.Elements.Reverse()
				return s
			case BLUE_STRUCT_OBJ:
				s := args[0].(*BlueStruct)
				s.Fields = slices.Clone(s.Fields)
				slices.Reverse(s.Fields)
				slices.Reverse(s.Values)
				s.fieldIndex.Store(blueStructSchemaForFields(s.Fields))
				return s
			default:
				return newPositionalTypeError("reversed", 1, LIST_OBJ+", STRING, SET, MAP, or STRUCT", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`reversed` reverses a string, list, set, map, or struct in place and returns the collection, except strings which return a reversed copy",
			signature:   "reversed(arg: list[any]|str|set[any]|map[any:any]|struct) -> list[any]|str|set[any]|map[any:any]|struct",
			errors:      "InvalidArgCount,PositionalType",
			example:     "reversed([1,2,3]) => [3,2,1]",
		},
	},
	{
		Name: "find_groups",
		Fun: func(args ...Object) Object {
			re, input, errObj := regexAndInput("find_groups", args)
			if errObj != nil {
				return errObj
			}
			matches := re.FindStringSubmatch(input)
			if matches == nil {
				return NULL
			}
			return &List{Elements: createStringList(matches)}
		},
		help: helpStrArgs{
			explanation: "`find_groups` returns the first regex match and its capture groups as a list, or null when there is no match; accepts (str, regex|str) in either argument order",
			signature:   "find_groups(str_to_search: str, query: str|regex) -> list[str]|null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "find_groups('abc123', r/([a-z]+)([0-9]+)/) => ['abc123', 'abc', '123']",
		},
	},
	{
		Name: "find_all_groups",
		Fun: func(args ...Object) Object {
			re, input, errObj := regexAndInput("find_all_groups", args)
			if errObj != nil {
				return errObj
			}
			matches := re.FindAllStringSubmatch(input, -1)
			results := make([]Object, len(matches))
			for i, match := range matches {
				results[i] = &List{Elements: createStringList(match)}
			}
			return &List{Elements: results}
		},
		help: helpStrArgs{
			explanation: "`find_all_groups` returns a list of regex matches with their capture groups; accepts (str, regex|str) in either argument order",
			signature:   "find_all_groups(str_to_search: str, query: str|regex) -> list[list[str]]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "find_all_groups('a1 b2', r/([a-z])([0-9])/) => [['a1', 'a', '1'], ['b2', 'b', '2']]",
		},
	},
	{
		Name: "find_index",
		Fun: func(args ...Object) Object {
			re, input, errObj := regexAndInput("find_index", args)
			if errObj != nil {
				return errObj
			}
			index := re.FindStringIndex(input)
			if index == nil {
				return NULL
			}
			return &List{Elements: []Object{NewInteger(int64(index[0])), NewInteger(int64(index[1]))}}
		},
		help: helpStrArgs{
			explanation: "`find_index` returns the byte start and end index of the first regex match as a two-element list, or null when there is no match; accepts (str, regex|str) in either argument order",
			signature:   "find_index(str_to_search: str, query: str|regex) -> list[int]|null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "find_index('abc123', r/[0-9]+/) => [3, 6]",
		},
	},
	{
		Name: "find_all_index",
		Fun: func(args ...Object) Object {
			re, input, errObj := regexAndInput("find_all_index", args)
			if errObj != nil {
				return errObj
			}
			indexes := re.FindAllStringIndex(input, -1)
			results := make([]Object, len(indexes))
			for i, index := range indexes {
				results[i] = &List{Elements: []Object{NewInteger(int64(index[0])), NewInteger(int64(index[1]))}}
			}
			return &List{Elements: results}
		},
		help: helpStrArgs{
			explanation: "`find_all_index` returns a list of byte start and end index pairs for all regex matches; accepts (str, regex|str) in either argument order",
			signature:   "find_all_index(str_to_search: str, query: str|regex) -> list[list[int]]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "find_all_index('a1b22', r/[0-9]+/) => [[1, 2], [3, 5]]",
		},
	},
	{
		Name: "subexp_names",
		Fun: func(args ...Object) Object {
			re, errObj := regexOnlyArg("subexp_names", args)
			if errObj != nil {
				return errObj
			}
			return &List{Elements: createStringList(re.SubexpNames())}
		},
		help: helpStrArgs{
			explanation: "`subexp_names` returns the capture group names of a regex (the first entry is the full match and is empty)",
			signature:   "subexp_names(pattern: regex|str) -> list[str]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "subexp_names(r/(?P<word>[a-z]+)/) => ['', 'word']",
		},
	},
	{
		Name: "num_subexp",
		Fun: func(args ...Object) Object {
			re, errObj := regexOnlyArg("num_subexp", args)
			if errObj != nil {
				return errObj
			}
			return NewInteger(int64(re.NumSubexp()))
		},
		help: helpStrArgs{
			explanation: "`num_subexp` returns the number of capturing groups in a regex",
			signature:   "num_subexp(pattern: regex|str) -> int",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "num_subexp(r/(a)(b)/) => 2",
		},
	},
	{
		Name: "quote_regex",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("quote_regex", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("quote_regex", 1, STRING_OBJ, args[0].Type())
			}
			return NewString(regexp.QuoteMeta(args[0].(*Stringo).Value))
		},
		help: helpStrArgs{
			explanation: "`quote_regex` returns a string with regex metacharacters escaped so it matches literally",
			signature:   "quote_regex(arg: str) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "quote_regex('a.b') => 'a\\.b'",
		},
	},
	{
		Name: "replace_regex_literal",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("replace_regex_literal", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("replace_regex_literal", 1, STRING_OBJ, args[0].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("replace_regex_literal", 3, STRING_OBJ, args[2].Type())
			}
			var re *regexp.Regexp
			switch args[1].Type() {
			case REGEX_OBJ:
				re = args[1].(*Regex).Value
			case STRING_OBJ:
				var err error
				re, err = compileRegexCached(args[1].(*Stringo).Value)
				if err != nil {
					return newError("`replace_regex_literal` error: %s", err.Error())
				}
			default:
				return newPositionalTypeError("replace_regex_literal", 2, "STRING or REGEX", args[1].Type())
			}
			return NewString(re.ReplaceAllLiteralString(args[0].(*Stringo).Value, args[2].(*Stringo).Value))
		},
		help: helpStrArgs{
			explanation: "`replace_regex_literal` replaces all regex matches with a literal string, without expanding $1 or other replacement syntax",
			signature:   "replace_regex_literal(str_to_replace: str, replacer: str|regex, replaced: str) -> str",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "replace_regex_literal('a1b2', r/[0-9]/, '$') => 'a$b$'",
		},
	},
}

var sendHelp = helpStrArgs{
	explanation: "`send` will take the given value and send it to a process, websocket, or server-sent events connection",
	signature:   "send(obj: any, value: any) -> null",
	errors:      "InvalidArgCount,PositionalType,CustomError",
	example:     "send(pid, 'hello') => null",
}

var recvHelp = helpStrArgs{
	explanation: "`recv` waits for a value on the given process and returns it",
	signature:   "recv(pid: PROCESS) -> any",
	errors:      "InvalidArgCount,PositionalType,CustomError",
	example:     "recv(#{name: '', id: 1}) => 'something'",
}

func SendHelpString() string {
	return sendHelp.String()
}

func RecvHelpString() string {
	return recvHelp.String()
}

var AllBuiltins = []struct {
	Name     string
	Builtins []*Builtin
}{
	{Name: "core", Builtins: Builtins},
	{Name: "http", Builtins: HttpBuiltins},
	{Name: "time", Builtins: TimeBuiltins},
	{Name: "search", Builtins: SearchBuiltins},
	{Name: "db", Builtins: DbBuiltins},
	{Name: "math", Builtins: MathBuiltins},
	{Name: "config", Builtins: ConfigBuiltins},
	{Name: "crypto", Builtins: CryptoBuiltins},
	{Name: "net", Builtins: NetBuiltins},
	{Name: "color", Builtins: ColorBuiltins},
	{Name: "csv", Builtins: CsvBuiltins},
	{Name: "psutil", Builtins: PsutilBuiltins},
	{Name: "wasm", Builtins: WazmBuiltins},
	{Name: "crypto", Builtins: CryptoBuiltins},
	{Name: "ui", Builtins: UiBuiltins},
	{Name: "gg", Builtins: GgBuiltins},
	{Name: "ml", Builtins: MlBuiltins},
	{Name: "num", Builtins: NumBuiltins},
	{Name: "plot", Builtins: PlotBuiltins},
}

func GetNameOfModuleByIndex(index int) string {
	for i, builtins := range AllBuiltins {
		if i == index {
			return builtins.Name
		}
	}
	return ""
}

// BuiltinFingerprint returns a stable hash of the builtin surface: the module
// order, and the name of every builtin within each module, in slot order.
//
// Bytecode addresses builtins by (module index, slot index), so any change to
// this list (adding, removing or reordering a builtin) makes previously
// compiled images invalid. The run cache folds this into the build
// fingerprint so stale images are never served against a different surface.
func BuiltinFingerprint() uint64 {
	h := fnv.New64a()
	for _, mod := range AllBuiltins {
		_, _ = h.Write([]byte(mod.Name))
		_, _ = h.Write([]byte{0})
		for _, b := range mod.Builtins {
			_, _ = h.Write([]byte(b.Name))
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64()
}

func GetIndexAndBuiltinsOf(name string) (int, []*Builtin) {
	for i, builtins := range AllBuiltins {
		if builtins.Name == name {
			return i, builtins.Builtins
		}
	}
	return -1, nil
}

func GetBasicObjectForGoObj[T any](arg Object) (string, T, bool) {
	var zero T
	if arg == nil {
		return "", zero, false
	}
	if arg.Type() != MAP_OBJ {
		return "", zero, false
	}
	objPairs := arg.(*Map).Pairs
	if objPairs.Len() != 2 {
		return "", zero, false
	}
	// Get the 't' value
	hk1 := objPairs.Keys[0]
	mp1, ok := objPairs.Get(hk1)
	if !ok {
		return "", zero, false
	}
	if mp1.Key.Type() != STRING_OBJ {
		return "", zero, false
	}
	if mp1.Value.Type() != STRING_OBJ {
		return "", zero, false
	}
	if mp1.Key.(*Stringo).Value != "t" {
		return "", zero, false
	}
	t := mp1.Value.(*Stringo).Value
	// Get the 'v' value
	hk2 := objPairs.Keys[1]
	mp2, ok := objPairs.Get(hk2)
	if !ok {
		return "", zero, false
	}
	if mp2.Key.Type() != STRING_OBJ {
		return "", zero, false
	}
	if mp2.Value.Type() != GO_OBJ {
		return "", zero, false
	}
	if mp2.Key.(*Stringo).Value != "v" {
		return "", zero, false
	}
	v := mp2.Value.(*GoObj[T]).Value
	return t, v, true
}

type helpStrArgs struct {
	explanation string
	signature   string
	errors      string
	example     string
}

var builtinHelpCache sync.Map

func (hsa helpStrArgs) isZero() bool {
	return hsa.explanation == "" && hsa.signature == "" && hsa.errors == "" && hsa.example == ""
}

func (hsa helpStrArgs) String() string {
	return fmt.Sprintf("%s\n    Signature:  %s\n    Error(s):   %s\n    Example(s): %s\n", hsa.explanation, hsa.signature, hsa.errors, hsa.example)
}

func getBuiltinMap(bt BuiltinType) []*Builtin {
	switch bt {
	case BuiltinBaseType:
		return Builtins
	case BuiltinHttpType:
		return HttpBuiltins
	case BuiltinTimeType:
		return TimeBuiltins
	case BuiltinSearchType:
		return SearchBuiltins
	case BuiltinDbType:
		return DbBuiltins
	case BuiltinMathType:
		return MathBuiltins
	case BuiltinConfigType:
		return ConfigBuiltins
	case BuiltinCryptoType:
		return CryptoBuiltins
	case BuiltinNetType:
		return NetBuiltins
	case BuiltinColorType:
		return ColorBuiltins
	case BuiltinCsvType:
		return CsvBuiltins
	case BuiltinPsutilType:
		return PsutilBuiltins
	case BuiltinWasmType:
		return WazmBuiltins
	case BuiltinUiType:
		return UiBuiltins
	case BuiltinGgType:
		return GgBuiltins
	case BuiltinMlType:
		return MlBuiltins
	case BuiltinNumType:
		return NumBuiltins
	case BuiltinPlotType:
		return PlotBuiltins
	}
	log.Fatalf("Unsupported Builtin Type: %s", bt)
	return nil
}

func GetBuiltinByName(bt BuiltinType, name string) *Builtin {
	for _, def := range getBuiltinMap(bt) {
		if def.Name == name {
			return def
		}
	}
	return nil
}

const regexCacheMax = 64

var regexCache = struct {
	sync.Mutex
	values map[string]*regexp.Regexp
	order  []string
}{values: make(map[string]*regexp.Regexp, regexCacheMax)}

func regexAndInput(funName string, args []Object) (*regexp.Regexp, string, *Error) {
	if len(args) != 2 {
		return nil, "", newInvalidArgCountError(funName, len(args), 2, "")
	}
	switch {
	case args[0].Type() == REGEX_OBJ && args[1].Type() == STRING_OBJ:
		return args[0].(*Regex).Value, args[1].(*Stringo).Value, nil
	case args[0].Type() == STRING_OBJ && args[1].Type() == REGEX_OBJ:
		return args[1].(*Regex).Value, args[0].(*Stringo).Value, nil
	case args[0].Type() == STRING_OBJ && args[1].Type() == STRING_OBJ:
		re, err := compileRegexCached(args[1].(*Stringo).Value)
		if err != nil {
			return nil, "", newError("`%s` error: %s", funName, err.Error())
		}
		return re, args[0].(*Stringo).Value, nil
	default:
		return nil, "", newError("PositionalTypeError: `%s` expects (str, str|regex). got=(%s, %s)", funName, args[0].Type(), args[1].Type())
	}
}

func regexOnlyArg(funName string, args []Object) (*regexp.Regexp, *Error) {
	if len(args) != 1 {
		return nil, newInvalidArgCountError(funName, len(args), 1, "")
	}
	switch args[0].Type() {
	case REGEX_OBJ:
		return args[0].(*Regex).Value, nil
	case STRING_OBJ:
		re, err := compileRegexCached(args[0].(*Stringo).Value)
		if err != nil {
			return nil, newError("`%s` error: %s", funName, err.Error())
		}
		return re, nil
	default:
		return nil, newError("PositionalTypeError: `%s` expects REGEX or STRING. got=%s", funName, args[0].Type())
	}
}

func compileRegexCached(pattern string) (*regexp.Regexp, error) {
	re, _, err := compileRegexCachedFlags(pattern, "")
	return re, err
}

func compileRegexCachedFlags(pattern, flags string) (*regexp.Regexp, string, error) {
	normalizedFlags, _, err := normalizeRegexFlags(flags)
	if err != nil {
		return nil, "", err
	}
	key := normalizedFlags + "\x00" + pattern
	regexCache.Lock()
	if re, ok := regexCache.values[key]; ok {
		regexCache.Unlock()
		return re, normalizedFlags, nil
	}
	regexCache.Unlock()

	re, normalized, err := CompileRegex(pattern, normalizedFlags)
	if err != nil {
		return nil, "", err
	}

	regexCache.Lock()
	if existing, ok := regexCache.values[key]; ok {
		regexCache.Unlock()
		return existing, normalized, nil
	}
	if len(regexCache.order) >= regexCacheMax {
		old := regexCache.order[0]
		delete(regexCache.values, old)
		copy(regexCache.order, regexCache.order[1:])
		regexCache.order = regexCache.order[:len(regexCache.order)-1]
	}
	regexCache.values[key] = re
	regexCache.order = append(regexCache.order, key)
	regexCache.Unlock()
	return re, normalized, nil
}
