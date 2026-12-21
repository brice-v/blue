package vm

import (
	"blue/code"
	"blue/consts"
	"blue/object"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"maps"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/clbanning/mxj/v2"
	"github.com/gofiber/fiber/v3"
)

const fiberCtxFunctionStateKey = "blue.ctx.functions.state"

func executeIntegerRangeOperator(leftVal, rightVal int64) object.Object {
	var i int64

	if leftVal < rightVal {
		size := rightVal - leftVal + 1
		listElems := make([]object.Object, size)
		for i = leftVal; i <= rightVal; i++ {
			listElems[i-leftVal] = object.NewInteger(i)
		}
		return &object.List{Elements: listElems}
	} else if rightVal < leftVal {
		size := leftVal - rightVal + 1
		listElems := make([]object.Object, size)
		for i = leftVal; i >= rightVal; i-- {
			listElems[leftVal-i] = object.NewInteger(i)
		}
		return &object.List{Elements: listElems}
	}
	// When they are equal just return a value (leftVal in this case)
	return &object.List{Elements: []object.Object{object.NewInteger(leftVal)}}
}

func executeIntegerNonInclusiveRangeOperator(leftVal, rightVal int64) object.Object {
	var i int64

	if leftVal < rightVal {
		size := rightVal - leftVal
		listElems := make([]object.Object, size)
		for i = leftVal; i < rightVal; i++ {
			listElems[i-leftVal] = object.NewInteger(i)
		}
		return &object.List{Elements: listElems}
	} else if rightVal < leftVal {
		size := leftVal - rightVal
		listElems := make([]object.Object, size)
		for i = leftVal; i > rightVal; i-- {
			listElems[leftVal-i] = object.NewInteger(i)
		}
		return &object.List{Elements: listElems}
	}
	return &object.List{Elements: []object.Object{}}
}

func NewGoObj[T any](obj T) *object.GoObj[T] {
	gob := &object.GoObj[T]{Value: obj, Id: object.GoObjId.Add(1)}
	// Note: This is disabled for now due to the complexity of handling all Go Object Types supported by blue
	// t := fmt.Sprintf("%T", gob)
	// if _, ok := goObjDecoders[t]; !ok {
	// 	goObjDecoders[t] = gob.Decoder
	// }
	return gob
}

func newError(format string, a ...any) *object.Error {
	return &object.Error{Message: fmt.Sprintf(format, a...)}
}

func newPositionalTypeError(funName string, pos int, expectedType object.Type, currentType object.Type) *object.Error {
	return newError("PositionalTypeError: `%s` expects argument %d to be %s. got=%s", funName, pos, expectedType, currentType)
}

func newPositionalTypeErrorForGoObj(funName string, pos int, expectedType object.Type, currentObj any) *object.Error {
	return newError("PositionalTypeError: `%s` expects argument %d to be %s. got=%T", funName, pos, expectedType, currentObj)
}

func newInvalidArgCountError(funName string, got, want int, otherCount string) *object.Error {
	if otherCount == "" {
		return newError("InvalidArgCountError: `%s` wrong number of args. got=%d, want=%d", funName, got, want)
	}
	return newError("InvalidArgCountError: `%s` wrong number of args. got=%d, want=%d %s", funName, got, want, otherCount)
}

func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

func nativeToBooleanObject(b bool) *object.Boolean {
	if b {
		return object.TRUE
	}
	return object.FALSE
}

// for now everything that is not null or false returns true
func isTruthy(obj object.Object) bool {
	switch o := obj.(type) {
	case *object.Null:
		return false
	case *object.Boolean:
		return o.Value
	case *object.Map:
		return len(o.Pairs.Keys) > 0
	case *object.List:
		return len(o.Elements) > 0
	case *object.Set:
		return len(o.Elements.Keys) > 0
	default:
		return true
	}
}

// isError is the helper function to determine if an object is an error
func isError(obj object.Object) bool {
	if obj != nil {
		_, isError := obj.(*object.Error)
		return isError
	}
	return false
}

func matches(left, right object.Object) bool {
	if left.Type() != right.Type() {
		return false
	}
	switch left.Type() {
	case object.MAP_OBJ:
		return matchMap(left.(*object.Map), right.(*object.Map))
	case object.LIST_OBJ:
		return matchList(left.(*object.List), right.(*object.List))
	case object.SET_OBJ:
		return matchSet(left.(*object.Set), right.(*object.Set))
	case object.BLUE_STRUCT_OBJ:
		return matchStruct(left.(*object.BlueStruct), right.(*object.BlueStruct))
	default:
		if isPrimitive(left.Type()) {
			return matchPrimitive(left, right)
		}
		return object.HashObject(left) == object.HashObject(right)
	}
}

