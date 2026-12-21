package object

import (
	"blue/ml"
	"fmt"
	"hash/maphash"
)

const TENSOR_OBJ Type = "TENSOR"

type Tensor struct {
	T *ml.Tensor

	shapeCache   *List
	stridesCache *List
	ndimCache    *Integer
	dtypeCache   *Stringo
	deviceCache  *Stringo
	methods      map[string]*Builtin
}

func (t *Tensor) Type() Type {
	return TENSOR_OBJ
}

func (t *Tensor) Inspect() string {
	return t.T.String()
}

func (t *Tensor) Help() string {
	return createHelpStringForObject("Tensor", "is the object that represents tensor values", t)
}

func (t *Tensor) Encode() ([]byte, error) {
	return marshalObjectWrapper(t)
}

func (t *Tensor) IType() iType {
	return i_TENSOR_OBJ
}

func (t *Tensor) Clone() Object {
	return &Tensor{T: t.T.Clone()}
}

func (t *Tensor) hashTensor() uint64 {
	hasher := newHashWriter()
	maphash.WriteComparable(&hasher, uint8(t.T.DType()))
	maphash.WriteComparable(&hasher, uint8(t.T.Device()))
	for _, d := range t.T.Shape() {
		maphash.WriteComparable(&hasher, d)
	}
	raw := t.T.ContiguousRaw()
	nbytes := raw.NumElements() * raw.DType().Size()
	if nbytes > 0 {
		hasher.Write(raw.Data()[:nbytes])
	}
	return hasher.Sum64()
}

func newIntList(a []int) *List {
	es := make([]Object, len(a))
	for i, e := range a {
		es[i] = NewInteger(int64(e))
	}
	return &List{Elements: es}
}

func intListMatches(l *List, a []int) bool {
	if len(l.Elements) != len(a) {
		return false
	}
	for i, e := range l.Elements {
		n, ok := e.(*Integer)
		if !ok || n.Value != int64(a[i]) {
			return false
		}
	}
	return true
}

func (t *Tensor) shapeList() *List {
	shape := t.T.Shape()
	if t.shapeCache == nil || !intListMatches(t.shapeCache, shape) {
		t.shapeCache = newIntList(shape)
	}
	return t.shapeCache
}

func (t *Tensor) stridesList() *List {
	strides := t.T.Strides()
	if t.stridesCache == nil || !intListMatches(t.stridesCache, strides) {
		t.stridesCache = newIntList(strides)
	}
	return t.stridesCache
}

func (t *Tensor) ndimObject() Object {
	n := len(t.T.Shape())
	if t.ndimCache == nil || int(t.ndimCache.Value) != n {
		t.ndimCache = NewInteger(int64(n))
	}
	return t.ndimCache
}

func (t *Tensor) dtypeObject() Object {
	v := t.T.DType().String()
	if t.dtypeCache == nil || t.dtypeCache.Value != v {
		t.dtypeCache = &Stringo{Value: v}
	}
	return t.dtypeCache
}

func (t *Tensor) deviceObject() Object {
	v := t.T.Device().String()
	if t.deviceCache == nil || t.deviceCache.Value != v {
		t.deviceCache = &Stringo{Value: v}
	}
	return t.deviceCache
}

func (t *Tensor) Get(property string) (Object, error) {
	switch property {
	case "shape":
		return t.shapeList(), nil
	case "strides":
		return t.stridesList(), nil
	case "grad":
		if g := t.T.Grad(); g != nil {
			return &Tensor{T: g}, nil
		}
		return NULL, nil
	case "T":
		if len(t.T.Shape()) <= 1 {
			return t, nil
		}
		tt, err := ml.Transpose(t.T, 0, 1)
		if err != nil {
			return nil, err
		}
		return &Tensor{T: tt}, nil
	case "offset":
		return NewInteger(int64(t.T.Offset())), nil
	case "dtype":
		return t.dtypeObject(), nil
	case "device":
		return t.deviceObject(), nil
	case "ndim":
		return t.ndimObject(), nil
	case "requires_grad":
		return nativeToBooleanObject(t.T.RequiresGrad()), nil
	}
	if b, ok := t.methodProperty(property); ok {
		return b, nil
	}
	return nil, fmt.Errorf("unsupported property on tensor: %s", property)
}

