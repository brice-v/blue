package object

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os/exec"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
)

const (
	maxSerializeDepth = 512
	MaxJSONDepth      = 512
)

func CreateBasicMapObject(objType string, objValue uint64) *Map {
	m := NewMapWithSize(2)
	m.SetStrKey("t", &Stringo{Value: objType})
	m.SetStrKey("v", &UInteger{Value: objValue})
	return m
}

func CreateBasicMapObjectForGoObj[T any](objType string, goObj *GoObj[T]) *Map {
	m := NewMapWithSize(2)
	m.SetStrKey("t", &Stringo{Value: objType})
	m.SetStrKey("v", goObj)
	return m
}

func NewMapWithSize(size int) *Map {
	return &Map{Pairs: NewPairsMapWithSize(size)}
}

func createHelpStringForObject(name, desc string, obj Object) string {
	return fmt.Sprintf("Help:    `%s` %s\nType:    '%s'\nInspect: %s", name, desc, obj.Type(), obj.Inspect())
}

func IsCollectionType(t Type) bool {
	return t == LIST_OBJ || t == SET_OBJ || t == MAP_OBJ
}

// newError is the wrapper function to add an error to the evaluator
func newError(format string, a ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, a...)}
}

func newPositionalTypeError(funName string, pos int, expectedType Type, currentType Type) *Error {
	return newError("PositionalTypeError: `%s` expects argument %d to be %s. got=%s", funName, pos, expectedType, currentType)
}

func newPositionalTypeErrorForGoObj(funName string, pos int, expectedType Type, currentObj any) *Error {
	return newError("PositionalTypeError: `%s` expects argument %d to be %s. got=%T", funName, pos, expectedType, currentObj)
}

func newInvalidArgCountError(funName string, got, want int, otherCount string) *Error {
	if otherCount == "" {
		return newError("InvalidArgCountError: `%s` wrong number of args. got=%d, want=%d", funName, got, want)
	}
	return newError("InvalidArgCountError: `%s` wrong number of args. got=%d, want=%d %s", funName, got, want, otherCount)
}

func anyBlueObjectToGoObject(blueObject Object) (any, error) {
	if blueObject == nil {
		return nil, fmt.Errorf("blueObjectToGoObject: blueObject must not be nil")
	}
	switch blueObject.Type() {
	case STRING_OBJ, INTEGER_OBJ, FLOAT_OBJ, NULL_OBJ, BOOLEAN_OBJ, MAP_OBJ, LIST_OBJ, SET_OBJ:
		return blueObjectToGoObject(blueObject)
	case UINTEGER_OBJ:
		return blueObject.(*UInteger).Value, nil
	default:
		return nil, fmt.Errorf("blueObjectToGoObject: TODO: Type currently unsupported: %s (%T)", blueObject.Type(), blueObject)
	}
}