func isPrimitive(t object.Type) bool {
	switch t {
	case object.STRING_OBJ, object.INTEGER_OBJ, object.UINTEGER_OBJ, object.FLOAT_OBJ, object.BIG_INTEGER_OBJ, object.BIG_FLOAT_OBJ, object.BOOLEAN_OBJ:
		return true
	default:
		return false
	}
}

func matchMap(left, right *object.Map) bool {
	keys := left.Pairs.Keys
	for _, k := range keys {
		leftPair, _ := left.Pairs.Get(k)
		if leftPair.Key == object.VM_IGNORE {
			continue
		}
		rightPair, ok := right.Pairs.Get(k)
		if !ok {
			return false
		}
		// Both keys matched at this point, check values
		if leftPair.Value == object.VM_IGNORE {
			continue
		}
		if leftPair.Value.Type() != rightPair.Value.Type() {
			return false
		}
		if isPrimitive(leftPair.Value.Type()) && matchPrimitive(leftPair.Value, rightPair.Value) {
			continue
		} else if leftPair.Value.Type() == object.MAP_OBJ && matchMap(leftPair.Value.(*object.Map), rightPair.Value.(*object.Map)) {
			continue
		} else if leftPair.Value.Type() == object.LIST_OBJ && matchList(leftPair.Value.(*object.List), rightPair.Value.(*object.List)) {
			continue
		} else if leftPair.Value.Type() == object.SET_OBJ && matchSet(leftPair.Value.(*object.Set), rightPair.Value.(*object.Set)) {
			continue
		} else if leftPair.Value.Type() == object.BLUE_STRUCT_OBJ && matchStruct(leftPair.Value.(*object.BlueStruct), rightPair.Value.(*object.BlueStruct)) {
			continue
		} else if object.HashObject(leftPair.Value) == object.HashObject(rightPair.Value) {
			continue
		} else {
			return false
		}
	}
	return true
}

func matchList(left, right *object.List) bool {
	if len(left.Elements) != len(right.Elements) {
		return false
	}
	for i := range left.Elements {
		leftElem := left.Elements[i]
		rightElem := right.Elements[i]
		if leftElem == object.VM_IGNORE {
			continue
		}
		if leftElem.Type() != rightElem.Type() {
			return false
		}
		if isPrimitive(leftElem.Type()) && matchPrimitive(leftElem, rightElem) {
			continue
		} else if leftElem.Type() == object.MAP_OBJ && matchMap(leftElem.(*object.Map), rightElem.(*object.Map)) {
			continue
		} else if leftElem.Type() == object.LIST_OBJ && matchList(leftElem.(*object.List), rightElem.(*object.List)) {
			continue
		} else if leftElem.Type() == object.SET_OBJ && matchSet(leftElem.(*object.Set), rightElem.(*object.Set)) {
			continue
		} else if leftElem.Type() == object.BLUE_STRUCT_OBJ && matchStruct(leftElem.(*object.BlueStruct), rightElem.(*object.BlueStruct)) {
			continue
		} else if object.HashObject(leftElem) == object.HashObject(rightElem) {
			continue
		} else {
			return false
		}
	}
	return true
}

