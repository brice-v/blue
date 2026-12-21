package object

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"blue/ml"

	"github.com/shopspring/decimal"
)

func TestStringHashKey(t *testing.T) {
	hello1 := &Stringo{Value: "Hello World"}
	hello2 := &Stringo{Value: "Hello World"}
	hello1hk := HashKey{Type: STRING_OBJ, Value: HashObject(hello1)}
	hello2hk := HashKey{Type: STRING_OBJ, Value: HashObject(hello2)}
	diff1 := &Stringo{Value: "My name is johnny"}
	diff2 := &Stringo{Value: "My name is johnny"}
	diff1hk := HashKey{Type: STRING_OBJ, Value: HashObject(diff1)}
	diff2hk := HashKey{Type: STRING_OBJ, Value: HashObject(diff2)}
	if hello1hk != hello2hk {
		t.Errorf("strings with same content have different hash keys")
	}
	if diff1hk != diff2hk {
		t.Errorf("strings with same content have different hash keys")
	}
	if hello1hk == diff1hk {
		t.Errorf("strings with different content have same hash keys")
	}
}

func TestFunctionString(t *testing.T) {
	f := &Function{
		Parameters:        []string{"a", "b"},
		DefaultParameters: []Object{nil, &Null{}},
		Body:              "",
	}
	expectedInspect := "fun(a, b=null) {\n\n}"
	if f.Inspect() != expectedInspect {
		t.Fatalf("function with default parameters inspect did not match expected. got=%q, want=%q", f.Inspect(), expectedInspect)
	}
}

func TestBlueStruct(t *testing.T) {
	names := []string{"a", "b"}
	values := []Object{&Integer{Value: 123}, &Stringo{Value: "Hello World"}}
	s, err := NewBlueStruct(names, values)
	if err != nil {
		t.Fatalf("Failed to create Blue Struct: %s", err.Error())
	}
	sl, ok := s.(*BlueStruct)
	if !ok {
		t.Fatalf("sl was not a *BlueStruct. got=%T", s)
	}
	v, _ := sl.Get("a")
	i, ok := v.(*Integer)
	if !ok {
		t.Fatalf("field value for name `a` was not an Integer. got=%T", v)
	}
	if i.Value != 123 {
		t.Errorf("Integer Value was not 123, got=%d", i.Value)
	}
	v1, _ := sl.Get("b")
	s1, ok := v1.(*Stringo)
	if !ok {
		t.Fatalf("field value for name `b` was not a String. got=%T", v1)
	}
	if s1.Value != "Hello World" {
		t.Errorf("String Value was not \"Hello World\", got=%s", s1.Value)
	}
	err = sl.SetWithFieldName("a", &Stringo{Value: "abc"})
	if err != nil && err.Error() != "failed to set on struct literal: existing value type = INTEGER, new value type = STRING" {
		t.Fatalf("should receive set error got = %s", err.Error())
	}
	v2, _ := sl.Get("a")
	s2, ok := v2.(*Integer)
	if !ok {
		t.Fatalf("field value for name `a` was not a Integer. got=%T", v2)
	}
	if s2.Value != 123 {
		t.Errorf("Integer Value was not 123, got=%d", s2.Value)
	}
	err = sl.SetWithFieldName("b", &Stringo{Value: "abc"})
	if err != nil {
		t.Fatalf("set should succeed here for `b` but got error: %s", err.Error())
	}
	v3, _ := sl.Get("b")
	s3, ok := v3.(*Stringo)
	if !ok {
		t.Fatalf("field value for name `b` was not a String. got=%T", v3)
	}
	if s3.Value != "abc" {
		t.Errorf("String Value was not abc, got=%s", s3.Value)
	}
}

func TestNewBlueStruct(t *testing.T) {
	for count := range 14 {
		t.Run(fmt.Sprintf("%d-fields", count), func(t *testing.T) {
			names := make([]string, count)
			values := make([]Object, count)
			list := &List{Elements: []Object{&Integer{Value: 1}}}
			for i := range count {
				names[i] = fmt.Sprintf("f%d", i)
				values[i] = &Integer{Value: int64(i)}
			}
			if count > 0 {
				values[0] = list
			}

			obj, err := NewBlueStruct(names, values)
			if err != nil {
				t.Fatalf("NewBlueStruct() error = %v", err)
			}
			bs := obj.(*BlueStruct)
			if len(bs.Values) != count {
				t.Fatalf("len(Values) = %d, want %d", len(bs.Values), count)
			}
			if count == 0 {
				return
			}
			if bs.Values[0] != Object(list) {
				t.Fatal("struct should reference the field value instead of cloning it")
			}

			original := bs.Values[0]
			values[0] = &Integer{Value: -1}
			if bs.Values[0] != original {
				t.Fatal("struct Values must not alias the input slice")
			}
		})
	}
}

