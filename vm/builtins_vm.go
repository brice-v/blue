package vm

import (
	"blue/consts"
	"blue/object"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/gookit/color"
)

// Core Builtins

func createStrBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newInvalidArgCountError("str", len(args), 1, "")
		}
		if args[0].Type() == object.BYTES_OBJ {
			return object.NewString(string(args[0].(*object.Bytes).Value))
		}
		if it, ok := args[0].(*object.Integer); ok {
			// str(int) repeats heavily in practice; format through a stack
			// buffer and intern so repeated values do not allocate.
			return object.InternInt(it.Value)
		}
		return object.InternString(vm.CustomInspect(args[0]))
	}
}

func printHelper(vm *VM, useLn bool, args ...object.Object) object.Object {
	useColorPrinter := false
	var style color.Style
	for i, arg := range args {
		if i == 0 {
			t, s, ok := object.GetBasicObjectForGoObj[color.Style](arg)
			if ok && t == "color" {
				// Use color printer
				useColorPrinter = true
				style = s
				continue
			} else {
				useColorPrinter = false
			}
		}
		inspectedStr := vm.CustomInspect(arg)
		if useColorPrinter {
			style.Print(inspectedStr)
		} else {
			fmt.Print(inspectedStr)
		}
		if useLn {
			fmt.Println()
		}
	}
	if len(args) == 0 && useLn {
		fmt.Println()
	}
	return object.NULL
}

func createPrintBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		return printHelper(vm, false, args...)
	}
}

func createPrintLnBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		return printHelper(vm, true, args...)
	}
}

func createToNumBuiltinFun() func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newInvalidArgCountError("to_num", len(args), 1, "")
		}
		if args[0].Type() != object.STRING_OBJ {
			return newPositionalTypeError("to_num", 1, object.STRING_OBJ, args[0].Type())
		}
		s := args[0].(*object.Stringo).Value
		if strings.Contains(s, "+Inf") {
			return &object.Float{Value: math.Inf(1)}
		} else if strings.Contains(s, "-Inf") {
			return &object.Float{Value: math.Inf(-1)}
		}
		obj := parseNum(s)
		if isError(obj) {
			return obj
		}
		if obj.Type() != object.INTEGER_OBJ && obj.Type() != object.UINTEGER_OBJ && obj.Type() != object.FLOAT_OBJ && obj.Type() != object.BIG_FLOAT_OBJ && obj.Type() != object.BIG_INTEGER_OBJ {
			return newError("`to_num` error: failed to get number type from string '%s'. got=%s", s, obj.Type())
		}
		return obj
	}
}

func validateSortArgs(args []object.Object) *object.Error {
	if len(args) != 3 {
		return newInvalidArgCountError("sort", len(args), 3, "")
	}
	switch args[0].Type() {
	case object.LIST_OBJ, object.MAP_OBJ, object.SET_OBJ, object.BLUE_STRUCT_OBJ, object.STRING_OBJ:
	default:
		return newPositionalTypeError("sort", 1, object.Type("LIST, MAP, SET, STRUCT, or STRING"), args[0].Type())
	}
	if args[1].Type() != object.BOOLEAN_OBJ {
		return newPositionalTypeError("sort", 2, object.BOOLEAN_OBJ, args[1].Type())
	}
	if args[2].Type() != object.NULL_OBJ && args[2].Type() != object.CLOSURE && args[2].Type() != object.LIST_OBJ {
		return newPositionalTypeError("sort", 3, object.CLOSURE+" or null", args[2].Type())
	}
	return nil
}

func getSortedCollectionHelper(vm *VM, args ...object.Object) object.Object {
	if errObj := validateSortArgs(args); errObj != nil {
		return errObj
	}
	reverse := args[1].(*object.Boolean).Value
	keyArg := args[2]
	switch target := args[0].(type) {
	case *object.List:
		return sortList(vm, target, reverse, keyArg)
	case *object.Map:
		return sortMap(vm, target, reverse, keyArg)
	case *object.Set:
		return sortSet(vm, target, reverse, keyArg)
	case *object.BlueStruct:
		obj, _, errObj := sortStruct(vm, target, reverse, keyArg)
		if errObj != nil {
			return errObj
		}
		return obj
	case *object.Stringo:
		return sortString(vm, target, reverse, keyArg)
	}
	return object.NULL
}