func matchSet(left, right *object.Set) bool {
	for _, lk := range left.Elements.Keys {
		leftPair, _ := left.Elements.Get(lk)
		if leftPair.Value == object.VM_IGNORE {
			continue
		}
		found := false
		for _, rk := range right.Elements.Keys {
			rightPair, _ := right.Elements.Get(rk)
			if matches(leftPair.Value, rightPair.Value) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func matchStruct(left, right *object.BlueStruct) bool {
	for i, field := range left.Fields {
		leftVal := left.Values[i]
		if leftVal == object.VM_IGNORE {
			continue
		}
		rightVal, _ := right.Get(field)
		if rightVal == nil {
			return false
		}
		if leftVal.Type() != rightVal.Type() {
			return false
		}
		if !matches(leftVal, rightVal) {
			return false
		}
	}
	return true
}

func matchPrimitive(left, right object.Object) bool {
	switch left.Type() {
	case object.STRING_OBJ:
		return left.(*object.Stringo).Value == right.(*object.Stringo).Value
	case object.INTEGER_OBJ:
		return left.(*object.Integer).Value == right.(*object.Integer).Value
	case object.UINTEGER_OBJ:
		return left.(*object.UInteger).Value == right.(*object.UInteger).Value
	case object.FLOAT_OBJ:
		return left.(*object.Float).Value == right.(*object.Float).Value
	case object.BIG_INTEGER_OBJ:
		return left.(*object.BigInteger).Value.Cmp(right.(*object.BigInteger).Value) == 0
	case object.BIG_FLOAT_OBJ:
		return left.(*object.BigFloat).Value.Equal(right.(*object.BigFloat).Value)
	case object.BOOLEAN_OBJ:
		return left.(*object.Boolean).Value == right.(*object.Boolean).Value
	default:
		return false
	}
}

func isBooleanOperator(op code.Opcode) bool {
	return op == code.OpEqual || op == code.OpNotEqual || op == code.OpAnd || op == code.OpOr || op == code.OpNot
}

// goObjectToBlueObject will only work for simple go types
func goObjectToBlueObject(goObject any) (object.Object, error) {
	switch obj := goObject.(type) {
	case string:
		return &object.Stringo{Value: obj}, nil
	case int:
		return object.NewInteger(int64(obj)), nil
	case int64:
		return object.NewInteger(obj), nil
	case uint:
		return &object.UInteger{Value: uint64(obj)}, nil
	case uint64:
		return &object.UInteger{Value: obj}, nil
	case float32:
		return &object.Float{Value: float64(obj)}, nil
	case float64:
		return &object.Float{Value: obj}, nil
	case bool:
		x := nativeToBooleanObject(obj)
		return x, nil
	case nil:
		return object.NULL, nil
	case []any:
		l := &object.List{Elements: make([]object.Object, len(obj))}
		for i, e := range obj {
			val, err := goObjectToBlueObject(e)
			if err != nil {
				return nil, err
			}
			l.Elements[i] = val
		}
		return l, nil
	case map[string]any:
		m := &object.Map{Pairs: object.NewPairsMap()}
		for k, v := range obj {
			key := &object.Stringo{Value: k}
			hashKey := object.HashObject(key)
			hk := object.HashKey{
				Type:  object.STRING_OBJ,
				Value: hashKey,
			}
			val, err := goObjectToBlueObject(v)
			if err != nil {
				return nil, err
			}
			m.Pairs.Set(hk, object.MapPair{
				Key:   key,
				Value: val,
			})
		}
		return m, nil
	case *object.OrderedMap2[string, any]:
		m := &object.Map{Pairs: object.NewPairsMap()}
		for _, k := range obj.Keys {
			v, _ := obj.Get(k)
			key := &object.Stringo{Value: k}
			hk := object.HashKey{
				Type:  object.STRING_OBJ,
				Value: object.HashObject(key),
			}
			val, err := goObjectToBlueObject(v)
			if err != nil {
				return nil, err
			}
			m.Pairs.Set(hk, object.MapPair{
				Key:   key,
				Value: val,
			})
		}
		return m, nil
	case *object.OrderedMap2[int64, any]:
		m := &object.Map{Pairs: object.NewPairsMap()}
		for _, k := range obj.Keys {
			v, _ := obj.Get(k)
			key := object.NewInteger(k)
			hk := object.HashKey{
				Type:  object.INTEGER_OBJ,
				Value: object.HashObject(key),
			}
			val, err := goObjectToBlueObject(v)
			if err != nil {
				return nil, err
			}
			m.Pairs.Set(hk, object.MapPair{
				Key:   key,
				Value: val,
			})
		}
		return m, nil
	case *object.OrderedMap2[float64, any]:
		m := &object.Map{Pairs: object.NewPairsMap()}
		for _, k := range obj.Keys {
			v, _ := obj.Get(k)
			key := &object.Float{Value: k}
			hk := object.HashKey{
				Type:  object.FLOAT_OBJ,
				Value: object.HashObject(key),
			}
			val, err := goObjectToBlueObject(v)
			if err != nil {
				return nil, err
			}
			m.Pairs.Set(hk, object.MapPair{
				Key:   key,
				Value: val,
			})
		}
		return m, nil
	case *object.OrderedMap2[uint64, object.SetPairGo]:
		set := &object.Set{Elements: object.NewOrderedMap[uint64, object.SetPair]()}
		for _, k := range obj.Keys {
			v, _ := obj.Get(k)
			val, err := goObjectToBlueObject(v.Value)
			if err != nil {
				return nil, err
			}
			set.Elements.Set(k, object.SetPair{Value: val, Present: v.Present})
		}
		return set, nil
	default:
		return nil, fmt.Errorf("goObjectToBlueObject: TODO: Type currently unsupported: (%T)", obj)
	}
}

func blueObjectToGoObject(blueObject object.Object) (any, error) {
	if blueObject == nil {
		return nil, fmt.Errorf("blueObjectToGoObject: blueObject must not be nil")
	}
	switch blueObject.Type() {
	case object.STRING_OBJ:
		return blueObject.(*object.Stringo).Value, nil
	case object.INTEGER_OBJ:
		return blueObject.(*object.Integer).Value, nil
	case object.FLOAT_OBJ:
		return blueObject.(*object.Float).Value, nil
	case object.NULL_OBJ:
		return nil, nil
	case object.BOOLEAN_OBJ:
		return blueObject.(*object.Boolean).Value, nil
	case object.MAP_OBJ:
		m := blueObject.(*object.Map)
		allInts := true
		allFloats := true
		allStrings := true
		for _, k := range m.Pairs.Keys {
			mp, _ := m.Pairs.Get(k)
			allInts = allInts && mp.Key.Type() == object.INTEGER_OBJ
			allFloats = allFloats && mp.Key.Type() == object.FLOAT_OBJ
			allStrings = allStrings && mp.Key.Type() == object.STRING_OBJ
		}
		if !allStrings && !allFloats && !allInts {
			return nil, fmt.Errorf("blueObjectToGoObject: Map must only have STRING, INTEGER, or FLOAT keys")
		}
		if allStrings {
			pairs := object.NewOrderedMap[string, any]()
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == object.MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*object.Stringo).Value, val)
			}
			return pairs, nil
		} else if allInts {
			pairs := object.NewOrderedMap[int64, any]()
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == object.MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*object.Integer).Value, val)
			}
			return pairs, nil
		} else {
			// Floats
			pairs := object.NewOrderedMap[float64, any]()
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == object.MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*object.Float).Value, val)
			}
			return pairs, nil
		}
	case object.LIST_OBJ:
		l := blueObject.(*object.List).Elements
		elements := make([]any, len(l))
		for i, e := range l {
			if e.Type() == object.LIST_OBJ {
				return nil, fmt.Errorf("blueObjectToGoObject: List of lists unsupported")
			}
			val, err := blueObjectToGoObject(e)
			if err != nil {
				return nil, err
			}
			elements[i] = val
		}
		return elements, nil
	case object.SET_OBJ:
		s := blueObject.(*object.Set)
		set := object.NewOrderedMap[uint64, object.SetPairGo]()
		for _, k := range s.Elements.Keys {
			v, _ := s.Elements.Get(k)
			val, err := blueObjectToGoObject(v.Value)
			if err != nil {
				return nil, err
			}
			set.Set(k, object.SetPairGo{Value: val, Present: struct{}{}})
		}
		return set, nil
	default:
		return nil, fmt.Errorf("blueObjectToGoObject: TODO: Type currently unsupported: %s (%T)", blueObject.Type(), blueObject)
	}
}