func TestNewBlueStructLengthMismatch(t *testing.T) {
	_, err := NewBlueStruct([]string{"a"}, nil)
	if err == nil {
		t.Fatal("expected error for mismatched names and values")
	}
}

func TestHashObject(t *testing.T) {
	o := &Float{Value: 0.5}
	ho := HashObject(o)
	o1 := &Integer{Value: 0}
	ho1 := HashObject(o1)
	if ho == ho1 {
		t.Errorf("These should never be equal float hash = %d, integer hash = %d", ho, ho1)
	}
}

func TestTensorHashing(t *testing.T) {
	mk := func(vals []float32) *Tensor {
		tt, err := ml.NewTensor(vals, []int{2, 2}, ml.Float32, ml.CPU)
		if err != nil {
			t.Fatalf("NewTensor() error: %v", err)
		}
		return &Tensor{T: tt}
	}

	a := mk([]float32{1, 2, 3, 4})
	b := mk([]float32{1, 2, 3, 4})
	c := mk([]float32{1, 2, 3, 5})

	if HashObject(a) != HashObject(b) {
		t.Error("equal tensors must hash equal")
	}
	if HashObject(a) == HashObject(c) {
		t.Error("tensors with different values must not hash equal")
	}
	if !IsHashable(a) {
		t.Error("tensors must be usable as Map/Set keys")
	}

	// A transposed view has logical values [1,3,2,4], so it must hash like a
	// packed tensor with those same values. This fails if the raw backing slice
	// is hashed instead of the logical elements.
	tr, err := ml.Transpose(a.T, 0, 1)
	if err != nil {
		t.Fatalf("Transpose() error: %v", err)
	}
	if HashObject(&Tensor{T: tr}) != HashObject(mk([]float32{1, 3, 2, 4})) {
		t.Error("a view must hash like its packed logical values")
	}
}