func sortCategory(o object.Object) int {
	if o == nil {
		return -1
	}
	switch o.Type() {
	case object.NULL_OBJ:
		return 0
	case object.BOOLEAN_OBJ:
		return 1
	case object.INTEGER_OBJ, object.UINTEGER_OBJ, object.BIG_INTEGER_OBJ, object.FLOAT_OBJ, object.BIG_FLOAT_OBJ:
		return 2
	case object.STRING_OBJ:
		return 3
	default:
		return -1
	}
}

func validateDefaultSortElements(elems []object.Object) bool {
	category := 0
	for _, e := range elems {
		c := sortCategory(e)
		if c < 0 {
			return false
		}
		if c == 0 {
			continue
		}
		if category == 0 {
			category = c
		} else if category != c {
			return false
		}
	}
	return true
}

func isSortableScalar(o object.Object) bool {
	return sortCategory(o) >= 0
}

func keyFunctionArityValid(fun *object.Closure, allowTwoArgs bool) bool {
	n := len(fun.Fun.Parameters)
	if allowTwoArgs {
		return n == 1 || n == 2
	}
	return n == 1
}

func parseSortKeyFuns(keyArg object.Object, allowTwoArgs bool) ([]*object.Closure, *object.Error) {
	if keyArg.Type() == object.CLOSURE {
		fun := keyArg.(*object.Closure)
		if !keyFunctionArityValid(fun, allowTwoArgs) {
			if allowTwoArgs {
				return nil, newError("`sort` key error: key function must take 1 or 2 args. got=%d", len(fun.Fun.Parameters))
			}
			return nil, newError("`sort` key error: key function must take 1 arg. got=%d", len(fun.Fun.Parameters))
		}
		return []*object.Closure{fun}, nil
	}
	ll, ok := keyArg.(*object.List)
	if !ok {
		return nil, newError("`sort` key error: key must be a function, list of functions, or null")
	}
	funs := make([]*object.Closure, len(ll.Elements))
	for i, e := range ll.Elements {
		if e.Type() != object.CLOSURE {
			return nil, newError("`sort` key error: all elements must be function")
		}
		fun := e.(*object.Closure)
		if !keyFunctionArityValid(fun, allowTwoArgs) {
			if allowTwoArgs {
				return nil, newError("`sort` key error: each key function must take 1 or 2 args. got=%d for index %d", len(fun.Fun.Parameters), i)
			}
			return nil, newError("`sort` key error: each key function must take 1 arg. got=%d for index %d", len(fun.Fun.Parameters), i)
		}
		funs[i] = fun
	}
	return funs, nil
}

func callSortKey(vm *VM, fun *object.Closure, keyObj, valueObj object.Object, passValue bool) object.Object {
	if passValue && len(fun.Fun.Parameters) == 2 {
		return vm.applyFunctionFastWithMultipleArgs(fun, []object.Object{keyObj, valueObj})
	}
	return vm.applyFunctionFast(fun, keyObj)
}

func validateSortKeyResult(keyObj object.Object) *object.Error {
	if keyObj == nil {
		return newError("`sort` key error: key function returned nil")
	}
	if isError(keyObj) {
		return newError("`sort` key error: %s", keyObj.(*object.Error).Message)
	}
	if !isSortableScalar(keyObj) {
		return newError("`sort` key error: key function must return INTEGER, FLOAT, STRING, BOOLEAN, or NULL. got = %T (%s)", keyObj, keyObj.Inspect())
	}
	return nil
}

type keyedSortEntry struct {
	key  object.Object
	keys []object.Object
	idx  int
}

func compareSortKeys(a, b object.Object) int {
	if a == nil || b == nil {
		return 0
	}
	aNull := a.Type() == object.NULL_OBJ
	bNull := b.Type() == object.NULL_OBJ
	if aNull || bNull {
		switch {
		case aNull && bNull:
			return 0
		case aNull:
			return 1
		default:
			return -1
		}
	}
	if a.Type() == object.BOOLEAN_OBJ && b.Type() == object.BOOLEAN_OBJ {
		av := a.(*object.Boolean).Value
		bv := b.(*object.Boolean).Value
		if av == bv {
			return 0
		}
		if !av {
			return -1
		}
		return 1
	}
	if c, ok := object.CompareNumericObjects(a, b); ok {
		return c
	}
	if a.Type() == object.STRING_OBJ && b.Type() == object.STRING_OBJ {
		left := a.(*object.Stringo).Value
		right := b.(*object.Stringo).Value
		switch {
		case left < right:
			return -1
		case left > right:
			return 1
		}
	}
	return 0
}