func (vm *VM) buildSliceFrom(maybeSliceable, start, stop, step object.Object) object.Object {
	if maybeSliceable.Type() == object.TENSOR_OBJ {
		return vm.buildTensorSlice(maybeSliceable.(*object.Tensor), start, stop, step)
	}
	if maybeSliceable.Type() != object.LIST_OBJ && maybeSliceable.Type() != object.STRING_OBJ && maybeSliceable.Type() != object.SET_OBJ {
		return newError("slice cannot be created with type: %s", maybeSliceable.Type())
	}
	if start.Type() != object.INTEGER_OBJ {
		return newError("slice cannot be created with start index type: %s", start.Type())
	}
	if stop.Type() != object.INTEGER_OBJ {
		return newError("slice cannot be created with stop index type: %s", stop.Type())
	}
	if step != nil && step.Type() != object.INTEGER_OBJ {
		return newError("slice cannot be created with step size type: %s", step.Type())
	}
	minSliceIndex := int(start.(*object.Integer).Value)
	maxSliceIndex := int(stop.(*object.Integer).Value)
	stepInt := 1
	if step != nil {
		stepInt = int(step.(*object.Integer).Value)
		if stepInt <= 0 {
			return newError("slice cannot be created with a step size of %d", stepInt)
		}
	}
	if maybeSliceable.Type() == object.LIST_OBJ {
		var result []object.Object
		elems := maybeSliceable.(*object.List).Elements
		elemLen := len(elems)
		if minSliceIndex < 0 || maxSliceIndex > elemLen {
			return newError("slice index out of bounds. %d, %d for len %d", minSliceIndex, maxSliceIndex, elemLen)
		}
		result = []object.Object{}
		for i := minSliceIndex; i < maxSliceIndex; i += stepInt {
			result = append(result, elems[i])
		}
		return &object.List{Elements: result}
	} else if maybeSliceable.Type() == object.SET_OBJ {
		s := maybeSliceable.(*object.Set)
		elemLen := s.Elements.Len()
		if minSliceIndex < 0 || maxSliceIndex > elemLen {
			return newError("slice index out of bounds. %d, %d for len %d", minSliceIndex, maxSliceIndex, elemLen)
		}
		result := object.NewSetElementsWithSize(elemLen)
		for i := minSliceIndex; i < maxSliceIndex; i += stepInt {
			sp := s.Elements.Keys[i]
			obj, _ := s.Elements.Get(sp)
			result.Set(sp, obj)
		}
		return &object.Set{Elements: result}
	} else {
		s := maybeSliceable.(*object.Stringo).Value
		elemLen := utf8.RuneCountInString(s)
		if minSliceIndex < 0 || maxSliceIndex > elemLen {
			return newError("slice index out of bounds. %d, %d for len %d", minSliceIndex, maxSliceIndex, elemLen)
		}
		if stepInt == 1 {
			// Slice by byte range of the requested runes instead of copying
			// the whole string into a []rune first.
			if sub, ok := object.RuneRange(s, int64(minSliceIndex), int64(maxSliceIndex)); ok {
				return object.NewString(sub)
			}
			// Invalid UTF-8 in the window: reproduce the previous []rune
			// slicing behavior exactly.
			sliceable := []rune(s)
			result := sliceable[minSliceIndex:maxSliceIndex]
			return &object.Stringo{Value: string(result)}
		}
		return object.NewString(object.RuneRangeStep(s, int64(minSliceIndex), int64(maxSliceIndex), int64(stepInt)))
	}
}