func (t *Tensor) methodProperty(name string) (*Builtin, bool) {
	if b, ok := t.methods[name]; ok {
		return b, true
	}
	var b *Builtin
	switch name {
	case "size":
		b = t.noArgMethod("size", func() Object {
			return t.shapeList()
		})
	// Binary arithmetic and comparisons have one spelling each: the operators
	// (+ - * / ** @ == != > >= < <=) and the ml.* functions. Methods are not
	// duplicated here, so there is exactly one way to add or compare tensors.
	case "neg":
		b = t.unaryMethod("neg", ml.Neg)
	case "relu":
		b = t.unaryMethod("relu", ml.Relu)
	case "exp":
		b = t.unaryMethod("exp", ml.Exp)
	case "log":
		b = t.unaryMethod("log", ml.Log)
	case "sqrt":
		b = t.unaryMethod("sqrt", ml.Sqrt)
	case "backward":
		b = t.noArgMethod("backward", func() Object {
			if err := t.T.Backward(); err != nil {
				return newError("%s", err.Error())
			}
			return NULL
		})
	case "zero_grad":
		b = t.noArgMethod("zero_grad", func() Object {
			t.T.ZeroGrad()
			return NULL
		})
	case "to_list":
		b = t.noArgMethod("to_list", func() Object {
			return t.ToList()
		})
	case "item":
		b = t.noArgMethod("item", func() Object {
			v, err := t.T.Item()
			if err != nil {
				return newError("%s", err.Error())
			}
			return &Float{Value: float64(v)}
		})
	case "sum":
		b = t.sumMethod()
	case "mean":
		b = t.reductionMethod("mean", ml.Mean)
	case "max":
		b = t.reductionMethod("max", ml.Max)
	case "min":
		b = t.reductionMethod("min", ml.Min)
	case "argmax":
		b = t.intMethod("argmax", ml.ArgMax)
	case "argmin":
		b = t.intMethod("argmin", ml.ArgMin)
	case "softmax":
		b = t.intMethod("softmax", ml.Softmax)
	case "reshape":
		b = t.listMethod("reshape", func(a *ml.Tensor, dims []int) (*ml.Tensor, error) {
			return ml.Reshape(a, dims...)
		})
	case "permute":
		b = t.listMethod("permute", func(a *ml.Tensor, dims []int) (*ml.Tensor, error) {
			return ml.Permute(a, dims...)
		})
	case "broadcast_to":
		b = t.listMethod("broadcast_to", ml.BroadcastTo)
	case "unsqueeze":
		b = t.intMethod("unsqueeze", ml.Unsqueeze)
	case "squeeze":
		b = t.squeezeMethod()
	case "flatten":
		b = t.unaryMethod("flatten", ml.Flatten)
	case "abs":
		b = t.unaryMethod("abs", ml.Abs)
	case "sigmoid":
		b = t.unaryMethod("sigmoid", ml.Sigmoid)
	case "tanh":
		b = t.unaryMethod("tanh", ml.Tanh)
	case "detach":
		b = t.noArgMethod("detach", func() Object {
			return &Tensor{T: t.T.Detach()}
		})
	case "clone":
		b = t.noArgMethod("clone", func() Object {
			return &Tensor{T: t.T.Clone()}
		})
	case "retain_grad":
		b = t.noArgMethod("retain_grad", func() Object {
			t.T.RetainGrad()
			return NULL
		})
	case "to":
		b = t.toMethod()
	case "cast":
		b = t.castMethod()
	default:
		return nil, false
	}
	if t.methods == nil {
		t.methods = make(map[string]*Builtin, 8)
	}
	t.methods[name] = b
	return b, true
}