func blueObjectToGoObject(blueObject Object) (any, error) {
	if blueObject == nil {
		return nil, fmt.Errorf("blueObjectToGoObject: blueObject must not be nil")
	}
	switch blueObject.Type() {
	case STRING_OBJ:
		return blueObject.(*Stringo).Value, nil
	case INTEGER_OBJ:
		return blueObject.(*Integer).Value, nil
	case FLOAT_OBJ:
		return blueObject.(*Float).Value, nil
	case NULL_OBJ:
		return nil, nil
	case BOOLEAN_OBJ:
		return blueObject.(*Boolean).Value, nil
	case MAP_OBJ:
		m := blueObject.(*Map)
		allInts := true
		allFloats := true
		allStrings := true
		for _, k := range m.Pairs.Keys {
			mp, _ := m.Pairs.Get(k)
			allInts = allInts && mp.Key.Type() == INTEGER_OBJ
			allFloats = allFloats && mp.Key.Type() == FLOAT_OBJ
			allStrings = allStrings && mp.Key.Type() == STRING_OBJ
		}
		if !allStrings && !allFloats && !allInts {
			return nil, fmt.Errorf("blueObjectToGoObject: Map must only have STRING, INTEGER, or FLOAT keys")
		}
		if allStrings {
			pairs := NewOrderedMapWithSize[string, any](m.Pairs.Len())
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*Stringo).Value, val)
			}
			return pairs, nil
		} else if allInts {
			pairs := NewOrderedMapWithSize[int64, any](m.Pairs.Len())
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*Integer).Value, val)
			}
			return pairs, nil
		} else {
			// Floats
			pairs := NewOrderedMapWithSize[float64, any](m.Pairs.Len())
			for _, k := range m.Pairs.Keys {
				mp, _ := m.Pairs.Get(k)
				if mp.Value.Type() == MAP_OBJ {
					return nil, fmt.Errorf("blueObjectToGoObject: Map must not have map values. got=%s", mp.Value.Type())
				}
				val, err := blueObjectToGoObject(mp.Value)
				if err != nil {
					return nil, err
				}
				pairs.Set(mp.Key.(*Float).Value, val)
			}
			return pairs, nil
		}
	case LIST_OBJ:
		l := blueObject.(*List).Elements
		elements := make([]any, len(l))
		for i, e := range l {
			if e.Type() == LIST_OBJ {
				return nil, fmt.Errorf("blueObjectToGoObject: List of lists unsupported")
			}
			val, err := blueObjectToGoObject(e)
			if err != nil {
				return nil, err
			}
			elements[i] = val
		}
		return elements, nil
	case SET_OBJ:
		s := blueObject.(*Set)
		set := NewOrderedMapWithSize[uint64, SetPairGo](s.Elements.Len())
		for _, k := range s.Elements.Keys {
			v, _ := s.Elements.Get(k)
			val, err := blueObjectToGoObject(v.Value)
			if err != nil {
				return nil, err
			}
			set.Set(k, SetPairGo{Value: val, Present: struct{}{}})
		}
		return set, nil
	default:
		return nil, fmt.Errorf("blueObjectToGoObject: TODO: Type currently unsupported: %s (%T)", blueObject.Type(), blueObject)
	}
}

func getBlueObjectFromResp(resp *http.Response) Object {
	var bodyText strings.Builder
	_, err := io.Copy(&bodyText, resp.Body)
	if err != nil {
		return newError("`fetch` error reading response body: %s", err.Error())
	}
	defer func() {
		err := resp.Body.Close()
		if err != nil {
			log.Printf("Failed to close response body, error: %s", err.Error())
		}
	}()
	body := &Stringo{Value: bodyText.String()}
	contentLength := NewInteger(resp.ContentLength)
	headersToMapObj := func(header http.Header) Object {
		m := NewMapWithSize(len(header))
		for k, v := range header {
			list := &List{Elements: make([]Object, len(v))}
			for i, e := range v {
				list.Elements[i] = &Stringo{Value: e}
			}
			m.SetStrKey(k, list)
		}
		return m
	}
	headers := headersToMapObj(resp.Header)
	proto := &Stringo{Value: resp.Proto}
	requestToMapObj := func(req *http.Request) Object {
		m := NewMapWithSize(3)
		m.SetStrKey("method", &Stringo{Value: req.Method})
		m.SetStrKey("proto", &Stringo{Value: req.Proto})
		m.SetStrKey("url", &Stringo{Value: req.URL.String()})
		return m
	}
	request := requestToMapObj(resp.Request)
	rawStatus := &Stringo{Value: resp.Status}
	status := NewInteger(int64(resp.StatusCode))

	trailer := headersToMapObj(resp.Trailer)
	transferEncoding := &List{Elements: make([]Object, len(resp.TransferEncoding))}
	for i, v := range resp.TransferEncoding {
		transferEncoding.Elements[i] = &Stringo{Value: v}
	}
	uncompressed := nativeToBooleanObject(resp.Uncompressed)
	_cookies := resp.Cookies()
	cookieToMapObj := func(c *http.Cookie) Object {
		m := NewMapWithSize(9)
		m.SetStrKey("name", &Stringo{Value: c.Name})
		m.SetStrKey("value", &Stringo{Value: c.Value})
		m.SetStrKey("path", &Stringo{Value: c.Path})
		m.SetStrKey("domain", &Stringo{Value: c.Domain})
		m.SetStrKey("expires", NewInteger(c.Expires.Unix()))
		m.SetStrKey("http_only", nativeToBooleanObject(c.HttpOnly))
		m.SetStrKey("secure", nativeToBooleanObject(c.Secure))
		m.SetStrKey("samesite", NewInteger(int64(c.SameSite)))
		m.SetStrKey("raw", &Stringo{Value: c.String()})
		return m
	}
	cookies := &List{Elements: make([]Object, len(_cookies))}
	for i, c := range _cookies {
		cookies.Elements[i] = cookieToMapObj(c)
	}

	returnMap := NewMapWithSize(11)
	returnMap.SetStrKey("status", status)
	returnMap.SetStrKey("body", body)
	returnMap.SetStrKey("content_len", contentLength)
	returnMap.SetStrKey("headers", headers)
	returnMap.SetStrKey("proto", proto)
	returnMap.SetStrKey("request", request)
	returnMap.SetStrKey("raw_status", rawStatus)
	returnMap.SetStrKey("trailer", trailer)
	returnMap.SetStrKey("transfer_encoding", transferEncoding)
	returnMap.SetStrKey("uncompressed", uncompressed)
	returnMap.SetStrKey("cookies", cookies)
	return returnMap
}