// TODO: Doesnt work properly currently, mostly here as a stub
func getErrorTokenTraceAsJson(vm *VM) any {
	return getErrorTokenTraceAsJsonWithError(vm, "")
}

func getErrorTokenTraceAsJsonWithError(vm *VM, errorMsg string) any {
	var disableHttpServerDebug bool
	disableHttpServerDebugStr := os.Getenv(consts.BLUE_DISABLE_HTTP_SERVER_DEBUG)
	disableHttpServerDebug, err := strconv.ParseBool(disableHttpServerDebugStr)
	if err != nil {
		disableHttpServerDebug = false
	}
	var errors []string
	if errorMsg == "" {
		errors = []string{}
	} else {
		errors = []string{errorMsg}
	}
	if !disableHttpServerDebug {
		// for e.ErrorTokens.Len() > 0 {
		// 	firstPart, carat := lexer.GetErrorLineMessageForJson(e.ErrorTokens.PopBack())
		// 	errors = append(errors, firstPart, carat)
		// }
		fmt.Println("`http handler` error: " + errorMsg)
		for _, err := range errors {
			fmt.Printf("%s\n", err)
		}
	}
	return errors
}

func prepareAndApplyHttpHandleFn(vm *VM, fn *object.Closure, c fiber.Ctx, method string) (*VM, object.Object) {
	isGet := method == "GET"
	isDelete := method == "DELETE"
	methodLower := strings.ToLower(method)
	defer expireCtxFunctions(c)
	handlerFn := cloneHandlerClosure(fn)
	if !isGet && !isDelete {
		handleSpecialFunctionArgs2(handlerFn, methodLower+"_values", c)
	}
	handleSpecialFunctionArgs2(handlerFn, "query_params", c)
	fnArgs := getAndSetHttpParams(handlerFn, c)
	handlerVM := vm.CloneForHTTPHandler(vm.PID)
	return handlerVM, handlerVM.applyFunctionFastWithMultipleArgs(handlerFn, fnArgs)
}

