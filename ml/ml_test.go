package ml

import (
	"bytes"
	"encoding/binary"
	"math"
	"path/filepath"
	"slices"
	"testing"
)

const eps = 1e-5

func dense(data []float32, shape ...int) *Tensor {
	t, err := NewTensor(data, shape, Float32, CPU)
	if err != nil {
		panic(err)
	}
	return t
}

func scalar(v float32) *Tensor {
	return dense([]float32{v}, 1)
}

func check(t *testing.T, name string, got *Tensor, err error, wantShape []int, wantData []float32) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", name, err)
	}
	if got == nil {
		t.Fatalf("%s: got nil tensor, want shape=%v data=%v", name, wantShape, wantData)
	}
	if !slices.Equal(got.Shape(), wantShape) {
		t.Fatalf("%s: shape = %v, want %v", name, got.Shape(), wantShape)
	}
	data := got.ContiguousData()
	if len(data) != len(wantData) {
		t.Fatalf("%s: len(data) = %d, want %d (got %v)", name, len(data), len(wantData), data)
	}
	for i := range wantData {
		if math.Abs(float64(data[i]-wantData[i])) > eps {
			t.Fatalf("%s: data[%d] = %v, want %v (got %v)", name, i, data[i], wantData[i], data)
		}
	}
}

func TestTensorBasics(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)
	if !slices.Equal(x.Shape(), []int{2, 3}) {
		t.Fatalf("shape = %v", x.Shape())
	}
	if x.Numel() != 6 || !x.IsContiguous() {
		t.Fatalf("numel=%d contiguous=%v", x.Numel(), x.IsContiguous())
	}
	if x.DType() != Float32 || x.Device() != CPU {
		t.Fatalf("dtype=%s device=%s", x.DType(), x.Device())
	}
	if v, err := dense([]float32{7}, 1).Item(); err != nil || v != 7 {
		t.Fatalf("item = %v, %v", v, err)
	}
}

func TestMatMulAddDelegates(

	// Eager reference under the same seed.
	t *testing.T) {
	a := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)
	b := dense([]float32{7, 8, 9, 10, 11, 12}, 3, 2)
	c, err := MatMul(a, b)
	check(t, "matmul", c, err, []int{2, 2}, []float32{58, 64, 139, 154})

	s, err := Add(c, scalar(1))
	check(t, "add scalar", s, err, []int{2, 2}, []float32{59, 65, 140, 155})
}

func TestAutogradMatMul(t *testing.T) {
	w := dense([]float32{2}, 1, 1)
	w.SetRequiresGrad(true)
	x := dense([]float32{3}, 1, 1)

	y, err := MatMul(x, w)
	if err != nil {
		t.Fatalf("MatMul: %v", err)
	}
	if err := y.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	check(t, "dy/dw", w.Grad(), nil, []int{1, 1}, []float32{3})
}