func nativeToBooleanObject(input bool) *Boolean {
	if input {
		return TRUE
	}
	return FALSE
}

func NewGoObj[T any](obj T) *GoObj[T] {
	gob := &GoObj[T]{Value: obj, Id: GoObjId.Add(1)}
	// Note: This is disabled for now due to the complexity of handling all Go Object Types supported by blue
	// t := fmt.Sprintf("%T", gob)
	// if _, ok := goObjDecoders[t]; !ok {
	// 	goObjDecoders[t] = gob.Decoder
	// }
	return gob
}

func ExecStringCommand(str string) Object {
	if NoExec {
		return newError("cannot execute string command `%s`. NoExec set to true.", str)
	}
	splitStr := strings.Split(str, " ")
	if len(splitStr) == 0 {
		return newError("unable to exec the string `%s`", str)
	}
	if len(splitStr) == 1 {
		stdout, stderr, err := execCommand(splitStr[0])
		if err != nil {
			return newExecCmdError(str, err.Error(), stderr)
		}
		if len(stdout) == 0 {
			return NULL
		}
		return &Stringo{Value: stdout}
	}
	cleanedStrings := []string{}
	for _, v := range splitStr {
		if v != "" {
			cleanedStrings = append(cleanedStrings, v)
			continue
		}
	}
	if len(cleanedStrings) == 0 {
		return newError("unable to exec the string `%s`", str)
	}
	first := cleanedStrings[0]
	rest := cleanedStrings[1:]

	stdout, stderr, err := execCommand(first, rest...)
	if err != nil {
		return newExecCmdError(str, err.Error(), stderr)
	}
	if len(stdout) == 0 {
		return NULL
	}
	return &Stringo{Value: stdout}
}

func newExecCmdError(commandStr, err, stderr string) Object {
	return newError("unable to exec the string `%s`. error: %s, stderr: %s", commandStr, err, stderr)
}

func execCommand(arg0 string, args ...string) (string, string, error) {
	execCmd := exec.Command(arg0, args...)
	var stdout, stderr bytes.Buffer
	execCmd.Stdout = &stdout
	execCmd.Stderr = &stderr
	err := execCmd.Run()
	stdoutStr := stdout.String()
	stderrStr := stderr.String()
	if len(stderrStr) == 0 {
		return stdoutStr, stderrStr, err
	}
	if len(stdoutStr) == 0 {
		return stderrStr, stderrStr, err
	}
	var combined strings.Builder
	combined.Grow(len(stdoutStr) + len(stderrStr))
	combined.WriteString(stdoutStr)
	combined.WriteString(stderrStr)
	return combined.String(), stderrStr, err
}