func handleSpecialFunctionArgs2(fn *object.Closure, varName string, c fiber.Ctx) {
	if fn.Fun.SpecialFunctionParameters == nil {
		return
	}
	for i, p := range fn.Fun.Parameters {
		if !fn.Fun.ParameterHasDefault[i] {
			continue
		}
		key := object.NameIndexKey{Name: p, Index: i}
		switch p {
		case "query_params":
			fn.Fun.WithSpecialFunctionParameters(func(sfp map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
				if objectMap, ok := sfp[key]; ok {
					for k := range objectMap {
						objectMap[k] = &object.Stringo{Value: c.Query(k.Name)}
					}
				}
			})
		case "cookies":
			fn.Fun.WithSpecialFunctionParameters(func(sfp map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
				if objectMap, ok := sfp[key]; ok {
					for k := range objectMap {
						objectMap[k] = &object.Stringo{Value: c.Cookies(k.Name)}
					}
				}
			})
		case varName:
			contentType := c.Get("Content-Type")
			bodyObj, err := decodeBodyToObject(contentType, c.Body())
			fn.Fun.WithSpecialFunctionParameters(func(sfp map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
				if objectMap, ok := sfp[key]; ok {
					for k := range objectMap {
						if err != nil {
							objectMap[k] = &object.Error{Message: err.Error()}
							continue
						}
						s := k.Name
						if m, ok := bodyObj.(*object.Map); ok {
							if pair, found := m.GetStrKey(s); found {
								objectMap[k] = pair.Value
								continue
							}
						}
						objectMap[k] = &object.Stringo{Value: c.FormValue(s)}
					}
				}
			})
		}
	}
}

func decodeBodyToObject(contentType string, body []byte) (object.Object, error) {
	if strings.Contains(contentType, "json") {
		obj := object.FromJSONBytes(body)
		if isError(obj) {
			return nil, fmt.Errorf("%s", obj.(*object.Error).Message)
		}
		if _, ok := obj.(*object.Map); !ok {
			return nil, fmt.Errorf("json body must be an object")
		}
		return normalizeJSONBodyNumbers(obj), nil
	}
	if !strings.Contains(contentType, "xml") {
		return nil, nil
	}
	var v map[string]any
	reader := bytes.NewReader(body)
	_ = xml.NewDecoder(reader).Decode(&v)
	if v == nil {
		v = make(map[string]any)
	}
	for {
		mv, err := mxj.NewMapXmlReader(reader)
		if err != nil || mv == nil {
			break
		}
		maps.Copy(v, mv)
	}
	return decodeInterfaceToObject(v), nil
}

func normalizeJSONBodyNumbers(obj object.Object) object.Object {
	switch x := obj.(type) {
	case *object.Integer:
		return &object.Float{Value: float64(x.Value)}
	case *object.List:
		for i, e := range x.Elements {
			x.Elements[i] = normalizeJSONBodyNumbers(e)
		}
		return x
	case *object.Map:
		for _, hk := range x.Pairs.Keys {
			pair, ok := x.Pairs.Get(hk)
			if !ok {
				continue
			}
			pair.Value = normalizeJSONBodyNumbers(pair.Value)
			x.Pairs.Set(hk, pair)
		}
		return x
	default:
		return obj
	}
}

func decodeInterfaceToObject(value any) object.Object {
	switch x := value.(type) {
	case int64:
		return &object.Integer{Value: x}
	case float64:
		return &object.Float{Value: x}
	case string:
		return &object.Stringo{Value: x}
	case bool:
		return nativeToBooleanObject(x)
	case []any:
		list := &object.List{Elements: make([]object.Object, len(x))}
		for i, e := range x {
			list.Elements[i] = decodeInterfaceToObject(e)
		}
		return list
	case map[string]any:
		m := object.NewMapWithSize(len(x))
		for k, v := range x {
			m.SetStrKey(k, decodeInterfaceToObject(v))
		}
		return m
	case *object.OrderedMap2[string, any]:
		m := object.NewMapWithSize(len(x.Keys))
		for _, k := range x.Keys {
			v, _ := x.Get(k)
			m.SetStrKey(k, decodeInterfaceToObject(v))
		}
		return m
	case nil:
		// null json object would come to here
		return object.NULL
	default:
		return newError("decodeInterfaceToObject: unsupported type %T", value)
	}
}

func getAndSetHttpParams(fn *object.Closure, c fiber.Ctx) []object.Object {
	fnArgs := make([]object.Object, len(fn.Fun.Parameters))
	for i, v := range fn.Fun.Parameters {
		switch v {
		case "headers":
			fnArgs[i] = getReqHeaderMapObj(c)
		case "request":
			fnArgs[i] = getReqRequestMapObj(c)
		case "ctx", "context":
			fnArgs[i] = getCtxFunctionMapObj(c)
		default:
			fnArgs[i] = &object.Stringo{Value: c.Params(v)}
		}
	}
	return fnArgs
}