func (t *Tensor) Set(property string, val Object) error {
	switch property {
	case "requires_grad":
		b, ok := val.(*Boolean)
		if !ok {
			return fmt.Errorf("requires_grad must be set to boolean. got=%s", val.Type())
		}
		t.T.SetRequiresGrad(b.Value)
		return nil
	case "grad":
		g, ok := val.(*Tensor)
		if !ok {
			return fmt.Errorf("grad must be set to tensor. got=%s", val.Type())
		}
		t.T.SetGrad(g.T)
		return nil
	}
	return fmt.Errorf("unsupported property on tensor: %s", property)
}

// ToList returns the tensor's values as nested blue lists, one level per
// dimension, so the nesting matches the shape. A 0-D tensor returns a single
// value. Values match the tensor's dtype.
func (t *Tensor) ToList() Object {
	raw := t.T.ContiguousRaw()
	dt := t.T.DType()
	shape := t.T.Shape()
	n := raw.NumElements()
	pos := 0
	var leaf func() Object
	if n > 0 {
		switch raw.DType() {
		case ml.Float32:
			data := raw.AsFloat32()
			leaf = func() Object {
				v := data[pos]
				pos++
				return scalarObject(dt, float64(v))
			}
		case ml.Float64:
			data := raw.AsFloat64()
			leaf = func() Object {
				v := data[pos]
				pos++
				return scalarObject(dt, v)
			}
		case ml.Int32:
			data := raw.AsInt32()
			leaf = func() Object {
				v := data[pos]
				pos++
				return NewInteger(int64(v))
			}
		case ml.Int64:
			data := raw.AsInt64()
			leaf = func() Object {
				v := data[pos]
				pos++
				return scalarObject(dt, float64(v))
			}
		case ml.Uint8:
			data := raw.AsUint8()
			leaf = func() Object {
				v := data[pos]
				pos++
				return scalarObject(dt, float64(v))
			}
		case ml.Bool:
			data := raw.AsBool()
			leaf = func() Object {
				v := data[pos]
				pos++
				return nativeToBooleanObject(v)
			}
		}
	}
	if leaf == nil {
		leaf = func() Object {
			pos++
			return scalarObject(dt, 0)
		}
	}
	var build func(dims []int) Object
	build = func(dims []int) Object {
		if len(dims) == 0 {
			return leaf()
		}
		elems := make([]Object, dims[0])
		for i := range elems {
			elems[i] = build(dims[1:])
		}
		return &List{Elements: elems}
	}
	return build(shape)
}

func (t *Tensor) unaryMethod(name string, f func(a *ml.Tensor) (*ml.Tensor, error)) *Builtin {
	return &Builtin{
		Name: name,
		Fun: func(args ...Object) Object {
			err := checkArgCount(name, 0, args)
			if err != nil {
				return err
			}
			out, ferr := f(t.T)
			if ferr != nil {
				return newError("%s", ferr.Error())
			}
			return &Tensor{T: out}
		},
	}
}

func (t *Tensor) noArgMethod(name string, f func() Object) *Builtin {
	return &Builtin{
		Name: name,
		Fun: func(args ...Object) Object {
			err := checkArgCount(name, 0, args)
			if err != nil {
				return err
			}
			return f()
		},
	}
}

func scalarObject(dt ml.DType, v float64) Object {
	switch dt {
	case ml.Bool:
		return nativeToBooleanObject(v != 0)
	case ml.Int32:
		return NewInteger(int64(v))
	default:
		return &Float{Value: v}
	}
}

func (t *Tensor) sumMethod() *Builtin {
	return &Builtin{
		Name: "sum",
		Fun: func(args ...Object) Object {
			vals, err := bindArgs("sum", args, "dim", "keepdim")
			if err != nil {
				return err
			}
			return tensorSum(t.T, vals["dim"], vals["keepdim"])
		},
	}
}

// reductionMethod builds a.sum/mean/max/min(dim=null, keepdim=false).
func (t *Tensor) reductionMethod(name string, f func(*ml.Tensor, []int, bool) (*ml.Tensor, error)) *Builtin {
	return &Builtin{
		Name: name,
		Fun: func(args ...Object) Object {
			vals, err := bindArgs(name, args, "dim", "keepdim")
			if err != nil {
				return err
			}
			return tensorReduction(name, t.T, vals["dim"], vals["keepdim"], f)
		},
	}
}