func TestFloatInspectFormatting(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{5.0, "5.0"},
		{-7.0, "-7.0"},
		{0.5, "0.5"},
		{2.25, "2.25"},
		{100000.0, "100000.0"},
		// exponent forms are left alone since they already carry no
		// ambiguity with integers
		{1e8, "1e+08"},
		{math.Inf(1), "+Inf"},
		{math.Inf(-1), "-Inf"},
		{math.NaN(), "NaN"},
	}
	for _, tt := range tests {
		f := &Float{Value: tt.value}
		if got := f.Inspect(); got != tt.want {
			t.Errorf("Float(%v).Inspect() = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func intListValues(t *testing.T, o Object) []int64 {
	t.Helper()
	l, ok := o.(*List)
	if !ok {
		t.Fatalf("got %T, want *List", o)
	}
	vals := make([]int64, len(l.Elements))
	for i, e := range l.Elements {
		n, ok := e.(*Integer)
		if !ok {
			t.Fatalf("element %d is %T, want *Integer", i, e)
		}
		vals[i] = n.Value
	}
	return vals
}

func TestTensorSize(t *testing.T) {
	tests := []struct {
		name  string
		data  []float32
		shape []int
		want  []int64
	}{
		{name: "matrix", data: []float32{1, 2, 3, 4}, shape: []int{2, 2}, want: []int64{2, 2}},
		{name: "scalar", data: []float32{7}, shape: []int{}, want: []int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tObj := &Tensor{T: newTensorForTest(t, tt.data, tt.shape)}

			prop, err := tObj.Get("size")
			if err != nil {
				t.Fatalf("Get(size): %v", err)
			}
			fn, ok := prop.(*Builtin)
			if !ok {
				t.Fatalf("size property is %T, want *Builtin", prop)
			}
			if got := intListValues(t, fn.Fun()); !slices.Equal(got, tt.want) {
				t.Fatalf("size() = %v, want %v", got, tt.want)
			}
			if out := fn.Fun(NewInteger(0)); out.Type() != ERROR_OBJ {
				t.Fatalf("size(0) returned %T, want an error", out)
			}

			shape, err := tObj.Get("shape")
			if err != nil {
				t.Fatalf("Get(shape): %v", err)
			}
			if got := intListValues(t, shape); !slices.Equal(got, tt.want) {
				t.Fatalf("shape = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStringHashStableAcrossInstances(t *testing.T) {
	want := HashObject(&Stringo{Value: "hello"})
	if got := HashObject(NewString("hello")); got != want {
		t.Fatalf("NewString hash = %d, want %d", got, want)
	}
	if got := HashObject(&Stringo{Value: "hello"}); got != want {
		t.Fatalf("second literal hash = %d, want %d", got, want)
	}
	if got := stringHash("hello"); got != want {
		t.Fatalf("stringHash = %d, want %d", got, want)
	}
}

func TestStringHashDiffers(t *testing.T) {
	seen := map[uint64]string{}
	for _, s := range []string{"", "a", "b", "ab", "ba", "hello", "world", "user_1", "user_2"} {
		h := HashObject(NewString(s))
		if other, ok := seen[h]; ok {
			t.Fatalf("hash collision between %q and %q", s, other)
		}
		seen[h] = s
	}
}

func TestStringHashDiffersFromOtherTypes(t *testing.T) {
	if HashObject(NewString("1")) == HashObject(&Integer{Value: 1}) {
		t.Fatal("string and integer hash should differ")
	}
}

func TestHashObjectBooleanNull(t *testing.T) {
	if got := HashObject(TRUE); got != 1 {
		t.Fatalf("TRUE hash = %d, want 1", got)
	}
	if got := HashObject(FALSE); got != 0 {
		t.Fatalf("FALSE hash = %d, want 0", got)
	}
	if got := HashObject(NULL); got != 2 {
		t.Fatalf("NULL hash = %d, want 2", got)
	}
}

func TestRuneByteSpanAt(t *testing.T) {
	s := "aé🙂z"
	cases := []struct {
		idx       int64
		start, sz int
		ok        bool
	}{
		{0, 0, 1, true},
		{1, 1, 2, true},
		{2, 3, 4, true},
		{3, 7, 1, true},
		{4, 0, 0, false},
		{-1, 0, 0, false},
	}
	for _, c := range cases {
		start, sz, ok := RuneByteSpanAt(s, c.idx)
		if start != c.start || sz != c.sz || ok != c.ok {
			t.Fatalf("RuneByteSpanAt(%d) = (%d,%d,%v), want (%d,%d,%v)", c.idx, start, sz, ok, c.start, c.sz, c.ok)
		}
	}
}

func TestRuneRangeStep(t *testing.T) {
	s := "aé🙂z"
	cases := []struct {
		start, end, step int64
		want             string
	}{
		{0, 4, 1, "aé🙂z"},
		{1, 4, 2, "éz"},
		{0, 4, 3, "az"},
		{2, 2, 1, ""},
		{3, 4, 1, "z"},
	}
	for _, c := range cases {
		if got := RuneRangeStep(s, c.start, c.end, c.step); got != c.want {
			t.Fatalf("RuneRangeStep(%d,%d,%d) = %q, want %q", c.start, c.end, c.step, got, c.want)
		}
	}
}

func TestRuneHelpersDoNotRetainParent(t *testing.T) {
	parent := strings.Repeat("x", 1<<20) + "é"
	parentPtr := unsafe.StringData(parent)
	if got, ok := RuneAtIndex(parent, 1<<20); !ok || got != "é" {
		t.Fatalf("RuneAtIndex = %q, %v", got, ok)
	} else if unsafe.StringData(got) == (*byte)(unsafe.Add(unsafe.Pointer(parentPtr), 1<<20)) {
		t.Fatal("RuneAtIndex result still shares the parent backing array")
	}
	if got, ok := RuneRange(parent, 1<<20, 1<<20+1); !ok || got != "é" {
		t.Fatalf("RuneRange = %q, %v", got, ok)
	} else if unsafe.StringData(got) == (*byte)(unsafe.Add(unsafe.Pointer(parentPtr), 1<<20)) {
		t.Fatal("RuneRange result still shares the parent backing array")
	}
}

func TestJSONBytesValidation(t *testing.T) {
	valid := `{"a": [1, 2, 3], "b": "text"}`
	if !IsValidJSONString(valid) {
		t.Fatal("expected valid JSON string")
	}
	if IsValidJSONString("") || IsValidJSONString("{bad}") {
		t.Fatal("expected invalid JSON string")
	}
	fromString := FromJsonString(valid)
	fromBytes := FromJSONBytes([]byte(valid))
	if fromString.Inspect() != fromBytes.Inspect() {
		t.Fatalf("FromJSONBytes = %q, want %q", fromBytes.Inspect(), fromString.Inspect())
	}
	if err := FromJSONBytes([]byte("{bad}")); err == nil || err.Type() != ERROR_OBJ {
		t.Fatalf("expected error for invalid JSON bytes, got %v", err)
	}
}

func TestMapStringKeyFastPath(t *testing.T) {
	m := NewMapWithSize(20)
	for i := range 20 {
		m.SetStrKey(string(rune('a'+i)), NewInteger(int64(i)))
	}
	pair, ok := m.GetStrKey("k")
	if !ok || pair.Value.Inspect() != "10" {
		t.Fatalf("GetStrKey k = %v, %v", pair, ok)
	}
	m.SetStrKey("k", NewInteger(99))
	pair, ok = m.GetStrKey("k")
	if !ok || pair.Value.Inspect() != "99" {
		t.Fatalf("SetStrKey update = %v, %v", pair, ok)
	}
	if m.Pairs.Len() != 20 {
		t.Fatalf("map length = %d, want 20", m.Pairs.Len())
	}
}

func TestOrderedMapRemoveClearsDeletedValues(t *testing.T) {
	m := NewOrderedMapWithSize[int, *int](2)
	v := new(int)
	m.Set(1, v)
	m.Set(2, new(int))
	valsBacking := m.vals[:cap(m.vals)]
	m.Delete(1)
	if m.Len() != 1 {
		t.Fatalf("len = %d, want 1", m.Len())
	}
	if len(m.vals) != 1 || m.vals[0] == nil {
		t.Fatalf("unexpected vals after delete: %#v", m.vals)
	}
	if valsBacking[1] != nil {
		t.Fatal("deleted map value slot was not cleared")
	}
}

func TestToJSONPrettyDirectFormatting(t *testing.T) {
	m := newTestMap(
		&Stringo{Value: "a"}, NewInteger(1),
		&Stringo{Value: "b"}, &List{Elements: []Object{NewInteger(2), NewInteger(3)}},
	)
	pretty := BlueObjToJsonPrettyObject(m, "  ")
	s, ok := pretty.(*Stringo)
	if !ok {
		t.Fatalf("pretty JSON returned %T", pretty)
	}
	want := "{\n  \"a\": 1,\n  \"b\": [\n    2,\n    3\n  ]\n}"
	if s.Value != want {
		t.Fatalf("pretty JSON = %q, want %q", s.Value, want)
	}
	if empty := BlueObjToJsonPrettyObject(&Map{Pairs: NewPairsMapWithSize(0)}, "  "); empty.Inspect() != "{}" {
		t.Fatalf("empty pretty map = %q", empty.Inspect())
	}
}

func TestHashObjectPrimitiveFastPaths(t *testing.T) {
	if HashObject(&Integer{Value: 42}) != HashObject(NewInteger(42)) {
		t.Fatal("equal integers hashed differently")
	}
	if HashObject(&Integer{Value: 42}) == HashObject(&Integer{Value: 43}) {
		t.Fatal("distinct integers hashed equal")
	}
	u1 := &UInteger{Value: 42}
	u2 := &UInteger{Value: 42}
	if HashObject(u1) != HashObject(u2) {
		t.Fatal("equal uintegers hashed differently")
	}
	if HashObject(&UInteger{Value: 42}) == HashObject(&Integer{Value: 42}) {
		t.Fatal("integer and uinteger hashed equal")
	}
	posZero := &Float{Value: 0}
	negZero := &Float{Value: math.Copysign(0, -1)}
	if HashObject(posZero) != HashObject(negZero) {
		t.Fatal("-0.0 and 0.0 should hash equally")
	}
	f1 := &Float{Value: 1.5}
	f2 := &Float{Value: 1.5}
	if HashObject(f1) != HashObject(f2) {
		t.Fatal("equal floats hashed differently")
	}
	if HashObject(&Float{Value: 1.5}) == HashObject(&Integer{Value: 1}) {
		t.Fatal("float and integer hashed equal")
	}

	m := NewMapWithSize(20)
	m.Set(negZero, NewString("zero"))
	pair, ok := m.Get(posZero)
	if !ok || pair.Value.Inspect() != "zero" {
		t.Fatalf("promoted map did not match normalized zero keys: %v, %v", pair, ok)
	}
	m.Set(posZero, NewString("updated"))
	if m.Pairs.Len() != 1 {
		t.Fatalf("zero keys produced %d entries, want 1", m.Pairs.Len())
	}
	pair, ok = m.Get(negZero)
	if !ok || pair.Value.Inspect() != "updated" {
		t.Fatalf("updated zero key lookup = %v, %v", pair, ok)
	}
}

func TestFastEqualConcreteBigAndBytes(t *testing.T) {
	bf1 := &BigFloat{Value: decimal.RequireFromString("1.2300")}
	bf2 := &BigFloat{Value: decimal.RequireFromString("1.23")}
	bf3 := &BigFloat{Value: decimal.RequireFromString("1.24")}
	if !FastEqual(bf1, bf2) {
		t.Fatal("numerically equal BigFloats should be equal")
	}
	if FastEqual(bf1, bf3) {
		t.Fatal("distinct BigFloats should not be equal")
	}
	if !FastEqual(*bf1, *bf2) {
		t.Fatal("BigFloat values should compare equal")
	}
	if !FastEqual(&BigFloat{Value: decimal.RequireFromString("2")}, BigFloat{Value: decimal.RequireFromString("2")}) {
		t.Fatal("pointer and value BigFloat should compare equal")
	}

	bi1 := &BigInteger{Value: big.NewInt(123456789012345)}
	bi2 := &BigInteger{Value: big.NewInt(123456789012345)}
	bi3 := &BigInteger{Value: big.NewInt(123456789012346)}
	if !FastEqual(bi1, bi2) || FastEqual(bi1, bi3) {
		t.Fatal("BigInteger FastEqual mismatch")
	}
	b1 := &Bytes{Value: []byte{1, 2, 3}}
	b2 := &Bytes{Value: []byte{1, 2, 3}}
	b3 := &Bytes{Value: []byte{1, 2, 4}}
	if !FastEqual(b1, b2) || FastEqual(b1, b3) {
		t.Fatal("Bytes FastEqual mismatch")
	}

	var ctx equalCtx
	if !ctx.equal(bf1, bf2) || ctx.equal(bf1, bf3) {
		t.Fatal("equalCtx BigFloat mismatch")
	}
	if !ctx.equal(bi1, bi2) || ctx.equal(bi1, bi3) {
		t.Fatal("equalCtx BigInteger mismatch")
	}
	if !ctx.equal(b1, b2) || ctx.equal(b1, b3) {
		t.Fatal("equalCtx Bytes mismatch")
	}
}

func TestMapsEqualSmallAndPromoted(t *testing.T) {
	small := NewMapWithSize(0)
	small.Set(NewString("a"), &BigInteger{Value: big.NewInt(5)})
	small.Set(&Integer{Value: 7}, &Bytes{Value: []byte("xy")})
	promoted := NewMapWithSize(20)
	promoted.Set(&Integer{Value: 7}, &Bytes{Value: []byte("xy")})
	promoted.Set(NewString("a"), &BigInteger{Value: big.NewInt(5)})

	if !FastEqual(small, promoted) || !FastEqual(promoted, small) {
		t.Fatal("equal small and promoted maps should compare equal")
	}
	var ctx equalCtx
	if !ctx.equal(small, promoted) || !ctx.equal(promoted, small) {
		t.Fatal("equalCtx small/promoted map mismatch")
	}
	promoted.Set(NewString("a"), &BigInteger{Value: big.NewInt(6)})
	if FastEqual(small, promoted) {
		t.Fatal("maps with different values compared equal")
	}
}

func TestBlueStructSharedFieldSchema(t *testing.T) {
	aObj, err := NewBlueStruct([]string{"name", "age", "active"}, []Object{NewString("Alice"), NewInteger(30), TRUE})
	if err != nil {
		t.Fatal(err)
	}
	bObj, err := NewBlueStruct([]string{"name", "age", "active"}, []Object{NewString("Bob"), NewInteger(40), FALSE})
	if err != nil {
		t.Fatal(err)
	}
	a := aObj.(*BlueStruct)
	b := bObj.(*BlueStruct)
	if a.fieldIndex.Load() == nil || a.fieldIndex.Load() != b.fieldIndex.Load() {
		t.Fatal("structs with the same fields should share their field index schema")
	}
	want := []string{"Alice", "30", "true"}
	names := []string{"name", "age", "active"}
	for i, name := range names {
		v, idx := a.Get(name)
		if idx != i || v == nil || v.Inspect() != want[i] {
			t.Fatalf("Get(%q) = %v, %d", name, v, idx)
		}
	}
	if v, idx := a.Get("missing"); v != nil || idx != -1 {
		t.Fatalf("Get(missing) = %v, %d", v, idx)
	}
	if err := a.SetWithFieldName("age", NewInteger(31)); err != nil {
		t.Fatalf("SetWithFieldName: %v", err)
	}
	if err := a.SetWithFieldName("age", NewString("bad")); err == nil || !strings.Contains(err.Error(), "failed to set on struct literal") {
		t.Fatalf("SetWithFieldName type error = %v", err)
	}
	if err := a.SetWithFieldName("nope", NewInteger(1)); err == nil {
		t.Fatal("SetWithFieldName missing field should error")
	}
	direct := &BlueStruct{Fields: []string{"x", "y"}, Values: []Object{NewInteger(1), NewInteger(2)}}
	if v, idx := direct.Get("y"); idx != 1 || v.Inspect() != "2" {
		t.Fatalf("direct struct Get = %v, %d", v, idx)
	}
	if err := direct.SetWithFieldName("x", NewInteger(9)); err != nil {
		t.Fatal(err)
	}
	if v, _ := direct.Get("x"); v.Inspect() != "9" {
		t.Fatalf("direct struct after set = %v", v)
	}
	clone := a.Clone().(*BlueStruct)
	if v, idx := clone.Get("name"); idx != 0 || v.Inspect() != "Alice" {
		t.Fatalf("clone Get = %v, %d", v, idx)
	}
}

func TestSmallMapReadersAndOperations(t *testing.T) {
	m := &Map{Pairs: NewPairsMap()}
	const n = smallMapThreshold
	for i := range n {
		m.Set(&Stringo{Value: string(rune('a' + i))}, NewInteger(int64(i)))
	}
	if !m.Pairs.Small() {
		t.Fatal("map should remain small at threshold")
	}
	keysFn := coreBuiltinFn(t, "keys")
	valuesFn := coreBuiltinFn(t, "values")
	lenFn := coreBuiltinFn(t, "len")
	getFn := coreBuiltinFn(t, "_get_")
	keysList, ok := keysFn(m).(*List)
	if !ok || len(keysList.Elements) != n {
		t.Fatalf("keys() = %v", keysFn(m))
	}
	for i, e := range keysList.Elements {
		if e.Inspect() != string(rune('a'+i)) {
			t.Fatalf("keys()[%d] = %s", i, e.Inspect())
		}
	}
	valuesList, ok := valuesFn(m).(*List)
	if !ok || len(valuesList.Elements) != n {
		t.Fatalf("values() = %v", valuesFn(m))
	}
	for i := range n {
		idx := NewInteger(int64(i))
		v := getFn(m, idx, FALSE)
		if v.Inspect() != NewInteger(int64(i)).Inspect() {
			t.Fatalf("for-in _get_(%d) = %s", i, v.Inspect())
		}
		pairList, ok := getFn(m, idx, TRUE).(*List)
		if !ok || len(pairList.Elements) != 2 || pairList.Elements[0].Inspect() != string(rune('a'+i)) || pairList.Elements[1].Inspect() != NewInteger(int64(i)).Inspect() {
			t.Fatalf("for-in _get_(%d, with_index) = %v", i, getFn(m, idx, TRUE))
		}
	}
	if lenFn(m).Inspect() != NewInteger(n).Inspect() {
		t.Fatalf("len small map = %s", lenFn(m).Inspect())
	}

	clone := m.Clone().(*Map)
	if !FastEqual(m, clone) || HashObject(m) != HashObject(clone) {
		t.Fatal("cloned small map should be equal and hash equally")
	}
	if clone.Inspect() != m.Inspect() {
		t.Fatalf("clone inspect = %s, want %s", clone.Inspect(), m.Inspect())
	}
	clone.Delete(NewString("b"))
	if clone.Pairs.Len() != n-1 || m.Pairs.Len() != n {
		t.Fatal("deleting from clone affected original or failed")
	}
	if clone.Inspect() != "{a: 0, c: 2, d: 3, e: 4, f: 5, g: 6, h: 7}" {
		t.Fatalf("clone after delete = %s", clone.Inspect())
	}

	m.Delete(NewString("c"))
	if m.Pairs.Len() != n-1 {
		t.Fatalf("small delete len = %d, want %d", m.Pairs.Len(), n-1)
	}
	if _, ok := m.Get(NewString("c")); ok {
		t.Fatal("deleted key still present")
	}
	if m.Inspect() != "{a: 0, b: 1, d: 3, e: 4, f: 5, g: 6, h: 7}" {
		t.Fatalf("small map after delete = %s", m.Inspect())
	}
	m.Set(NewString("c"), NewInteger(22))
	m.Set(NewString("i"), NewInteger(8))
	if m.Pairs.Small() {
		t.Fatal("map should promote after exceeding threshold")
	}
	if m.Inspect() != "{a: 0, b: 1, d: 3, e: 4, f: 5, g: 6, h: 7, c: 22, i: 8}" {
		t.Fatalf("promoted map = %s", m.Inspect())
	}
	if pair, ok := m.Get(NewString("c")); !ok || pair.Value.Inspect() != "22" {
		t.Fatalf("promoted Get(c) = %v, %v", pair, ok)
	}
}

func TestToJSONSinglePassErrorsAndOutput(t *testing.T) {
	m := newTestMap(
		NewString("a"), NewInteger(1),
		NewString("b"), &List{Elements: []Object{TRUE, NULL, &Float{Value: 1.5}}},
		NewString("s"), NewString("x\n\"y\""),
	)
	got := BlueObjToJsonObject(m)
	if s, ok := got.(*Stringo); !ok || s.Value != `{"a":1,"b":[true,null,1.500000],"s":"x\n\"y\""}` {
		t.Fatalf("to_json = %v", got)
	}
	invalidKey := newTestMap(&Integer{Value: 1}, NewInteger(2))
	out := BlueObjToJsonObject(invalidKey)
	if out.Type() != ERROR_OBJ || !strings.Contains(out.Inspect(), "all keys should be STRING, found invalid key type INTEGER") || !strings.Contains(out.Inspect(), "validating MAP object") {
		t.Fatalf("invalid map key error = %v", out)
	}
	invalidValue := &List{Elements: []Object{NewInteger(1), &Builtin{Name: "len"}}}
	out = BlueObjToJsonObject(invalidValue)
	if out.Type() != ERROR_OBJ || !strings.Contains(out.Inspect(), "all values should be of the types") || !strings.Contains(out.Inspect(), "validating LIST object") {
		t.Fatalf("invalid list value error = %v", out)
	}
	cyclic := &Map{Pairs: NewPairsMap()}
	cyclic.Set(NewString("self"), cyclic)
	out = BlueObjToJsonObject(cyclic)
	if out.Type() != ERROR_OBJ || !strings.Contains(out.Inspect(), "cycle detected") {
		t.Fatalf("cyclic map error = %v", out)
	}
}

func TestClearSpecialFunctionParameters(t *testing.T) {
	cf := &CompiledFunction{}
	cf.ClearSpecialFunctionParameters()
	key := NameIndexKey{Name: "defaults", Index: 1}
	innerKey := NameIndexKey{Name: "x", Index: 0}
	cf.SpecialFunctionParameters = map[NameIndexKey]map[NameIndexKey]Object{
		key: {innerKey: NewString("value")},
	}
	cf.ClearSpecialFunctionParameters()
	if cf.SpecialFunctionParameters[key][innerKey] != nil {
		t.Fatal("special function parameter was not cleared")
	}
}

func TestGetStringUsesSingleRuneWalk(t *testing.T) {
	get := coreBuiltinFn(t, "_get_")
	got := get(&Stringo{Value: "aé🙂z"}, NewInteger(2), FALSE)
	if s, ok := got.(*Stringo); !ok || s.Value != "🙂" {
		t.Fatalf("_get_ unicode index = %v", got)
	}
	for _, idx := range []int64{-1, 4} {
		out := get(&Stringo{Value: "aé🙂z"}, NewInteger(idx), FALSE)
		if out.Type() != ERROR_OBJ || !strings.Contains(out.Inspect(), "`_get_` index") {
			t.Fatalf("_get_ index %d = %v", idx, out)
		}
	}
	withIndex := get(&Stringo{Value: "az"}, NewInteger(1), TRUE)
	if list, ok := withIndex.(*List); !ok || len(list.Elements) != 2 || list.Elements[0].Inspect() != "1" || list.Elements[1].Inspect() != "z" {
		t.Fatalf("_get_ with index = %v", withIndex)
	}
	getFn := coreBuiltinFn(t, "get")
	if out := getFn(&Stringo{Value: "aé🙂z"}, NewInteger(-1)); out.Inspect() != "z" {
		t.Fatalf("get(-1) = %v", out)
	}
	if out := getFn(&Stringo{Value: "aé🙂z"}, NewInteger(9), NewString("d")); out.Inspect() != "d" {
		t.Fatalf("get out of bounds default = %v", out)
	}
}

func TestMatchesCachesStringPatterns(t *testing.T) {
	matches := coreBuiltinFn(t, "matches")
	for i := range 3 {
		out := matches(NewString("hello"), NewString("^he"))
		if out != TRUE {
			t.Fatalf("matches iteration %d = %v", i, out)
		}
	}
	if out := matches(NewString("hello"), NewString("^ll")); out != FALSE {
		t.Fatalf("non-match = %v", out)
	}
	if out := matches(NewString("hello"), NewString("(")); out.Type() != ERROR_OBJ || !strings.Contains(out.Inspect(), "`matches` error") {
		t.Fatalf("invalid pattern = %v", out)
	}
}

func TestTensorPropertyAndMethodCache(t *testing.T) {
	obj := &Tensor{T: newTensorForTest(t, []float32{1, 2, 3, 4}, []int{2, 2})}
	s1, err := obj.Get("shape")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := obj.Get("shape")
	if err != nil {
		t.Fatal(err)
	}
	if s1.(*List) != s2.(*List) {
		t.Fatal("shape property was not cached")
	}
	s1.(*List).Elements[0] = NewInteger(99)
	s3, err := obj.Get("shape")
	if err != nil {
		t.Fatal(err)
	}
	if got := intListValues(t, s3); !slices.Equal(got, []int64{2, 2}) {
		t.Fatalf("mutated cached shape leaked: %v", got)
	}
	st1, _ := obj.Get("strides")
	st2, _ := obj.Get("strides")
	if st1.(*List) != st2.(*List) {
		t.Fatal("strides property was not cached")
	}
	nd1, _ := obj.Get("ndim")
	nd2, _ := obj.Get("ndim")
	if nd1.(*Integer) != nd2.(*Integer) {
		t.Fatal("ndim property was not cached")
	}
	b1, _ := obj.Get("relu")
	b2, _ := obj.Get("relu")
	if b1.(*Builtin) != b2.(*Builtin) {
		t.Fatal("method builtin was not cached")
	}

	obj.T = newTensorForTest(t, []float32{1, 2, 3, 4, 5, 6}, []int{6})
	s4, _ := obj.Get("shape")
	if got := intListValues(t, s4); !slices.Equal(got, []int64{6}) {
		t.Fatalf("shape cache stale after shape change: %v", got)
	}
	nd3, _ := obj.Get("ndim")
	if nd3.(*Integer).Value != 1 {
		t.Fatalf("ndim cache stale after shape change: %v", nd3)
	}
	st3, _ := obj.Get("strides")
	if got := intListValues(t, st3); !slices.Equal(got, []int64{1}) {
		t.Fatalf("strides cache stale after shape change: %v", got)
	}
	sizeProp, _ := obj.Get("size")
	out := sizeProp.(*Builtin).Fun()
	if got := intListValues(t, out); !slices.Equal(got, []int64{6}) {
		t.Fatalf("size() after shape change = %v", got)
	}
}