func TestAutogradSumMul(t *testing.T) {
	x := dense([]float32{1, 2, 3}, 1, 3)
	x.SetRequiresGrad(true)

	sq, err := Mul(x, x)
	if err != nil {
		t.Fatalf("Mul: %v", err)
	}
	loss, err := Sum(sq, nil, false)
	if err != nil {
		t.Fatalf("Sum: %v", err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	check(t, "d(x^2)/dx", x.Grad(), nil, []int{1, 3}, []float32{2, 4, 6})
}

func TestComparisonsReturnBool(t *testing.T) {
	a := dense([]float32{1, 2, 3}, 3)
	b := dense([]float32{1, 0, 4}, 3)
	got, err := Eq(a, b)
	check(t, "eq", got, err, []int{3}, []float32{1, 0, 0})
	if got.DType() != Bool {
		t.Fatalf("eq dtype = %s, want bool", got.DType())
	}
	got, err = Gt(a, b)
	check(t, "gt", got, err, []int{3}, []float32{0, 1, 0})
}

func TestSoftmaxDelegates(t *testing.T) {
	x := dense([]float32{1, 2, 3}, 1, 3)
	s, err := Softmax(x, 1)
	check(t, "softmax", s, err, []int{1, 3},
		[]float32{0.09003057, 0.24472847, 0.66524096})
}

func TestReductions(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)

	s, err := Sum(x, []int{0}, false)
	check(t, "sum", s, err, []int{3}, []float32{5, 7, 9})

	all, err := Sum(x, nil, false)
	check(t, "sum all", all, err, []int{}, []float32{21})

	m, err := Mean(x, []int{0}, false)
	check(t, "mean", m, err, []int{3}, []float32{2.5, 3.5, 4.5})

	mx, err := Max(x, []int{1}, false)
	check(t, "max", mx, err, []int{2}, []float32{3, 6})

	mn, err := Min(x, []int{1}, false)
	check(t, "min", mn, err, []int{2}, []float32{1, 4})

	am, err := ArgMax(x, 1)
	check(t, "argmax", am, err, []int{2}, []float32{2, 2})
}

func TestCreationOps(t *testing.T) {
	z, _ := Zeros([]int{2, 2}, Float32, CPU)
	check(t, "zeros", z, nil, []int{2, 2}, []float32{0, 0, 0, 0})

	o, _ := Ones([]int{2, 2}, Float32, CPU)
	check(t, "ones", o, nil, []int{2, 2}, []float32{1, 1, 1, 1})

	f, _ := Full([]int{2}, 5, Float32, CPU)
	check(t, "full", f, nil, []int{2}, []float32{5, 5})

	e, _ := Eye(2, Float32, CPU)
	check(t, "eye", e, nil, []int{2, 2}, []float32{1, 0, 0, 1})

	r, _ := Arange(0, 5, 1, Float32, CPU)
	check(t, "arange", r, nil, []int{5}, []float32{0, 1, 2, 3, 4})

	rn, _ := Randn([]int{2, 3}, Float32, CPU)
	if !slices.Equal(rn.Shape(), []int{2, 3}) {
		t.Fatalf("randn shape = %v", rn.Shape())
	}
}

func TestPowNegativeBaseIntegerExponent(t *testing.T) {
	x := dense([]float32{-2, 3}, 1, 2)
	y, err := Pow(x, scalar(2))
	check(t, "pow", y, err, []int{1, 2}, []float32{4, 9})

	x.SetRequiresGrad(true)
	out, err := Pow(x, scalar(2))
	if err != nil {
		t.Fatalf("Pow: %v", err)
	}
	loss, err := Sum(out, nil, false)
	if err != nil {
		t.Fatalf("Sum: %v", err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	check(t, "pow grad", x.Grad(), nil, []int{1, 2}, []float32{-4, 6})
}

func TestShapeOps(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)

	r, err := Reshape(x, 3, 2)
	check(t, "reshape", r, err, []int{3, 2}, []float32{1, 2, 3, 4, 5, 6})

	tp, err := Transpose(x, 0, 1)
	check(t, "transpose", tp, err, []int{3, 2}, []float32{1, 4, 2, 5, 3, 6})

	fl, err := Flatten(x)
	check(t, "flatten", fl, err, []int{6}, []float32{1, 2, 3, 4, 5, 6})
}

func TestTensorRepr(t *testing.T) {
	f32 := func(data []float32, shape ...

	// Mean over dims 0 and 2 for each of the 3 middle positions.
	int) *Tensor {
		tt, err := NewTensor(data, shape, Float32, CPU)
		if err != nil {
			t.Fatal(err)
		}
		return tt
	}
	tests := []struct {
		name string
		got  *Tensor
		want string
	}{
		{
			name: "scalar int",
			got: func() *Tensor {
				tt, err := NewInt64Tensor([]int64{7}, nil, CPU)
				if err != nil {
					t.Fatal(err)
				}
				return tt
			}(),
			want: "tensor(7)",
		},
		{
			name: "scalar float",
			got:  f32([]float32{7}, []int{}...),
			want: "tensor(7.)",
		},
		{
			name: "vector float",
			got:  f32([]float32{1, 2, 3}, 3),
			want: "tensor([1., 2., 3.])",
		},
		{
			name: "matrix float",
			got:  f32([]float32{1, 2, 3, 4, 5, 6}, 2, 3),
			want: "tensor([[1., 2., 3.],\n        [4., 5., 6.]])",
		},
		{
			name: "non integral precision",
			got:  f32([]float32{1.5, 2.25}, 2),
			want: "tensor([1.5000, 2.2500])",
		},
		{
			name: "bool padding",
			got: func() *Tensor {
				tt, err := NewBoolTensor([]bool{true, false}, []int{2}, CPU)
				if err != nil {
					t.Fatal(err)
				}
				return tt
			}(),
			want: "tensor([ true, false])",
		},
		{
			name: "int32 suffix",
			got: func() *Tensor {
				tt, err := NewInt32Tensor([]int32{1, 2, 3}, []int{3}, CPU)
				if err != nil {
					t.Fatal(err)
				}
				return tt
			}(),
			want: "tensor([1, 2, 3], dtype=int32)",
		},
		{
			name: "float64 suffix",
			got: func() *Tensor {
				tt, err := NewFloat64Tensor([]float64{1, 2}, []int{2}, CPU)
				if err != nil {
					t.Fatal(err)
				}
				return tt
			}(),
			want: "tensor([1., 2.], dtype=float64)",
		},
		{
			name: "requires grad",
			got: func() *Tensor {
				tt := f32([]float32{1, 2}, 2)
				tt.SetRequiresGrad(true)
				return tt
			}(),
			want: "tensor([1., 2.], requires_grad=True)",
		},
		{
			name: "three dims",
			got:  f32([]float32{1, 2, 3, 4, 5, 6, 7, 8}, 2, 2, 2),
			want: "tensor([[[1., 2.],\n         [3., 4.]],\n\n        [[5., 6.],\n         [7., 8.]]])",
		},
		{
			name: "summarized int",
			got: func() *Tensor {
				data := make([]int64, 2000)
				for i := range data {
					data[i] = int64(i)
				}
				tt, err := NewInt64Tensor(data, []int{2000}, CPU)
				if err != nil {
					t.Fatal(err)
				}
				return tt
			}(),
			want: "tensor([   0,    1,    2,  ..., 1997, 1998, 1999])",
		},
	}
	for _, tt := range tests {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("%s:\n got: %q\nwant: %q", tt.name, got, tt.want)
		}
	}
}

func TestNewScalarTensorDTypePolicy(t *testing.T) {
	references := map[string]*Tensor{}
	for _, dtype := range []DType{Float32, Float64, Int32, Int64} {
		reference, err := Zeros([]int{1}, dtype, CPU)
		if err != nil {
			t.Fatalf("Zeros(%s): %v", dtype, err)
		}
		references[dtype.String()] = reference
	}

	tests := []struct {
		name      string
		value     any
		reference *Tensor
		want      DType
	}{
		{name: "default integer", value: int64(1), want: Int64},
		{name: "default float", value: float64(1), want: Float32},
		{name: "integer in float32", value: int64(1), reference: references["float32"], want: Float32},
		{name: "integer in float64", value: int64(1), reference: references["float64"], want: Float64},
		{name: "integer in int32", value: int64(1), reference: references["int32"], want: Int32},
		{name: "integer in int64", value: int64(1), reference: references["int64"], want: Int64},
		{name: "out of range int32", value: int64(1) << 31, reference: references["int32"], want: Int64},
		{name: "float in float64", value: float64(0.5), reference: references["float64"], want: Float64},
		{name: "float in int64", value: float64(0.5), reference: references["int64"], want: Float32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewScalarTensor(tt.value, tt.reference)
			if err != nil {
				t.Fatalf("NewScalarTensor: %v", err)
			}
			if got.DType() != tt.want {
				t.Fatalf("NewScalarTensor dtype = %s, want %s", got.DType(), tt.want)
			}
		})
	}
}