func getListOfProcesses(arg Object) ([]*Process, bool) {
	if arg.Type() != LIST_OBJ {
		return nil, false
	}
	elems := arg.(*List).Elements
	processes := make([]*Process, 0, len(elems))
	for _, e := range elems {
		if e.Type() != PROCESS_OBJ {
			return nil, false
		}
		v := e.(*Process)
		processes = append(processes, v)
	}
	return processes, true
}

func medianBucket(h *metrics.Float64Histogram) float64 {
	total := uint64(0)
	for _, count := range h.Counts {
		total += count
	}
	thresh := total / 2
	total = 0
	for i, count := range h.Counts {
		total += count
		if total >= thresh {
			return h.Buckets[i]
		}
	}
	// No bucket crossed the threshold (an empty histogram). Returning zero
	// keeps the metrics builtin from taking the process down.
	return 0
}

func createStringList(input []string) []Object {
	list := make([]Object, len(input))
	for i, v := range input {
		list[i] = &Stringo{Value: strings.Clone(v)}
	}
	return list
}

// isError is the helper function to determine if an object is an error
func isError(obj Object) bool {
	if obj != nil {
		_, isError := obj.(*Error)
		return isError
	}
	return false
}

func blueObjToJsonObject(obj Object) Object {
	return BlueObjToJsonObject(obj)
}

func BlueObjToJsonObject(obj Object) Object {
	return newJSONConverter().marshal(obj, false, "")
}

func BlueObjToJsonPrettyObject(obj Object, indent string) Object {
	return newJSONConverter().marshal(obj, true, indent)
}

type JSONConverter struct {
	seen map[Object]struct{}
}

func newJSONConverter() *JSONConverter {
	return &JSONConverter{seen: make(map[Object]struct{})}
}

func (c *JSONConverter) marshal(obj Object, pretty bool, indent string) Object {
	rootNodeType := obj.Type()
	if isError(obj) {
		return obj
	}
	if !isValidJsonValueType(rootNodeType) {
		return newPositionalTypeError("to_json", 1, "MAP, LIST, NUM, NULL, BOOLEAN", rootNodeType)
	}
	w := &jsonWriter{pretty: pretty, indent: indent, seen: c.seen}
	if err := w.writeValue(obj, 0); err != nil {
		switch rootNodeType {
		case MAP_OBJ:
			return newError("`to_json` error validating MAP object. %s", err.Error())
		case LIST_OBJ:
			return newError("`to_json` error validating LIST object. %s", err.Error())
		default:
			return newError("`to_json` error: %s", err.Error())
		}
	}
	return &Stringo{Value: w.b.String()}
}

func isValidJsonValueType(t Type) bool {
	return t == STRING_OBJ || t == INTEGER_OBJ || t == UINTEGER_OBJ || t == BIG_FLOAT_OBJ || t == BIG_INTEGER_OBJ || t == FLOAT_OBJ || t == NULL_OBJ || t == BOOLEAN_OBJ || t == MAP_OBJ || t == LIST_OBJ
}

type jsonWriter struct {
	b       strings.Builder
	scratch []byte
	pretty  bool
	indent  string
	seen    map[Object]struct{}
}

func (w *jsonWriter) writeIndent(depth int) {
	for range depth {
		w.b.WriteString(w.indent)
	}
}

func (w *jsonWriter) writeQuoted(s string) {
	w.scratch = strconv.AppendQuote(w.scratch[:0], s)
	w.b.Write(w.scratch)
}