func sortKeyedEntries(entries []keyedSortEntry, singleKey, reverse bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if singleKey {
			c := compareSortKeys(a.key, b.key)
			if reverse {
				return c > 0
			}
			return c < 0
		}
		for k := range a.keys {
			c := compareSortKeys(a.keys[k], b.keys[k])
			if c == 0 && k != len(a.keys)-1 {
				continue
			}
			if reverse {
				return c > 0
			}
			return c < 0
		}
		return false
	})
}

func buildElementSortEntries(vm *VM, elems []object.Object, keyArg object.Object) ([]keyedSortEntry, bool, *object.Error) {
	entries := make([]keyedSortEntry, len(elems))
	if keyArg.Type() == object.NULL_OBJ {
		for i, e := range elems {
			entries[i] = keyedSortEntry{key: e, idx: i}
		}
		return entries, true, nil
	}
	funs, errObj := parseSortKeyFuns(keyArg, false)
	if errObj != nil {
		return nil, false, errObj
	}
	singleKey := len(funs) == 1
	for i, e := range elems {
		if singleKey {
			keyObj := callSortKey(vm, funs[0], e, nil, false)
			if errObj := validateSortKeyResult(keyObj); errObj != nil {
				return nil, false, errObj
			}
			entries[i] = keyedSortEntry{key: keyObj, idx: i}
			continue
		}
		keys := make([]object.Object, len(funs))
		for k := range funs {
			keyObj := callSortKey(vm, funs[k], e, nil, false)
			if errObj := validateSortKeyResult(keyObj); errObj != nil {
				return nil, false, errObj
			}
			keys[k] = keyObj
		}
		entries[i] = keyedSortEntry{keys: keys, idx: i}
	}
	return entries, singleKey, nil
}

func sortElementOrder(vm *VM, elems []object.Object, reverse bool, keyArg object.Object) ([]int, *object.Error) {
	entries, singleKey, errObj := buildElementSortEntries(vm, elems, keyArg)
	if errObj != nil {
		return nil, errObj
	}
	sortKeyedEntries(entries, singleKey, reverse)
	order := make([]int, len(entries))
	for i := range entries {
		order[i] = entries[i].idx
	}
	return order, nil
}

func fastSortDefaultElements(elems []object.Object, reverse bool) ([]object.Object, bool) {
	if len(elems) == 0 {
		return []object.Object{}, true
	}
	allInts := true
	allFloats := true
	allStrings := true
	for _, e := range elems {
		allInts = allInts && e.Type() == object.INTEGER_OBJ
		allFloats = allFloats && e.Type() == object.FLOAT_OBJ
		allStrings = allStrings && e.Type() == object.STRING_OBJ
	}
	newElems := make([]object.Object, len(elems))
	if allStrings {
		strs := make([]string, len(elems))
		for i, e := range elems {
			strs[i] = e.(*object.Stringo).Value
		}
		if reverse {
			sort.Stable(sort.Reverse(sort.StringSlice(strs)))
		} else {
			sort.Strings(strs)
		}
		for i, e := range strs {
			newElems[i] = &object.Stringo{Value: e}
		}
		return newElems, true
	}
	if allInts {
		ints := make([]int, len(elems))
		for i, e := range elems {
			ints[i] = int(e.(*object.Integer).Value)
		}
		if reverse {
			sort.Stable(sort.Reverse(sort.IntSlice(ints)))
		} else {
			sort.Ints(ints)
		}
		for i, e := range ints {
			newElems[i] = object.NewInteger(int64(e))
		}
		return newElems, true
	}
	if allFloats {
		floats := make([]float64, len(elems))
		for i, e := range elems {
			floats[i] = e.(*object.Float).Value
		}
		if reverse {
			sort.Stable(sort.Reverse(sort.Float64Slice(floats)))
		} else {
			sort.Float64s(floats)
		}
		for i, e := range floats {
			newElems[i] = &object.Float{Value: e}
		}
		return newElems, true
	}
	return nil, false
}