func TestTensorLen(t *testing.T) {
	tests := []struct {
		name    string
		data    []float32
		shape   []int
		want    int
		wantErr string
	}{
		{name: "one dimensional", data: []float32{1, 2, 3}, shape: []int{3}, want: 3},
		{name: "two dimensional uses dim 0", data: []float32{1, 2, 3, 4, 5, 6}, shape: []int{2, 3}, want: 2},
		{name: "three dimensional uses dim 0", data: make([]float32, 24), shape: []int{2, 3, 4}, want: 2},
		{name: "zero dimensional is an error", data: []float32{7}, shape: []int{}, wantErr: "len() of a 0-d tensor"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tn, err := NewTensor(tt.data, tt.shape, Float32, CPU)
			if err != nil {
				t.Fatalf("NewTensor: %v", err)
			}
			got, err := tn.Len()
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("Len() = %d, want error %q", got, tt.wantErr)
				}
				if err.Error() != tt.wantErr {
					t.Fatalf("Len() error = %q, want %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Len(): %v", err)
			}
			if got != tt.want {
				t.Fatalf("Len() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTensorLenTracksViews(t *testing.T) {
	base, err := NewTensor([]float32{1, 2, 3, 4, 5, 6}, []int{2, 3}, Float32, CPU)
	if err != nil {
		t.Fatalf("NewTensor: %v", err)
	}
	transposed, err := Transpose(base, 0, 1)
	if err != nil {
		t.Fatalf("Transpose: %v", err)
	}
	if got, err := transposed.Len(); err != nil || got != 3 {
		t.Fatalf("len(transposed) = %d, %v, want 3", got, err)
	}
	flat, err := Flatten(base)
	if err != nil {
		t.Fatalf("Flatten: %v", err)
	}
	if got, err := flat.Len(); err != nil || got != 6 {
		t.Fatalf("len(flattened) = %d, %v, want 6", got, err)
	}
	reduced, err := Sum(base, []int{0, 1}, false)
	if err != nil {
		t.Fatalf("Sum: %v", err)
	}
	if got, err := reduced.Len(); err == nil || got != 0 {
		t.Fatalf("len(0-d sum) = %d, %v, want an error", got, err)
	}
}
func TestCumsumLargeAndNonPowerOfTwo(t *testing.T) {
	withNoGrad(t, func() {
		data := make([]float32, 2*1025)
		for i := range data {
			data[i] = float32(i%7) - 3
		}
		x := dense(data, 2, 1025)
		out, err := Cumsum(x, 1)
		if err != nil {
			t.Fatalf("Cumsum: %v", err)
		}
		got := out.ContiguousData()
		if len(got) != len(data) {
			t.Fatalf("len = %d, want %d", len(got), len(data))
		}
		for row := range 2 {
			var acc float32
			for col := range 1025 {
				acc += data[row*1025+col]
				if math.Abs(float64(got[row*1025+col]-acc)) > 1e-4 {
					t.Fatalf("out[%d,%d] = %v, want %v", row, col, got[row*1025+col], acc)
				}
			}
		}
	})
}

func TestCumsumBackwardDim1(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)
	x.SetRequiresGrad(true)
	y, err := Cumsum(x, 1)
	if err != nil {
		t.Fatalf("Cumsum: %v", err)
	}
	s, err := Sum(y, nil, false)
	if err != nil {
		t.Fatalf("Sum: %v", err)
	}
	if err := s.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	check(t, "cumsum dim1 grad", x.Grad(), nil, []int{2, 3}, []float32{3, 2, 1, 3, 2, 1})
}

func TestDropoutDeterministicAndMask(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}, 16)
	ManualSeed(42)
	out, err := Dropout(x, 0.5, true)
	if err != nil {
		t.Fatalf("Dropout: %v", err)
	}
	ManualSeed(42)
	out2, err := Dropout(x, 0.5, true)
	if err != nil {
		t.Fatalf("Dropout second: %v", err)
	}
	got := out.ContiguousData()
	if !slices.Equal(got, out2.ContiguousData()) {
		t.Fatalf("seeded dropout is not reproducible: %v vs %v", got, out2.ContiguousData())
	}
	for i, v := range got {
		want := x.ContiguousData()[i] * 2
		if v != 0 && math.Abs(float64(v-want)) > 1e-5 {
			t.Fatalf("out[%d] = %v, want 0 or %v", i, v, want)
		}
	}
	same, err := Dropout(x, 0.5, false)
	if err != nil {
		t.Fatalf("Dropout inference: %v", err)
	}
	if same != x {
		t.Fatal("inference dropout should return the input tensor")
	}
}