func (w *jsonWriter) writeScalar(element Object) {
	w.scratch = w.scratch[:0]
	switch t := element.(type) {
	case *Integer:
		w.scratch = strconv.AppendInt(w.scratch, t.Value, 10)
		w.b.Write(w.scratch)
	case *UInteger:
		w.scratch = strconv.AppendUint(w.scratch, t.Value, 10)
		w.b.Write(w.scratch)
	case *BigInteger:
		w.b.WriteString(t.Value.String())
	case *BigFloat:
		w.b.WriteString(t.Value.String())
	case BigFloat:
		w.b.WriteString(t.Value.String())
	case *Stringo:
		w.writeQuoted(t.Value)
	case *Null:
		w.b.WriteString("null")
	case *Float:
		w.scratch = strconv.AppendFloat(w.scratch, t.Value, 'f', 6, 64)
		w.b.Write(w.scratch)
	case *Boolean:
		if t.Value {
			w.b.WriteString("true")
		} else {
			w.b.WriteString("false")
		}
	}
}

func (w *jsonWriter) writeList(elements []Object, depth int) error {
	w.b.WriteByte('[')
	if len(elements) == 0 {
		w.b.WriteByte(']')
		return nil
	}
	if w.pretty {
		w.b.WriteByte('\n')
	}
	for i, e := range elements {
		elType := e.Type()
		if !isValidJsonValueType(elType) {
			return errors.New("all values should be of the types STRING, INTEGER, FLOAT, BOOLEAN, NULL, LIST, or MAP. found " + string(elType))
		}
		if i > 0 {
			w.b.WriteByte(',')
			if w.pretty {
				w.b.WriteByte('\n')
			}
		}
		if w.pretty {
			w.writeIndent(depth + 1)
		}
		if err := w.writeValue(e, depth+1); err != nil {
			return err
		}
	}
	if w.pretty {
		w.b.WriteByte('\n')
		w.writeIndent(depth)
	}
	w.b.WriteByte(']')
	return nil
}

func (w *jsonWriter) writeMapEntry(index int, mp MapPair, depth int) error {
	keyType := mp.Key.Type()
	if keyType != STRING_OBJ {
		return errors.New("all keys should be STRING, found invalid key type " + string(keyType))
	}
	valueType := mp.Value.Type()
	if !isValidJsonValueType(valueType) {
		return errors.New("all values should be of the types STRING, INTEGER, FLOAT, BOOLEAN, NULL, LIST, or MAP. found " + string(valueType))
	}
	if index > 0 {
		w.b.WriteByte(',')
		if w.pretty {
			w.b.WriteByte('\n')
		}
	}
	if w.pretty {
		w.writeIndent(depth + 1)
	}
	w.writeQuoted(mp.Key.(*Stringo).Value)
	w.b.WriteByte(':')
	if w.pretty {
		w.b.WriteByte(' ')
	}
	return w.writeValue(mp.Value, depth+1)
}

func (w *jsonWriter) writeMap(pairs OrderedMap2[HashKey, MapPair], depth int) error {
	w.b.WriteByte('{')
	if pairs.Len() == 0 {
		w.b.WriteByte('}')
		return nil
	}
	if w.pretty {
		w.b.WriteByte('\n')
	}
	if pairs.Small() {
		for i := range pairs.vals {
			if err := w.writeMapEntry(i, pairs.vals[i], depth); err != nil {
				return err
			}
		}
	} else {
		for i, hk := range pairs.Keys {
			mp, _ := pairs.Get(hk)
			if err := w.writeMapEntry(i, mp, depth); err != nil {
				return err
			}
		}
	}
	if w.pretty {
		w.b.WriteByte('\n')
		w.writeIndent(depth)
	}
	w.b.WriteByte('}')
	return nil
}