func sortList(vm *VM, l *object.List, reverse bool, keyArg object.Object) object.Object {
	if keyArg.Type() == object.NULL_OBJ {
		if !validateDefaultSortElements(l.Elements) {
			return newError("`sort` error: all elements in list must be STRING, INTEGER, or FLOAT")
		}
		if newElems, ok := fastSortDefaultElements(l.Elements, reverse); ok {
			return &object.List{Elements: newElems}
		}
	}
	order, errObj := sortElementOrder(vm, l.Elements, reverse, keyArg)
	if errObj != nil {
		return errObj
	}
	newElems := make([]object.Object, len(order))
	for i, idx := range order {
		newElems[i] = l.Elements[idx]
	}
	return &object.List{Elements: newElems}
}

func sortString(vm *VM, s *object.Stringo, reverse bool, keyArg object.Object) object.Object {
	chars := make([]object.Object, 0, len(s.Value))
	for _, r := range s.Value {
		chars = append(chars, object.NewString(string(r)))
	}
	order, errObj := sortElementOrder(vm, chars, reverse, keyArg)
	if errObj != nil {
		return errObj
	}
	var b strings.Builder
	b.Grow(len(s.Value))
	for _, idx := range order {
		b.WriteString(chars[idx].(*object.Stringo).Value)
	}
	return object.NewString(b.String())
}

func sortMap(vm *VM, m *object.Map, reverse bool, keyArg object.Object) object.Object {
	pairs := make([]object.MapPair, 0, m.Pairs.Len())
	for _, k := range m.Pairs.Keys {
		pair, ok := m.Pairs.Get(k)
		if !ok {
			continue
		}
		pairs = append(pairs, pair)
	}
	entries := make([]keyedSortEntry, len(pairs))
	singleKey := true
	if keyArg.Type() == object.NULL_OBJ {
		keys := make([]object.Object, len(pairs))
		for i := range pairs {
			keys[i] = pairs[i].Key
		}
		if !validateDefaultSortElements(keys) {
			return newError("`sort` error: all map keys must be STRING, INTEGER, FLOAT, BOOLEAN, or NULL")
		}
		for i := range pairs {
			entries[i] = keyedSortEntry{key: pairs[i].Key, idx: i}
		}
	} else {
		funs, errObj := parseSortKeyFuns(keyArg, true)
		if errObj != nil {
			return errObj
		}
		singleKey = len(funs) == 1
		for i := range pairs {
			if singleKey {
				keyObj := callSortKey(vm, funs[0], pairs[i].Key, pairs[i].Value, true)
				if errObj := validateSortKeyResult(keyObj); errObj != nil {
					return errObj
				}
				entries[i] = keyedSortEntry{key: keyObj, idx: i}
				continue
			}
			entryKeys := make([]object.Object, len(funs))
			for k := range funs {
				keyObj := callSortKey(vm, funs[k], pairs[i].Key, pairs[i].Value, true)
				if errObj := validateSortKeyResult(keyObj); errObj != nil {
					return errObj
				}
				entryKeys[k] = keyObj
			}
			entries[i] = keyedSortEntry{keys: entryKeys, idx: i}
		}
	}
	sortKeyedEntries(entries, singleKey, reverse)
	newMap := object.NewMapWithSize(len(pairs))
	newMap.IsEnvBuiltin = m.IsEnvBuiltin
	newMap.IsHTTPAction = m.IsHTTPAction
	for _, entry := range entries {
		pair := pairs[entry.idx]
		hk := object.HashKey{Type: pair.Key.Type(), Value: object.HashObject(pair.Key)}
		newMap.Pairs.Set(hk, pair)
	}
	return newMap
}

func sortSet(vm *VM, s *object.Set, reverse bool, keyArg object.Object) object.Object {
	hashes := make([]uint64, 0, s.Elements.Len())
	pairs := make([]object.SetPair, 0, s.Elements.Len())
	for _, k := range s.Elements.Keys {
		pair, ok := s.Elements.Get(k)
		if !ok {
			continue
		}
		hashes = append(hashes, k)
		pairs = append(pairs, pair)
	}
	elems := make([]object.Object, len(pairs))
	for i := range pairs {
		elems[i] = pairs[i].Value
	}
	if keyArg.Type() == object.NULL_OBJ && !validateDefaultSortElements(elems) {
		return newError("`sort` error: all elements in set must be STRING, INTEGER, FLOAT, BOOLEAN, or NULL")
	}
	order, errObj := sortElementOrder(vm, elems, reverse, keyArg)
	if errObj != nil {
		return errObj
	}
	newSet := &object.Set{Elements: object.NewSetElementsWithSize(len(order))}
	for _, idx := range order {
		newSet.Elements.Set(hashes[idx], pairs[idx])
	}
	return newSet
}

