package object

import (
	"math"
	"math/big"

	"github.com/shopspring/decimal"
)

// greatest common divisor (GCD) via Euclidean algorithm
func gcd(a, b int64) int64 {
	for b != 0 {
		t := b
		b = a % b
		a = t
	}
	return a
}

// find Least Common Multiple (LCM) via GCD
func lcm(a, b int64, integers ...int64) int64 {
	result := a * b / gcd(a, b)
	for i := range integers {
		result = lcm(result, integers[i])
	}
	return result
}

func compareFloatValues(a, b float64) int {
	if math.IsNaN(a) || math.IsNaN(b) {
		return 0
	}
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func isSpecialFloat(f float64) bool {
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func compareFloatToDecimal(f float64, d decimal.Decimal) int {
	if math.IsNaN(f) {
		return 0
	}
	if math.IsInf(f, 1) {
		return 1
	}
	if math.IsInf(f, -1) {
		return -1
	}
	return decimal.NewFromFloat(f).Cmp(d)
}

func compareDecimalToFloat(d decimal.Decimal, f float64) int {
	if math.IsNaN(f) {
		return 0
	}
	if math.IsInf(f, 1) {
		return -1
	}
	if math.IsInf(f, -1) {
		return 1
	}
	return d.Cmp(decimal.NewFromFloat(f))
}

func compareUintValues(a, b uint64) int {
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func compareIntValues(a, b int64) int {
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

func CompareNumericObjects(a, b Object) (int, bool) {
	return compareNumericObjects(a, b)
}

func compareNumericObjects(a, b Object) (int, bool) {
	switch x := a.(type) {
	case *Float:
		switch y := b.(type) {
		case *Float:
			return compareFloatValues(x.Value, y.Value), true
		case *Integer:
			return compareFloatValues(x.Value, float64(y.Value)), true
		case *UInteger:
			return compareFloatValues(x.Value, float64(y.Value)), true
		case *BigInteger:
			return compareFloatToDecimal(x.Value, decimal.NewFromBigInt(y.Value, 0)), true
		case *BigFloat:
			return compareFloatToDecimal(x.Value, y.Value), true
		}
	case *Integer:
		switch y := b.(type) {
		case *Integer:
			return compareIntValues(x.Value, y.Value), true
		case *UInteger:
			if x.Value < 0 {
				return -1, true
			}
			return compareUintValues(uint64(x.Value), y.Value), true
		case *Float:
			return compareFloatValues(float64(x.Value), y.Value), true
		case *BigInteger:
			return new(big.Int).SetInt64(x.Value).Cmp(y.Value), true
		case *BigFloat:
			return decimal.NewFromInt(x.Value).Cmp(y.Value), true
		}
	case *UInteger:
		switch y := b.(type) {
		case *UInteger:
			return compareUintValues(x.Value, y.Value), true
		case *Integer:
			if y.Value < 0 {
				return 1, true
			}
			return compareUintValues(x.Value, uint64(y.Value)), true
		case *Float:
			return compareFloatValues(float64(x.Value), y.Value), true
		case *BigInteger:
			return new(big.Int).SetUint64(x.Value).Cmp(y.Value), true
		case *BigFloat:
			return decimal.NewFromBigInt(new(big.Int).SetUint64(x.Value), 0).Cmp(y.Value), true
		}
	case *BigInteger:
		switch y := b.(type) {
		case *BigInteger:
			return x.Value.Cmp(y.Value), true
		case *Integer:
			return x.Value.Cmp(new(big.Int).SetInt64(y.Value)), true
		case *UInteger:
			return x.Value.Cmp(new(big.Int).SetUint64(y.Value)), true
		case *Float:
			return compareDecimalToFloat(decimal.NewFromBigInt(x.Value, 0), y.Value), true
		case *BigFloat:
			return decimal.NewFromBigInt(x.Value, 0).Cmp(y.Value), true
		}
	case *BigFloat:
		switch y := b.(type) {
		case *BigFloat:
			return x.Value.Cmp(y.Value), true
		case *Integer:
			return x.Value.Cmp(decimal.NewFromInt(y.Value)), true
		case *UInteger:
			return x.Value.Cmp(decimal.NewFromBigInt(new(big.Int).SetUint64(y.Value), 0)), true
		case *Float:
			return compareDecimalToFloat(x.Value, y.Value), true
		case *BigInteger:
			return x.Value.Cmp(decimal.NewFromBigInt(y.Value, 0)), true
		}
	}
	return 0, false
}

func compareMaxMinObjects(a, b Object) (int, bool) {
	if cmp, ok := compareNumericObjects(a, b); ok {
		return cmp, true
	}
	if x, ok := a.(*Stringo); ok {
		if y, ok := b.(*Stringo); ok {
			if x.Value > y.Value {
				return 1, true
			}
			if x.Value < y.Value {
				return -1, true
			}
			return 0, true
		}
	}
	return 0, false
}

func isMathNumber(o Object) bool {
	switch o.(type) {
	case *Integer, *UInteger, *Float, *BigInteger, *BigFloat:
		return true
	}
	return false
}

func addIntegerValues(a, b int64) Object {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		sum := new(big.Int).Add(new(big.Int).SetInt64(a), new(big.Int).SetInt64(b))
		return &BigInteger{Value: sum}
	}
	return NewInteger(a + b)
}

func addNumericObjects(a, b Object) (Object, bool) {
	switch x := a.(type) {
	case *Integer:
		switch y := b.(type) {
		case *Integer:
			return addIntegerValues(x.Value, y.Value), true
		case *UInteger:
			if x.Value < 0 {
				return nil, false
			}
			return &UInteger{Value: uint64(x.Value) + y.Value}, true
		case *Float:
			return &Float{Value: float64(x.Value) + y.Value}, true
		case *BigInteger:
			return &BigInteger{Value: new(big.Int).Add(new(big.Int).SetInt64(x.Value), y.Value)}, true
		case *BigFloat:
			return &BigFloat{Value: decimal.NewFromInt(x.Value).Add(y.Value)}, true
		}
	case *UInteger:
		switch y := b.(type) {
		case *Integer:
			if y.Value < 0 {
				return nil, false
			}
			return &UInteger{Value: x.Value + uint64(y.Value)}, true
		case *UInteger:
			return &UInteger{Value: x.Value + y.Value}, true
		case *Float:
			return &Float{Value: float64(x.Value) + y.Value}, true
		case *BigInteger:
			return &BigInteger{Value: new(big.Int).Add(new(big.Int).SetUint64(x.Value), y.Value)}, true
		case *BigFloat:
			return &BigFloat{Value: decimal.NewFromBigInt(new(big.Int).SetUint64(x.Value), 0).Add(y.Value)}, true
		}
	case *Float:
		switch y := b.(type) {
		case *Integer:
			return &Float{Value: x.Value + float64(y.Value)}, true
		case *UInteger:
			return &Float{Value: x.Value + float64(y.Value)}, true
		case *Float:
			return &Float{Value: x.Value + y.Value}, true
		case *BigInteger:
			if isSpecialFloat(x.Value) {
				return &Float{Value: x.Value}, true
			}
			return &BigFloat{Value: decimal.NewFromFloat(x.Value).Add(decimal.NewFromBigInt(y.Value, 0))}, true
		case *BigFloat:
			if isSpecialFloat(x.Value) {
				return &Float{Value: x.Value}, true
			}
			return &BigFloat{Value: decimal.NewFromFloat(x.Value).Add(y.Value)}, true
		}
	case *BigInteger:
		switch y := b.(type) {
		case *Integer:
			return &BigInteger{Value: new(big.Int).Add(x.Value, new(big.Int).SetInt64(y.Value))}, true
		case *UInteger:
			return &BigInteger{Value: new(big.Int).Add(x.Value, new(big.Int).SetUint64(y.Value))}, true
		case *BigInteger:
			return &BigInteger{Value: new(big.Int).Add(x.Value, y.Value)}, true
		case *Float:
			if isSpecialFloat(y.Value) {
				return &Float{Value: y.Value}, true
			}
			return &BigFloat{Value: decimal.NewFromBigInt(x.Value, 0).Add(decimal.NewFromFloat(y.Value))}, true
		case *BigFloat:
			return &BigFloat{Value: decimal.NewFromBigInt(x.Value, 0).Add(y.Value)}, true
		}
	case *BigFloat:
		switch y := b.(type) {
		case *Integer:
			return &BigFloat{Value: x.Value.Add(decimal.NewFromInt(y.Value))}, true
		case *UInteger:
			return &BigFloat{Value: x.Value.Add(decimal.NewFromBigInt(new(big.Int).SetUint64(y.Value), 0))}, true
		case *Float:
			if isSpecialFloat(y.Value) {
				return &Float{Value: y.Value}, true
			}
			return &BigFloat{Value: x.Value.Add(decimal.NewFromFloat(y.Value))}, true
		case *BigInteger:
			return &BigFloat{Value: x.Value.Add(decimal.NewFromBigInt(y.Value, 0))}, true
		case *BigFloat:
			return &BigFloat{Value: x.Value.Add(y.Value)}, true
		}
	}
	return nil, false
}

func sumMathNumbers(elems []Object) (Object, bool) {
	if len(elems) == 0 {
		return NewInteger(0), true
	}
	switch elems[0].(type) {
	case *Integer:
		var intSum int64
		var bigSum *big.Int
		allInts := true
		for _, e := range elems {
			v, ok := e.(*Integer)
			if !ok {
				allInts = false
				break
			}
			if bigSum != nil {
				bigSum.Add(bigSum, new(big.Int).SetInt64(v.Value))
				continue
			}
			if (v.Value > 0 && intSum > math.MaxInt64-v.Value) || (v.Value < 0 && intSum < math.MinInt64-v.Value) {
				bigSum = new(big.Int).SetInt64(intSum)
				bigSum.Add(bigSum, new(big.Int).SetInt64(v.Value))
				continue
			}
			intSum += v.Value
		}
		if allInts {
			if bigSum != nil {
				return &BigInteger{Value: bigSum}, true
			}
			return NewInteger(intSum), true
		}
	case *Float:
		var floatSum float64
		allFloats := true
		for _, e := range elems {
			v, ok := e.(*Float)
			if !ok {
				allFloats = false
				break
			}
			floatSum += v.Value
		}
		if allFloats {
			return &Float{Value: floatSum}, true
		}
	case *UInteger:
		var uintSum uint64
		allUints := true
		for _, e := range elems {
			v, ok := e.(*UInteger)
			if !ok {
				allUints = false
				break
			}
			uintSum += v.Value
		}
		if allUints {
			return &UInteger{Value: uintSum}, true
		}
	}
	var sum Object = NewInteger(0)
	for _, e := range elems {
		if !isMathNumber(e) {
			return nil, false
		}
		var ok bool
		sum, ok = addNumericObjects(sum, e)
		if !ok {
			return nil, false
		}
	}
	return sum, true
}

var MathBuiltins = []*Builtin{
	{
		Name: "_rand",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`rand` returns a FLOAT a pseudo-random number in the half-open interval [0.0,1.0)",
			signature:   "rand() -> float",
			errors:      "InvalidArgCount",
			example:     "rand() => 0.125215",
		},
	},
	{
		Name: "_NaN",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("NaN", len(args), 0, "")
			}
			return &Float{Value: math.NaN()}
		},
		help: helpStrArgs{
			explanation: "`NaN` is the representation of NaN",
			signature:   "NaN() -> NaN",
			errors:      "InvalidArgCount",
			example:     "NaN() => NaN",
		},
	},
	{
		Name: "_acos",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("acos", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("acos", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Acos(x)}
		},
		help: helpStrArgs{
			explanation: "`acos` returns the arccosine, in radians, of x",
			signature:   "acos(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "acos(0.5) => 1.047198",
		},
	},
	{
		Name: "_acosh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("acosh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("acosh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Acosh(x)}
		},
		help: helpStrArgs{
			explanation: "`acosh` returns the inverse hyperbolic cosine of x",
			signature:   "acosh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "acosh(1.04) => 0.281908",
		},
	},
	{
		Name: "_asin",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("asin", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("asin", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Asin(x)}
		},
		help: helpStrArgs{
			explanation: "`asin` returns the arcsine, in radians, of x",
			signature:   "asin(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "asin(0.4) => 0.411517",
		},
	},
	{
		Name: "_asinh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("asinh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("asinh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Asinh(x)}
		},
		help: helpStrArgs{
			explanation: "`asinh` returns the inverse hyperbolic sine of x",
			signature:   "asinh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "asinh(0.4) => 0.390035",
		},
	},
	{
		Name: "_atan",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("atan", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("atan", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Atan(x)}
		},
		help: helpStrArgs{
			explanation: "`atan` returns the arctangent, in radians, of x",
			signature:   "atan(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "atan(0.4) => 0.380506",
		},
	},
	{
		Name: "_atan2",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("atan2", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("atan2", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("atan2", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Atan2(x, y)}
		},
		help: helpStrArgs{
			explanation: "`atan2` returns the arc tangent of y/x, using the signs of the two to determine the quadrant of the return value",
			signature:   "atan2(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "atan2(0.4,0.4) => 0.785398",
		},
	},
	{
		Name: "_atanh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("atanh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("atanh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Atanh(x)}
		},
		help: helpStrArgs{
			explanation: "`atanh` returns the inverse hyperbolic tangent of x",
			signature:   "atanh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "atanh(0.4) => 0.423649",
		},
	},
	{
		Name: "_cbrt",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("cbrt", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("cbrt", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Cbrt(x)}
		},
		help: helpStrArgs{
			explanation: "`cbrt` returns the cube root of x",
			signature:   "cbrt(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "cbrt(8.0) => 2.0",
		},
	},
	{
		Name: "_ceil",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("ceil", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("ceil", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Ceil(x)}
		},
		help: helpStrArgs{
			explanation: "`ceil` returns the least integer value greater than or equal to x",
			signature:   "ceil(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "ceil(1.2) => 2.0",
		},
	},
	{
		Name: "_copysign",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("copysign", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("copysign", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("copysign", 2, FLOAT_OBJ, args[1].Type())
			}
			f := args[0].(*Float).Value
			sign := args[1].(*Float).Value
			return &Float{Value: math.Copysign(f, sign)}
		},
		help: helpStrArgs{
			explanation: "`copysign` returns a value with the magnitude of f and the sign of sign",
			signature:   "copysign(f: float, sign: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "copysign(1.2, -2.8) => -1.2",
		},
	},
	{
		Name: "_cos",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("cos", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("cos", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Cos(x)}
		},
		help: helpStrArgs{
			explanation: "`cos` returns the cosine of the radian argument x",
			signature:   "cos(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "cos(1.20) => 0.362358",
		},
	},
	{
		Name: "_cosh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("cosh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("cosh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Cosh(x)}
		},
		help: helpStrArgs{
			explanation: "`cosh` returns the hyperbolic cosine of x",
			signature:   "cosh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "cosh(1.2) => 1.810656",
		},
	},
	{
		Name: "_dim",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("dim", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("dim", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("dim", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Dim(x, y)}
		},
		help: helpStrArgs{
			explanation: "`dim` returns the maximum of x-y or 0",
			signature:   "dim(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "dim(3.4, 1.2) => 2.2",
		},
	},
	{
		Name: "_erf",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("erf", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("erf", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Erf(x)}
		},
		help: helpStrArgs{
			explanation: "`erf` returns the error function of x",
			signature:   "erf(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "erf(1.234567) => 0.919179",
		},
	},
	{
		Name: "_erfc",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("erfc", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("erfc", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Erfc(x)}
		},
		help: helpStrArgs{
			explanation: "`erfc` returns the complementary error function of x",
			signature:   "erfc(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "erfc(1.234567) => 0.080821",
		},
	},
	{
		Name: "_erfcinv",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("erfcinv", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("erfcinv", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Erfcinv(x)}
		},
		help: helpStrArgs{
			explanation: "`erfcinv` returns the inverse of erfc(x)",
			signature:   "erfcinv(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "erfcinv(1.234567) => -0.210968",
		},
	},
	{
		Name: "_erfinv",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("erfinv", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("erfinv", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Erfinv(x)}
		},
		help: helpStrArgs{
			explanation: "`erfinv` returns the inverse error function of x",
			signature:   "erfinv(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "erfinv(0.234567) => 0.210968",
		},
	},
	{
		Name: "_fma",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("fma", len(args), 3, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("fma", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("fma", 2, FLOAT_OBJ, args[1].Type())
			}
			if args[2].Type() != FLOAT_OBJ {
				return newPositionalTypeError("fma", 3, FLOAT_OBJ, args[2].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			z := args[2].(*Float).Value
			return &Float{Value: math.FMA(x, y, z)}
		},
		help: helpStrArgs{
			explanation: "`fma` returns x * y + z, computed with only one rounding. fma returns the fused multiply-add of x, y, and z",
			signature:   "fma(x: float, y: float, z: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "fma(2.0, 3.0, 4.0) => 10.0",
		},
	},
	{
		Name: "_floor",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("floor", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("floor", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Floor(x)}
		},
		help: helpStrArgs{
			explanation: "`floor` returns the greatest integer value less than or equal to x",
			signature:   "floor(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "floor(1.2) => 1.0",
		},
	},
	{
		Name: "_frexp",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("frexp", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("frexp", 1, FLOAT_OBJ, args[0].Type())
			}
			frac, exp := math.Frexp(args[0].(*Float).Value)
			m := NewMapWithSize(2)
			m.SetStrKey("frac", &Float{Value: frac})
			m.SetStrKey("exp", NewInteger(int64(exp)))
			return m
		},
		help: helpStrArgs{
			explanation: "`frexp` breaks f into a normalized fraction and an integral power of two. it returns frac and exp satisfying f == frac x 2**exp, with the absolute value of frac in the interval [1/2, 1)",
			signature:   "frexp(x: float) -> {frac: float, exp: int}",
			errors:      "InvalidArgCount,PositionalType",
			example:     "frexp(3.0) => {frac: 0.750000, exp: 2}",
		},
	},
	{
		Name: "_gamma",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("gamma", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("gamma", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Gamma(x)}
		},
		help: helpStrArgs{
			explanation: "`gamma` returns the Gamma function of x",
			signature:   "gamma(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "gamma(2.0) => 1.0",
		},
	},
	{
		Name: "_gcd",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("gcd", len(args), 2, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("gcd", 1, INTEGER_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("gcd", 2, INTEGER_OBJ, args[1].Type())
			}
			a, b := args[0].(*Integer).Value, args[1].(*Integer).Value
			return NewInteger(gcd(a, b))
		},
		help: helpStrArgs{
			explanation: "`gcd` returns the greatest common divisor (GCD) via Euclidean algorithm",
			signature:   "gcd(a: int, b: int) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "gcd(10,20) => 10",
		},
	},
	{
		Name: "_hypot",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("hypot", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("hypot", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("hypot", 2, FLOAT_OBJ, args[1].Type())
			}
			p := args[0].(*Float).Value
			q := args[1].(*Float).Value
			return &Float{Value: math.Hypot(p, q)}
		},
		help: helpStrArgs{
			explanation: "`hypot` returns sqrt(p*p + q*q), taking care to avoid unnecessary overflow and underflow",
			signature:   "hypot(p: float, q: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "hypot(3.0,4.0) => 5.0",
		},
	},
	{
		Name: "_ilogb",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("ilogb", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("ilogb", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return NewInteger(int64(math.Ilogb(x)))
		},
		help: helpStrArgs{
			explanation: "`ilogb` returns the binary exponent of x as an INTEGER",
			signature:   "ilogb(x: float) -> int",
			errors:      "InvalidArgCount,PositionalType",
			example:     "ilogb(203.0) => 7",
		},
	},
	{
		Name: "_inf",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("inf", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("inf", 1, INTEGER_OBJ, args[0].Type())
			}
			sign := args[0].(*Integer).Value
			return &Float{Value: math.Inf(int(sign))}
		},
		help: helpStrArgs{
			explanation: "`inf` returns positive infinity if sign >= 0, negative infinity if sign < 0",
			signature:   "inf(sign: int) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "inf(1) => +Inf",
		},
	},
	{
		Name: "_is_inf",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("is_inf", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("is_inf", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("is_inf", 2, INTEGER_OBJ, args[1].Type())
			}
			f := args[0].(*Float).Value
			sign := int(args[1].(*Integer).Value)
			return nativeToBooleanObject(math.IsInf(f, sign))
		},
		help: helpStrArgs{
			explanation: "`is_inf` reports whether f is an infinity, according to sign. if sign > 0 { f == +Inf } else if sign < 0 { f == -Inf } else if sign == 0 { f == +Inf || f == -Inf}",
			signature:   "is_inf(x: float, sign: int) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_inf(inf(1), 0) => true",
		},
	},
	{
		Name: "_is_NaN",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("is_NaN", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("is_NaN", 1, FLOAT_OBJ, args[0].Type())
			}
			f := args[0].(*Float).Value
			return nativeToBooleanObject(math.IsNaN(f))
		},
		help: helpStrArgs{
			explanation: "`is_NaN` reports whether f is not-a-number value",
			signature:   "is_NaN(x: float) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "is_NaN(NaN) => true",
		},
	},
	{
		Name: "_j0",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("j0", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("j0", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.J0(x)}
		},
		help: helpStrArgs{
			explanation: "`j0` returns the order-zero Bessel function of the first kind",
			signature:   "j0(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "j0(1.2) => 0.671133",
		},
	},
	{
		Name: "_j1",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("j1", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("j1", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.J1(x)}
		},
		help: helpStrArgs{
			explanation: "`j1` returns the order-one Bessel function of the first kind",
			signature:   "j1(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "j1(1.2) => 0.498289",
		},
	},
	{
		Name: "_jn",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("jn", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("jn", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("jn", 2, INTEGER_OBJ, args[1].Type())
			}
			n := int(args[1].(*Integer).Value)
			x := args[0].(*Float).Value
			return &Float{Value: math.Jn(n, x)}
		},
		help: helpStrArgs{
			explanation: "`jn` returns the order-n Bessel function of the first kind",
			signature:   "jn(x: float, n: int) -> float",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "jn(1.2, 3) => 0.032874",
		},
	},
	{
		Name: "_lcm",
		Fun: func(args ...Object) Object {
			if len(args) < 1 {
				return newInvalidArgCountError("lcm", len(args), 1, "as a list, or 2 or more")
			}
			if args[0].Type() == LIST_OBJ {
				l := args[0].(*List)
				ints := make([]int64, len(l.Elements))
				if len(l.Elements) < 2 {
					return newError("`lcm` error: list must be at least 2 elements long")
				}
				for i, e := range l.Elements {
					if e.Type() != INTEGER_OBJ {
						return newError("`lcm` error: all elements in list need to be INTEGER. got=%s", e.Type())
					}
					ints[i] = e.(*Integer).Value
				}
				if len(ints) > 2 {
					return NewInteger(lcm(ints[0], ints[1], ints[2:]...))
				}
				return NewInteger(lcm(ints[0], ints[1]))
			}
			if len(args) < 2 {
				return newInvalidArgCountError("lcm", len(args), 2, "or more")
			}
			if len(args) == 2 {
				if args[0].Type() != INTEGER_OBJ {
					return newPositionalTypeError("lcm", 1, INTEGER_OBJ, args[0].Type())
				}
				if args[1].Type() != INTEGER_OBJ {
					return newPositionalTypeError("lcm", 2, INTEGER_OBJ, args[1].Type())
				}
				return NewInteger(lcm(args[0].(*Integer).Value, args[1].(*Integer).Value))
			} else {
				ints := make([]int64, len(args))
				for i, e := range args {
					if e.Type() != INTEGER_OBJ {
						return newPositionalTypeError("lcm", i+1, INTEGER_OBJ, e.Type())
					}
					ints[i] = e.(*Integer).Value
				}
				return NewInteger(lcm(ints[0], ints[1], ints[2:]...))
			}
		},
		help: helpStrArgs{
			explanation: "`lcm` finds the Least Common Multiple (LCM) via GCD",
			signature:   "lcm(a: int, b: int, args: int) -> int || lcm(arg: list[int]) -> int",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "lcm(1,2,3,4) => 12",
		},
	},
	{
		Name: "_ldexp",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("ldexp", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("ldexp", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("ldexp", 2, INTEGER_OBJ, args[1].Type())
			}
			frac := args[0].(*Float).Value
			exp := int(args[1].(*Integer).Value)
			return &Float{Value: math.Ldexp(frac, exp)}
		},
		help: helpStrArgs{
			explanation: "`ldexp` is the inverse of frexp, returns frac x 2**exp.",
			signature:   "ldexp(frac: float, exp: int) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "ldexp(0.75, 2) => 3.0",
		},
	},
	{
		Name: "_lgamma",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("lgamma", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("lgamma", 1, FLOAT_OBJ, args[0].Type())
			}
			lgamma, sign := math.Lgamma(args[0].(*Float).Value)
			m := NewMapWithSize(2)
			m.SetStrKey("lgamma", &Float{Value: lgamma})
			m.SetStrKey("sign", NewInteger(int64(sign)))
			return m
		},
		help: helpStrArgs{
			explanation: "`lgamma` returns the natural logarithm and sign (-1 or +1) of gamma(x)",
			signature:   "lgamma(x: float) -> {lgamma: float, sign: int}",
			errors:      "InvalidArgCount,PositionalType",
			example:     "lgamma(2.3) => {lgamma: 0.154189, sign: 1}",
		},
	},
	{
		Name: "_log",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("log", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("log", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Log(x)}
		},
		help: helpStrArgs{
			explanation: "`log` returns the natural logarithm of x",
			signature:   "log(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "log(120.0) => 4.787492",
		},
	},
	{
		Name: "_log10",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("log10", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("log10", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Log10(x)}
		},
		help: helpStrArgs{
			explanation: "`log10` returns the decimal logarithm of x",
			signature:   "log10(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "log10(120.0) => 2.079181",
		},
	},
	{
		Name: "_log1p",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("log1p", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("log1p", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Log1p(x)}
		},
		help: helpStrArgs{
			explanation: "`log1p` returns the natural logarithm of 1 plus its argument x. it is more accurate than log(1 + x) when x is near zero",
			signature:   "log1p(x: float) -> null",
			errors:      "InvalidArgCount,PositionalType",
			example:     "log1p(0.2) => 0.182322",
		},
	},
	{
		Name: "_log2",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("log2", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("log2", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Log2(x)}
		},
		help: helpStrArgs{
			explanation: "`log2` returns the binary logarithm of x",
			signature:   "log2(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "log2(0.2) => -2.321928",
		},
	},
	{
		Name: "_logb",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("logb", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("logb", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Logb(x)}
		},
		help: helpStrArgs{
			explanation: "`logb` returns the binary exponent of x",
			signature:   "logb(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "logb(0.2) => -3.0",
		},
	},
	{
		Name: "_modf",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("modf", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("modf", 1, FLOAT_OBJ, args[0].Type())
			}
			i, frac := math.Modf(args[0].(*Float).Value)
			m := NewMapWithSize(2)
			m.SetStrKey("i", NewInteger(int64(i)))
			m.SetStrKey("frac", &Float{Value: frac})
			return m
		},
		help: helpStrArgs{
			explanation: "`modf` returns INTEGER and fractional FLOAT numbers that sum to f. both values have the same sign as f",
			signature:   "modf(x: float) -> {i: int, frac: float}",
			errors:      "InvalidArgCount,PositionalType",
			example:     "modf(10.1) => {i: 10, frac: 0.1}",
		},
	},
	{
		Name: "_next_after",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("next_after", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("next_after", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("next_after", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Nextafter(x, y)}
		},
		help: helpStrArgs{
			explanation: "`next_after` returns the next representable FLOAT value after x towards y",
			signature:   "next_after(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "next_after(3.1, 5.0) => 3.1",
		},
	},
	{
		Name: "_remainder",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("remainder", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("remainder", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("remainder", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Remainder(x, y)}
		},
		help: helpStrArgs{
			explanation: "`remainder` returns the FLOAT remainder of x/y",
			signature:   "remainder(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "remainder(98.2,38.3) => -16.7",
		},
	},
	{
		Name: "_round",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("round", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("round", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Round(x)}
		},
		help: helpStrArgs{
			explanation: "`round` returns the nearest integer as a float, rounding half away from zero",
			signature:   "round(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "round(3.5) => 4.0",
		},
	},
	{
		Name: "_round_to_even",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("round_to_even", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("round_to_even", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.RoundToEven(x)}
		},
		help: helpStrArgs{
			explanation: "`round_to_even` returns the nearest integer as a float, rounding ties to even",
			signature:   "round_to_even(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "round_to_even(3.2) => 3.0",
		},
	},
	{
		Name: "_signbit",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("signbit", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("signbit", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return nativeToBooleanObject(math.Signbit(x))
		},
		help: helpStrArgs{
			explanation: "`signbit` reports whether x is negative or negative zero",
			signature:   "signbit(x: float) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "signbit(-3.0) => true",
		},
	},
	{
		Name: "_sin",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sin", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("sin", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Sin(x)}
		},
		help: helpStrArgs{
			explanation: "`sin` returns the sine of the radian argument x",
			signature:   "sin(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "sin(0.5) => 0.479426",
		},
	},
	{
		Name: "_sincos",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sincos", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("sincos", 1, FLOAT_OBJ, args[0].Type())
			}
			sin, cos := math.Sincos(args[0].(*Float).Value)
			m := NewMapWithSize(2)
			m.SetStrKey("sin", &Float{Value: sin})
			m.SetStrKey("cos", &Float{Value: cos})
			return m
		},
		help: helpStrArgs{
			explanation: "`sincos` returns sin(x), cos(x)",
			signature:   "sincos(x: float) -> {sin: float, cos: float}",
			errors:      "InvalidArgCount,PositionalType",
			example:     "sincos(0.5) => {sin: 0.479426, cos: 0.877583}",
		},
	},
	{
		Name: "_sinh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sinh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("sinh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Sinh(x)}
		},
		help: helpStrArgs{
			explanation: "`sinh` returns the hyperbolic sine of x",
			signature:   "sinh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "sinh(0.5) => 0.521095",
		},
	},
	{
		Name: "_tan",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("tan", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("tan", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Tan(x)}
		},
		help: helpStrArgs{
			explanation: "`tan` returns the tangent of the radian argument x",
			signature:   "tan(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "tan(0.5) => 0.546302",
		},
	},
	{
		Name: "_tanh",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("tanh", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("tanh", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Tanh(x)}
		},
		help: helpStrArgs{
			explanation: "`tanh` returns the hyperbolic tangent of x",
			signature:   "tanh(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "tanh(0.5) => 0.462117",
		},
	},
	{
		Name: "_trunc",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("trunc", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("trunc", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Trunc(x)}
		},
		help: helpStrArgs{
			explanation: "`trunc` returns the integer value of x as a FLOAT",
			signature:   "trunc(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "trunc(2.5) => 2.0",
		},
	},
	{
		Name: "_y0",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("y0", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("y0", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Y0(x)}
		},
		help: helpStrArgs{
			explanation: "`y0` returns the order-zero Bessel function of the second kind",
			signature:   "y0(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "y0(2.0) => 0.510376",
		},
	},
	{
		Name: "_y1",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("y1", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("y1", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Y1(x)}
		},
		help: helpStrArgs{
			explanation: "`y1` returns the order-one Bessel function of the second kind",
			signature:   "y1(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "y1(2.0) => -0.107032",
		},
	},
	{
		Name: "_yn",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("yn", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("yn", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != INTEGER_OBJ {
				return newPositionalTypeError("yn", 2, INTEGER_OBJ, args[1].Type())
			}
			n := int(args[1].(*Integer).Value)
			x := args[0].(*Float).Value
			return &Float{Value: math.Yn(n, x)}
		},
		help: helpStrArgs{
			explanation: "`yn` returns the order-n Bessel function of the second kind",
			signature:   "yn(x: float, n: int) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "yn(3.0, 5) => -1.905946",
		},
	},
	{
		Name: "_exp",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("exp", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("exp", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Exp(x)}
		},
		help: helpStrArgs{
			explanation: "`exp` returns the base-e exponential of x",
			signature:   "exp(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "exp(1.0) => 2.718282",
		},
	},
	{
		Name: "_exp2",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("exp2", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("exp2", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Exp2(x)}
		},
		help: helpStrArgs{
			explanation: "`exp2` returns the base-2 exponential of x",
			signature:   "exp2(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "exp2(3.0) => 8.0",
		},
	},
	{
		Name: "_expm1",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("expm1", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("expm1", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			return &Float{Value: math.Expm1(x)}
		},
		help: helpStrArgs{
			explanation: "`expm1` returns e**x - 1, as a floating-point value",
			signature:   "expm1(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "expm1(0.0) => 0.0",
		},
	},
	{
		Name: "_fmod",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("fmod", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("fmod", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("fmod", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Mod(x, y)}
		},
		help: helpStrArgs{
			explanation: "`fmod` returns the floating-point remainder of x/y",
			signature:   "fmod(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "fmod(9.5, 3.0) => 0.5",
		},
	},
	{
		Name: "_pow",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("pow", len(args), 2, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("pow", 1, FLOAT_OBJ, args[0].Type())
			}
			if args[1].Type() != FLOAT_OBJ {
				return newPositionalTypeError("pow", 2, FLOAT_OBJ, args[1].Type())
			}
			x := args[0].(*Float).Value
			y := args[1].(*Float).Value
			return &Float{Value: math.Pow(x, y)}
		},
		help: helpStrArgs{
			explanation: "`pow` returns x raised to the power of y",
			signature:   "pow(x: float, y: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "pow(2.0, 8.0) => 256.0",
		},
	},
	{
		Name: "_signum",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("signum", len(args), 1, "")
			}
			if args[0].Type() != FLOAT_OBJ {
				return newPositionalTypeError("signum", 1, FLOAT_OBJ, args[0].Type())
			}
			x := args[0].(*Float).Value
			var sign float64
			if x > 0 {
				sign = 1
			} else if x < 0 {
				sign = -1
			}
			return &Float{Value: sign}
		},
		help: helpStrArgs{
			explanation: "`signum` returns the sign of x as a FLOAT: -1.0, 0.0, or 1.0",
			signature:   "signum(x: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "signum(-5.0) => -1.0\nsignum(0.0) => 0.0\nsignum(5.0) => 1.0",
		},
	},
	{
		Name: "_seed",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`seed` sets the seed for the pseudo-random number generator and returns a BOOLEAN",
			signature:   "seed(n: int) -> bool",
			errors:      "InvalidArgCount,PositionalType",
			example:     "seed(42) => true",
		},
	},
	{
		Name: "_gauss",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`gauss` returns a FLOAT from a normal (Gaussian) distribution with given mean and standard deviation",
			signature:   "gauss(mean: float, stddev: float) -> float",
			errors:      "InvalidArgCount,PositionalType",
			example:     "gauss(0.0, 1.0) => 0.534219",
		},
	},
	{
		Name: "_weighted_choice",
		Fun:  nil,
		help: helpStrArgs{
			explanation: "`weighted_choice` returns a randomly chosen item from the items list, weighted by the corresponding weights list",
			signature:   "weighted_choice(items: list, weights: list[float]) -> any",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "weighted_choice([10,20,30],[1,1,1]) => 20",
		},
	},
	{
		Name: "_max",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("max", len(args), 2, "")
			}
			cmp, ok := compareMaxMinObjects(args[0], args[1])
			if !ok {
				if _, ok := compareMaxMinObjects(args[0], args[0]); !ok {
					return newPositionalTypeError("max", 1, "number", args[0].Type())
				}
				return newPositionalTypeError("max", 2, "number", args[1].Type())
			}
			if cmp > 0 {
				return args[0]
			}
			return args[1]
		},
		help: helpStrArgs{
			explanation: "`max` returns the larger of the 2 values passed in",
			signature:   "max(x: num, y: num) -> num",
			errors:      "InvalidArgCount,PositionalType",
			example:     "max(1, 2) => 2",
		},
	},
	{
		Name: "_min",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("min", len(args), 2, "")
			}
			cmp, ok := compareMaxMinObjects(args[0], args[1])
			if !ok {
				if _, ok := compareMaxMinObjects(args[0], args[0]); !ok {
					return newPositionalTypeError("min", 1, "number", args[0].Type())
				}
				return newPositionalTypeError("min", 2, "number", args[1].Type())
			}
			if cmp < 0 {
				return args[0]
			}
			return args[1]
		},
		help: helpStrArgs{
			explanation: "`min` returns the smaller of the 2 values passed in",
			signature:   "min(x: num, y: num) -> num",
			errors:      "InvalidArgCount,PositionalType",
			example:     "min(1, 2) => 1",
		},
	},
	{
		Name: "_abs",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("abs", len(args), 1, "")
			}
			switch v := args[0].(type) {
			case *Integer:
				if v.Value >= 0 {
					return args[0]
				}
				if v.Value == math.MinInt64 {
					return &BigInteger{Value: new(big.Int).Abs(big.NewInt(v.Value))}
				}
				return NewInteger(-v.Value)
			case *UInteger:
				return args[0]
			case *Float:
				if v.Value < 0 {
					return &Float{Value: -v.Value}
				}
				return args[0]
			case *BigInteger:
				if v.Value.Sign() < 0 {
					return &BigInteger{Value: new(big.Int).Abs(v.Value)}
				}
				return args[0]
			case *BigFloat:
				if v.Value.IsNegative() {
					return &BigFloat{Value: v.Value.Neg()}
				}
				return args[0]
			default:
				return newPositionalTypeError("abs", 1, "number", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`abs` returns the absolute value of the number passed in",
			signature:   "abs(x: num) -> num",
			errors:      "InvalidArgCount,PositionalType",
			example:     "abs(-2) => 2",
		},
	},
	{
		Name: "_sqrt",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sqrt", len(args), 1, "")
			}
			switch v := args[0].(type) {
			case *Float:
				return &Float{Value: math.Sqrt(v.Value)}
			case *Integer:
				return &Float{Value: math.Sqrt(float64(v.Value))}
			case *UInteger:
				return &Float{Value: math.Sqrt(float64(v.Value))}
			case *BigInteger:
				return &BigFloat{Value: decimal.NewFromBigInt(v.Value, 0).Pow(decimal.NewFromFloat(0.5))}
			case *BigFloat:
				return &BigFloat{Value: v.Value.Pow(decimal.NewFromFloat(0.5))}
			default:
				return newPositionalTypeError("sqrt", 1, "number", args[0].Type())
			}
		},
		help: helpStrArgs{
			explanation: "`sqrt` returns the square root of the number passed in",
			signature:   "sqrt(x: num) -> num",
			errors:      "InvalidArgCount,PositionalType",
			example:     "sqrt(4) => 2.0",
		},
	},
	{
		Name: "_sum",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sum", len(args), 1, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("sum", 1, LIST_OBJ, args[0].Type())
			}
			sum, ok := sumMathNumbers(args[0].(*List).Elements)
			if !ok {
				return newError("`sum` error: list contains a non-number or incompatible numeric value")
			}
			return sum
		},
		help: helpStrArgs{
			explanation: "`sum` adds up all the numbers of the list passed in",
			signature:   "sum(x: list[num]) -> num",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "sum([1, 2, 3]) => 6",
		},
	},
}