func (w *jsonWriter) writeValue(element Object, depth int) error {
	switch t := element.(type) {
	case *List:
		if _, ok := w.seen[t]; ok {
			return errors.New("cycle detected")
		}
		w.seen[t] = struct{}{}
		err := w.writeList(t.Elements, depth)
		delete(w.seen, t)
		return err
	case *Map:
		if _, ok := w.seen[t]; ok {
			return errors.New("cycle detected")
		}
		w.seen[t] = struct{}{}
		err := w.writeMap(t.Pairs, depth)
		delete(w.seen, t)
		return err
	default:
		w.writeScalar(element)
		return nil
	}
}

func checkArgCount(name string, expectedCount int, args []Object) Object {
	if len(args) != expectedCount {
		return newInvalidArgCountError(name, len(args), expectedCount, "")
	}
	return nil
}

func checkArgsCount(name string, expectedCounts []int, args []Object) Object {
	if len(expectedCounts) < 1 {
		panic("checkArgsCount expectedCounts len must be greater than 0")
	}
	argLen := len(args)
	orErrStr := strings.Builder{}
	for i, count := range expectedCounts {
		if count == argLen {
			return nil
		}
		if i != 0 {
			fmt.Fprintf(&orErrStr, "or %d ", count)
		}
	}
	return newInvalidArgCountError(name, argLen, expectedCounts[0], orErrStr.String())
}

func checkArgType(name string, position int, expectedType Type, args []Object) Object {
	arg := args[position-1]
	if arg.Type() != expectedType {
		return newPositionalTypeError(name, position, expectedType, arg.Type())
	}
	return nil
}

func CreateHelpStringFromBodyTokens(functionName string, funObj Object, helpStrTokens []string) string {
	explanation := ""
	if len(helpStrTokens) > 0 && helpStrTokens[0] == "core:ignore" {
		return ""
	}
	if len(helpStrTokens) == 1 {
		explanation = helpStrTokens[0]
	} else if len(helpStrTokens) == 0 {
		explanation = ""
	} else {
		explanation = strings.Join(helpStrTokens, "\n")
	}
	helpStr := fmt.Sprintf("%s\n\ntype(%s) = '%s'\ninspect(%s) = '%s'", explanation, functionName, funObj.Type(), functionName, funObj.Inspect())
	return helpStr
}

func CreateHelpStringFromProgramTokens(modName string, helpStrTokens []string, pubFunHelpStr string) string {
	explanation := ""
	if len(helpStrTokens) == 1 {
		explanation = helpStrTokens[0]
	} else if len(helpStrTokens) == 0 {
		explanation = ""
	} else {
		explanation = strings.Join(helpStrTokens, "\n")
	}
	return fmt.Sprintf("MODULE `%s`: %s\n\ntype(%s) = '%s'\n\nPUBLIC FUNCTIONS:%s", modName, explanation, modName, MODULE_OBJ, pubFunHelpStr)
}

func bindArgs(name string, args []Object, params ...string) (map[string]Object, Object) {
	pos := args
	var named *DefaultArgs
	if len(pos) > 0 {
		if da, ok := pos[len(pos)-1].(*DefaultArgs); ok {
			named = da
			pos = pos[:len(pos)-1]
		}
	}
	if len(pos) > len(params) {
		return nil, newInvalidArgCountError(name, len(pos), len(params), "")
	}
	vals := make(map[string]Object, len(params))
	declared := make(map[string]bool, len(params))
	for _, p := range params {
		declared[p] = true
	}
	for i, v := range pos {
		vals[params[i]] = v
	}
	if named != nil {
		for k, v := range named.Value {
			if !declared[k] {
				return nil, newError("`%s` unexpected keyword argument '%s'", name, k)
			}
			if _, dup := vals[k]; dup {
				return nil, newError("`%s` multiple values for argument '%s'", name, k)
			}
			vals[k] = v
		}
		for k := range named.Value {
			if !declared[k] {
				return nil, newError("`%s` unexpected keyword argument '%s'", name, k)
			}
		}
	}
	return vals, nil
}

type equalPair struct {
	a Object
	b Object
}

const equalPairStackSize = 8