func sortStructOrder(vm *VM, bs *object.BlueStruct, reverse bool, keyArg object.Object) ([]int, *object.Error) {
	entries := make([]keyedSortEntry, len(bs.Fields))
	singleKey := true
	if keyArg.Type() == object.NULL_OBJ {
		for i, f := range bs.Fields {
			entries[i] = keyedSortEntry{key: object.NewString(f), idx: i}
		}
	} else {
		funs, errObj := parseSortKeyFuns(keyArg, true)
		if errObj != nil {
			return nil, errObj
		}
		singleKey = len(funs) == 1
		for i, f := range bs.Fields {
			fieldObj := object.NewString(f)
			if singleKey {
				keyObj := callSortKey(vm, funs[0], fieldObj, bs.Values[i], true)
				if errObj := validateSortKeyResult(keyObj); errObj != nil {
					return nil, errObj
				}
				entries[i] = keyedSortEntry{key: keyObj, idx: i}
				continue
			}
			keys := make([]object.Object, len(funs))
			for k := range funs {
				keyObj := callSortKey(vm, funs[k], fieldObj, bs.Values[i], true)
				if errObj := validateSortKeyResult(keyObj); errObj != nil {
					return nil, errObj
				}
				keys[k] = keyObj
			}
			entries[i] = keyedSortEntry{keys: keys, idx: i}
		}
	}
	sortKeyedEntries(entries, singleKey, reverse)
	order := make([]int, len(entries))
	for i := range entries {
		order[i] = entries[i].idx
	}
	return order, nil
}

func sortStruct(vm *VM, bs *object.BlueStruct, reverse bool, keyArg object.Object) (*object.BlueStruct, []int, *object.Error) {
	order, errObj := sortStructOrder(vm, bs, reverse, keyArg)
	if errObj != nil {
		return nil, nil, errObj
	}
	fields := make([]string, len(order))
	values := make([]object.Object, len(order))
	for i, idx := range order {
		fields[i] = bs.Fields[idx]
		values[i] = bs.Values[idx]
	}
	obj, err := object.NewBlueStruct(fields, values)
	if err != nil {
		return nil, nil, newError("`sort` error: %s", err.Error())
	}
	result, ok := obj.(*object.BlueStruct)
	if !ok {
		return nil, nil, newError("`sort` error: expected struct result")
	}
	return result, order, nil
}

func createSortBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		return getSortedCollectionHelper(vm, args...)
	}
}

func createSortedBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if errObj := validateSortArgs(args); errObj != nil {
			return errObj
		}
		reverse := args[1].(*object.Boolean).Value
		keyArg := args[2]
		if bs, ok := args[0].(*object.BlueStruct); ok {
			order, errObj := sortStructOrder(vm, bs, reverse, keyArg)
			if errObj != nil {
				return errObj
			}
			bs.ReorderFields(order)
			return object.NULL
		}
		o := getSortedCollectionHelper(vm, args...)
		if isError(o) {
			return o
		}
		switch target := args[0].(type) {
		case *object.List:
			target.Elements = o.(*object.List).Elements
		case *object.Map:
			target.Pairs = o.(*object.Map).Pairs
		case *object.Set:
			target.Elements = o.(*object.Set).Elements
		case *object.Stringo:
			target.Value = o.(*object.Stringo).Value
		}
		return object.NULL
	}
}

func createAllBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newInvalidArgCountError("all", len(args), 2, "")
		}
		if args[0].Type() != object.LIST_OBJ {
			return newPositionalTypeError("all", 1, object.LIST_OBJ, args[0].Type())
		}
		if args[1].Type() != object.CLOSURE && args[1].Type() != object.BUILTIN_OBJ {
			return newPositionalTypeError("all", 2, object.CLOSURE+" or BUILTIN", args[1].Type())
		}
		l := args[0].(*object.List)
		if args[1].Type() == object.CLOSURE {
			fn := args[1].(*object.Closure)
			if len(fn.Fun.Parameters) != 1 {
				return newError("`all` error: function must have 1 parameter")
			}
			for _, elem := range l.Elements {
				obj := vm.applyFunctionFast(fn, elem)
				if isError(obj) {
					errMsg := obj.(*object.Error).Message
					return newError("`all` error: %s", errMsg)
				}
				if obj.Type() != object.BOOLEAN_OBJ {
					return newError("`all` error: function must return boolean")
				}
				if !obj.(*object.Boolean).Value {
					return object.FALSE
				}
			}
		} else {
			fn := args[1].(*object.Builtin)
			for _, elem := range l.Elements {
				obj := vm.applyFunctionFast(fn, elem)
				if isError(obj) {
					errMsg := obj.(*object.Error).Message
					return newError("`all` error: %s", errMsg)
				}
				if obj.Type() != object.BOOLEAN_OBJ {
					return newError("`all` error: function must return boolean")
				}
				if !obj.(*object.Boolean).Value {
					return object.FALSE
				}
			}
		}
		return object.TRUE
	}
}

func createAnyBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newInvalidArgCountError("any", len(args), 2, "")
		}
		if args[0].Type() != object.LIST_OBJ {
			return newPositionalTypeError("any", 1, object.LIST_OBJ, args[0].Type())
		}
		if args[1].Type() != object.CLOSURE && args[1].Type() != object.BUILTIN_OBJ {
			return newPositionalTypeError("any", 2, object.CLOSURE+" or BUILTIN", args[1].Type())
		}
		l := args[0].(*object.List)
		if args[1].Type() == object.CLOSURE {
			fn := args[1].(*object.Closure)
			if len(fn.Fun.Parameters) != 1 {
				return newError("`any` error: function must have 1 parameter")
			}
			for _, elem := range l.Elements {
				obj := vm.applyFunctionFast(fn, elem)
				if isError(obj) {
					errMsg := obj.(*object.Error).Message
					return newError("`any` error: %s", errMsg)
				}
				if obj.Type() != object.BOOLEAN_OBJ {
					return newError("`any` error: function must return boolean")
				}
				if obj.(*object.Boolean).Value {
					return object.TRUE
				}
			}
		} else {
			fn := args[1].(*object.Builtin)
			for _, elem := range l.Elements {
				obj := vm.applyFunctionFast(fn, elem)
				if isError(obj) {
					errMsg := obj.(*object.Error).Message
					return newError("`any` error: %s", errMsg)
				}
				if obj.Type() != object.BOOLEAN_OBJ {
					return newError("`any` error: function must return boolean")
				}
				if obj.(*object.Boolean).Value {
					return object.TRUE
				}
			}
		}
		return object.FALSE
	}
}

func createMapBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newInvalidArgCountError("map", len(args), 2, "")
		}
		if args[0].Type() != object.LIST_OBJ {
			return newPositionalTypeError("map", 1, object.LIST_OBJ, args[0].Type())
		}
		if args[1].Type() != object.CLOSURE && args[1].Type() != object.BUILTIN_OBJ {
			return newPositionalTypeError("map", 2, object.CLOSURE+" or BUILTIN", args[1].Type())
		}
		l := args[0].(*object.List)
		newElements := make([]object.Object, len(l.Elements))
		for i, elem := range l.Elements {
			obj := vm.applyFunctionFast(args[1], elem)
			if isError(obj) {
				errMsg := obj.(*object.Error).Message
				return newError("`map` error: %s", errMsg)
			}
			newElements[i] = obj
		}
		return &object.List{Elements: newElements}
	}
}

func createFilterBuiltinFun(vm *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newInvalidArgCountError("filter", len(args), 2, "")
		}
		if args[0].Type() != object.LIST_OBJ {
			return newPositionalTypeError("filter", 1, object.LIST_OBJ, args[0].Type())
		}
		if args[1].Type() != object.CLOSURE && args[1].Type() != object.BUILTIN_OBJ {
			return newPositionalTypeError("filter", 2, object.CLOSURE+" or BUILTIN", args[1].Type())
		}
		l := args[0].(*object.List)
		newElements := []object.Object{}
		for _, elem := range l.Elements {
			obj := vm.applyFunctionFast(args[1], elem)
			if isError(obj) {
				errMsg := obj.(*object.Error).Message
				return newError("`filter` error: %s", errMsg)
			}
			if isTruthy(obj) {
				newElements = append(newElements, elem)
			}
		}
		return &object.List{Elements: newElements}
	}
}