func getReqRequestMapObj(c fiber.Ctx) object.Object {
	req := c.Request()
	m := object.NewMapWithSize(11)
	m.SetStrKey("method", &object.Stringo{Value: c.Method()})
	m.SetStrKey("proto", &object.Stringo{Value: c.Scheme()})
	m.SetStrKey("uri", &object.Stringo{Value: string(req.URI().FullURI())})
	m.SetStrKey("scheme", &object.Stringo{Value: string(req.URI().Scheme())})
	m.SetStrKey("host", &object.Stringo{Value: string(req.URI().Host())})
	m.SetStrKey("request_uri", &object.Stringo{Value: string(req.URI().RequestURI())})
	m.SetStrKey("hash", &object.Stringo{Value: string(req.URI().Hash())})
	m.SetStrKey("headers", getReqHeaderMapObj(c))
	m.SetStrKey("ip", &object.Stringo{Value: c.IP()})
	m.SetStrKey("is_from_local", nativeToBooleanObject(c.IsFromLocal()))
	m.SetStrKey("is_secure", nativeToBooleanObject(c.Secure()))
	return m
}

func getReqHeaderMapObj(c fiber.Ctx) object.Object {
	headers := c.GetReqHeaders()
	headerKeys := make([]string, len(headers))
	m := object.NewMapWithSize(len(headers))
	i := 0
	for k := range headers {
		headerKeys[i] = k
		i++
	}
	// Sort by key to always have the headers in order
	sort.Strings(headerKeys)
	for i := 0; i < len(headers); i++ {
		values := headers[headerKeys[i]]
		var value string
		if len(values) == 1 {
			value = values[0]
		} else {
			value = strings.Join(values, ", ")
		}
		m.SetStrKey(headerKeys[i], &object.Stringo{Value: value})
	}
	return m
}

type ctxFunctionState struct {
	expired atomic.Bool
}

func expireCtxFunctions(c fiber.Ctx) {
	if state, ok := c.Locals(fiberCtxFunctionStateKey).(*ctxFunctionState); ok {
		state.expired.Store(true)
	}
}

func ctxFunctionsActive(c fiber.Ctx) bool {
	state, ok := c.Locals(fiberCtxFunctionStateKey).(*ctxFunctionState)
	return ok && !state.expired.Load()
}

func getCtxFunctionMapObj(c fiber.Ctx) object.Object {
	state := &ctxFunctionState{}
	c.Locals(fiberCtxFunctionStateKey, state)
	m := object.NewMapWithSize(5)
	m.SetStrKey("clear_cookie", &object.Builtin{
		Name: "clear_cookie",
		Fun: func(args ...object.Object) object.Object {
			if !ctxFunctionsActive(c) {
				return newError("`clear_cookie` error: request context has expired")
			}
			cookieArgs := []string{}
			for i, arg := range args {
				if args[i].Type() != object.STRING_OBJ {
					return newPositionalTypeError("clear_cookie", i+1, object.STRING_OBJ, args[i].Type())
				}
				cookie := arg.(*object.Stringo).Value
				cookieArgs = append(cookieArgs, cookie)
			}
			c.ClearCookie(cookieArgs...)
			return object.NULL
		},
	})
	m.SetStrKey("set_cookie", &object.Builtin{
		Name: "set_cookie",
		Fun: func(args ...object.Object) object.Object {
			// Arg len should be 1
			// Arg should be map
			// Map requires name - all the rest could be empty
			if len(args) != 1 {
				return newInvalidArgCountError("set_cookie", len(args), 1, "")
			}
			if args[0].Type() != object.MAP_OBJ {
				return newPositionalTypeError("set_cookie", 1, object.MAP_OBJ, args[0].Type())
			}
			if !ctxFunctionsActive(c) {
				return newError("`set_cookie` error: request context has expired")
			}
			jsonO := object.BlueObjToJsonObject(args[0])
			if isError(jsonO) {
				return newError("`set_cookie` error: %s", jsonO.(*object.Error).Message)
			}
			if jj, ok := jsonO.(*object.Stringo); ok {
				cookie := new(fiber.Cookie)
				err := json.Unmarshal([]byte(jj.Value), cookie)
				if err != nil {
					return newError("`set_cookie` error: %s", err.Error())
				}
				if cookie.Domain == "" {
					cookie.Domain = strings.Split(c.Hostname(), ":")[0]
				}
				c.Cookie(cookie)
			}
			return object.NULL
		},
	})
	m.SetStrKey("get_cookie", &object.Builtin{
		Name: "get_cookie",
		Fun: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newInvalidArgCountError("get_cookie", len(args), 1, "")
			}
			if args[0].Type() != object.STRING_OBJ {
				return newPositionalTypeError("get_cookie", 1, object.STRING_OBJ, args[0].Type())
			}
			if !ctxFunctionsActive(c) {
				return newError("`get_cookie` error: request context has expired")
			}
			return &object.Stringo{Value: c.Cookies(args[0].(*object.Stringo).Value)}
		},
	})
	m.SetStrKey("set_local", &object.Builtin{
		Name: "set_local",
		Fun: func(args ...object.Object) object.Object {
			if len(args) != 2 {
				return newInvalidArgCountError("set_local", len(args), 2, "")
			}
			if isError(args[0]) {
				return args[0]
			}
			if isError(args[1]) {
				return args[1]
			}
			if !ctxFunctionsActive(c) {
				return newError("`set_local` error: request context has expired")
			}
			a, err := blueObjectToGoObject(args[0])
			if err != nil {
				return newError("`set_local` error: %s", err.Error())
			}
			b, err := blueObjectToGoObject(args[1])
			if err != nil {
				return newError("`set_local` error: %s", err.Error())
			}
			c.Locals(a, b)
			return object.NULL
		},
	})
	m.SetStrKey("get_local", &object.Builtin{
		Name: "get_local",
		Fun: func(args ...object.Object) object.Object {
			if len(args) != 1 {
				return newInvalidArgCountError("get_local", len(args), 1, "")
			}
			if isError(args[0]) {
				return args[0]
			}
			if !ctxFunctionsActive(c) {
				return newError("`get_local` error: request context has expired")
			}
			a, err := blueObjectToGoObject(args[0])
			if err != nil {
				return newError("`get_local` error: %s", err.Error())
			}
			localObj := c.Locals(a)
			obj, err := goObjectToBlueObject(localObj)
			if err != nil {
				return newError("`get_local` error: Locals variable was not an object. got=%s", err.Error())
			}
			return obj
		},
	})
	return m
}