type equalCtx struct {
	stack    [equalPairStackSize]equalPair
	depth    int
	overflow []equalPair
}

func FastEqual(a, b Object) bool {
	if a == nil || b == nil {
		return a == b
	}
	if isNaNFloat(a) || isNaNFloat(b) {
		return false
	}
	if a == b {
		return true
	}
	if a.Type() != b.Type() {
		return false
	}
	switch x := a.(type) {
	case *Integer:
		y, ok := b.(*Integer)
		return ok && x.Value == y.Value
	case *UInteger:
		y, ok := b.(*UInteger)
		return ok && x.Value == y.Value
	case *Float:
		y, ok := b.(*Float)
		return ok && x.Value == y.Value
	case *BigFloat:
		switch y := b.(type) {
		case *BigFloat:
			return x.Value.Equal(y.Value)
		case BigFloat:
			return x.Value.Equal(y.Value)
		}
		return false
	case BigFloat:
		switch y := b.(type) {
		case *BigFloat:
			return x.Value.Equal(y.Value)
		case BigFloat:
			return x.Value.Equal(y.Value)
		}
		return false
	case *BigInteger:
		y, ok := b.(*BigInteger)
		return ok && x.Value.Cmp(y.Value) == 0
	case *Bytes:
		y, ok := b.(*Bytes)
		return ok && bytes.Equal(x.Value, y.Value)
	case *Stringo:
		y, ok := b.(*Stringo)
		return ok && x.Value == y.Value
	case *Boolean:
		y, ok := b.(*Boolean)
		return ok && x.Value == y.Value
	case *Null:
		return true
	case *Builtin:
		y, ok := b.(*Builtin)
		if !ok {
			return false
		}
		xModule, xName, xok := builtinIdentity(x)
		yModule, yName, yok := builtinIdentity(y)
		return xok && yok && xModule == yModule && xName == yName
	case *BuiltinObj:
		y, ok := b.(*BuiltinObj)
		if !ok {
			return false
		}
		xModule, xName, xok := builtinIdentity(x)
		yModule, yName, yok := builtinIdentity(y)
		return xok && yok && xModule == yModule && xName == yName
	}
	var ctx equalCtx
	return ctx.equal(a, b)
}

func (c *equalCtx) enter(a, b Object) bool {
	pair := equalPair{a: a, b: b}
	limit := min(c.depth, len(c.stack))
	for i := range limit {
		if c.stack[i] == pair {
			return false
		}
	}
	if slices.Contains(c.overflow, pair) {
		return false
	}
	if c.depth < len(c.stack) {
		c.stack[c.depth] = pair
	} else {
		c.overflow = append(c.overflow, pair)
	}
	c.depth++
	return true
}

func (c *equalCtx) leave() {
	c.depth--
	if c.depth < len(c.stack) {
		c.stack[c.depth] = equalPair{}
	} else {
		c.overflow = c.overflow[:len(c.overflow)-1]
	}
}