func createLoadBuiltinFun(_ *VM) func(args ...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newInvalidArgCountError("load", len(args), 1, "")
		}
		if args[0].Type() != object.BYTES_OBJ {
			return newPositionalTypeError("load", 1, object.BYTES_OBJ, args[0].Type())
		}
		obj, err := object.Decode(args[0].(*object.Bytes).Value)
		if err != nil {
			return newError("`load` error: %s", err.Error())
		}
		switch o := obj.(type) {
		case *object.Boolean:
			return nativeToBooleanObject(o.Value)
		case *object.Null:
			return object.NULL
		case *object.StringFunction:
			obj := vmStr(o.Value)
			if isError(obj) {
				return newError("`load` error: %s", obj.(*object.Error).Message)
			}
			if o, ok := obj.(*object.Function); ok {
				return o
			}
			return newError("`load` error: failed to decode function %s", o.Value)
		case *object.GoObjectGob:
			// Note: This is disabled for now due to the complexity of handling all Go Object Types supported by blue
			// log.Printf("GO OBJECT = %#+v", o)
			// decoder := goObjDecoders[o.T].(func([]byte) (any, error))
			// log.Printf("%T", decoder)
			// a, err := decoder(o.Value)
			// if err != nil {
			// 	return newError("`load` error: %s", err)
			// }
			// log.Printf("t = %T, a = %+#v", a, a)
			// switch o := a.(type) {
			// case object.GoObj[color.RGBA]:
			// 	return &o
			// case *object.GoObj[*os.File]:
			// 	return o
			// default:
			// 	return newError("`load` error: %T is not handled", a)
			// }
			return newError("`load` error: Go Object %T not enabled for decoding", o)
		default:
			return obj
		}
	}
}

func GetBuiltinFunWithVm(name string, vm *VM) func(args ...object.Object) object.Object {
	if vm.builtinFuns != nil {
		if builtinFun, ok := vm.builtinFuns[name]; ok {
			return builtinFun
		}
	} else {
		vm.builtinFuns = make(map[string]func(args ...object.Object) object.Object)
	}
	var builtinFun func(args ...object.Object) object.Object
	switch name {
	case "str":
		builtinFun = createStrBuiltinFun(vm)
	case "print":
		builtinFun = createPrintBuiltinFun(vm)
	case "println":
		builtinFun = createPrintLnBuiltinFun(vm)
	case "to_num":
		builtinFun = createToNumBuiltinFun()
	case "_sort":
		builtinFun = createSortBuiltinFun(vm)
	case "_sorted":
		builtinFun = createSortedBuiltinFun(vm)
	case "all":
		builtinFun = createAllBuiltinFun(vm)
	case "any":
		builtinFun = createAnyBuiltinFun(vm)
	case "map":
		builtinFun = createMapBuiltinFun(vm)
	case "filter":
		builtinFun = createFilterBuiltinFun(vm)
	case "load":
		builtinFun = createLoadBuiltinFun(vm)
	default:
		builtinFun = unresolvableBuiltin(name)
	}
	vm.builtinFuns[name] = builtinFun
	return builtinFun
}

// isolatedFramesPool lends full-depth frame arrays to applyFunctionFast and
// applyFunctionFastWithMultipleArgs so repeated callback invocations (map /
// filter / sort keys / dunder calls / ws handlers / spawned processes) do not
// allocate a fresh array per call. The arrays are MaxFrames long because the
// invoked function runs on this array like on a real vm: it can call other
// blue functions, which push more frames (a small fixed-size array here used
// to overflow and panic for callbacks that make nested calls). Slots are
// never read before being written during a run, so reuse across vms is safe.
// The pool holds *[]Frame because putting a slice value would box a new
// interface allocation on every Put.
var isolatedFramesPool = sync.Pool{
	New: func() any {
		frames := make([]Frame, MaxFrames)
		return &frames
	},
}