func tryGetHttpActionAndMap(respObj object.Object) (isAction bool, action string, m *object.OrderedMap2[string, any]) {
	isAction, action, m = false, "", nil
	mapObj, ok := respObj.(*object.Map)
	if !ok || !mapObj.IsHTTPAction {
		return
	}
	mObj, err := blueObjectToGoObject(respObj)
	if err == nil {
		if mm, ok := mObj.(*object.OrderedMap2[string, any]); ok {
			if kt, ok := mm.Get("t"); ok {
				if kts, ok := kt.(string); ok {
					if strings.Contains(kts, "http/") {
						// Now we know this is good to use
						isAction = true
						action = strings.Split(kts, "/")[1]
						m = mm
						return
					}
				}
			}
		}
	}
	return
}

func (vm *VM) pushSpecialFunctionParameter(parameterIndex, listIndex int) error {
	var (
		found  bool
		result object.Object
	)
	vm.currentFrame().cl.Fun.WithSpecialFunctionParameters(func(sfp map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
		for k, v := range sfp {
			if k.Index != parameterIndex {
				continue
			}
			for kk, vv := range v {
				if kk.Index != listIndex {
					continue
				}
				found = true
				result = vv
				return
			}
		}
	})
	if !found {
		// Default behavior if not found is to put empty string
		return vm.push(object.EmptyString)
	}
	return vm.push(result)
}

func (vm *VM) pushSpecialFunctionParameter2(name string) error {
	var (
		found  bool
		result object.Object
	)
	vm.currentFrame().cl.Fun.WithSpecialFunctionParameters(func(sfp map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
		for _, v := range sfp {
			for kk, vv := range v {
				if vv == nil || kk.Name != name {
					continue
				}
				found = true
				result = vv
				return
			}
		}
	})
	if !found {
		// Default behavior if not found is to put empty string
		return vm.push(object.EmptyString)
	}
	return vm.push(result)
}

func (vm *VM) executeEvalOperation(strToEval object.Object) error {
	str, ok := strToEval.(*object.Stringo)
	if !ok {
		err := vm.push(newError("value after `eval` must be STRING. got %s", strToEval.Type()))
		if err != nil {
			return err
		}
	} else {
		result := vmStr(str.Value)
		return vm.push(result)
	}
	return nil
}

func (vm *VM) CustomInspect(arg object.Object) string {
	var inspectedStr string
	if fn, ok := object.HasDunderFun(object.DunderStr, arg); ok {
		resultObj := vm.applyFunctionFast(fn, nil)
		if resultObj == nil || resultObj.Type() != object.STRING_OBJ {
			inspectedStr = arg.Inspect()
		} else {
			inspectedStr = resultObj.(*object.Stringo).Value
		}
	} else {
		inspectedStr = arg.Inspect()
	}
	return inspectedStr
}