func (c *equalCtx) equal(a, b Object) bool {
	if a == nil || b == nil {
		return a == b
	}
	if isNaNFloat(a) || isNaNFloat(b) {
		return false
	}
	if a == b {
		return true
	}
	if a.Type() != b.Type() {
		return false
	}
	switch x := a.(type) {
	case *Integer:
		y, ok := b.(*Integer)
		return ok && x.Value == y.Value
	case *UInteger:
		y, ok := b.(*UInteger)
		return ok && x.Value == y.Value
	case *Float:
		y, ok := b.(*Float)
		return ok && x.Value == y.Value
	case *BigFloat:
		switch y := b.(type) {
		case *BigFloat:
			return x.Value.Equal(y.Value)
		case BigFloat:
			return x.Value.Equal(y.Value)
		}
		return false
	case BigFloat:
		switch y := b.(type) {
		case *BigFloat:
			return x.Value.Equal(y.Value)
		case BigFloat:
			return x.Value.Equal(y.Value)
		}
		return false
	case *BigInteger:
		y, ok := b.(*BigInteger)
		return ok && x.Value.Cmp(y.Value) == 0
	case *Bytes:
		y, ok := b.(*Bytes)
		return ok && bytes.Equal(x.Value, y.Value)
	case *Stringo:
		y, ok := b.(*Stringo)
		return ok && x.Value == y.Value
	case *Boolean:
		y, ok := b.(*Boolean)
		return ok && x.Value == y.Value
	case *Null:
		return true
	case *Builtin:
		y, ok := b.(*Builtin)
		if !ok {
			return false
		}
		xModule, xName, xok := builtinIdentity(x)
		yModule, yName, yok := builtinIdentity(y)
		return xok && yok && xModule == yModule && xName == yName
	case *BuiltinObj:
		y, ok := b.(*BuiltinObj)
		if !ok {
			return false
		}
		xModule, xName, xok := builtinIdentity(x)
		yModule, yName, yok := builtinIdentity(y)
		return xok && yok && xModule == yModule && xName == yName
	case *List:
		y, ok := b.(*List)
		if !ok || !c.enter(x, y) {
			return ok
		}
		defer c.leave()
		return c.listsEqual(x, y)
	case *Map:
		y, ok := b.(*Map)
		if !ok || !c.enter(x, y) {
			return ok
		}
		defer c.leave()
		return c.mapsEqual(x, y)
	case *Set:
		y, ok := b.(*Set)
		if !ok || !c.enter(x, y) {
			return ok
		}
		defer c.leave()
		return c.setsEqual(x, y)
	case *BlueStruct:
		y, ok := b.(*BlueStruct)
		if !ok || !c.enter(x, y) {
			return ok
		}
		defer c.leave()
		return c.structsEqual(x, y)
	}
	return HashObject(a) == HashObject(b)
}

func (c *equalCtx) listsEqual(a, b *List) bool {
	if len(a.Elements) != len(b.Elements) {
		return false
	}
	for i := range a.Elements {
		if !c.equal(a.Elements[i], b.Elements[i]) {
			return false
		}
	}
	return true
}

func (c *equalCtx) mapsEqual(a, b *Map) bool {
	if a.Pairs.Len() != b.Pairs.Len() {
		return false
	}
	if a.Pairs.Small() {
		for i, hashKey := range a.Pairs.Keys {
			pair := a.Pairs.vals[i]
			other, ok := b.Pairs.Get(hashKey)
			if !ok || !c.equal(pair.Value, other.Value) {
				return false
			}
		}
		return true
	}
	for _, hashKey := range a.Pairs.Keys {
		pair, ok := a.Pairs.Get(hashKey)
		if !ok {
			continue
		}
		other, ok := b.Pairs.Get(hashKey)
		if !ok || !c.equal(pair.Value, other.Value) {
			return false
		}
	}
	return true
}

func isNaNFloat(obj Object) bool {
	f, ok := obj.(*Float)
	return ok && math.IsNaN(f.Value)
}

func mapKeyEqual(a, b Object) bool {
	if a == b {
		if f, ok := a.(*Float); ok && math.IsNaN(f.Value) {
			return false
		}
		return true
	}
	return FastEqual(a, b)
}

func (c *equalCtx) setsEqual(a, b *Set) bool {
	if a.Elements.Len() != b.Elements.Len() {
		return false
	}
	for _, hashKey := range a.Elements.Keys {
		pair, ok := a.Elements.Get(hashKey)
		if !ok {
			continue
		}
		other, ok := b.Elements.Get(hashKey)
		if !ok || !c.equal(pair.Value, other.Value) {
			return false
		}
	}
	return true
}

func (c *equalCtx) structsEqual(a, b *BlueStruct) bool {
	if len(a.Fields) != len(b.Fields) {
		return false
	}
	for i, name := range a.Fields {
		other, index := b.Get(name)
		if index < 0 || !c.equal(a.Values[i], other) {
			return false
		}
	}
	return true
}