func (vm *VM) applyFunctionFastWithMultipleArgs(fun object.Object, args []object.Object) object.Object {
	existingFrames := vm.frames
	existingFrameIndex := vm.framesIndex
	existingStackPointer := vm.sp
	framesPtr := isolatedFramesPool.Get().(*[]Frame)
	frames := *framesPtr
	defer isolatedFramesPool.Put(framesPtr)
	vm.frames = frames
	vm.frames[0] = *NewFrame(emptyMainClosure, 0)
	vm.framesIndex = 2
	err := vm.push(fun)
	if err != nil {
		vm.frames = existingFrames
		vm.framesIndex = existingFrameIndex
		vm.sp = existingStackPointer
		return newError("error: %s", err.Error())
	}
	argCount := 0
	for _, arg := range args {
		err = vm.push(arg)
		if err != nil {
			vm.frames = existingFrames
			vm.framesIndex = existingFrameIndex
			vm.sp = existingStackPointer
			return newError("error: %s", err.Error())
		}
		argCount++
	}
	err = vm.executeCallFastFrame(argCount)
	if err != nil {
		vm.frames = existingFrames
		vm.framesIndex = existingFrameIndex
		vm.sp = existingStackPointer
		return newError("error: %s", err.Error())
	}
	err = vm.Run()
	var returnValue object.Object
	if err != nil && err.Error() != consts.NORMAL_EXIT_ON_RETURN {
		returnValue = &object.Error{Message: err.Error()}
	} else {
		returnValue = vm.pop()
	}
	vm.frames = existingFrames
	vm.framesIndex = existingFrameIndex
	vm.sp = existingStackPointer
	return returnValue
}

func (vm *VM) applyFunctionFastRecovered(fun, arg object.Object) (obj object.Object) {
	existingFrames := vm.frames
	existingFrameIndex := vm.framesIndex
	existingStackPointer := vm.sp
	defer func() {
		if r := recover(); r != nil {
			vm.frames = existingFrames
			vm.framesIndex = existingFrameIndex
			vm.sp = existingStackPointer
			obj = newError("function panic: %v", r)
		}
	}()
	return vm.applyFunctionFast(fun, arg)
}

func (vm *VM) applyFunctionFastWithMultipleArgsRecovered(fun object.Object, args []object.Object) (obj object.Object) {
	existingFrames := vm.frames
	existingFrameIndex := vm.framesIndex
	existingStackPointer := vm.sp
	defer func() {
		if r := recover(); r != nil {
			vm.frames = existingFrames
			vm.framesIndex = existingFrameIndex
			vm.sp = existingStackPointer
			obj = newError("function panic: %v", r)
		}
	}()
	return vm.applyFunctionFastWithMultipleArgs(fun, args)
}

func (vm *VM) applyFunctionFast(fun, arg object.Object) object.Object {
	var returnValue object.Object
	if _, isClosure := fun.(*object.Closure); isClosure {
		existingFrames := vm.frames
		existingFrameIndex := vm.framesIndex
		existingStackPointer := vm.sp
		framesPtr := isolatedFramesPool.Get().(*[]Frame)
		frames := *framesPtr
		defer isolatedFramesPool.Put(framesPtr)
		vm.frames = frames
		vm.frames[0] = *NewFrame(emptyMainClosure, 0)
		vm.framesIndex = 2
		err := vm.push(fun)
		if err != nil {
			vm.frames = existingFrames
			vm.framesIndex = existingFrameIndex
			vm.sp = existingStackPointer
			return newError("error: %s", err.Error())
		}
		if arg != nil {
			err = vm.push(arg)
			if err != nil {
				vm.frames = existingFrames
				vm.framesIndex = existingFrameIndex
				vm.sp = existingStackPointer
				return newError("error: %s", err.Error())
			}
		}
		argCount := 0
		if arg != nil {
			argCount++
		}
		err = vm.executeCallFastFrame(argCount)
		if err != nil {
			vm.frames = existingFrames
			vm.framesIndex = existingFrameIndex
			vm.sp = existingStackPointer
			return newError("error: %s", err.Error())
		}
		err = vm.Run()
		if err != nil && err.Error() != consts.NORMAL_EXIT_ON_RETURN {
			returnValue = &object.Error{Message: err.Error()}
		} else {
			returnValue = vm.pop()
		}
		vm.frames = existingFrames
		vm.framesIndex = existingFrameIndex
		vm.sp = existingStackPointer
	} else if _, isBuiltin := fun.(*object.Builtin); isBuiltin {
		err := vm.push(fun)
		if err != nil {
			return newError("error: %s", err.Error())
		}
		err = vm.push(arg)
		if err != nil {
			return newError("error: %s", err.Error())
		}
		err = vm.executeCall(1)
		if err != nil {
			return newError("error: %s", err.Error())
		}
		returnValue = vm.pop()
	} else {
		return newError("%T (%s) is not callable", fun, fun)
	}

	return returnValue
}