// intMethod builds a single-int-argument method like a.argmax(dim).
func (t *Tensor) intMethod(name string, f func(*ml.Tensor, int) (*ml.Tensor, error)) *Builtin {
	return &Builtin{
		Name: name,
		Fun: func(args ...Object) Object {
			if err := checkArgCount(name, 1, args); err != nil {
				return err
			}
			n, ok := args[0].(*Integer)
			if !ok {
				return newPositionalTypeError(name, 1, INTEGER_OBJ, args[0].Type())
			}
			out, err := f(t.T, int(n.Value))
			if err != nil {
				return newError("`%s` error: %s", name, err.Error())
			}
			return &Tensor{T: out}
		},
	}
}

// listMethod builds a method that takes one list[int], like a.reshape([2, 3]).
func (t *Tensor) listMethod(name string, f func(*ml.Tensor, []int) (*ml.Tensor, error)) *Builtin {
	return &Builtin{
		Name: name,
		Fun: func(args ...Object) Object {
			if err := checkArgCount(name, 1, args); err != nil {
				return err
			}
			l, ok := args[0].(*List)
			if !ok {
				return newPositionalTypeError(name, 1, LIST_OBJ, args[0].Type())
			}
			dims, err := toIntList(name, l)
			if err != nil {
				return newError("%s", err.Error())
			}
			out, ferr := f(t.T, dims)
			if ferr != nil {
				return newError("`%s` error: %s", name, ferr.Error())
			}
			return &Tensor{T: out}
		},
	}
}

// toMethod builds a.to(dev_or_dtype), like PyTorch's Tensor.to: a device name
// moves the tensor, a dtype name casts it.
func (t *Tensor) toMethod() *Builtin {
	return &Builtin{
		Name: "to",
		Fun: func(args ...Object) Object {
			if err := checkArgCount("to", 1, args); err != nil {
				return err
			}
			s, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("to", 1, STRING_OBJ, args[0].Type())
			}
			if dev, derr := ml.ParseDevice(s.Value); derr == nil {
				out, err := t.T.To(dev)
				if err != nil {
					return newError("`to` error: %s", err.Error())
				}
				return &Tensor{T: out}
			}
			dt, derr := ml.ParseDType(s.Value)
			if derr != nil {
				return newError("`to` error: expected a device (cpu/gpu) or dtype (float32/float64/int32/int64/uint8/bool), got %q", s.Value)
			}
			out, err := t.T.Cast(dt)
			if err != nil {
				return newError("`to` error: %s", err.Error())
			}
			return &Tensor{T: out}
		},
	}
}

// castMethod builds a.cast(dtype), an explicit dtype conversion.
func (t *Tensor) castMethod() *Builtin {
	return &Builtin{
		Name: "cast",
		Fun: func(args ...Object) Object {
			if err := checkArgCount("cast", 1, args); err != nil {
				return err
			}
			s, ok := args[0].(*Stringo)
			if !ok {
				return newPositionalTypeError("cast", 1, STRING_OBJ, args[0].Type())
			}
			dt, derr := ml.ParseDType(s.Value)
			if derr != nil {
				return newError("`cast` error: %s", derr.Error())
			}
			out, err := t.T.Cast(dt)
			if err != nil {
				return newError("`cast` error: %s", err.Error())
			}
			return &Tensor{T: out}
		},
	}
}

// squeezeMethod builds a.squeeze(dim=null): null drops every size-1 dim.
func (t *Tensor) squeezeMethod() *Builtin {
	return &Builtin{
		Name: "squeeze",
		Fun: func(args ...Object) Object {
			vals, err := bindArgs("squeeze", args, "dim")
			if err != nil {
				return err
			}
			var dims []int
			if d, ok := vals["dim"]; ok && d != nil {
				parsed, errObj := dimsFromObject("squeeze", d)
				if errObj != nil {
					return errObj
				}
				dims = parsed
			}
			out, ferr := ml.Squeeze(t.T, dims)
			if ferr != nil {
				return newError("`squeeze` error: %s", ferr.Error())
			}
			return &Tensor{T: out}
		},
	}
}