func TestDropoutBackward(t *testing.T) {
	data := make([]float32, 64)
	for i := range data {
		data[i] = float32(i + 1)
	}
	x := dense(data, 8, 8)
	x.SetRequiresGrad(true)
	ManualSeed(7)
	out, err := Dropout(x, 0.25, true)
	if err != nil {
		t.Fatalf("Dropout: %v", err)
	}
	loss, err := Sum(out, nil, false)
	if err != nil {
		t.Fatalf("Sum: %v", err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	od, gd := out.ContiguousData(), x.Grad().ContiguousData()
	for i := range od {
		if od[i] == 0 {
			if gd[i] != 0 {
				t.Fatalf("grad[%d] = %v, want 0", i, gd[i])
			}
			continue
		}
		if math.Abs(float64(gd[i]-1/0.75)) > 1e-5 {
			t.Fatalf("grad[%d] = %v, want %v", i, gd[i], 1/0.75)
		}
	}
}

func TestContiguousRawViews(t *testing.T) {
	withNoGrad(t, func() {
		x := dense([]float32{1, 2, 3, 4, 5, 6}, 2, 3)
		rev, err := Slice(x, 1, 2, -1, -1)
		if err != nil {
			t.Fatalf("Slice reverse: %v", err)
		}
		if got := rev.ContiguousRaw().AsFloat32(); !slices.Equal(got, []float32{3, 2, 1, 6, 5, 4}) {
			t.Fatalf("reversed view raw = %v", got)
		}
		step, err := Slice(x, 1, 0, 3, 2)
		if err != nil {
			t.Fatalf("Slice step: %v", err)
		}
		if got := step.ContiguousRaw().AsFloat32(); !slices.Equal(got, []float32{1, 3, 4, 6}) {
			t.Fatalf("strided view raw = %v", got)
		}
		i64, err := NewInt64Tensor([]int64{1 << 60, 7, -9, 42}, []int{2, 2}, CPU)
		if err != nil {
			t.Fatal(err)
		}
		rev64, err := Slice(i64, 1, 1, -1, -1)
		if err != nil {
			t.Fatalf("Slice i64 reverse: %v", err)
		}
		if got := rev64.ContiguousRaw().AsInt64(); !slices.Equal(got, []int64{7, 1 << 60, 42, -9}) {
			t.Fatalf("int64 reversed view raw = %v", got)
		}
	})
}

func TestSerializeRawDTypeRoundTrip(t *testing.T) {
	f64 := make([]float64, 4)
	for i := range f64 {
		f64[i] = 1.0 / float64(i+3)
	}
	i64 := []int64{1 << 60, -7, 0, 42}
	tensors := []*Tensor{
		mustFloat32Tensor(t, []float32{1, 2, 3, 4}),
		mustFloat64Tensor(t, f64),
		mustInt32Tensor(t, []int32{-1, 0, 7, 9}),
		mustInt64Tensor(t, i64),
		mustUint8Tensor(t, []uint8{0, 1, 127, 255}),
		mustBoolTensor(t, []bool{true, false, true, false}),
	}
	for _, src := range tensors {
		var buf bytes.Buffer
		if err := writeTensor(&buf, src); err != nil {
			t.Fatalf("writeTensor(%s): %v", src.DType(), err)
		}
		wantSize := len(tensorMagic) + 1 + 4 + 8 + 4*src.DType().Size()
		if buf.Len() != wantSize {
			t.Fatalf("%s serialized size = %d, want %d", src.DType(), buf.Len(), wantSize)
		}
		got, err := readTensor(bytes.NewReader(buf.Bytes()), CPU)
		if err != nil {
			t.Fatalf("readTensor(%s): %v", src.DType(), err)
		}
		if got.DType() != src.DType() || !slices.Equal(got.Shape(), src.Shape()) {
			t.Fatalf("%s round trip metadata = %s %v", src.DType(), got.DType(), got.Shape())
		}
		assertRawEqual(t, src, got)
	}
}

func TestStateRawDTypeRoundTripAndV1(t *testing.T) {
	f64 := []float64{math.Pi, -1.0 / 3.0, 1e300, 0}
	i64 := []int64{1 << 60, -9, 5, 77}
	entries := []NamedTensor{
		{Name: "f32", Tensor: mustFloat32Tensor(t, []float32{1, 2, 3, 4})},
		{Name: "f64", Tensor: mustFloat64Tensor(t, f64)},
		{Name: "i32", Tensor: mustInt32Tensor(t, []int32{1, -2, 3, -4})},
		{Name: "i64", Tensor: mustInt64Tensor(t, i64)},
		{Name: "u8", Tensor: mustUint8Tensor(t, []uint8{0, 2, 128, 255})},
		{Name: "b", Tensor: mustBoolTensor(t, []bool{true, false, false, true})},
	}
	var buf bytes.Buffer
	if err := writeState(&buf, entries); err != nil {
		t.Fatalf("writeState: %v", err)
	}
	got, err := readState(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("readState: %v", err)
	}
	if len(got) != len(entries) {
		t.Fatalf("len = %d, want %d", len(got), len(entries))
	}
	for i := range entries {
		if got[i].Name != entries[i].Name || got[i].Tensor.DType() != entries[i].Tensor.DType() {
			t.Fatalf("entry %d metadata mismatch", i)
		}
		assertRawEqual(t, entries[i].Tensor, got[i].Tensor)
	}

	var legacy bytes.Buffer
	legacy.WriteString("BLUESTATE1")
	_ = binary.Write(&legacy, binary.LittleEndian, uint32(1))
	_ = binary.Write(&legacy, binary.LittleEndian, uint32(1))
	legacy.WriteString("x")
	_ = binary.Write(&legacy, binary.LittleEndian, uint8(Int32))
	_ = binary.Write(&legacy, binary.LittleEndian, uint32(1))
	_ = binary.Write(&legacy, binary.LittleEndian, int64(3))
	_ = binary.Write(&legacy, binary.LittleEndian, []float32{1, 0, 1})
	old, err := readState(bytes.NewReader(legacy.Bytes()))
	if err != nil {
		t.Fatalf("readState v1: %v", err)
	}
	if len(old) != 1 || old[0].Tensor.DType() != Int32 {
		t.Fatalf("v1 state metadata mismatch: %+v", old)
	}

	var legacyTensor bytes.Buffer
	legacyTensor.WriteString("BLUETNSR1")
	_ = binary.Write(&legacyTensor, binary.LittleEndian, uint8(Bool))
	_ = binary.Write(&legacyTensor, binary.LittleEndian, uint32(1))
	_ = binary.Write(&legacyTensor, binary.LittleEndian, int64(2))
	_ = binary.Write(&legacyTensor, binary.LittleEndian, []float32{1, 0})
	oldT, err := readTensor(bytes.NewReader(legacyTensor.Bytes()), CPU)
	if err != nil {
		t.Fatalf("readTensor v1: %v", err)
	}
	if oldT.DType() != Bool {
		t.Fatalf("v1 tensor dtype = %s", oldT.DType())
	}
	if gotData := oldT.ContiguousData(); !slices.Equal(gotData, []float32{1, 0}) {
		t.Fatalf("v1 tensor data = %v", gotData)
	}

	var bad bytes.Buffer
	bad.WriteString("BLUETNSR2")
	_ = binary.Write(&bad, binary.LittleEndian, uint8(200))
	_ = binary.Write(&bad, binary.LittleEndian, uint32(1))
	_ = binary.Write(&bad, binary.LittleEndian, int64(1))
	if _, err := readTensor(bytes.NewReader(bad.Bytes()), CPU); err == nil {
		t.Fatal("readTensor with invalid dtype should error")
	}
}

func mustFloat32Tensor(t *testing.T, data []float32) *Tensor {
	t.Helper()
	tt, err := NewTensor(data, []int{len(data)}, Float32, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func mustFloat64Tensor(t *testing.T, data []float64) *Tensor {
	t.Helper()
	tt, err := NewFloat64Tensor(data, []int{len(data)}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func mustInt32Tensor(t *testing.T, data []int32) *Tensor {
	t.Helper()
	tt, err := NewInt32Tensor(data, []int{len(data)}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func mustInt64Tensor(t *testing.T, data []int64) *Tensor {
	t.Helper()
	tt, err := NewInt64Tensor(data, []int{len(data)}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func mustUint8Tensor(t *testing.T, data []uint8) *Tensor {
	t.Helper()
	tt, err := NewUint8Tensor(data, []int{len(data)}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func mustBoolTensor(t *testing.T, data []bool) *Tensor {
	t.Helper()
	tt, err := NewBoolTensor(data, []int{len(data)}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func assertRawEqual(t *testing.T, a, b *Tensor) {
	t.Helper()
	if a.DType() != b.DType() || !slices.Equal(a.Shape(), b.Shape()) {
		t.Fatalf("metadata mismatch: %s %v vs %s %v", a.DType(), a.Shape(), b.DType(), b.Shape())
	}
	ar, br := a.ContiguousRaw(), b.ContiguousRaw()
	switch ar.DType() {
	case Float32:
		if !slices.Equal(ar.AsFloat32(), br.AsFloat32()) {
			t.Fatalf("float32 data mismatch: %v vs %v", ar.AsFloat32(), br.AsFloat32())
		}
	case Float64:
		if !slices.Equal(ar.AsFloat64(), br.AsFloat64()) {
			t.Fatalf("float64 data mismatch: %v vs %v", ar.AsFloat64(), br.AsFloat64())
		}
	case Int32:
		if !slices.Equal(ar.AsInt32(), br.AsInt32()) {
			t.Fatalf("int32 data mismatch")
		}
	case Int64:
		if !slices.Equal(ar.AsInt64(), br.AsInt64()) {
			t.Fatalf("int64 data mismatch: %v vs %v", ar.AsInt64(), br.AsInt64())
		}
	case Uint8:
		if !slices.Equal(ar.AsUint8(), br.AsUint8()) {
			t.Fatalf("uint8 data mismatch: %v vs %v", ar.AsUint8(), br.AsUint8())
		}
	case Bool:
		if !slices.Equal(ar.AsBool(), br.AsBool()) {
			t.Fatalf("bool data mismatch: %v vs %v", ar.AsBool(), br.AsBool())
		}
	}
}
func TestBackwardPlanRootsOnlyParameters(t *testing.T) {
	l1, err := NNLinear(3, 4, CPU)
	if err != nil {
		t.Fatal(err)
	}
	l2, err := NNLinear(4, 2, CPU)
	if err != nil {
		t.Fatal(err)
	}
	x := dense([]float32{0.1, 0.2, 0.3, 0.4, 0.5, 0.6}, 2, 3)
	fwd := func(v *Tensor) (*Tensor, error) {
		h := NNForward(l1, v)
		h, _ = Relu(h)
		return NNForward(l2, h), nil
	}
	c := NewCompiled()
	tr, err := NewTracer(x)
	if err != nil {
		t.Fatal(err)
	}
	out, err := fwd(tr.InputTensor())
	if err != nil {
		t.Fatal(err)
	}
	fg, err := tr.Finish(out)
	if err != nil {
		t.Fatal(err)
	}
	fg.Optimize()
	c.Install(x, fg)
	bp := c.BackwardPlan(x)
	if bp == nil {
		t.Fatal("BackwardPlan returned nil")
	}
	for id := range bp.paramGrads {
		v := &fg.values[id]
		if v.param == nil && v.raw == nil {
			t.Fatalf("paramGrads includes intermediate value %d", id)
		}
	}
	if got, want := len(bp.paramGrads), 4; got != want {
		t.Fatalf("paramGrads has %d entries, want %d parameters", got, want)
	}
	seen := map[int]bool{}
	for _, id := range bp.graph.outputs {
		if seen[id] {
			t.Fatalf("duplicate backward output root %d", id)
		}
		seen[id] = true
	}
}

func TestCompiledBackwardReusesForwardSlots(t *testing.T) {
	l, err := NNLinear(4, 3, CPU)
	if err != nil {
		t.Fatal(err)
	}
	x := dense([]float32{0.1, 0.2, 0.3, 0.4, -0.5, 0.6, -0.7, 0.8}, 2, 4)
	seed := dense([]float32{0.5, -1, 2, 1, -0.25, 0.75}, 2, 3)

	fwd := func(v *Tensor) *Tensor { return NNForward(l, v) }

	out := fwd(x)
	loss, err := Mul(out, seed)
	if err != nil {
		t.Fatal(err)
	}
	loss, err = Sum(loss, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatal(err)
	}
	want := map[*Param][]float32{}
	var params []*Param
	for _, p := range NNParameters(l) {
		params = append(params, p)
		g := lastGradsFor(x.be)[p.Tensor().Raw()]
		want[p] = append([]float32(nil), wrapRaw(x.be, g).ContiguousData()...)
	}

	c := NewCompiled()
	tr, err := NewTracer(x)
	if err != nil {
		t.Fatal(err)
	}
	trOut := fwd(tr.InputTensor())
	fg, err := tr.Finish(trOut)
	if err != nil {
		t.Fatal(err)
	}
	fg.Optimize()
	c.Install(x, fg)
	if bp := c.BackwardPlan(x); bp == nil {
		t.Fatal("BackwardPlan returned nil")
	}

	if _, err := c.Run(x); err != nil {
		t.Fatalf("Compiled.Run: %v", err)
	}
	c.mu.Lock()
	cached := c.lastFwd != nil
	c.mu.Unlock()
	if !cached {
		t.Fatal("forward replay did not cache activation slots for backward")
	}
	if err := c.BackwardWithSeed(x, seed); err != nil {
		t.Fatalf("BackwardWithSeed: %v", err)
	}
	c.mu.Lock()
	left := c.lastFwd
	c.mu.Unlock()
	if left != nil {
		t.Fatal("forward cache was not cleared after backward")
	}
	for _, p := range params {
		g := lastGradsFor(x.be)[p.Tensor().Raw()]
		if g == nil {
			t.Fatal("compiled backward left a parameter without a gradient")
		}
		if got := wrapRaw(x.be, g).ContiguousData(); !closeData(want[p], got) {
			t.Fatalf("cached-backward gradient differs:\n want %v\n got  %v", want[p], got)
		}
	}
}

func TestLogSoftmaxStableLargeLogits(t *testing.T) {
	x := dense([]float32{1000, 1001, 999, -1000, -1001, -999}, 2, 3)
	ls, err := LogSoftmax(x, 1)
	if err != nil {
		t.Fatalf("LogSoftmax: %v", err)
	}
	got := ls.ContiguousData()
	for _, v := range got {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("log_softmax produced non-finite value: %v", got)
		}
	}
	sm, err := Softmax(x, 1)
	if err != nil {
		t.Fatal(err)
	}
	ex := make([]float32, len(got))
	for i, v := range got {
		ex[i] = float32(math.Exp(float64(v)))
	}
	if !closeData(ex, sm.ContiguousData()) {
		t.Fatalf("exp(log_softmax) = %v, want softmax %v", ex, sm.ContiguousData())
	}
	if math.Abs(float64(got[0])+1.40760595) > 1e-4 {
		t.Fatalf("log_softmax[0] = %v, want -1.40760595", got[0])
	}
}

func TestCrossEntropyGradFloat64AndInt64Target(t *testing.T) {
	logits, err := NewFloat64Tensor([]float64{2, 1, 0.1, -1, 0.5, 2.5}, []int{2, 3}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	target, err := NewInt64Tensor([]int64{0, 2}, []int{2}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	grad, err := CrossEntropyGrad(logits, target)
	if err != nil {
		t.Fatalf("CrossEntropyGrad: %v", err)
	}
	if grad.DType() != Float64 {
		t.Fatalf("grad dtype = %s, want float64", grad.DType())
	}
	probs, err := Softmax(logits, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := probs.ContiguousData()
	for i := range want {
		want[i] *= 0.5
	}
	want[0] -= 0.5
	want[1*3+2] -= 0.5
	if !closeData(want, grad.ContiguousData()) {
		t.Fatalf("CrossEntropyGrad = %v, want %v", grad.ContiguousData(), want)
	}
	bad, err := NewInt64Tensor([]int64{0, 3}, []int{2}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CrossEntropyGrad(logits, bad); err == nil {
		t.Fatal("out-of-range target should error")
	}
}

func TestReduceCollapsedDimsAndBackward(t *testing.T) {
	data := make([]float32, 2*3*4)
	for i := range data {
		data[i] = float32(i + 1)
	}
	x := dense(data, 2, 3, 4)

	sumRow, err := Sum(x, []int{1, 2}, false)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "sum collapsed", sumRow, nil, []int{2}, []float32{78, 222})
	sumKeep, err := Sum(x, []int{1, 2}, true)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "sum collapsed keepdim", sumKeep, nil, []int{2, 1, 1}, []float32{78, 222})

	meanLanes, err := Mean(x, []int{0, 2}, false)
	if err != nil {
		t.Fatal(err)
	}

	wantMean := []float32{}
	for j := range 3 {
		var total float32
		for i := range 2 {
			for k := range 4 {
				total += data[(i*3+j)*4+k]
			}
		}
		wantMean = append(wantMean, total/8)
	}
	check(t, "mean collapsed", meanLanes, nil, []int{3}, wantMean)

	g := dense(data, 2, 3, 4)
	g.SetRequiresGrad(true)
	out, err := Sum(g, []int{1, 2}, false)
	if err != nil {
		t.Fatal(err)
	}
	loss, err := Sum(out, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatalf("Backward: %v", err)
	}
	ones := make([]float32, len(data))
	for i := range ones {
		ones[i] = 1
	}
	if !closeData(ones, g.Grad().ContiguousData()) {
		t.Fatalf("collapsed sum grad = %v, want all ones", g.Grad().ContiguousData())
	}

	withNoGrad(t, func() {
		vp, verr := Variance(x, []int{1}, false, false)
		if verr != nil {
			t.Fatalf("Variance: %v", verr)
		}
		if !slices.Equal(vp.Shape(), []int{2, 4}) {
			t.Fatalf("Variance shape = %v", vp.Shape())
		}
		sp, serr := Std(x, nil, false, true)
		if serr != nil || len(sp.Shape()) != 0 {
			t.Fatalf("Std all = %v, %v", sp, serr)
		}
	})
}

func TestExtremumDimKeepdimAndTies(t *testing.T) {
	x := dense([]float32{2, 2, 1, 1, 3, 3}, 2, 3)
	v, idx, err := MaxDim(x, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "max keepdim values", v, nil, []int{2, 1}, []float32{2, 3})
	check(t, "max keepdim idx", idx, nil, []int{2, 1}, []float32{0, 1})

	v, idx, err = MinDim(x, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "min ties values", v, nil, []int{2}, []float32{1, 1})
	check(t, "min ties idx", idx, nil, []int{2}, []float32{2, 0})
}

func TestMaskedFillDirectAndGradPath(t *testing.T) {
	x := dense([]float32{1, 2, 3, 4}, 2, 2)
	mask, err := NewBoolTensor([]bool{true, false, false, true}, []int{2, 2}, CPU)
	if err != nil {
		t.Fatal(err)
	}
	var out *Tensor
	withNoGrad(t, func() {
		out, err = MaskedFill(x, mask, -7)
	})
	check(t, "masked_fill bool", out, err, []int{2, 2}, []float32{-7, 2, 3, -7})

	g := dense([]float32{1, 2, 3, 4}, 2, 2)
	g.SetRequiresGrad(true)
	goOut, err := MaskedFill(g, mask, -7)
	if err != nil {
		t.Fatal(err)
	}
	loss, err := Sum(goOut, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := loss.Backward(); err != nil {
		t.Fatalf("masked_fill grad backward: %v", err)
	}
	check(t, "masked_fill grad", g.Grad(), nil, []int{2, 2}, []float32{0, 1, 1, 0})
}

func TestSaveStateLargeBufferedFile(t *testing.T) {
	dir := t.TempDir()
	data := make([]float32, 4096)
	for i := range data {
		data[i] = float32(i%23) - 11
	}
	src := dense(data, 64, 64)
	path := filepath.Join(dir, "large.state")
	if err := SaveState([]NamedTensor{{Name: "w", Tensor: src}}, path); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Name != "w" {
		t.Fatalf("loaded state metadata mismatch: %+v", loaded)
	}
	assertRawEqual(t, src, loaded[0].Tensor)

	tpath := filepath.Join(dir, "large.bin")
	if err := Save(src, tpath); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(tpath, CPU)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	assertRawEqual(t, src, got)
}

func TestPowGeneralHostPath(t *testing.T) {
	x := dense([]float32{1e4, 2.25, 0.0625}, 3)
	half := dense([]float32{0.5, 0.5, 0.5}, 3)
	out, err := Pow(x, half)
	if err != nil {
		t.Fatalf("Pow: %v", err)
	}
	check(t, "pow half", out, nil, []int{3}, []float32{100, 1.5, 0.25})

	neg := dense([]float32{-2}, 1)
	if _, err := Pow(neg, half); err == nil {
		t.Fatal("non-integer exponent with negative base should error")
	}
	if got := minFloatRaw(mustFloat32Tensor(t, []float32{3, -2, 5}).Raw()); got != -2 {
		t.Fatalf("minFloatRaw = %v, want -2", got)
	}
	getter := dense([]float32{2}, 1)
	if n, ok := uniformIntExponent(getter); !ok || n != 2 {
		t.Fatalf("uniformIntExponent = %d, %v, want 2, true", n, ok)
	}
}
